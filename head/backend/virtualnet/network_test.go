package virtualnet

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/instancekey"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func networkTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("LITE_INSTANCE_KEY_FILE", filepath.Join(t.TempDir(), "instance.key"))
	instancekey.Reload()
	t.Cleanup(instancekey.Reload)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Network{}, &NetworkHost{}, &Profile{}, &Policy{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

func TestSingletonNetworkEncryptionAndRevision(t *testing.T) {
	db := networkTestDB(t)
	in := NetworkInput{Mode: "create", Name: "test-network", CIDR: "10.144.144.0/24"}
	n, err := SaveNetwork(db, in)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := secretcrypt.Open(n.Secret)
	if err != nil || len(secret) < 40 || !n.HasSecret {
		t.Fatal("generated secret unavailable", err)
	}
	data, _ := json.Marshal(n)
	if strings.Contains(string(data), secret) || strings.Contains(string(data), secretcrypt.Prefix) || strings.Contains(string(data), `"secret":`) {
		t.Fatal("secret leaked")
	}
	if _, err := SaveNetwork(db, in); err == nil {
		t.Fatal("stale revision accepted")
	}
	in.Revision = n.Revision
	in.Name = "another-network"
	if _, err := SaveNetwork(db, in); err == nil {
		t.Fatal("second identity accepted")
	}
	in.Name = n.Name
	in.Secret = "replacement"
	if _, err := SaveNetwork(db, in); err == nil {
		t.Fatal("silent key rotation accepted")
	}
	in.Secret = ""
	in.Peers = []string{"tcp://example.test:11010"}
	saved, err := SaveNetwork(db, in)
	if err != nil || saved.Secret != n.Secret || saved.Revision != 2 {
		t.Fatal("entry point update failed", err)
	}
	var count int64
	db.Model(&Network{}).Count(&count)
	if count != 1 {
		t.Fatal("more than one managed network")
	}
}

func TestNetworkImportSubsetAndReadOnly(t *testing.T) {
	db := networkTestDB(t)
	in := NetworkInput{Mode: "import", CIDR: "10.144.144.0/24", Config: `hostname="original"
ipv4="10.144.144.2/24"
listeners=["tcp://0.0.0.0:11010"]
[network_identity]
network_name="existing"
network_secret="test-secret"
[[peer]]
uri="tcp://example.test:11010"
`}
	n, err := SaveNetwork(db, in)
	if err != nil || n.Name != "existing" || len(n.Peers) != 1 || !n.HasSecret {
		t.Fatal("basic import failed", err)
	}
	for _, text := range []string{
		"[network_identity]\nnetwork_name=\"existing\"\nnetwork_secret=\"SENSITIVE\"\n[flags]\nenable_encryption=false",
		"[network_identity]\nnetwork_name=\"existing\"\nnetwork_secret=\"SENSITIVE\"\n[[peer]]\nuri=\"tcp://example.test:11010\"\npeer_public_key=\"unsupported\"",
		"[network_identity]\nnetwork_name=\"existing\"\nnetwork_secret=\"SENSITIVE\"\nextra=true",
		"network_secret = \"SENSITIVE\n",
		"[secure_mode]\nenabled=true",
	} {
		input := NetworkInput{Mode: "import", CIDR: in.CIDR, Config: text}
		if _, err := SaveNetwork(db, input); err == nil || strings.Contains(err.Error(), "SENSITIVE") {
			t.Fatalf("unsafe import or error leakage: %v", err)
		}
	}
	other := networkTestDB(t)
	ro := NetworkInput{Mode: "import", Name: "read-only", CIDR: in.CIDR}
	if _, err := SaveNetwork(other, ro); err == nil {
		t.Fatal("implicit read-only import accepted")
	}
	ro.ReadOnly = true
	n, err = SaveNetwork(other, ro)
	if err != nil || n.HasSecret {
		t.Fatal("read-only import failed", err)
	}
	ro.Revision = n.Revision
	ro.Secret = "real-secret"
	ro.ReadOnly = false
	if _, err := SaveNetwork(other, ro); err != nil {
		t.Fatal("read-only promotion failed", err)
	}
}

func TestNetworkInputValidation(t *testing.T) {
	for _, cidr := range []string{"0.0.0.0/0", "8.8.8.0/24", "127.0.0.0/8", "10.144.144.1/24", "10.0.0.0/31", "100.64.0.0/8", "172.16.0.0/8", "192.168.0.0/8", "::/0", "not-a-cidr"} {
		db := networkTestDB(t)
		if _, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: cidr}); err == nil {
			t.Fatal("invalid cidr accepted", cidr)
		}
	}
	for _, value := range []string{"tcp://user:secret@example.test:11010", "http://example.test:11010", "udp://example.test:0", "tcp://example.test:70000", "tcp://example.test:11010/?secret=value", "tcp://example.test:11010/command", "tcp://example.test:11010\n"} {
		if validatePeerURI(value) {
			t.Fatal("invalid endpoint accepted", value)
		}
	}
	for _, value := range []string{"tcp://example.test:11010", "udp://[2001:db8::1]:11010"} {
		if !validatePeerURI(value) {
			t.Fatal(value)
		}
	}
}

