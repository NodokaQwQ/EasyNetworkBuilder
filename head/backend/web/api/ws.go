package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/trafficledger"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/config"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	agent_runtime "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

const (
	wsClientsSnapshotTTL           = 500 * time.Millisecond
	maxPublicClientsWSMessageBytes = 4096
	publicClientsWSIdleTimeout     = 2 * time.Minute
	publicClientsWSWriteTimeout    = 10 * time.Second
)

type wsClientsSnapshotKey struct {
	db       *gorm.DB
	cacheGen uint64
	isLogin  bool
	group    string
}

type wsClientsSnapshotEntry struct {
	payload []byte
	expires time.Time
}

var (
	wsSnapshotMu     sync.RWMutex
	wsSnapshotCache  = make(map[wsClientsSnapshotKey]wsClientsSnapshotEntry)
	wsSnapshotFlight singleflight.Group
)

type wsClientsPayload struct {
	Online []string             `json:"online"`
	Data   map[string]v2.Report `json:"data"`
}

func loadWSHiddenAndGroupMaps(db *gorm.DB, needHidden, needGroup bool, group, targetUUID string) (map[string]bool, map[string]bool) {
	if (!needHidden && !needGroup) || db == nil {
		return nil, nil
	}
	var hiddenMap map[string]bool
	if needHidden {
		hiddenMap = make(map[string]bool)
	}
	var groupMap map[string]bool
	if needGroup {
		groupMap = make(map[string]bool)
	}
	q := db.Model(&models.Client{})
	if targetUUID != "" {
		q = q.Where("uuid = ?", targetUUID)
	}
	switch {
	case needHidden && !needGroup:
		var uuids []string
		_ = q.Where("hidden = ?", true).Pluck("uuid", &uuids).Error
		for _, id := range uuids {
			hiddenMap[id] = true
		}
	case !needHidden && needGroup:
		var uuids []string
		_ = q.Where("\"group\" = ?", group).Pluck("uuid", &uuids).Error
		for _, id := range uuids {
			groupMap[id] = true
		}
	default:
		var rows []struct {
			UUID   string
			Hidden bool
			Group  string
		}
		_ = q.Select("uuid", "hidden", "group").Where("hidden = ? OR \"group\" = ?", true, group).Scan(&rows).Error
		for _, cli := range rows {
			if cli.Hidden {
				hiddenMap[cli.UUID] = true
			}
			if cli.Group == group {
				groupMap[cli.UUID] = true
			}
		}
	}
	return hiddenMap, groupMap
}

func buildWSClientsPayload(ctx context.Context, db *gorm.DB, isLogin bool, group, targetUUID string) wsClientsPayload {
	resp := wsClientsPayload{
		Online: []string{},
		Data:   map[string]v2.Report{},
	}
	needHidden := !isLogin
	needGroup := group != ""
	hiddenMap, groupMap := loadWSHiddenAndGroupMaps(db, needHidden, needGroup, group, targetUUID)

	for _, key := range agent_runtime.GetAllOnlineUUIDs() {
		if needHidden && hiddenMap[key] {
			continue
		}
		if needGroup && !groupMap[key] {
			continue
		}
		if targetUUID != "" && key != targetUUID {
			continue
		}
		resp.Online = append(resp.Online, key)
	}

	calibrated, _ := trafficledger.CurrentCalibratedCycleUsages(ctx, db, time.Now().UTC())
	addReport := func(key string, report *v2.Report) {
		if report == nil {
			return
		}
		if needHidden && hiddenMap[key] {
			return
		}
		if needGroup && !groupMap[key] {
			return
		}
		report.UUID = "" // 不暴露 uuid
		if report.CPU.Usage == 0 {
			report.CPU.Usage = 0.01
		}
		if usage, ok := calibrated[key]; ok {
			report.Network.TotalUp = usage.Up
			report.Network.TotalDown = usage.Down
		}
		resp.Data[key] = *report
	}
	if targetUUID != "" {
		if report, ok := agent_runtime.GetLatestReportByUUID(targetUUID); ok {
			addReport(targetUUID, report)
		}
	} else {
		for key, report := range agent_runtime.GetLatestReport() {
			addReport(key, report)
		}
	}
	return resp
}

