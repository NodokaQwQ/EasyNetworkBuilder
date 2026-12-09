package virtualnet

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
)

func detectedFixture(t *testing.T, config, address string) (DetectedNetwork, []byte) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"node_info": map[string]any{"peer_id": 1, "hostname": "seed", "ipv4_addr": address, "config": config}, "peer_routes": []any{}})
	peers, err := ParseRoutes(raw)
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDetectedNetwork(Discovery{RPC: "127.0.0.1:15888", Instance: "not-the-network-name", Peers: peers}, raw)
	if err != nil {
		t.Fatal(err)
	}
	return d, raw
}

const detectedConfig = `ipv4="10.144.144.2/24"
hostname="seed"
[network_identity]
network_name="existing"
network_secret="fixture-secret-no-leak"
[[peer]]
uri="tcp://entry.example.test:11010"
` + validACLFixture

func TestDetectedNetworkReusesAllowlistedConfigurationWithoutLeakingSecrets(t *testing.T) {
	d, raw := detectedFixture(t, detectedConfig, "10.144.144.2/24")
	if d.Name != "existing" || d.CIDR != "10.144.144.0/24" || !d.HasSecret || !d.CanDeploy || len(d.Peers) != 1 || len(d.Missing) != 0 {
		t.Fatalf("incorrect safe defaults: %+v", d)
	}
	public, _ := json.Marshal(d)
	if strings.Contains(string(public), "fixture-secret-no-leak") || strings.Contains(string(public), "default_action") || strings.Contains(string(public), `"config"`) {
		t.Fatal("raw configuration leaked")
	}
	peers, err := ParseRoutes(raw)
	if err != nil {
		t.Fatal(err)
	}
	public, _ = json.Marshal(peers)
	if strings.Contains(string(public), "secret") || strings.Contains(string(public), "config") {
		t.Fatal("device discovery now leaks configuration")
	}
	db := networkTestDB(t)
	n, err := saveDetectedNetwork(db, NetworkInput{Mode: "import", Name: d.Name, CIDR: d.CIDR, Peers: d.Peers, UseDiscoveredSecret: true}, d)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := secretcrypt.Open(n.Secret)
	if err != nil || secret != "fixture-secret-no-leak" {
		t.Fatal("existing secret not retained")
	}
	template, err := secretcrypt.Open(n.Template)
	if err != nil || !strings.Contains(template, "default_action = 2") || strings.Contains(template, "fixture-secret-no-leak") {
		t.Fatal("ACL lost or template secret not masked")
	}
}

func TestDetectedNetworkMissingFieldsAreNotGuessed(t *testing.T) {
	d, _ := detectedFixture(t, "", "10.144.144.2")
	if d.Name != "" || d.CIDR != "" || d.HasSecret || len(d.Peers) != 0 || len(d.Missing) != 4 {
		t.Fatal("missing fields guessed from instance, IP or RPC")
	}
	d, _ = detectedFixture(t, "", "10.144.144.2/24")
	if d.CIDR != "10.144.144.0/24" {
		t.Fatal("explicit prefix not reused")
	}
	db := networkTestDB(t)
	n, err := saveDetectedNetwork(db, NetworkInput{Mode: "import", Name: "completed", CIDR: d.CIDR, ReadOnly: true}, d)
	if err != nil || n.HasSecret {
		t.Fatal("read only completion failed", err)
	}
	d, _ = detectedFixture(t, "ipv4='10.144.144.2/24'\n"+validACLFixture, "10.144.144.2/24")
	if !d.CanDeploy || d.Name != "" || d.template == "" {
		t.Fatal("missing identity incorrectly treated as unsupported configuration")
	}
	for _, address := range []string{"10.144.144.2/32", "203.0.113.2/24"} {
		d, _ = detectedFixture(t, "", address)
		if d.CIDR != "" || len(d.Warnings) == 0 {
			t.Fatal("unusable prefix locked into address pool")
		}
	}
}