func TestManagedDiscoveryVerifiesIdentityWithoutReturningConfiguration(t *testing.T) {
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24", Secret: "SENSITIVE-secret"})
	if err != nil {
		t.Fatal(err)
	}
	h := NetworkHost{ID: uuid.NewString(), Hostname: "server-1", IPv4: "10.144.144.1", ListenPort: 11010, RPCPort: 15888}
	_, config, err := NetworkDocuments(n, h)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"node_info": map[string]any{"peer_id": 1, "hostname": h.Hostname, "ipv4_addr": h.IPv4 + "/24", "config": config}, "peer_routes": []any{}})
	peers, err := parseManagedRoutes(raw, h, n)
	if err != nil || len(peers) != 1 {
		t.Fatal(err)
	}
	public, _ := json.Marshal(peers)
	if strings.Contains(string(public), "SENSITIVE") || strings.Contains(string(public), "config") {
		t.Fatal("raw config escaped adapter")
	}
	for _, bad := range [][]byte{bytes.ReplaceAll(raw, []byte("SENSITIVE-secret"), []byte("wrong-secret")), bytes.ReplaceAll(raw, []byte(h.ID), []byte(uuid.NewString()))} {
		if _, err := parseManagedRoutes(bad, h, n); err == nil || strings.Contains(err.Error(), "SENSITIVE") {
			t.Fatal("wrong network accepted or secret leaked", err)
		}
	}
}

