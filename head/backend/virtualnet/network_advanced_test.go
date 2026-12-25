package virtualnet

import (
	"encoding/json"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
)

func advancedFixture(t *testing.T) (Network, NetworkHost, string) {
	t.Helper()
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24", Secret: "fixture-shared-secret"})
	if err != nil {
		t.Fatal(err)
	}
	h := NetworkHost{ID: uuid.NewString(), Hostname: "server-1", IPv4: "10.144.144.1", ListenPort: 11010, RPCPort: 15888}
	_, text, err := NetworkDocuments(n, h)
	if err != nil {
		t.Fatal(err)
	}
	return n, h, text
}

func TestAdvancedTOMLMaskingValidationAndPreservation(t *testing.T) {
	n, h, text := advancedFixture(t)
	public, err := PublicNetworkTOML(text)
	if err != nil || strings.Contains(public, "fixture-shared-secret") || !strings.Contains(public, HiddenNetworkSecret) {
		t.Fatal("secret not masked", err)
	}
	public = strings.Replace(public, "server-1", "server-2", 1) + "\n" + validACLFixture
	validated, candidate, err := ValidateHostTOML(public, n, h)
	if err != nil || candidate.Hostname != "server-2" || !strings.Contains(validated, "default_action = 2") || !strings.Contains(validated, "fixture-shared-secret") {
		t.Fatal("advanced settings lost", err)
	}
	for _, bad := range []string{
		strings.Replace(public, h.ID, uuid.NewString(), 1),
		strings.Replace(public, "enb-et0", "eth0", 1),
		strings.Replace(public, "10.144.144.1/24", "10.144.144.255/24", 1),
		strings.Replace(public, HiddenNetworkSecret, "other-secret", 1),
		strings.Replace(public, "tcp://0.0.0.0:11010", "tcp://0.0.0.0:22", 1),
		public + "\n[file_logger]\ndir='/tmp/unsafe'\n",
		"network_identity = 'malformed-secret\n",
	} {
		if _, _, err := ValidateHostTOML(bad, n, h); err == nil || strings.Contains(err.Error(), "malformed-secret") {
			t.Fatal("unsafe edit or diagnostic leak", err)
		}
	}
}

func TestAdvancedTemplateEncryptedAndAppliedOnlyToFutureHosts(t *testing.T) {
	n, h, text := advancedFixture(t)
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: n.Name, CIDR: n.CIDR, Secret: "fixture-shared-secret"})
	if err != nil {
		t.Fatal(err)
	}
	text = strings.Replace(text, "disable_upnp = true", "disable_upnp = true\nmtu = 1300", 1)
	if err := SaveNetworkTemplate(db, n.Revision, text); err != nil {
		t.Fatal(err)
	}
	n, err = LoadNetwork(db)
	if err != nil || !n.HasTemplate || !strings.HasPrefix(n.Template, secretcrypt.Prefix) {
		t.Fatal("template not encrypted", err)
	}
	_, generated, err := NetworkDocuments(n, h)
	if err != nil || !strings.Contains(generated, "mtu = 1300") || !strings.Contains(generated, h.ID) {
		t.Fatal("template not merged", err)
	}
	if err := SaveNetworkTemplate(db, n.Revision-1, text); err == nil {
		t.Fatal("stale revision accepted")
	}
}

