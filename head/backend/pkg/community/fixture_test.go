package community

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExportCommunityFixtures(t *testing.T) {
	c, err := decode(bundled)
	if err != nil {
		t.Fatal(err)
	}
	var apps []map[string]any
	for _, app := range c.Apps {
		port := map[string]int{"nginx": 17891, "caddy": 17892}[app.ID]
		if port == 0 {
			continue
		}
		r, err := c.Render(Deployment{ID: app.ID, Revision: c.Revision, Project: "preview-" + app.ID, Bind: "127.0.0.1", Port: port, Files: app.Files})
		if err != nil {
			t.Fatal(err)
		}
		apps = append(apps, r)
	}
	b, err := json.Marshal(apps)
	if err != nil || len(apps) != 2 {
		t.Fatal("invalid fixtures")
	}
	if err = os.WriteFile(filepath.Join(os.Getenv("RUNNER_TEMP"), "apps.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
}
