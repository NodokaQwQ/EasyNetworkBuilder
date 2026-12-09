package virtualnet

import (
	"crypto/ecdh"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
)

const validACLFixture = `
[[acl.acl_v1.chains]]
name = "protect"
chain_type = 1
enabled = true
default_action = 2
[[acl.acl_v1.chains.rules]]
name = "allow-management"
priority = 1000
enabled = true
protocol = 1
ports = ["22", "443-444"]
source_ips = ["10.144.144.0/24"]
action = 1
`

const extraConfigFixture = `
ipv6 = "fd42:1234::1/64"
ipv6_public_addr_auto = true
ipv6_public_addr_provider = true
ipv6_public_addr_prefix = "2001:db8:100::/64"
routes = ["192.168.0.0/16"]
exit_nodes = ["10.144.144.2"]
mapped_listeners = ["wss://entry.example.test:443/"]
socks5_proxy = "socks5://127.0.0.1:1080"
tcp_whitelist = ["80", "8000-9000"]
udp_whitelist = ["53", "5000-6000"]
stun_servers = ["stun.example.test:3478"]
stun_servers_v6 = ["[2001:db8::1]:3478"]
[source]
source = "user"
[vpn_portal_config]
client_cidr = "10.200.0.0/24"
wireguard_listen = "0.0.0.0:22020"
[[port_forward]]
bind_addr = "127.0.0.1:18080"
dst_addr = "10.144.144.2:80"
proto = "tcp"
[[proxy_network]]
cidr = "192.168.1.0/24"
mapped_cidr = "192.168.2.0/24"
allow = ["tcp", "udp", "icmp"]
`

func TestEasyTierSchemaRejectsIgnoredFieldsTypesAndSecretsInErrors(t *testing.T) {
	_, _, text := advancedFixture(t)
	for _, extra := range []string{
		"manual_routes=['10.0.0.0/8']", "ipv6_public_addr_auto='fixture-secret'", "ipv6='bad'",
		"routes=['192.168.1.1/24']", "[acl]\ndefault_policy='deny'", "[flags]\nunknown_secret='fixture-secret'",
		"[flags]\nmtu='fixture-secret'", "[flags]\nrelay_all_peer_rpc='true'", "[flags]\nmtu=-1",
		"[flags]\ndata_compress_algo=3", "[secure_mode]\nenabled=true\nlocal_private_key='fixture-secret'",
		"[vpn_portal_config]\nwireguard_listen='bad'\nclient_cidr='10.0.0.0/24'",
		"[[port_forward]]\nbind_addr='0.0.0.0:1'\ndst_addr='10.0.0.1:2'\nproto='icmp'",
		"[flags]\nmtu=4294967296", "flags='bad'", "[acl.acl_v1]\nmisspelled=[]",
	} {
		// Put top-level fields before the generated tables.
		candidate := extra + "\n" + text
		if strings.HasPrefix(extra, "[") {
			candidate = "[network_identity]\nnetwork_name='test'\n" + extra
		}
		_, err := DecodeNetworkTOML(candidate)
		if err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatalf("accepted invalid schema or leaked value: %s (%v)", extra, err)
		}
	}
}

func TestEasyTierAllFlagsMatchPinnedSchema(t *testing.T) {
	if len(networkFlagSchema) != 41 {
		t.Fatalf("expected all 41 upstream flags, got %d", len(networkFlagSchema))
	}
	_, _, text := advancedFixture(t)
	doc, _ := DecodeNetworkTOML(text)
	flags := doc["flags"].(map[string]any)
	for key, rule := range networkFlagSchema {
		var value any
		for _, candidate := range []any{true, int64(1), "tcp", "aes-gcm", "example"} {
			if rule(candidate) {
				value = candidate
				break
			}
		}
		if value == nil {
			t.Fatal("no fixture for", key)
		}
		flags[key] = value
	}
	encoded, _ := encodeNetworkTOML(doc)
	if _, err := DecodeNetworkTOML(encoded); err != nil {
		t.Fatal(err)
	}
}