func TestExplicitAdvancedImportPreservesACLWhileBasicImportRejects(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		db := networkTestDB(t)
		n, err := SaveNetwork(db, NetworkInput{Mode: "import", CIDR: "10.144.144.0/24", AdvancedTemplate: advanced, Config: `[network_identity]
network_name='existing'
network_secret='fixture-import-secret'
[flags]
mtu=1300
` + validACLFixture})
		if !advanced {
			if err == nil {
				t.Fatal("basic import silently discarded advanced config")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		text, err := secretcrypt.Open(n.Template)
		if err != nil || !strings.Contains(text, "default_action = 2") || strings.Contains(text, "fixture-import-secret") {
			t.Fatal("advanced import dropped ACL or stored raw secret", err)
		}
	}
}

func TestAddressPlanningExcludesReservedObservedAndBroadcast(t *testing.T) {
	n := Network{CIDR: "10.0.0.0/29"}
	p := PlanAddresses(n, []NetworkHost{{ID: "a", Hostname: "a", IPv4: "10.0.0.1", PeerID: "1"}}, []Peer{{ID: "1", IPv4: "10.0.0.1"}, {ID: "2", IPv4: "10.0.0.2"}, {ID: "3", IPv4: "10.0.0.2"}})
	if p.Next != "10.0.0.3" || len(p.Conflicts) == 0 {
		t.Fatal(p)
	}
	if usableNetworkIP(netip.MustParsePrefix(n.CIDR), netip.MustParseAddr("10.0.0.7")) {
		t.Fatal("broadcast accepted")
	}
}

func TestTopologyOnlyContainsReportedKnownDirectEdges(t *testing.T) {
	peers := []Peer{{ID: "1", Local: true, IPv4: "10.0.0.1"}, {ID: "2", IPv4: "10.0.0.2"}, {ID: "3", IPv4: "10.0.0.3"}}
	raw := []byte(`[{"node_id":"1","direct_peers":[{"node_id":"2","latency_ms":4},{"node_id":"999","latency_ms":1}]},{"node_id":"2","direct_peers":[{"node_id":"1","latency_ms":4},{"node_id":"3","latency_ms":9}]}]`)
	topology, err := ParseMeshTopology(raw, peers)
	if err != nil || len(topology.Links) != 2 || topology.Links[0].Source != "1" || !topology.Partial {
		t.Fatal(topology, err)
	}
	peerRaw := []byte(`[
		{"id":"1","cost":"Local","tunnel_proto":"-"},
		{"id":"2","cost":"p2p","tunnel_proto":"tcp,udp"},
		{"id":"3","cost":"relay(1)","tunnel_proto":"udp"},
		{"id":"999","cost":"p2p","tunnel_proto":"quic"}
	]`)
	enriched := applyPeerProtocols(topology, peerRaw)
	if enriched.Links[0].Source != "1" || enriched.Links[0].Target != "2" || enriched.Links[0].Protocol != "TCP/UDP" {
		t.Fatalf("expected observer direct link protocol TCP/UDP, got %+v", enriched.Links[0])
	}
	if enriched.Links[1].Source != "2" || enriched.Links[1].Target != "3" || enriched.Links[1].Protocol != "" {
		t.Fatalf("remote-to-remote link must not infer protocol, got %+v", enriched.Links[1])
	}
	if _, err := ParseMeshTopology([]byte(`{"config":"SECRET"}`), peers); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("unexpected schema accepted")
	}
}

func TestIdentityJournalEncryptedBlocksSilentEditsAndCommits(t *testing.T) {
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "old", CIDR: "10.0.0.0/24", Secret: "fixture-old-secret"})
	if err != nil {
		t.Fatal(err)
	}
	next := n
	next.Name = "new"
	next.Revision++
	next.Secret, _ = secretcrypt.Seal("fixture-new-secret")
	if err := SaveIdentityJournal(db, n, next, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	saved, _, err := LoadIdentityJournal(db)
	if err != nil || !saved.NeedsRecovery || strings.Contains(saved.Recovery, "fixture-") {
		t.Fatal("journal leak", err)
	}
	if _, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: n.Name, CIDR: n.CIDR, Revision: n.Revision}); err == nil {
		t.Fatal("pending recovery overwritten")
	}
	if err := CommitIdentityJournal(db, next, nil); err != nil {
		t.Fatal(err)
	}
	saved, err = LoadNetwork(db)
	if err != nil || saved.Name != "new" || saved.NeedsRecovery {
		t.Fatal("journal not committed", err)
	}
	public, _ := json.Marshal(saved)
	if strings.Contains(string(public), "fixture-") || strings.Contains(string(public), secretcrypt.Prefix) {
		t.Fatal("secret escaped public response")
	}
}

