package virtualnet

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func serviceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&Profile{}, &NetworkHost{}, &ServicePolicy{}, &ServiceTarget{}, &ServiceTask{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestContainerMetadataPersistenceAndCAS(t *testing.T) {
	db := serviceTestDB(t)
	p, _ := LoadServicePolicy(db, "cards")
	p.ContainerNotes = map[string]string{"name:app": "Website"}
	p.ContainerRetention = map[string]int{"name:app": 0, "name:cache": 3}
	p.ProtectedNames = []string{"app"}
	if err := SaveContainerMetadata(db, p); err != nil {
		t.Fatal(err)
	}
	p, err := LoadServicePolicy(db, "cards")
	if err != nil || p.ContainerNotes["name:app"] != "Website" || len(p.ProtectedNames) != 1 || p.Enabled || p.ScanEnabled {
		t.Fatal(p, err)
	}
	if n, ok := p.ContainerRetention["name:app"]; !ok || n != 0 || p.ContainerRetention["name:cache"] != 3 {
		t.Fatal("per-container/zero retention lost", p)
	}
	p.ContainerNotes = map[string]string{}
	p.ProtectedNames = []string{}
	if err := SaveContainerMetadata(db, p); err != nil {
		t.Fatal(err)
	}
	if SaveContainerMetadata(db, p) == nil {
		t.Fatal("stale update overwrote metadata")
	}
	p, _ = LoadServicePolicy(db, "cards")
	if len(p.ContainerNotes) != 0 || len(p.ProtectedNames) != 0 {
		t.Fatal("clearing zero values failed", p)
	}
}

func TestServicePolicyExplicitAuthorizationAndCAS(t *testing.T) {
	db := serviceTestDB(t)
	p := Profile{PeerID: "service-test", Address: "192.0.2.2", AuthType: "password", Password: "fixture"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	policy, err := LoadServicePolicy(db, p.PeerID)
	if err != nil || policy.Enabled || policy.ScanEnabled || policy.Transport != "virtual" {
		t.Fatal(policy, err)
	}
	if _, err = ServiceDialProfile(context.Background(), db, policy); err == nil {
		t.Fatal("disabled policy dialed")
	}
	policy.Enabled = true
	policy.ScanEnabled = true
	if err = SaveServicePolicy(db, policy); err != nil {
		t.Fatal(err)
	}
	if err = SaveServicePolicy(db, policy); err == nil {
		t.Fatal("stale policy overwrote authorization")
	}
	policy, err = LoadServicePolicy(db, p.PeerID)
	if err != nil {
		t.Fatal(err)
	}
	policy.Enabled = false
	policy.ScanEnabled = false
	if err = SaveServicePolicy(db, policy); err != nil {
		t.Fatal(err)
	}
	saved, _ := LoadServicePolicy(db, p.PeerID)
	if saved.Enabled || saved.ScanEnabled {
		t.Fatal("zero values not persisted")
	}
	policy.Revision = saved.Revision
	policy.IntervalSeconds = 0
	if SaveServicePolicy(db, policy) == nil {
		t.Fatal("unbounded scan allowed")
	}
}

func TestServiceCanonicalHostAndVirtualOnlyDial(t *testing.T) {
	db := serviceTestDB(t)
	host := Profile{PeerID: "host:h", HostID: "h", Address: "203.0.113.8", AuthType: "password", Password: "fixture"}
	peer := host
	peer.PeerID = "peer"
	peer.Address = "100.99.1.2"
	for _, p := range []Profile{host, peer} {
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&NetworkHost{ID: "h", IPv4: "100.99.1.2", PeerID: "peer"}).Error; err != nil {
		t.Fatal(err)
	}
	got, err := CanonicalServiceProfile(db, "peer")
	if err != nil || got.PeerID != "host:h" {
		t.Fatal(got, err)
	}
	old := NetworkObserver
	t.Cleanup(func() { NetworkObserver = old })
	NetworkObserver = func(context.Context) (Discovery, bool, error) {
		return Discovery{Peers: []Peer{{ID: "peer", IPv4: "100.99.1.2"}}}, true, nil
	}
	got, err = ServiceSSHProfile(context.Background(), db, ServicePolicy{ProfileID: host.PeerID, Enabled: true, Transport: "virtual"})
	if err != nil || got.Address != "100.99.1.2" {
		t.Fatal(got, err)
	}
	NetworkObserver = func(context.Context) (Discovery, bool, error) { return Discovery{}, true, nil }
	if _, err = ServiceSSHProfile(context.Background(), db, ServicePolicy{ProfileID: host.PeerID, Enabled: true, Transport: "virtual"}); err == nil {
		t.Fatal("virtual failure fell back to public address")
	}
}

func TestServiceWebProtectionAndDependencies(t *testing.T) {
	protected := ServiceContainer{Name: "web", Image: "ghcr.io/example/enb-head:0.0.5"}
	if directProtection(protected, ServicePolicy{}) == "" {
		t.Fatal("head not protected")
	}
	for _, name := range []string{"enb-node", "enb-managed-node", "easytier", "lite-plus-agent"} {
		if directProtection(ServiceContainer{Name: name}, ServicePolicy{}) == "" {
			t.Fatal(name)
		}
	}
	if directProtection(ServiceContainer{Name: "redis", Image: "redis:7"}, ServicePolicy{}) != "" {
		t.Fatal("ordinary image blocked")
	}
	id := strings.Repeat("a", 64)
	if directProtection(ServiceContainer{ID: id}, ServicePolicy{ProtectedIDs: []string{id}}) == "" {
		t.Fatal("explicit ID ignored")
	}
	if !sharedServiceMount([]ServiceMount{{Type: "bind", Source: "/srv/data"}}, []ServiceMount{{Type: "bind", Source: "/srv/data/enb"}}) {
		t.Fatal("ancestor mount ignored")
	}
	rows := []ServiceContainer{{ID: id, Project: "shared", Directory: "/srv/shared", Protected: "head"}}
	if serviceTargetGuard(ServiceTarget{Kind: "compose", Name: "shared", Directory: "/srv/shared"}, rows) == nil {
		t.Fatal("protected project allowed")
	}
	if serviceTargetGuard(ServiceTarget{Kind: "container", ContainerID: strings.Repeat("b", 64)}, rows) == nil {
		t.Fatal("missing container allowed")
	}
}

func TestServiceConfigTargetValidation(t *testing.T) {
	valid := ServiceTarget{Kind: "compose", Name: "app", Directory: "/srv/app", Files: []string{"/srv/app/compose.yaml", "/srv/app/override.yaml"}}
	if err := ValidateServiceTarget(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"relative", "/", "/srv/../etc/config", "/srv/file\n"} {
		v := valid
		v.Files = []string{bad}
		if ValidateServiceTarget(v) == nil {
			t.Fatal("invalid source", bad)
		}
	}
	v := valid
	v.Files = []string{"/srv/app/a", "/srv/app/a"}
	if ValidateServiceTarget(v) == nil {
		t.Fatal("duplicate config accepted")
	}
	v = ServiceTarget{Kind: "nginx", Name: "site", Directory: "/etc/nginx", Files: []string{"/etc/nginx/nginx.conf"}, HealthURL: "https://example.test/health"}
	if ValidateServiceTarget(v) == nil {
		t.Fatal("global nginx editable")
	}
	v.Files = []string{"/etc/nginx/conf.d/site.conf"}
	if err := ValidateServiceTarget(v); err != nil {
		t.Fatal(err)
	}
	v.HealthURL = "https://user:pass@example.test/?token=x"
	if ValidateServiceTarget(v) == nil {
		t.Fatal("secret health URL allowed")
	}
	unlock, err := LockServiceHost("lock-test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = LockServiceHost("lock-test"); err == nil {
		t.Fatal("concurrent host operation allowed")
	}
	unlock()
	unlock, err = LockServiceHost("lock-test")
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}

func TestComposeFormPreservesUnknownSourceFields(t *testing.T) {
	files := []ServiceFile{{Path: "/srv/app/compose.yaml", Content: "# original\nservices:\n  app:\n    image: redis:7 # keep\n    x-custom: keep-me\n    restart: unless-stopped\n"}}
	patched, err := PatchComposeForm(files, files[0].Path, "app", map[string]string{"image": "redis:8", "ports": "[\"127.0.0.1:6379:6379\"]"})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"# original", "# keep", "x-custom: keep-me", "restart: unless-stopped", "redis:8", "127.0.0.1"} {
		if !strings.Contains(patched[0].Content, text) {
			t.Fatal("source field/comment lost", text)
		}
	}
	if strings.Contains(files[0].Content, "redis:8") {
		t.Fatal("mutated input draft")
	}
	if _, err = PatchComposeForm(files, files[0].Path, "app", map[string]string{"privileged": "true"}); err == nil {
		t.Fatal("unsupported form field accepted")
	}
}
