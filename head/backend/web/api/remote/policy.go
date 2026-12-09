package remote

import (
	"errors"
	"net/http"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/config"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/security"
	"github.com/gin-gonic/gin"
)

var (
	errRemoteManagementDisabled = errors.New("站点未启用远程管理")
	errAgentTooOld              = errors.New("Agent 版本过旧，请升级")
	errAgentRemoteDisabled      = errors.New("节点未启用远程控制")
	errRemoteOriginDenied       = errors.New("Remote origin is not allowed")
	errRemoteQueueFull          = errors.New("远程事件队列已满，请稍后重试")
	errRemoteClientOffline      = errors.New("Client is offline")
)

func RemoteManagementEnabled() bool {
	enabled, err := config.GetAs[bool](config.AllowRemoteManagementKey, false)
	return err == nil && enabled
}

func ensureRemoteAllowed(client models.Client) error {
	if !RemoteManagementEnabled() {
		return errRemoteManagementDisabled
	}
	return AgentRemoteAllowed(client)
}

func AgentRemoteAllowed(client models.Client) error {
	if client.RemoteProtocol != 2 {
		return errAgentTooOld
	}
	if !client.RemoteControlEnabled {
		return errAgentRemoteDisabled
	}
	return nil
}

// Empty allowlist is the legacy total switch. New Agents independently enforce
// the same feature gates; the panel must not advertise an unavailable action.
func AgentPermissionAllowed(client models.Client, name string) bool {
	if AgentRemoteAllowed(client) != nil {
		return false
	}
	if client.RemotePermissions == "" {
		return name != "containers"
	}
	for _, v := range strings.Split(client.RemotePermissions, ",") {
		if v == name {
			return true
		}
	}
	return false
}

func remotePolicyStatus(err error) int {
	switch {
	case errors.Is(err, errRemoteManagementDisabled), errors.Is(err, errAgentRemoteDisabled),
		errors.Is(err, errAgentTooOld):
		return http.StatusConflict
	default:
		return http.StatusForbidden
	}
}

func rejectIfRemoteOriginDenied(c *gin.Context) bool {
	if security.RemoteOriginAllowed(c.Request) {
		return true
	}
	api.RespondError(c, http.StatusForbidden, errRemoteOriginDenied.Error())
	return false
}
