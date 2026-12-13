package jsonrpc

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
)

func TestENBUpdateMethodsRequireAdministrator(t *testing.T) {
	for _, method := range []string{"admin:getENBReleases", "admin:getSelfUpdateStatus", "admin:startSelfUpdate"} {
		if rpc.CheckPrincipal(rpc.PrincipalFromRole(rpc.RoleGuest), method) {
			t.Fatalf("guest allowed %s", method)
		}
		if !rpc.CheckPrincipal(rpc.PrincipalFromRole(rpc.RoleAdmin), method) {
			t.Fatalf("admin denied %s", method)
		}
	}
}

func TestENBUpdateWithoutHostUpdaterIsUnavailable(t *testing.T) {
	t.Setenv("LITE_DEPLOYMENT", "docker")
	t.Setenv("ENB_UPDATER_SOCKET", "")
	value, rpcErr := adminGetSelfUpdateStatus(context.Background(), nil)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	status := value.(map[string]any)
	if status["supported"] != false || status["deployment"] != "docker" {
		t.Fatal(status)
	}
}

func TestENBBinaryDeploymentWithoutIndependentUpdaterIsUnavailable(t *testing.T) {
	t.Setenv("LITE_DEPLOYMENT", "linux")
	t.Setenv("ENB_UPDATER_SOCKET", "")
	value, rpcErr := adminGetSelfUpdateStatus(context.Background(), nil)
	if rpcErr != nil || value.(map[string]any)["supported"] != false {
		t.Fatalf("%v %v", value, rpcErr)
	}
}

func TestENBNativeDeploymentQueriesIndependentUpdaterAndRejectsMismatch(t *testing.T) {
	// Keep the Unix socket path within the platform's short sockaddr limit.
	directory, err := os.MkdirTemp("", "enb-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	socket := filepath.Join(directory, "u.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status" {
			t.Errorf("unexpected updater path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deployment": "linux", "supported": true,
			"last_result": map[string]string{"id": "native-transaction", "status": "succeeded"},
		})
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv("ENB_UPDATER_SOCKET", socket)
	t.Setenv("LITE_DEPLOYMENT", "linux")
	value, rpcErr := adminGetSelfUpdateStatus(context.Background(), nil)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	status := value.(map[string]any)
	// This package's test DB is outside data/, so its layout still blocks start.
	if status["last_result"].(map[string]any)["id"] != "native-transaction" {
		t.Fatal(status)
	}
	t.Setenv("LITE_DEPLOYMENT", "docker")
	value, rpcErr = adminGetSelfUpdateStatus(context.Background(), nil)
	if rpcErr != nil || value.(map[string]any)["supported"] != false {
		t.Fatalf("deployment mismatch was accepted: %v %v", value, rpcErr)
	}
}