func TestEasyTierAdvancedFieldsSurviveImportDiscoveryTemplateAndGeneration(t *testing.T) {
	text := extraConfigFixture + "\n[network_identity]\nnetwork_name='test'\nnetwork_secret='fixture-shared-secret'\n[flags]\nrelay_all_peer_rpc=true\n" + validACLFixture
	d, _ := detectedFixture(t, text, "10.144.144.1/24")
	if !d.CanDeploy || d.template == "" {
		t.Fatal("supported config forced read-only")
	}
	_, h, _ := advancedFixture(t)
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "import", CIDR: "10.144.144.0/24", Config: text, AdvancedTemplate: true})
	if err != nil {
		t.Fatal(err)
	}
	_, generated, err := NetworkDocuments(n, h)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := DecodeNetworkTOML(generated)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range strings.Fields("ipv6 ipv6_public_addr_auto ipv6_public_addr_provider ipv6_public_addr_prefix routes exit_nodes mapped_listeners socks5_proxy source vpn_portal_config port_forward proxy_network acl tcp_whitelist udp_whitelist stun_servers stun_servers_v6") {
		if _, ok := doc[key]; !ok {
			t.Fatal("field lost:", key)
		}
	}
	if doc["flags"].(map[string]any)["relay_all_peer_rpc"] != true {
		t.Fatal("real RPC relay flag lost")
	}
	if doc["flags"].(map[string]any)["disable_upnp"] != true {
		t.Fatal("template dropped managed defaults")
	}
	if _, _, err := ValidateHostTOML(generated, n, h); err != nil {
		t.Fatal(err)
	}
}

func TestEasyTierCredentialMaskingRestorationAndNoTemplateKeyCloning(t *testing.T) {
	n, h, text := advancedFixture(t)
	key, _ := ecdh.X25519().NewPrivateKey(make([]byte, 32))
	private := base64.StdEncoding.EncodeToString(key.Bytes())
	public := base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
	text += "\n[secure_mode]\nenabled=true\nlocal_private_key='" + private + "'\nlocal_public_key='" + public + "'\n[acl.acl_v1.group]\n[[acl.acl_v1.group.declares]]\ngroup_name='admins'\ngroup_secret='fixture-group-secret'\n"
	masked, err := PublicNetworkTOML(text)
	if err != nil || strings.Contains(masked, private) || strings.Contains(masked, "fixture-group-secret") {
		t.Fatal("credential leak", err)
	}
	if _, _, err := ValidateHostTOML(masked, n, h); err == nil {
		t.Fatal("unresolved placeholders accepted")
	}
	restored, err := RestoreHiddenConfig(masked, text)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ValidateHostTOML(restored, n, h); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreHiddenConfig(masked, ""); err == nil {
		t.Fatal("invented original credentials")
	}
	if _, err := RestoreHiddenConfig(strings.Replace(masked, "admins", "renamed", 1), text); err == nil {
		t.Fatal("secret inherited by renamed group")
	}
	db := networkTestDB(t)
	n, err = SaveNetwork(db, NetworkInput{Mode: "import", CIDR: n.CIDR, Config: text, AdvancedTemplate: true})
	if err != nil {
		t.Fatal(err)
	}
	template, _ := secretcrypt.Open(n.Template)
	if strings.Contains(template, "local_private_key") || strings.Contains(template, "local_public_key") {
		t.Fatal("node keys cloned into template")
	}
	maskedTemplate, err := PublicNetworkTOML(template)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveNetworkTemplate(db, n.Revision, maskedTemplate); err != nil {
		t.Fatal("masked template roundtrip", err)
	}
}

func TestEasyTierListenerPlanMatchesGeneratedConfigPreflightAndFirewall(t *testing.T) {
	n, h, _ := advancedFixture(t)
	h.WSPort, h.WSSPort, h.QUICPort, h.FakeTCPPort = 11011, 11012, 11012, 11013
	_, text, err := NetworkDocuments(n, h)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ValidateHostTOML(text, n, h); err != nil {
		t.Fatal(err)
	}
	firewall, _ := listenerFirewallScript(h)
	for _, port := range []string{"11011/tcp", "11012/tcp", "11012/udp", "11013/tcp"} {
		if !strings.Contains(firewall, port) {
			t.Fatal("firewall missing", port)
		}
	}
	if strings.Contains(firewall, "15888") || strings.Contains(firewall, "11011/udp") {
		t.Fatal("unexpected port exposed")
	}
	for _, port := range []string{"11011", "11012", "11013"} {
		if !strings.Contains(networkPreflightScript(h, n), port) {
			t.Fatal("missing preflight port")
		}
	}
	for _, uri := range []string{"tcp://entry.test:1", "udp://entry.test:1", "ws://entry.test:1", "wss://[2001:db8::1]:443/", "quic://entry.test:1", "faketcp://entry.test:1"} {
		if !validatePeerURI(uri) {
			t.Fatal("protocol rejected", uri)
		}
	}
	for _, port := range []int{-1, 65536, h.ListenPort, h.RPCPort} {
		bad := h
		bad.WSPort = port
		if _, err := plannedListeners(bad); err == nil {
			t.Fatal("invalid listener plan accepted")
		}
	}
	if _, err := DecodeNetworkTOML("listeners=['udp://[::]:11010']\n[network_identity]\nnetwork_name='test'"); err != nil {
		t.Fatal(err)
	}
}

