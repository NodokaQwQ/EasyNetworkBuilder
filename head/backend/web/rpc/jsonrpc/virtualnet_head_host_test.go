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
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/hostctl"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/remotectl"
	"github.com/google/uuid"
)

func TestHeadHostSaveRequiresExplicitReauthenticationAndPinsEndpoint(t *testing.T) {
	db := dbcore.GetDBInstance()
	previous, err := config.GetAs[bool](config.AllowRemoteManagementKey, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = config.Set(config.AllowRemoteManagementKey, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.Set(config.AllowRemoteManagementKey, previous) })
	user := models.User{UUID: uuid.NewString(), Username: "head-host-" + uuid.NewString()[:8], Passwd: "unused"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	login, err := accounts.CreateSession(user.UUID, 3600, "test", "127.0.0.1", "password")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		hostctl.ClosePeer(virtualnet.HeadHostPeerID)
		_ = accounts.DeleteSession(login)
		_ = db.Where("uuid = ?", user.UUID).Delete(&models.User{}).Error
		_ = db.Where("peer_id = ?", virtualnet.HeadHostPeerID).Delete(&virtualnet.Profile{}).Error
		_ = db.Where("peer_id = ?", virtualnet.HeadHostPeerID).Delete(&virtualnet.Policy{}).Error
	})
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewUserPrincipal(user.UUID), UserUUID: user.UUID, SessionToken: login})
	params := map[string]any{"peer_id": virtualnet.HeadHostPeerID, "address": "127.0.0.1", "port": 22, "username": "operator", "fingerprint": "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "auth_type": "password", "password": "test-fixture", "page_id": "head-host-test"}
	req := &rpc.JsonRpcRequest{Params: params}
	for _, handler := range []rpc.Handler{virtualnetSave, virtualnetFingerprint} {
		if _, e := handler(ctx, req); e == nil {
			t.Fatal("unconfirmed Head host endpoint accepted")
		}
	}
	params["head_host_confirmed"] = true
	if _, e := virtualnetSave(ctx, req); e == nil {
		t.Fatal("missing grant accepted")
	}
	grant, _, err := remotectl.IssueGrant(user.UUID, login, remotectl.ScopeRemote, "head-host-test")
	if err != nil {
		t.Fatal(err)
	}
	params["grant"] = grant
	params["address"] = "169.254.169.254"
	value, e := virtualnetSave(ctx, req)
	if e != nil {
		t.Fatal(e.Message)
	}
	result := value.(map[string]any)
	if result["error"] == nil || result["next_grant"] == nil || result["saved"] != nil {
		t.Fatal("failed resolution lost grant rotation", result)
	}
	params["address"] = "127.0.0.1"
	if _, e := virtualnetSave(ctx, req); e == nil {
		t.Fatal("consumed grant replay accepted")
	}
	params["grant"] = result["next_grant"]
	value, e = virtualnetSave(ctx, req)
	if e != nil || value.(map[string]any)["saved"] != true {
		t.Fatal(value, e)
	}
	p, err := loadVirtualnetProfile(ctx, req)
	if err != nil || p.Address != "127.0.0.1" || !p.CredentialsPresent() || p.Password == "test-fixture" {
		t.Fatal("local profile was not encrypted or discovery was required", err)
	}
	policy, err := virtualnet.LoadPolicy(db, p.PeerID)
	if err != nil || policy.HostTerminal || policy.HostFiles || policy.HostExec || policy.NodeContainers {
		t.Fatal("implicit host permissions granted", err)
	}
	// The UUID-based workbench can issue a local ticket without Agent or EasyTier.
	p.NodeUUID = uuid.NewString()
	if err = db.Save(&p).Error; err != nil {
		t.Fatal(err)
	}
	policy.HostTerminal = true
	if err = virtualnet.SavePolicy(db, policy); err != nil {
		t.Fatal(err)
	}
	params["grant"] = value.(map[string]any)["next_grant"]
	params["uuid"] = p.NodeUUID
	value, e = virtualnetWorkspaceTerminal(ctx, req)
	if e != nil || value.(map[string]any)["ticket"] == nil || value.(map[string]any)["address"] != p.Address {
		t.Fatal("local workspace ticket failed", value, e)
	}
	params["peer_id"] = "42"
	if _, e := virtualnetSave(ctx, req); e == nil {
		t.Fatal("local exception leaked to normal peers")
	}
	params["peer_id"] = virtualnet.HeadHostPeerID
	if err = config.Set(config.AllowRemoteManagementKey, false); err != nil {
		t.Fatal(err)
	}
	if _, err = loadVirtualnetProfile(ctx, req); err == nil {
		t.Fatal("Head host maintenance ignored site remote switch")
	}
}