func TestNetworkRouteOverlapFailsClosed(t *testing.T) {
	for _, report := range []string{"10.0.0.0/8 via 192.0.2.1 dev eth0", "10.144.144.128/25 dev tun0", "local 10.144.144.4 dev eth0 table local", "blackhole 10.144.144.0/24", "unexpected-route-format"} {
		if err := validateNetworkRoutes(report, "10.144.144.0/24"); err == nil {
			t.Fatal("overlap/invalid route accepted", report)
		}
	}
	if err := validateNetworkRoutes("default via 192.0.2.1 dev eth0\n192.0.2.0/24 dev eth0\nlocal 127.0.0.1 dev lo table local", "10.144.144.0/24"); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkDeploymentScriptFailurePreservesExistingServices(t *testing.T) {
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24", Secret: "payload-secret"})
	if err != nil {
		t.Fatal(err)
	}
	h := NetworkHost{ID: uuid.NewString(), Hostname: "server-1", IPv4: "10.144.144.1", ListenPort: 11010, WSPort: 11011, WSSPort: 11012, QUICPort: 11014, FakeTCPPort: 11013, RPCPort: 15888}
	payload, err := networkPayload(n, h)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"success", "pull-fail", "check-fail", "up-fail", "existing", "symlink", "port-conflict", "rpc-port-conflict", "ws-port-conflict", "wss-port-conflict", "quic-port-conflict", "faketcp-port-conflict", "route-conflict", "existing-service"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			bin := t.TempDir()
			write := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("docker", `printf '%s\n' "$*" >> "$ENB_TEST_LOG"
case "$*" in
  'compose version'|'info') exit 0;;
  'ps -aq '*) exit 0;;
  'ps -a '*) if [ "$ENB_TEST_MODE" = existing-service ]; then echo 'easytier/easytier old'; fi; exit 0;;
  *' config --quiet') exit 0;;
  *' config --images') echo 'easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20';;
  *' ps --status running -q easytier') if [ "$ENB_TEST_MODE" = up-fail ]; then exit 0; else echo easytier-container; fi;;
  'inspect -f {{.Config.Image}} '* ) echo 'easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20';;
  'image inspect -f {{join .RepoDigests'* ) echo 'easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20';;
  'image inspect -f {{.Os}}/{{.Architecture}} '* ) echo linux/amd64;;
  'image inspect -f {{.Id}} '*|'inspect -f {{.Image}} '* ) printf 'sha256:%064d\n' 0;;
  *' pull') test "$ENB_TEST_MODE" != pull-fail; exit;;
  run*) test "$ENB_TEST_MODE" != check-fail; exit;;
  *' up -d --pull never') test "$ENB_TEST_MODE" != up-fail; exit;;
  *) exit 99;;
esac
`)
			write("ip", `case "$*" in
  '-4 -o address show') echo '1: eth0 inet 192.0.2.1/24';;
  '-4 route show exact '*) if [ "$ENB_TEST_MODE" = route-conflict ]; then echo '10.144.144.0/24 dev other'; fi;;
  *) exit 1;;
esac
`)
			write("ss", `case "$ENB_TEST_MODE:$3" in
  'port-conflict:'*|'rpc-port-conflict:sport = :15888'|'ws-port-conflict:sport = :11011'|'wss-port-conflict:sport = :11012'|'quic-port-conflict:sport = :11014'|'faketcp-port-conflict:sport = :11013') echo 'LISTEN';;
esac
`)
			write("pgrep", "exit 1\n")
			write("systemctl", "exit 1\n")
			target := filepath.Join(home, "enb", "easytier")
			if mode == "existing" {
				if err := os.MkdirAll(target, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, "sentinel"), []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "symlink" {
				if err := os.Symlink(t.TempDir(), filepath.Join(home, "enb")); err != nil {
					t.Fatal(err)
				}
			}
			script := networkDeployScript(h, n)
			// Hardware/platform are preflighted separately; this test never calls
			// Docker or creates a TUN, and all file mutations stay in t.TempDir.
			script = strings.ReplaceAll(script, "test -c /dev/net/tun || exit 80", ":")
			script = strings.ReplaceAll(script, "test ! -e /sys/class/net/enb-et0 || exit 82", ":")
			log := filepath.Join(home, "docker.log")
			cmd := exec.Command("sh", "-c", script, "enb", home)
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "ENB_TEST_LOG="+log, "ENB_TEST_MODE="+mode)
			cmd.Stdin = bytes.NewReader(payload)
			err := cmd.Run()
			if mode == "success" && err != nil {
				t.Fatal(err)
			}
			if mode != "success" && err == nil {
				t.Fatal("expected failure")
			}
			data, _ := os.ReadFile(log)
			if bytes.Contains(data, []byte("payload-secret")) || bytes.Contains(data, []byte(" down")) {
				t.Fatal("secret in arguments or unrelated service stopped")
			}
			if mode == "success" || mode == "up-fail" {
				info, err := os.Stat(filepath.Join(target, "network.toml"))
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatal("installation/config permissions lost", err)
				}
			} else if mode == "existing" {
				data, err := os.ReadFile(filepath.Join(target, "sentinel"))
				if err != nil || string(data) != "original" {
					t.Fatal("existing data modified")
				}
			} else if mode != "symlink" {
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatal("partial target created before successful staging")
				}
			}
			if leftovers, _ := filepath.Glob(filepath.Join(home, "enb", ".easytier-install.*")); len(leftovers) != 0 {
				t.Fatal("secret staging files retained")
			}
		})
	}
}