func TestEasyTierFullSchemaAcceptedByPinnedBinary(t *testing.T) {
	binary := os.Getenv("ENB_TEST_EASYTIER_CORE")
	if binary == "" {
		t.Skip("set ENB_TEST_EASYTIER_CORE to the verified 2.6.4 binary")
	}
	if version, err := exec.Command(binary, "--version").Output(); err != nil || !strings.Contains(string(version), "2.6.4") {
		t.Fatal("expected EasyTier 2.6.4")
	}
	n, h, text := advancedFixture(t)
	doc, _ := DecodeNetworkTOML(text)
	extra, err := DecodeNetworkTOML(extraConfigFixture + "\n[network_identity]\nnetwork_name='test'\n" + validACLFixture)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range extra {
		if key != "network_identity" {
			doc[key] = value
		}
	}
	flags := doc["flags"].(map[string]any)
	for key, rule := range networkFlagSchema {
		if _, exists := flags[key]; exists {
			continue
		}
		for _, candidate := range []any{false, int64(2), "tcp", "aes-gcm", "example"} {
			if rule(candidate) {
				flags[key] = candidate
				break
			}
		}
	}
	encoded, _ := encodeNetworkTOML(doc)
	encoded, _, err = ValidateHostTOML(encoded, n, h)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "synthetic.toml")
	if err := os.WriteFile(path, []byte(encoded), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(binary, "--config-file", path, "--disable-env-parsing", "--check-config").CombinedOutput(); err != nil {
		t.Fatalf("upstream rejected synthetic configuration: %v (%d bytes hidden)", err, len(output))
	}
}

func TestEasyTierPeerPinsSurviveDiscoveryAndGeneration(t *testing.T) {
	_, h, _ := advancedFixture(t)
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	text := "ipv4='10.144.144.1/24'\n[network_identity]\nnetwork_name='test'\nnetwork_secret='fixture-shared-secret'\n[[peer]]\nuri='wss://entry.test:443'\npeer_public_key='" + key + "'\n"
	d, _ := detectedFixture(t, text, "10.144.144.1/24")
	db := networkTestDB(t)
	n, err := saveDetectedNetwork(db, NetworkInput{Mode: "import", Name: "test", CIDR: "10.144.144.0/24", Peers: d.Peers, UseDiscoveredSecret: true}, d)
	if err != nil {
		t.Fatal(err)
	}
	_, generated, err := NetworkDocuments(n, h)
	if err != nil || !strings.Contains(generated, key) {
		t.Fatal("peer authentication pin dropped", err)
	}
	n.Peers = []string{"wss://different.test:443"}
	_, generated, err = NetworkDocuments(n, h)
	if err != nil || strings.Contains(generated, key) {
		t.Fatal("pin inherited by a different peer", err)
	}
}

func TestEasyTierExtraServicesCannotShadowRPCOrListeners(t *testing.T) {
	n, h, text := advancedFixture(t)
	for _, port := range []string{"15888", "11010"} {
		for _, proto := range []string{"tcp", "udp"} {
			bad := text + "\n[[port_forward]]\nbind_addr='0.0.0.0:" + port + "'\ndst_addr='10.144.144.2:80'\nproto='" + proto + "'\n"
			if _, _, err := ValidateHostTOML(bad, n, h); err == nil {
				t.Fatal("service port shadowed private RPC/listener")
			}
		}
	}
}

func TestEasyTierListenerPlanPersistsAndCannotChangeAfterAttempt(t *testing.T) {
	db := networkTestDB(t)
	if _, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24"}); err != nil {
		t.Fatal(err)
	}
	in := testNetworkHostInput()
	in.WSPort, in.WSSPort, in.QUICPort, in.FakeTCPPort = 11011, 11012, 11012, 11013
	h, err := SaveNetworkHost(db, in)
	if err != nil {
		t.Fatal(err)
	}
	saved, _, err := LoadNetworkHost(db, h.ID)
	if err != nil || saved.WSPort != in.WSPort || saved.WSSPort != in.WSSPort || saved.QUICPort != in.QUICPort || saved.FakeTCPPort != in.FakeTCPPort {
		t.Fatal("listener plan not persisted", err)
	}
	if err := db.Model(&h).Update("state", "attempted").Error; err != nil {
		t.Fatal(err)
	}
	in.ID = h.ID
	for _, key := range []string{"ws", "wss", "quic", "faketcp"} {
		changed := in
		switch key {
		case "ws":
			changed.WSPort = 12000
		case "wss":
			changed.WSSPort = 12000
		case "quic":
			changed.QUICPort = 12000
		case "faketcp":
			changed.FakeTCPPort = 12000
		}
		if _, err := SaveNetworkHost(db, changed); err == nil {
			t.Fatal("attempted instance listener changed through SSH form", key)
		}
	}
	if _, err := SaveNetworkHost(db, in); err != nil {
		t.Fatal("unchanged listener plan blocked credential update", err)
	}
}
