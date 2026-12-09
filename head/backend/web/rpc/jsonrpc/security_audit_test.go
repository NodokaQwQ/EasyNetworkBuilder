package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/config"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestAdminEditSettingsSecurityBoundaries(t *testing.T) {
	apiCtx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{
		Principal:  rpc.NewAPIKeyPrincipal(),
		Permission: rpc.RoleAdmin,
	})
	for _, key := range []string{
		config.DescriptionKey,
		config.PrivateSiteKey,
		"tempory_share_token",
		"tempory_share_token_expire_at",
		config.GitHubProxyKey,
		config.ScriptDomainKey,
		config.BaseScriptsURLKey,
		config.SessionTTLSecondsKey,
		config.MCPMaxDurationMinKey,
		config.HTTPSEnabledKey,
		config.ThemeMarketSourcesKey,
	} {
		_, rpcErr := adminEditSettings(apiCtx, &rpc.JsonRpcRequest{
			Version: rpc.RPC_VERSION,
			ID:      1,
			Method:  "admin:editSettings",
			Params:  map[string]any{key: "x"},
		})
		if rpcErr == nil || rpcErr.Code != rpc.PermissionDenied {
			t.Fatalf("API key edit of %q expected PermissionDenied, got %#v", key, rpcErr)
		}
	}

	humanCtx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{
		Principal:    rpc.NewUserPrincipal("human-admin"),
		Permission:   rpc.RoleAdmin,
		SessionToken: "test-session",
	})
	for _, key := range []string{
		config.HTTPSEnabledKey,
		config.HTTPSCertificatePathKey,
		config.ThemeMarketSourcesKey,
		"theme_bundle_migration_v1",
		"arbitrary_unknown_key",
	} {
		_, rpcErr := adminEditSettings(humanCtx, &rpc.JsonRpcRequest{
			Version: rpc.RPC_VERSION,
			ID:      1,
			Method:  "admin:editSettings",
			Params:  map[string]any{key: "x"},
		})
		if rpcErr == nil || rpcErr.Code != rpc.InvalidParams {
			t.Fatalf("human edit of disallowed key %q expected InvalidParams, got %#v", key, rpcErr)
		}
	}
}

func TestNodemgtChainAndTemplateMutationsRejectAPIKey(t *testing.T) {
	apiCtx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{
		Principal:  rpc.NewAPIKeyPrincipal(),
		Permission: rpc.RoleAdmin,
	})
	cases := []struct {
		name string
		fn   func(context.Context, *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError)
	}{
		{"nodemgtChainUpsert", nodemgtChainUpsert},
		{"nodemgtChainDelete", nodemgtChainDelete},
		{"nodemgtTemplateUpsert", nodemgtTemplateUpsert},
		{"nodemgtTemplateDelete", nodemgtTemplateDelete},
		{"nodemgtTemplateBind", nodemgtTemplateBind},
	}
	for _, tc := range cases {
		_, rpcErr := tc.fn(apiCtx, &rpc.JsonRpcRequest{
			Version: rpc.RPC_VERSION,
			ID:      1,
			Params:  map[string]any{},
		})
		if rpcErr == nil || rpcErr.Code != rpc.PermissionDenied {
			t.Fatalf("%s with API key expected PermissionDenied, got %#v", tc.name, rpcErr)
		}
	}
}

func TestRPCBatchLimitAndBodyLimit(t *testing.T) {
	items := make([]string, rpc.MaxBatchSize+1)
	for i := range items {
		items[i] = `{"jsonrpc":"2.0","id":1,"method":"public:getVersion"}`
	}
	batch := []byte("[" + strings.Join(items, ",") + "]")
	if _, err := rpc.ParseRequests(batch); err == nil {
		t.Fatal("expected oversized JSON-RPC batch to be rejected")
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	oversized := bytes.Repeat([]byte("a"), maxRPCBodyBytes+1)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/rpc2", bytes.NewReader(oversized))
	servePost(c)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized RPC POST status = %d, want 413", w.Code)
	}
}

func TestPublicPingTasksFilterHiddenClientsForGuests(t *testing.T) {
	db := dbcore.GetDBInstance()
	visibleID := "vis-" + uuid.NewString()[:8]
	hiddenID := "hid-" + uuid.NewString()[:8]
	if err := db.Create(&models.Client{UUID: visibleID, Token: "tok-" + visibleID, Name: "Visible", Hidden: false}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Client{UUID: hiddenID, Token: "tok-" + hiddenID, Name: "Hidden", Hidden: true}).Error; err != nil {
		t.Fatal(err)
	}
	mixedTask := models.PingTask{Name: "mixed-ping", Clients: models.StringArray{visibleID, hiddenID}, Type: "icmp", Target: "1.1.1.1", Interval: 60}
	hiddenOnlyTask := models.PingTask{Name: "hidden-ping", Clients: models.StringArray{hiddenID}, Type: "icmp", Target: "8.8.8.8", Interval: 60}
	if err := db.Create(&mixedTask).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&hiddenOnlyTask).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Delete(&models.PingTask{}, mixedTask.Id).Error
		_ = db.Delete(&models.PingTask{}, hiddenOnlyTask.Id).Error
		_ = db.Where("uuid IN ?", []string{visibleID, hiddenID}).Delete(&models.Client{}).Error
	})

	guestCtx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{
		Principal:  rpc.NewAnonymousPrincipal(),
		Permission: rpc.RoleGuest,
	})
	raw, rpcErr := publicGetPublicPingTasks(guestCtx, &rpc.JsonRpcRequest{})
	if rpcErr != nil {
		t.Fatalf("publicGetPublicPingTasks guest error = %v", rpcErr)
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("json.Marshal(raw) error = %v", err)
	}
	text := string(encoded)
	if strings.Contains(text, hiddenID) {
		t.Fatalf("guest ping tasks leaked hidden client UUID: %s", text)
	}
	if strings.Contains(text, "hidden-ping") {
		t.Fatalf("guest ping tasks leaked hidden-only task: %s", text)
	}
	if !strings.Contains(text, visibleID) {
		t.Fatalf("guest ping tasks omitted visible client UUID: %s", text)
	}
}