func testNetworkHostInput() NetworkHostInput {
	return NetworkHostInput{Hostname: "server-1", IPv4: "10.144.144.1", ListenPort: 11010, RPCPort: 15888, SSH: ProfileInput{Address: "192.0.2.1", Port: 22, Username: "root", Fingerprint: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", AuthType: "password", Password: "ssh-secret"}}
}

func TestBootstrapHostIsIndependentAndCredentialsAreHidden(t *testing.T) {
	db := networkTestDB(t)
	if _, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24"}); err != nil {
		t.Fatal(err)
	}
	in := testNetworkHostInput()
	h, err := SaveNetworkHost(db, in)
	if err != nil {
		t.Fatal(err)
	}
	_, p, err := LoadNetworkHost(db, h.ID)
	if err != nil || p.PeerID != h.ProfileID() || p.Address != in.SSH.Address || !strings.HasPrefix(p.Password, secretcrypt.Prefix) {
		t.Fatal("bad host profile", err)
	}
	h.SSH = p
	data, _ := json.Marshal(h)
	if strings.Contains(string(data), "ssh-secret") || strings.Contains(string(data), secretcrypt.Prefix) {
		t.Fatal("host credential leaked")
	}
	if _, err := SaveNetworkHost(db, in); err == nil {
		t.Fatal("duplicate member IP accepted")
	}
	in.ID = h.ID
	in.SSH.Password = ""
	if _, err := SaveNetworkHost(db, in); err != nil {
		t.Fatal("credential preservation failed", err)
	}
	in.SSH.Address = "192.0.2.2"
	if _, err := SaveNetworkHost(db, in); err == nil {
		t.Fatal("credentials reused at new endpoint")
	}
	db.Model(&h).Update("state", "attempted")
	in.SSH.Password = "new-password"
	in.IPv4 = "10.144.144.2"
	if _, err := SaveNetworkHost(db, in); err == nil {
		t.Fatal("attempted installation silently rewritten")
	}
	in.IPv4 = h.IPv4
	if _, err := SaveNetworkHost(db, in); err != nil {
		t.Fatal("could not rotate SSH credentials without changing instance", err)
	}
	_, p, _ = LoadNetworkHost(db, h.ID)
	p.PeerID = "42"
	p.HostID = h.ID
	p.VirtualIPv4 = h.IPv4
	p.NodeUUID = "keep-node"
	p.Paused = true
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := SaveNetworkHost(db, in); err != nil {
		t.Fatal(err)
	}
	var linked Profile
	if db.First(&linked, "peer_id = ?", "42").Error != nil || linked.NodeUUID != "keep-node" || !linked.Paused || linked.VirtualIPv4 != h.IPv4 {
		t.Fatal("linked Node state lost on SSH update")
	}
	if err := ForgetNetworkHost(db, h.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadNetworkHost(db, h.ID); err == nil {
		t.Fatal("forgotten credentials still usable")
	}
	linked = Profile{}
	if db.First(&linked, "peer_id = ?", "42").Error != nil || linked.CredentialsPresent() || linked.NodeUUID != "keep-node" {
		t.Fatal("hidden credential copy retained or Node association removed")
	}
}

func TestAdoptExistingNetworkHostLinksLegacyNullHostID(t *testing.T) {
	db := networkTestDB(t)
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "100.64.0.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	password, err := secretcrypt.Seal("ssh-secret")
	if err != nil {
		t.Fatal(err)
	}
	existing := Profile{
		PeerID:      "42",
		Address:     "192.0.2.42",
		Port:        22,
		Username:    "nodoka",
		Fingerprint: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		AuthType:    "password",
		Password:    password,
	}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE enb_virtualnet_profiles SET host_id = NULL WHERE peer_id = ?", existing.PeerID).Error; err != nil {
		t.Fatal(err)
	}
	host := NetworkHost{ID: uuid.NewString(), Hostname: "server-42", IPv4: "100.64.0.42", ListenPort: 11010, RPCPort: 15888}
	if err := AdoptExistingNetworkHost(db, n, host, existing); err != nil {
		t.Fatal(err)
	}
	var linked Profile
	if err := db.First(&linked, "peer_id = ?", existing.PeerID).Error; err != nil {
		t.Fatal(err)
	}
	if linked.HostID != host.ID || linked.VirtualIPv4 != host.IPv4 {
		t.Fatalf("linked profile = %+v", linked)
	}
	if _, _, err := LoadNetworkHost(db, host.ID); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkObserverAndLinkedProfileAddressBinding(t *testing.T) {
	old := NetworkObserver
	t.Cleanup(func() { NetworkObserver = old })
	NetworkObserver = func(context.Context) (Discovery, bool, error) {
		return Discovery{RPC: "ssh:test", Peers: []Peer{{ID: "42", IPv4: "10.144.144.1"}}}, true, nil
	}
	d, err := Discover(context.Background())
	if err != nil || d.RPC != "ssh:test" {
		t.Fatal("observer not selected", err)
	}
	p := Profile{PeerID: "42", HostID: "host", Address: "192.0.2.1", VirtualIPv4: "10.144.144.1"}
	if _, err := FindProfilePeer(context.Background(), p); err != nil {
		t.Fatal("pinned out-of-band SSH endpoint rejected", err)
	}
	p.VirtualIPv4 = "10.144.144.2"
	if _, err := FindProfilePeer(context.Background(), p); err == nil {
		t.Fatal("same peer ID at a different member address accepted")
	}
}

func TestBootstrapAddressRejectsLocalAndMetadataEndpoints(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "::1", "0.0.0.0", "169.254.169.254", "fe80::1", "localhost", "-oProxyCommand=bad", "a\ncommand"} {
		if _, err := BootstrapProfile(context.Background(), Profile{Address: address}); err == nil {
			t.Fatal("unsafe SSH bootstrap target", address)
		}
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			host, _, _ := strings.Cut(addr.String(), "/")
			if host != "" {
				if _, err := BootstrapProfile(context.Background(), Profile{Address: host}); err == nil {
					t.Fatal("Head local interface accepted")
				}
			}
		}
	}
	if _, err := BootstrapProfile(context.Background(), Profile{Address: "192.0.2.1"}); err != nil {
		t.Fatal("remote documentation address rejected", err)
	}
}

