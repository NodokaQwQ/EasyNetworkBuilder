package virtualnet

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
)

func protocolHost() NetworkHost {
	return NetworkHost{ID: uuid.NewString(), Hostname: "server-1", IPv4: "100.64.0.8", ListenPort: 11010, WSPort: 11011, WSSPort: 11012, QUICPort: 11012, FakeTCPPort: 11013, RPCPort: 15888}
}

func TestNetworkTransportURIValidation(t *testing.T) {
	for _, scheme := range []string{"tcp", "udp", "ws", "wss", "quic", "faketcp"} {
		for _, host := range []string{"entry.example.test", "[2001:db8::1]"} {
			for _, suffix := range []string{"", "/"} {
				uri := scheme + "://" + host + ":11012" + suffix
				if !validatePeerURI(uri) {
					t.Fatal("supported URI rejected", uri)
				}
			}
		}
	}
	for _, uri := range []string{
		"wss://user:SECRET@entry.test:11012/", "wss://entry.test:11012/private", "wss://entry.test:11012/%2f",
		"ws://entry.test:11011?", "wss://entry.test:11012/?secret=SECRET", "wss://entry.test:11012/#",
		"wss://entry.test", "quic://entry.test:0", "faketcp://entry.test:65536", "ring://entry.test:11010",
		"wg://entry.test:11010", "https://entry.test:11012", "wss://entry.test:11012\t", "wss://:11012",
	} {
		if validatePeerURI(uri) {
			t.Fatal("unsafe/unsupported URI accepted")
		}
	}
}

func TestNetworkProtocolManualSaveAndAdvancedImport(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		db := networkTestDB(t)
		in := NetworkInput{Mode: "import", Name: "protocol-test", CIDR: "100.64.0.0/24", Secret: "fixture-secret-no-leak", Peers: []string{"wss://entry.example.test:11012/"}}
		if advanced {
			in.Config, in.AdvancedTemplate = protocolConfig(), true
		}
		n, err := SaveNetwork(db, in)
		if err != nil {
			t.Fatal("protocol save/import failed", err)
		}
		if !n.HasSecret || len(n.Peers) == 0 || advanced && n.Template == "" {
			t.Fatal("import lost protocol configuration")
		}
		in = NetworkInput{Revision: n.Revision, Mode: n.Mode, Name: n.Name, CIDR: n.CIDR, Peers: []string{"wss://entry.example.test:11012/?secret=DO_NOT_LEAK"}}
		if _, err := SaveNetwork(db, in); err == nil || strings.Contains(err.Error(), "DO_NOT_LEAK") {
			t.Fatal("unsafe protocol diagnostic")
		}
	}
}

// Reproduce the verified running configuration shape without real hostnames or
// credentials: fifteen peers, six listeners, automatic public IPv6 and five flags.
func protocolConfig() string {
	text := `hostname="seed"
ipv4="100.64.0.3/24"
ipv6_public_addr_auto=true
dhcp=false
listeners=["tcp://0.0.0.0:11010","udp://0.0.0.0:11010","quic://0.0.0.0:11012","wss://0.0.0.0:11012/","ws://0.0.0.0:11011/","faketcp://0.0.0.0:11013"]
[network_identity]
network_name="protocol-test"
network_secret="fixture-secret-no-leak"
[flags]
accept_dns=true
enable_exit_node=true
enable_kcp_proxy=true
enable_quic_proxy=true
need_p2p=true
`
	for i := 1; i <= 5; i++ {
		for _, scheme := range []string{"udp", "tcp", "wss"} {
			port := 11010
			if scheme == "wss" {
				port = 11012
			}
			text += fmt.Sprintf("\n[[peer]]\nuri=\"%s://entry%d.example.test:%d/\"\n", scheme, i, port)
		}
	}
	return text
}

