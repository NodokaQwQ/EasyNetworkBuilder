package jsonrpc

import (
	"context"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/google/uuid"
)

func TestNodeUpgradeRequiresAdminAndRejectsAPIKey(t *testing.T) {
	for _, method := range []string{"admin:virtualnet.node.releases", "admin:virtualnet.node.update"} {
		if rpc.CheckPrincipal(rpc.PrincipalFromRole(rpc.RoleGuest), method) {
			t.Fatal("guest allowed", method)
		}
		if !rpc.CheckPrincipal(rpc.PrincipalFromRole(rpc.RoleAdmin), method) {
			t.Fatal("admin denied", method)
		}
	}
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewAPIKeyPrincipal(), Permission: rpc.RoleAdmin})
	for _, handler := range []func(context.Context, *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError){virtualnetNodeReleases, virtualnetNodeUpdate} {
		_, err := handler(ctx, &rpc.JsonRpcRequest{})
		if err == nil || err.Code != rpc.PermissionDenied {
			t.Fatal("API key not rejected", err)
		}
	}
}

func TestNodeUpgradeRequiresExplicitConfirmation(t *testing.T) {
	_, err := virtualnetNodeUpdate(context.Background(), &rpc.JsonRpcRequest{Params: map[string]any{"confirmed": false}})
	if err == nil {
		t.Fatal("accepted unconfirmed upgrade")
	}
}

func TestNodeUpgradeHistoryShowsErrorsOnlyForFailedUpgrade(t *testing.T) {
	db := dbcore.GetDBInstance()
	peer := uuid.NewString()
	jobs := []virtualnet.Job{
		{ID: uuid.NewString(), PeerID: peer, Status: "succeeded", Stage: "node_update_complete", Error: "legacy success notice"},
		{ID: uuid.NewString(), PeerID: peer, Status: "rollback_failed", Stage: "node_update_manual_recovery", Error: "inspect remote transaction"},
	}
	if err := db.Create(&jobs).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Where("peer_id = ?", peer).Delete(&virtualnet.Job{}) })
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewUserPrincipal("admin"), SessionToken: "session"})
	result, err := virtualnetJobs(ctx, &rpc.JsonRpcRequest{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, job := range result.([]virtualnet.Job) {
		got[job.ID] = job.Error
	}
	if msg, ok := got[jobs[0].ID]; !ok || msg != "" || got[jobs[1].ID] != jobs[1].Error {
		t.Fatal("unexpected upgrade history", got)
	}
}
