package jsonrpc

import (
	"context"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/config"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/remotectl"
	"github.com/google/uuid"
)

func TestServicesRequiresHumanAndReauthentication(t *testing.T) {
	for _, handler := range []rpc.Handler{servicesList, servicesOperation, servicesNginx, servicesNginxConfig} {
		if _, e := handler(context.Background(), &rpc.JsonRpcRequest{}); e == nil {
			t.Fatal("anonymous accepted")
		}
		ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewAPIKeyPrincipal(), SessionToken: "fixture"})
		if _, e := handler(ctx, &rpc.JsonRpcRequest{}); e == nil {
			t.Fatal("API key accepted")
		}
	}
	db := dbcore.GetDBInstance()
	previous, _ := config.GetAs[bool](config.AllowRemoteManagementKey, false)
	if err := config.Set(config.AllowRemoteManagementKey, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.Set(config.AllowRemoteManagementKey, previous) })
	user := models.User{UUID: uuid.NewString(), Username: "services-" + uuid.NewString()[:8], Passwd: "unused"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	login, err := accounts.CreateSession(user.UUID, 3600, "test", "127.0.0.1", "password")
	if err != nil {
		t.Fatal(err)
	}
	p := virtualnet.Profile{PeerID: "services-" + uuid.NewString(), Address: "192.0.2.10", AuthType: "password", Password: "fixture"}
	if err = db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = accounts.DeleteSession(login)
		_ = db.Where("uuid = ?", user.UUID).Delete(&models.User{}).Error
		_ = db.Where("peer_id = ?", p.PeerID).Delete(&virtualnet.Profile{}).Error
		_ = db.Where("profile_id = ?", p.PeerID).Delete(&virtualnet.ServicePolicy{}).Error
		_ = db.Where("profile_id = ?", p.PeerID).Delete(&virtualnet.ServiceTask{}).Error
	})
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewUserPrincipal(user.UUID), UserUUID: user.UUID, SessionToken: login, RequestHost: "panel.example.test:8443"})
	for _, params := range []map[string]any{
		{"profile_id": p.PeerID, "action": "install"},
		{"profile_id": p.PeerID, "action": "install", "confirmed": true},
		{"profile_id": p.PeerID, "action": "remove", "confirmed": true},
		{"profile_id": p.PeerID, "action": "proxy-save", "confirmed": true},
	} {
		if _, e := servicesNginx(ctx, &rpc.JsonRpcRequest{Params: params}); e == nil {
			t.Fatalf("unauthorized Nginx action accepted: %v", params)
		}
	}
	preview := &rpc.JsonRpcRequest{Params: map[string]any{
		"profile_id": p.PeerID, "action": "proxy-preview", "site": virtualnet.NginxProxy{Domain: "panel.example.test", Upstream: "http://127.0.0.1:8080"},
	}}
	if _, e := servicesNginx(ctx, preview); e == nil {
		t.Fatal("reverse proxy accepted the current panel domain")
	}
	request := func(grant string) *rpc.JsonRpcRequest {
		return &rpc.JsonRpcRequest{Params: map[string]any{"profile_id": p.PeerID, "action": "policy", "confirmed": true, "page_id": "services-page", "grant": grant, "policy": map[string]any{"enabled": true, "transport": "virtual", "interval_seconds": 60, "revision": 0}}}
	}
	if _, e := servicesOperation(ctx, request("")); e == nil {
		t.Fatal("missing grant accepted")
	}
	t.Run("Nginx confirmation covers proxy and sync only", func(t *testing.T) {
		// Stop both handlers after authorization, before any SSH connection.
		unlock, err := virtualnet.LockServiceHost(p.PeerID)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		grant, deadline, err := remotectl.IssueGrant(user.UUID, login, remotectl.ScopeNginx, "services-page")
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range []struct {
			handler rpc.Handler
			action  string
		}{{servicesNginx, "proxy-list"}, {servicesNginxConfig, "sync"}} {
			if _, e := servicesOperation(ctx, request(grant)); e == nil || e.Message != remotectl.ErrGrantScope.Error() {
				t.Fatal("Nginx grant was not isolated from other host operations")
			}
			req := &rpc.JsonRpcRequest{Params: map[string]any{"profile_id": p.PeerID, "action": step.action, "confirmed": true, "page_id": "services-page", "grant": grant}}
			value, e := step.handler(ctx, req)
			if e != nil {
				t.Fatal(e.Message)
			}
			result := value.(map[string]any)
			next, _ := result["next_grant"].(string)
			if next == "" || next == grant || result["grant_expires"] != deadline {
				t.Fatalf("%s failed to rotate within the original window", step.action)
			}
			grant = next
		}
	})
	grant, _, err := remotectl.IssueGrant(user.UUID, login, remotectl.ScopeRemote, "services-page")
	if err != nil {
		t.Fatal(err)
	}
	value, e := servicesOperation(ctx, request(grant))
	if e != nil {
		t.Fatal(e.Message)
	}
	r := value.(map[string]any)
	if r["error"] != nil || r["saved"] != true || r["next_grant"] == nil {
		t.Fatal(r)
	}
	if _, e = servicesOperation(ctx, request(grant)); e == nil {
		t.Fatal("grant replay accepted")
	}
	value, e = servicesOperation(ctx, request(r["next_grant"].(string)))
	if e != nil {
		t.Fatal(e.Message)
	}
	r = value.(map[string]any)
	if r["error"] == nil || r["next_grant"] == nil {
		t.Fatal("CAS failure lost rotated grant", r)
	}
	value, e = servicesNginx(ctx, &rpc.JsonRpcRequest{Params: map[string]any{
		"action": "proxy-save", "confirmed": true, "profile_id": p.PeerID,
		"page_id": "services-page", "grant": r["next_grant"],
		"site": virtualnet.NginxProxy{Domain: "app.example.test", Upstream: "http://127.0.0.1:8080", TLS: "upload"},
	}})
	if e != nil {
		t.Fatal(e.Message)
	}
	r = value.(map[string]any)
	if r["error"] != "请通过 HTTPS 打开控制台后再上传证书和私钥" || r["next_grant"] == nil {
		t.Fatal("TLS upload did not require HTTPS", r)
	}
	install := &rpc.JsonRpcRequest{Params: map[string]any{
		"action": "install", "confirmed": true, "profile_id": p.PeerID,
		"page_id": "services-page", "grant": r["next_grant"],
	}}
	value, e = servicesNginx(ctx, install)
	if e != nil {
		t.Fatal(e.Message)
	}
	accepted := value.(map[string]any)
	task, ok := accepted["task"].(virtualnet.ServiceTask)
	if !ok || task.Status != "running" || task.ProfileID != p.PeerID {
		t.Fatalf("Nginx install was not queued: %v", accepted)
	}
	if _, e = servicesNginx(ctx, install); e == nil {
		t.Fatal("Nginx installation accepted the same grant twice")
	}
	// The fixture has no verified fingerprint; the background operation fails
	// before SSH and persists a result that a fresh status request can retrieve.
	statusRequest := &rpc.JsonRpcRequest{Params: map[string]any{"action": "status", "profile_id": p.PeerID}}
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		value, e = servicesNginx(ctx, statusRequest)
		if e != nil {
			t.Fatal(e.Message)
		}
		latest, _ := value.(map[string]any)["task"].(virtualnet.ServiceTask)
		if latest.ID == task.ID && latest.Status == "failed" && latest.FinishedAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Nginx installation result was not persisted")
		}
	}
	if err = config.Set(config.AllowRemoteManagementKey, false); err != nil {
		t.Fatal(err)
	}
	if _, e = servicesNginx(ctx, statusRequest); e == nil {
		t.Fatal("Nginx status accepted when remote management was disabled")
	}
	if _, e = servicesOperation(ctx, request(r["next_grant"].(string))); e == nil {
		t.Fatal("disabled site accepted")
	}
}