func TestNetworkProtocolsDiscoveryTemplateAndGeneration(t *testing.T) {
	d, _ := detectedFixture(t, protocolConfig(), "100.64.0.3/24")
	if !d.CanDeploy || len(d.Peers) != 15 || len(d.Warnings) != 0 || len(d.Missing) != 0 {
		t.Fatal("supported discovery still requires read-only review")
	}
	public, _ := json.Marshal(d)
	if strings.Contains(string(public), "fixture-secret-no-leak") {
		t.Fatal("discovery secret leaked")
	}
	db := networkTestDB(t)
	n, err := saveDetectedNetwork(db, NetworkInput{Mode: "import", Name: d.Name, CIDR: d.CIDR, Peers: d.Peers, UseDiscoveredSecret: true}, d)
	if err != nil {
		t.Fatal(err)
	}
	n, err = LoadNetwork(db)
	if err != nil || !n.HasSecret || !n.HasTemplate || n.TemplateReviewRequired || len(n.Peers) != 15 {
		t.Fatal("discovered configuration not persisted", err)
	}
	template, err := secretcrypt.Open(n.Template)
	if err != nil || strings.Contains(template, "fixture-secret-no-leak") || !strings.Contains(template, "ipv6_public_addr_auto = true") {
		t.Fatal("template field lost or secret unmasked", err)
	}
	if err := SaveNetworkTemplate(db, n.Revision, template); err != nil {
		t.Fatal(err)
	}
	n, _ = LoadNetwork(db)
	h := protocolHost()
	compose, config, err := NetworkDocuments(n, h)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if toml.Unmarshal([]byte(config), &doc) != nil {
		t.Fatal("invalid generated TOML")
	}
	if doc["ipv6_public_addr_auto"] != true || len(doc["peer"].([]any)) != 15 || len(doc["listeners"].([]any)) != 6 {
		t.Fatal("protocols or IPv6 lost in generation")
	}
	for _, key := range []string{"accept_dns", "enable_exit_node", "enable_kcp_proxy", "enable_quic_proxy", "need_p2p"} {
		if doc["flags"].(map[string]any)[key] != true {
			t.Fatal("flag lost", key)
		}
	}
	if !strings.Contains(compose, "127.0.0.1:15888") || strings.Contains(compose, "privileged:") {
		t.Fatal("RPC/container safety changed")
	}
	masked, err := PublicNetworkTOML(config)
	if err != nil || strings.Contains(masked, "fixture-secret-no-leak") {
		t.Fatal("public config secret leak", err)
	}
	if _, _, err := ValidateHostTOML(masked, n, h); err != nil {
		t.Fatal("generated host config cannot be edited", err)
	}
	if _, _, err := ValidateHostTOML(strings.Replace(masked, "wss://0.0.0.0:11012/", "wss://0.0.0.0:15888/", 1), n, h); err == nil {
		t.Fatal("host edit exposed RPC port")
	}
	if _, _, err := ValidateHostTOML(strings.Replace(masked, "ws://0.0.0.0:11011/", "ws://0.0.0.0:11014/", 1), n, h); err == nil {
		t.Fatal("host edit bypassed listener plan")
	}
	// Optional protocols are per-host, never silently inherited from the source.
	legacy := h
	legacy.WSPort, legacy.WSSPort, legacy.QUICPort, legacy.FakeTCPPort = 0, 0, 0, 0
	_, basic, err := NetworkDocuments(n, legacy)
	if err != nil {
		t.Fatal(err)
	}
	doc = nil
	if toml.Unmarshal([]byte(basic), &doc) != nil || len(doc["listeners"].([]any)) != 2 || doc["ipv6_public_addr_auto"] != true {
		t.Fatal("legacy listener defaults or IPv6 preservation changed")
	}
	for _, value := range []string{"true", "false"} {
		if _, err := DecodeNetworkTOML("ipv6_public_addr_auto=" + value + "\n[network_identity]\n"); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{"'true'", "1", "[]", "{}"} {
		if _, err := DecodeNetworkTOML("ipv6_public_addr_auto=" + value + "\n[network_identity]\n"); err == nil {
			t.Fatal("nonboolean IPv6 option accepted")
		}
	}
	core := os.Getenv("ENB_EASYTIER_CORE_TEST")
	if core == "" {
		t.Log("pinned upstream check omitted; set ENB_EASYTIER_CORE_TEST")
		return
	}
	file := filepath.Join(t.TempDir(), "network.toml")
	if err := os.WriteFile(file, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(core, "--config-file", file, "--disable-env-parsing", "--check-config").Run(); err != nil {
		t.Fatal("upstream rejected multi-protocol config (output hidden)", err)
	}
}

func TestManagedListenerPlanPersistenceAndSafety(t *testing.T) {
	h := protocolHost()
	listeners, err := ManagedListeners(h)
	if err != nil || len(listeners) != 6 {
		t.Fatal("valid same-number WSS/QUIC rejected", err)
	}
	for _, mutate := range []func(*NetworkHost){
		func(h *NetworkHost) { h.WSPort = -1 }, func(h *NetworkHost) { h.WSSPort = 65536 },
		func(h *NetworkHost) { h.WSSPort = h.RPCPort }, func(h *NetworkHost) { h.WSPort = h.ListenPort },
		func(h *NetworkHost) { h.QUICPort = h.ListenPort }, func(h *NetworkHost) { h.FakeTCPPort = h.WSPort },
		func(h *NetworkHost) { h.WSPort = h.WSSPort },
	} {
		bad := h
		mutate(&bad)
		if _, err := ManagedListeners(bad); err == nil {
			t.Fatal("invalid listener plan accepted")
		}
		if _, err := listenerFirewallScript(bad); err == nil {
			t.Fatal("invalid firewall plan accepted")
		}
	}
	preflight := networkPreflightScript(h, Network{CIDR: "100.64.0.0/24"})
	for _, port := range []string{"11010", "11011", "11012", "11013", "15888"} {
		if !strings.Contains(preflight, port) {
			t.Fatal("port missing from preflight", port)
		}
	}
	script, err := listenerFirewallScript(h)
	if err != nil {
		t.Fatal(err)
	}
	for _, port := range []string{"11010/tcp", "11010/udp", "11011/tcp", "11012/tcp", "11012/udp", "11013/tcp"} {
		if !strings.Contains(script, "ufw allow "+port) || !strings.Contains(script, "--add-port="+port) {
			t.Fatal("firewall port missing", port)
		}
	}
	for _, forbidden := range []string{"15888", "11011/udp", "11013/udp", "ufw enable", "--add-service=ssh"} {
		if strings.Contains(script, forbidden) {
			t.Fatal("unplanned firewall change", forbidden)
		}
	}
	db := networkTestDB(t)
	if _, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24"}); err != nil {
		t.Fatal(err)
	}
	in := testNetworkHostInput()
	in.WSPort, in.WSSPort, in.QUICPort, in.FakeTCPPort = h.WSPort, h.WSSPort, h.QUICPort, h.FakeTCPPort
	saved, err := SaveNetworkHost(db, in)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, _, err := LoadNetworkHost(db, saved.ID)
	got, planErr := ManagedListeners(reloaded)
	if err != nil || planErr != nil || !reflect.DeepEqual(got, listeners) {
		t.Fatal("listener plan did not survive database reload", err, planErr)
	}
	if err := db.Model(&saved).Update("state", "attempted").Error; err != nil {
		t.Fatal(err)
	}
	in.ID, in.WSSPort = saved.ID, 11014
	if _, err := SaveNetworkHost(db, in); err == nil {
		t.Fatal("attempted host listener plan changed")
	}
}

func TestMultiProtocolFirewallScriptExecutesOnlyPlannedRules(t *testing.T) {
	for _, backend := range []string{"ufw", "firewalld", "disabled"} {
		t.Run(backend, func(t *testing.T) {
			bin := t.TempDir()
			log := filepath.Join(bin, "rules.log")
			for name, body := range map[string]string{
				"ufw": `if [ "$1" = status ]; then
  if [ "$ENB_TEST_FIREWALL" = ufw ]; then echo 'Status: active'; else echo 'Status: inactive'; fi
else printf '%s\n' "ufw $*" >> "$ENB_TEST_LOG"; fi`,
				"firewall-cmd": `if [ "$1" = --state ]; then test "$ENB_TEST_FIREWALL" = firewalld
else printf '%s\n' "firewall-cmd $*" >> "$ENB_TEST_LOG"; fi`,
			} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			script, err := listenerFirewallScript(protocolHost())
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", "-c", "set -eu\n"+script)
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "ENB_TEST_FIREWALL="+backend, "ENB_TEST_LOG="+log)
			err = cmd.Run()
			data, _ := os.ReadFile(log)
			if backend == "disabled" {
				if err == nil || len(data) != 0 {
					t.Fatal("disabled firewall modified")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantLines := 6
			if backend == "firewalld" {
				wantLines = 12
			}
			if strings.Count(string(data), "\n") != wantLines || strings.Contains(string(data), "15888") {
				t.Fatal("unexpected firewall rule execution")
			}
			for _, port := range []string{"11010/tcp", "11010/udp", "11011/tcp", "11012/tcp", "11012/udp", "11013/tcp"} {
				if !strings.Contains(string(data), port) {
					t.Fatal("planned rule not executed", port)
				}
			}
		})
	}
}