func TestNetworkDocumentsSecretTransportAndUpstreamValidation(t *testing.T) {
	db := networkTestDB(t)
	secret := "quote\" dollar${NOT_AN_ENV} backslash\\ unicode密钥"
	n, err := SaveNetwork(db, NetworkInput{Mode: "create", Name: "test", CIDR: "10.144.144.0/24", Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	h := NetworkHost{ID: uuid.NewString(), Hostname: "server-1", IPv4: "10.144.144.1", ListenPort: 11010, RPCPort: 15888}
	compose, config, err := NetworkDocuments(n, h)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if toml.Unmarshal([]byte(config), &doc) != nil || doc["network_identity"].(map[string]any)["network_secret"] != secret {
		t.Fatal("TOML quoting changed secret")
	}
	for _, want := range []string{"@sha256:", "NET_ADMIN", "/dev/net/tun", "127.0.0.1:15888", "--disable-env-parsing", "driver: none"} {
		if !strings.Contains(compose, want) {
			t.Fatal("missing safety setting", want)
		}
	}
	if strings.Contains(compose, secret) || strings.Contains(compose, "privileged:") || strings.Contains(compose, "docker.sock") {
		t.Fatal("excess permissions or secret in Compose")
	}
	payload, err := networkPayload(n, h)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(payload))
	files := map[string]string{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Mode != 0600 {
			t.Fatal("secret file permissions")
		}
		body, _ := io.ReadAll(tr)
		files[header.Name] = string(body)
	}
	if len(files) != 2 || files["network.toml"] != config || files["compose.yaml"] != compose {
		t.Fatal("bad transport archive")
	}
	script := networkDeployScript(h, n)
	if strings.Contains(script, secret) || strings.Contains(script, "network_secret") || strings.Contains(script, " down") {
		t.Fatal("secret in command or existing service stopped")
	}
	if _, err := os.Stat("/opt/easytier/easytier-core"); err == nil {
		path := filepath.Join(t.TempDir(), "network.toml")
		if err := os.WriteFile(path, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/opt/easytier/easytier-core", "--config-file", path, "--disable-env-parsing", "--check-config")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("upstream rejected generated config: %v (output hidden, %d bytes)", err, len(output))
		}
	}
}
