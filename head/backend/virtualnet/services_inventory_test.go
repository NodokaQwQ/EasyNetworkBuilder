package virtualnet

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the actual Docker CLI template without a daemon, socket permissions,
// or real containers. Docker falls back to a strict map for optional fields;
// accessing .State.Health directly fails when HEALTHCHECK is not configured.
func TestServiceInventoryDockerOptionalHealth(t *testing.T) {
	docker, err := exec.LookPath("docker")
	if err != nil {
		t.Skip("Docker CLI unavailable")
	}
	for _, health := range []string{"absent", "null", "healthy", "unhealthy", "starting"} {
		for _, labels := range []string{"absent", "null", "empty", "compose"} {
			t.Run(health+"/"+labels, func(t *testing.T) {
				id := strings.Repeat("a", 64)
				state := map[string]any{"Status": "running"}
				if health == "null" {
					state["Health"] = nil
				} else if health != "absent" {
					state["Health"] = map[string]any{"Status": health}
				}
				config := map[string]any{"Image": "redis:7"}
				switch labels {
				case "null":
					config["Labels"] = nil
				case "empty":
					config["Labels"] = map[string]string{}
				case "compose":
					config["Labels"] = map[string]string{"com.docker.compose.project": "app"}
				}
				container := map[string]any{
					"Id": id, "Name": "/fixture", "Config": config, "State": state,
					"Mounts": []any{}, "NetworkSettings": map[string]any{"Networks": map[string]any{}, "Ports": map[string]any{}},
				}
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("API-Version", "1.45")
					w.Header().Set("Content-Type", "application/json")
					if r.Method == http.MethodHead || r.URL.Path == "/_ping" {
						return
					}
					if strings.HasSuffix(r.URL.Path, "/containers/json") {
						_ = json.NewEncoder(w).Encode([]map[string]string{{"Id": id}})
						return
					}
					if strings.HasSuffix(r.URL.Path, "/containers/"+id+"/json") {
						_ = json.NewEncoder(w).Encode(container)
						return
					}
					http.NotFound(w, r)
				}))
				defer server.Close()
				// Resolve docker above; use its directory but no user's Docker
				// context, TLS settings or config when talking to the fake API.
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "sh", "-c", serviceInventoryScript)
				cmd.Env = []string{
					"PATH=" + filepath.Dir(docker) + ":" + os.Getenv("PATH"),
					"HOME=" + t.TempDir(), "DOCKER_HOST=" + strings.Replace(server.URL, "http://", "tcp://", 1),
					"DOCKER_API_VERSION=1.45", "DOCKER_CONFIG=" + t.TempDir(),
				}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("inventory failed: %v: %s", err, out)
				}
				var rows []ServiceContainer
				if err := json.Unmarshal(out, &rows); err != nil || len(rows) != 1 {
					t.Fatalf("invalid inventory: %v: %s", err, out)
				}
				want := health
				if health == "absent" || health == "null" {
					want = "none"
				}
				if rows[0].ID != id || rows[0].Health != want {
					t.Fatalf("unexpected inventory: %+v", rows[0])
				}
				wantProject := ""
				if labels == "compose" {
					wantProject = "app"
				}
				if rows[0].Project != wantProject {
					t.Fatalf("unexpected project: %q", rows[0].Project)
				}
			})
		}
	}
}