func getCachedWSClientsSnapshot(ctx context.Context, db *gorm.DB, isLogin bool, group string) ([]byte, error) {
	cacheGen := clients.CacheGeneration()
	key := wsClientsSnapshotKey{
		db:       db,
		cacheGen: cacheGen,
		isLogin:  isLogin,
		group:    group,
	}
	now := time.Now()

	wsSnapshotMu.RLock()
	if entry, ok := wsSnapshotCache[key]; ok && now.Before(entry.expires) {
		wsSnapshotMu.RUnlock()
		return entry.payload, nil
	}
	wsSnapshotMu.RUnlock()

	sfKey := fmt.Sprintf("%p|%d|%t|%s", db, cacheGen, isLogin, group)
	val, err, _ := wsSnapshotFlight.Do(sfKey, func() (any, error) {
		checkNow := time.Now()
		wsSnapshotMu.RLock()
		if entry, ok := wsSnapshotCache[key]; ok && checkNow.Before(entry.expires) {
			wsSnapshotMu.RUnlock()
			return entry.payload, nil
		}
		wsSnapshotMu.RUnlock()

		resp := buildWSClientsPayload(ctx, db, isLogin, group, "")
		encoded, marshalErr := json.Marshal(gin.H{"status": "success", "data": resp})
		if marshalErr != nil {
			return nil, marshalErr
		}

		wsSnapshotMu.Lock()
		if len(wsSnapshotCache) >= 32 {
			for k, v := range wsSnapshotCache {
				if !checkNow.Before(v.expires) {
					delete(wsSnapshotCache, k)
				}
			}
			if len(wsSnapshotCache) >= 32 {
				wsSnapshotCache = make(map[wsClientsSnapshotKey]wsClientsSnapshotEntry)
			}
		}
		wsSnapshotCache[key] = wsClientsSnapshotEntry{
			payload: encoded,
			expires: time.Now().Add(wsClientsSnapshotTTL),
		}
		wsSnapshotMu.Unlock()
		return encoded, nil
	})
	if err != nil {
		return nil, err
	}
	return val.([]byte), nil
}

func GetClients(c *gin.Context) {
	// 升级到ws
	if !IsWebSocketUpgrade(c) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "error": "Require WebSocket upgrade"})
		return
	}
	// Upgrade the HTTP connection to a WebSocket connection
	conn, err := UpgradeWebSocket(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "error": "Failed to upgrade to WebSocket." + err.Error()})
		return
	}
	defer conn.Close()
	conn.SetReadLimit(maxPublicClientsWSMessageBytes)

	// 初始化用户信息
	session, _ := c.Cookie("session_token")
	authHeader := c.GetHeader("Authorization")
	userUUID := ""
	wasUserLogin := false
	wasAPIKeyLogin := false
	if isApiKeyValid(authHeader) {
		wasAPIKeyLogin = true
	} else if session != "" {
		if user, err := accounts.GetUserBySession(session); err == nil && user.UUID != "" {
			userUUID = user.UUID
			wasUserLogin = true
		}
	}
	group := strings.TrimSpace(c.Query("group"))

	// 请求
	for {
		_ = conn.SetReadDeadline(time.Now().Add(publicClientsWSIdleTimeout))
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		isLogin := false
		switch {
		case wasAPIKeyLogin:
			if !isApiKeyValid(authHeader) {
				return
			}
			isLogin = true
		case wasUserLogin:
			if !accounts.SessionStillValid(userUUID, session) {
				return
			}
			isLogin = true
		default:
			if privateSite, _ := config.GetAs[bool](config.PrivateSiteKey, false); privateSite && !hasTempAccess(c) {
				return
			}
		}
		message := string(data)

		if message == "get" {
			payload, snapErr := getCachedWSClientsSnapshot(c.Request.Context(), dbcore.GetDBInstance(), isLogin, group)
			if snapErr != nil {
				_ = conn.SetWriteDeadline(time.Now().Add(publicClientsWSWriteTimeout))
				if conn.WriteJSON(gin.H{"status": "error", "error": snapErr.Error()}) != nil {
					return
				}
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(publicClientsWSWriteTimeout))
			if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
			continue
		}

		if !strings.HasPrefix(message, "get ") {
			_ = conn.SetWriteDeadline(time.Now().Add(publicClientsWSWriteTimeout))
			if conn.WriteJSON(gin.H{"status": "error", "error": "Invalid message"}) != nil {
				return
			}
			continue
		}
		uuID := strings.TrimSpace(strings.TrimPrefix(message, "get "))
		resp := buildWSClientsPayload(c.Request.Context(), dbcore.GetDBInstance(), isLogin, group, uuID)
		_ = conn.SetWriteDeadline(time.Now().Add(publicClientsWSWriteTimeout))
		if err := conn.WriteJSON(gin.H{"status": "success", "data": resp}); err != nil {
			return
		}
	}
}
