package jsonrpc

import (
	"context"
	"testing"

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
	for _, handler := range []rpc.Handler{servicesList, servicesOperation} {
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
	})
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewUserPrincipal(user.UUID), UserUUID: user.UUID, SessionToken: login})
	request := func(grant string) *rpc.JsonRpcRequest {
		return &rpc.JsonRpcRequest{Params: map[string]any{"profile_id": p.PeerID, "action": "policy", "confirmed": true, "page_id": "services-page", "grant": grant, "policy": map[string]any{"enabled": true, "transport": "virtual", "interval_seconds": 60, "revision": 0}}}
	}
	if _, e := servicesOperation(ctx, request("")); e == nil {
		t.Fatal("missing grant accepted")
	}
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
	if err = config.Set(config.AllowRemoteManagementKey, false); err != nil {
		t.Fatal(err)
	}
	if _, e = servicesOperation(ctx, request(r["next_grant"].(string))); e == nil {
		t.Fatal("disabled site accepted")
	}
}
