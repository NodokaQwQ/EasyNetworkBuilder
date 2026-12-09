package jsonrpc

import (
	"context"
	"errors"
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

func TestWorkspaceTicketRequiresHostPolicyAndGrantNotAgentOnline(t *testing.T) {
	db := dbcore.GetDBInstance()
	previous, err := config.GetAs[bool](config.AllowRemoteManagementKey, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = config.Set(config.AllowRemoteManagementKey, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.Set(config.AllowRemoteManagementKey, previous) })
	user := models.User{UUID: uuid.NewString(), Username: "workspace-" + uuid.NewString()[:8], Passwd: "unused"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	login, err := accounts.CreateSession(user.UUID, 3600, "test-ua", "127.0.0.1", "password")
	if err != nil {
		t.Fatal(err)
	}
	p := virtualnet.Profile{PeerID: "workspace-" + uuid.NewString(), HostID: "linked-host", VirtualIPv4: "100.99.1.2", Address: "203.0.113.8", Port: 2222, Username: "operator", AuthType: "password", Password: "encrypted-fixture", NodeUUID: uuid.NewString()}
	if err = db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	policy := virtualnet.PolicyInput{Policy: virtualnet.Policy{PeerID: p.PeerID, HostTerminal: true, HostFiles: true}}
	if err = virtualnet.SavePolicy(db, policy); err != nil {
		t.Fatal(err)
	}
	oldObserver := virtualnet.NetworkObserver
	virtualnet.NetworkObserver = func(context.Context) (virtualnet.Discovery, bool, error) {
		return virtualnet.Discovery{Peers: []virtualnet.Peer{{ID: p.PeerID, IPv4: p.VirtualIPv4}}}, true, nil
	}
	t.Cleanup(func() {
		virtualnet.NetworkObserver = oldObserver
		hostctl.ClosePeer(p.PeerID)
		_ = accounts.DeleteSession(login)
		_ = db.Where("uuid = ?", user.UUID).Delete(&models.User{}).Error
		_ = db.Where("peer_id = ?", p.PeerID).Delete(&virtualnet.Profile{}).Error
		_ = db.Where("peer_id = ?", p.PeerID).Delete(&virtualnet.Policy{}).Error
	})
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewUserPrincipal(user.UUID), UserUUID: user.UUID, SessionToken: login})
	request := func(grant string) *rpc.JsonRpcRequest {
		return &rpc.JsonRpcRequest{Params: map[string]any{"uuid": p.NodeUUID, "peer_id": "untrusted-other-peer", "page_id": "workspace-test", "grant": grant}}
	}
	if _, e := virtualnetWorkspaceTerminal(ctx, request("")); e == nil {
		t.Fatal("missing reauthentication grant accepted")
	}
	grant, _, err := remotectl.IssueGrant(user.UUID, login, remotectl.ScopeRemote, "workspace-test")
	if err != nil {
		t.Fatal(err)
	}
	value, e := virtualnetWorkspaceTerminal(ctx, request(grant))
	if e != nil {
		t.Fatal(e.Message)
	}
	result := value.(map[string]any)
	if result["ticket"] == nil || result["address"] != p.VirtualIPv4 || result["port"] != p.Port || result["files_enabled"] != true || result["next_grant"] == "" {
		t.Fatal("virtual-only ticket was not issued", result)
	}
	if _, e = virtualnetWorkspaceTerminal(ctx, request(grant)); e == nil {
		t.Fatal("grant replay accepted")
	}
	next := result["next_grant"].(string)
	virtualnet.NetworkObserver = func(context.Context) (virtualnet.Discovery, bool, error) {
		return virtualnet.Discovery{}, true, errors.New("virtual network unavailable")
	}
	value, e = virtualnetWorkspaceTerminal(ctx, request(next))
	if e != nil {
		t.Fatal(e.Message)
	}
	result = value.(map[string]any)
	if result["ticket"] != nil || result["error"] == nil || result["next_grant"] == nil {
		t.Fatal("failure did not preserve rotation or fell back", result)
	}
	policy.HostTerminal = false
	if err = virtualnet.SavePolicy(db, policy); err != nil {
		t.Fatal(err)
	}
	if _, e = virtualnetWorkspaceTerminal(ctx, request(result["next_grant"].(string))); e == nil {
		t.Fatal("disabled host terminal accepted")
	}
}
