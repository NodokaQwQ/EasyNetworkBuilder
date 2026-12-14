package community

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRepositoryAndFallback(t *testing.T) {
	var current feed
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusNotFound)
		} else if calls == 2 {
			fmt.Fprintln(w, string(bundled)+"\n# new revision")
		} else {
			fmt.Fprintln(w, "schema: 99")
		}
	}))
	defer server.Close()
	load := func(force bool, want string) Catalog {
		t.Helper()
		c, err := current.load(context.Background(), server.URL, force)
		if err != nil || c.Source != want || len(c.Apps) == 0 {
			t.Fatalf("source = %s, wanted %s: %v", c.Source, want, err)
		}
		return c
	}
	initial := load(false, "bundled")
	load(false, "bundled")
	repo := load(true, "repository")
	cached := load(true, "cached")
	if repo.Revision == initial.Revision || cached.Revision != repo.Revision {
		t.Fatal("failed refresh replaced a valid repository catalog")
	}
	if _, err := repo.Render(Deployment{Revision: initial.Revision}); err == nil || !strings.Contains(err.Error(), "更新") {
		t.Fatal("stale preview was not rejected")
	}
}

func TestRenderCommunityApps(t *testing.T) {
	c, err := decode(bundled)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Apps {
		d := Deployment{ID: a.ID, Revision: c.Revision, Project: "demo-1", Bind: "127.0.0.1", Port: 8123, Files: a.Files}
		p, err := c.Render(d)
		if err != nil || !strings.Contains(p["compose"].(string), "127.0.0.1:8123:") || len(a.Images) == 0 {
			t.Fatalf("%s: %v", a.ID, err)
		}
		for _, change := range []func(*Deployment){
			func(d *Deployment) { d.Project = "../other" },
			func(d *Deployment) { d.Bind = "other" },
			func(d *Deployment) { d.Port = 65536 },
			func(d *Deployment) { d.Files = map[string]string{"extra.conf": "value"} },
		} {
			bad := d
			change(&bad)
			if _, err := c.Render(bad); err == nil {
				t.Fatalf("invalid settings accepted for %s", a.ID)
			}
		}
	}
}

func TestRejectInvalidCatalog(t *testing.T) {
	for _, bad := range []string{
		strings.Replace(string(bundled), "id: caddy", "id: nginx", 1),
		strings.Replace(string(bundled), "./Caddyfile", "../Caddyfile", 1),
		strings.Replace(string(bundled), "restart: unless-stopped", "privileged: true", 1),
		strings.Replace(string(bundled), "{{PORT}}", "3001", 1),
		string(bundled) + "\n---\napps: []",
	} {
		if _, err := decode([]byte(bad)); err == nil {
			t.Error("invalid catalog was accepted")
		}
	}
}