func TestRestartedPeerIDPreservesNodeAssociationAndRefusesCollision(t *testing.T) {
	db := networkTestDB(t)
	p := Profile{PeerID: "old", HostID: "host", NodeUUID: "keep-node", Password: "sealed", VirtualIPv4: "10.0.0.1"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	h := NetworkHost{ID: "host", PeerID: "new", IPv4: "10.0.0.2"}
	if err := ReconcileHostPeer(db, h); err != nil {
		t.Fatal(err)
	}
	var saved Profile
	if db.First(&saved, "peer_id = ?", "new").Error != nil || saved.NodeUUID != "keep-node" || saved.Password != "sealed" || saved.VirtualIPv4 != h.IPv4 {
		t.Fatal("Node association lost")
	}
	if err := db.Create(&Profile{PeerID: "collision", NodeUUID: "other-node"}).Error; err != nil {
		t.Fatal(err)
	}
	h.PeerID = "collision"
	if err := ReconcileHostPeer(db, h); err == nil {
		t.Fatal("existing peer overwritten")
	}
}

func TestAutomaticAdoptionRequiresOneUnambiguousSafeBind(t *testing.T) {
	id := strings.Repeat("a", 64)
	valid := `{"id":"` + id + `","mounts":[{"Type":"bind","Source":"/srv/easytier/network.toml","Destination":"/config/network.toml"}]}`
	got, path, err := parseAdoptionCandidates(valid)
	if err != nil || got != id || path != "/srv/easytier/network.toml" {
		t.Fatal("unique safe Docker candidate not detected", err)
	}
	for _, report := range []string{"", "{}", "invalid", valid + "\n" + valid, strings.Replace(valid, "bind", "volume", 1), strings.Replace(valid, "/srv/easytier/network.toml", "../network.toml", 1), strings.Replace(valid, id, "short-id", 1)} {
		if _, _, err := parseAdoptionCandidates(report); err == nil {
			t.Fatal("unsafe or ambiguous adoption report accepted")
		}
	}
}

func TestAdvancedGeneratedConfigAcceptedByPinnedUpstream(t *testing.T) {
	if _, err := os.Stat("/opt/easytier/easytier-core"); err != nil {
		t.Skip("optional upstream binary unavailable")
	}
	n, h, text := advancedFixture(t)
	doc, _ := DecodeNetworkTOML(text)
	doc["ipv6"] = "fd42:1234::1/64"
	doc["flags"].(map[string]any)["mtu"] = int64(1300)
	b, _ := toml.Marshal(doc)
	text, _, err := ValidateHostTOML(string(b), n, h)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("/opt/easytier/easytier-core", "--config-file", path, "--disable-env-parsing", "--check-config").CombinedOutput(); err != nil {
		t.Fatalf("pinned binary rejected configuration: %v (%d bytes hidden)", err, len(output))
	}
}

func TestConfigApplyScriptValidationAndRollbackPreserveBindInode(t *testing.T) {
	_, h, text := advancedFixture(t)
	for _, mode := range []string{"success", "check-fail", "start-fail", "stale"} {
		t.Run(mode, func(t *testing.T) {
			home, bin := t.TempDir(), t.TempDir()
			target := filepath.Join(home, "enb", "easytier")
			if err := os.MkdirAll(target, 0700); err != nil {
				t.Fatal(err)
			}
			config := filepath.Join(target, "network.toml")
			old := text + "\n# old-inode-content\n"
			if err := os.WriteFile(config, []byte(old), 0600); err != nil {
				t.Fatal(err)
			}
			before, _ := os.Stat(config)
			log := filepath.Join(home, "commands")
			write := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("docker", `printf '%s\n' "$*" >> "$ENB_TEST_LOG"
case "$1" in
 ps) echo fixture-container;;
 inspect)
  case "$3" in
   *working_dir*) echo "$ENB_TEST_TARGET";;
   *Config.Image*) echo '`+EasyTierImage+`';;
   *Mounts*) echo "$ENB_TEST_TARGET/network.toml";;
   *) exit 1;;
  esac;;
 run) test "$ENB_TEST_MODE" != check-fail;;
 stop) :;;
 start) test "$ENB_TEST_MODE" != start-fail || grep -q old-inode-content "$ENB_TEST_TARGET/network.toml";;
 *) exit 1;;
esac
`)
			// Do not launch a background process in a unit test. Verify the
			// watchdog invocation separately below; invoke rollback synchronously.
			write("nohup", "exit 0\n")
			id := uuid.NewString()
			digest := ConfigDigest(old)
			if mode == "stale" {
				digest = ConfigDigest("different")
			}
			script := hostConfigApplyScript(h, id, digest)
			if !strings.Contains(script, "sleep 900") || strings.Contains(script, "fixture-shared-secret") || strings.Contains(script, "mv ") {
				t.Fatal("watchdog missing or secret in command/replaced inode")
			}
			cmd := exec.Command("sh", "-c", script, "enb", home)
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "ENB_TEST_TARGET="+target, "ENB_TEST_LOG="+log, "ENB_TEST_MODE="+mode)
			cmd.Stdin = strings.NewReader(text)
			err := cmd.Run()
			if (mode == "success") != (err == nil) {
				t.Fatalf("mode %s: %v", mode, err)
			}
			after, _ := os.Stat(config)
			if !os.SameFile(before, after) {
				t.Fatal("bind-mounted inode replaced")
			}
			commands, _ := os.ReadFile(log)
			if (mode == "check-fail" || mode == "stale") && strings.Contains(string(commands), "stop ") {
				t.Fatal("service stopped before validation")
			}
			txDir := filepath.Join(home, "enb", ".et-edit-"+id)
			if mode == "success" || mode == "start-fail" {
				rollback := exec.Command("sh", filepath.Join(txDir, "rollback.sh"), txDir)
				rollback.Env = cmd.Env
				if output, err := rollback.CombinedOutput(); err != nil {
					t.Fatalf("rollback failed %v (%d bytes hidden)", err, len(output))
				}
			}
			restored, _ := os.ReadFile(config)
			if string(restored) != old {
				t.Fatal("old TOML not retained/restored")
			}
		})
	}
}