func TestDetectedUnsupportedConfigurationIsReadOnlyWithoutSecret(t *testing.T) {
	d, _ := detectedFixture(t, detectedConfig+"[file_logger]\ndir='/private/path'\n", "10.144.144.2/24")
	if d.CanDeploy || len(d.Warnings) == 0 {
		t.Fatal("unsupported configuration silently ignored")
	}
	db := networkTestDB(t)
	in := NetworkInput{Mode: "import", Name: d.Name, CIDR: d.CIDR, Peers: d.Peers, UseDiscoveredSecret: true}
	if _, err := saveDetectedNetwork(db, in, d); err == nil {
		t.Fatal("unsupported deployment enabled")
	}
	in.ReadOnly = true
	in.Secret = "ignore-for-read-only"
	n, err := saveDetectedNetwork(db, in, d)
	if err != nil || n.HasSecret || n.Secret != "" {
		t.Fatal("read only enrollment retained deployment credentials", err)
	}
	if !n.TemplateReviewRequired {
		t.Fatal("template review gate missing")
	}
	in = NetworkInput{Revision: n.Revision, Mode: n.Mode, Name: n.Name, CIDR: n.CIDR, Peers: n.Peers, Secret: "fixture-secret-no-leak"}
	if _, err := SaveNetwork(db, in); err == nil {
		t.Fatal("credential completion bypassed unsupported template review")
	}
	if err := SaveNetworkTemplate(db, n.Revision, detectedConfig); err != nil {
		t.Fatal(err)
	}
	in.Revision++
	n, err = SaveNetwork(db, in)
	if err != nil || !n.HasSecret || n.TemplateReviewRequired {
		t.Fatal("reviewed template did not enable completion", err)
	}
}

func TestDetectedConfigurationErrorsDoNotQuoteSource(t *testing.T) {
	for _, config := range []string{"network_identity='fixture-secret-no-leak\n", strings.Repeat("fixture-secret-no-leak", 4096)} {
		raw, _ := json.Marshal(map[string]any{"node_info": map[string]any{"config": config}})
		if _, err := parseDetectedNetwork(Discovery{}, raw); err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatal("unsafe diagnostic", err)
		}
	}
}

func TestReadOnlyEnrollmentDoesNotRestoreSecretFromTemplate(t *testing.T) {
	for _, detected := range []bool{false, true} {
		db := networkTestDB(t)
		in := NetworkInput{Mode: "import", Name: "existing", CIDR: "10.144.144.0/24", ReadOnly: true, Config: detectedConfig, AdvancedTemplate: true}
		var n Network
		var err error
		if detected {
			d, _ := detectedFixture(t, detectedConfig, "10.144.144.2/24")
			in.Config = ""
			in.Peers = d.Peers
			in.UseDiscoveredSecret = true
			n, err = saveDetectedNetwork(db, in, d)
		} else {
			n, err = SaveNetwork(db, in)
		}
		if err != nil || n.HasSecret || n.Secret != "" || n.Template == "" {
			t.Fatal("read-only template restored credentials", err)
		}
		var hosts int64
		if err := db.Model(&NetworkHost{}).Count(&hosts).Error; err != nil || hosts != 0 {
			t.Fatal("enrollment created hosts", err)
		}
	}
}

func TestDiscoveredEnrollmentRechecksSourceAndNeedsConfirmation(t *testing.T) {
	db := networkTestDB(t)
	_, raw := detectedFixture(t, detectedConfig, "10.144.144.2/24")
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	bin := filepath.Join(dir, "cli")
	if err := os.WriteFile(report, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ncat "+quote(report)+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENB_EASYTIER_CLI", bin)
	t.Setenv("ENB_EASYTIER_RPC", "127.0.0.1:15888")
	before := DiscoverySettings
	DiscoverySettings = nil
	t.Cleanup(func() { DiscoverySettings = before })
	detected, err := DetectNetwork(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	in := NetworkInput{Mode: "import", Name: "existing", CIDR: "10.144.144.0/24", Peers: []string{"tcp://entry.example.test:11010"}, UseDiscoveredSecret: true}
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("unconfirmed enrollment accepted")
	}
	in.ConfirmedDiscovery = true
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("unbound source accepted")
	}
	in.DiscoveryRevision = detected.SourceRevision
	for _, changed := range []string{
		strings.Replace(detectedConfig, "fixture-secret-no-leak", "rotated-fixture-secret", 1),
		strings.Replace(detectedConfig, "entry.example.test", "changed.example.test", 1),
		strings.Replace(detectedConfig, "default_action = 2", "default_action = 1", 1),
	} {
		_, changedRaw := detectedFixture(t, changed, "10.144.144.2/24")
		if err := os.WriteFile(report, changedRaw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
			t.Fatal("changed source configuration accepted")
		}
	}
	if err := os.WriteFile(report, raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENB_EASYTIER_INSTANCE", "changed-source")
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("changed instance accepted")
	}
	t.Setenv("ENB_EASYTIER_INSTANCE", detected.Instance)
	in.Name = "wrong-network"
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("stale identity accepted")
	}
	in.Name = "existing"
	in.CIDR = "10.0.0.0/24"
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("stale prefix accepted")
	}
	in.CIDR = "10.144.144.0/24"
	in.Secret = "other-secret"
	in.UseDiscoveredSecret = false
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("different network secret accepted")
	}
	in.Secret = ""
	in.UseDiscoveredSecret = true
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveDiscoveredNetwork(context.Background(), db, in); err == nil {
		t.Fatal("overwrote already managed network")
	}
}
