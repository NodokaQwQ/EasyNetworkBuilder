package containers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercises actual helper source transactions with an isolated CLI and Engine
// fixture. This is not real Docker acceptance.
func TestComposeHelperTransactions(t *testing.T) {
	for _, mode := range []string{"apply", "drift", "up-failed", "create-existing", "create"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "compose.yaml")
			before := "services:\n  app:\n    image: nginx:old\n"
			after := strings.ReplaceAll(before, "nginx:old", "nginx:new")
			if mode != "create" {
				if err := os.WriteFile(file, []byte(before), 0600); err != nil {
					t.Fatal(err)
				}
			}
			bin := t.TempDir()
			script := `#!/bin/sh
for arg in "$@"; do
  case "$arg" in
    config) echo '{"services":{"app":{"image":"nginx:alpine"}}}'; exit 0;;
    up) test "$FIXTURE_MODE" != up-failed; exit $?;;
  esac
done
exit 0
`
			if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("FIXTURE_MODE", mode)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/containers/json" {
					if mode == "create" || mode == "create-existing" {
						_, _ = w.Write([]byte(`[]`))
					} else {
						_, _ = w.Write([]byte(`[{"Id":"fixture"}]`))
					}
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"Id": "fixture", "Name": "/app", "Config": map[string]any{"Image": "nginx:old", "Labels": map[string]string{"com.docker.compose.project": "app", "com.docker.compose.project.working_dir": dir, "com.docker.compose.project.config_files": file}}, "State": map[string]string{"Status": "running"}})
			}))
			defer server.Close()
			manager := &Manager{Client: &http.Client{Transport: redirectTransport{http.DefaultTransport, server.URL}}}
			q := composeRequest{Target: Target{ID: "target", Kind: "compose", Name: "app", Directory: dir, Files: []string{file}}, Action: "read"}
			invoke := func() (map[string]any, error) {
				b, _ := json.Marshal(q)
				var output bytes.Buffer
				err := composeHelper(context.Background(), manager, bytes.NewReader(b), &output)
				var result map[string]any
				_ = json.Unmarshal(output.Bytes(), &result)
				return result, err
			}
			if mode == "create" || mode == "create-existing" {
				q.Action = "create"
			} else {
				result, err := invoke()
				if err != nil {
					t.Fatal(err)
				}
				q.Digest = result["digest"].(string)
				q.Action = "apply"
			}
			q.Files = []File{{Path: file, Content: after}}
			if mode == "drift" {
				_ = os.WriteFile(file, []byte(before+"# external change\n"), 0600)
			}
			result, err := invoke()
			if mode == "drift" || mode == "create-existing" {
				if err == nil {
					t.Fatal("unsafe transaction accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			current, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			want := after
			if mode == "up-failed" {
				want = before
				if result["failed"] != true {
					t.Fatal("failure not returned")
				}
			}
			if string(current) != want {
				t.Fatalf("wrong source after %s: %s", mode, current)
			}
			id, _ := result["backup_id"].(string)
			if id == "" {
				t.Fatal("backup omitted")
			}
			if _, err := os.Stat(filepath.Join(dir, ".enb-service-backups", id+".json")); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, ".enb-node-compose.lock")); !os.IsNotExist(err) {
				t.Fatal("lock retained after completed helper")
			}
		})
	}
}
