package virtualnet

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/pelletier/go-toml/v2"
	"golang.org/x/crypto/ssh"
)

// Same immutable upstream image used to build the Head's EasyTier CLI.
const EasyTierImage = "easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20"

const networkPaths = `
case "$1" in /*) ;; *) exit 80;; esac
test -d "$1"
enb_home=$(cd -P "$1" && pwd)
test "$enb_home" != /
enb_parent="$enb_home/enb"
enb_target="$enb_parent/easytier"
test ! -L "$enb_parent"
test ! -e "$enb_target" || exit 81
test ! -L "$enb_target" || exit 81
`

func networkPreflightScript(h NetworkHost, n Network) string {
	return `set -eu
` + networkPaths + `
test "$(uname -s)" = Linux || exit 80
case "$(uname -m)" in x86_64|amd64) ;; *) exit 80;; esac
test -c /dev/net/tun || exit 80
for enb_cmd in docker ip ss flock tar ping timeout; do command -v "$enb_cmd" >/dev/null || exit 80; done
docker compose version >/dev/null || exit 80
docker info >/dev/null || exit 80
test -z "$(docker ps -aq --filter label=com.docker.compose.project=enb-managed-easytier)" || exit 81
if docker ps -a --format '{{.Image}} {{.Names}}' | grep -qi easytier; then exit 81; fi
if command -v pgrep >/dev/null 2>&1; then
  if pgrep -x easytier-core >/dev/null; then exit 81; fi
else
  exit 80
fi
for enb_unit in easytier easytier-core easytier@default; do
  if command -v systemctl >/dev/null 2>&1 && systemctl is-enabled "$enb_unit" >/dev/null 2>&1; then exit 81; fi
done
enb_addresses=$(ip -4 -o address show) || exit 80
if printf '%s\n' "$enb_addresses" | grep -F ' ` + h.IPv4 + `/'; then exit 82; fi
enb_routes=$(ip -4 route show exact ` + n.CIDR + `) || exit 80
test -z "$enb_routes" || exit 82
test ! -e /sys/class/net/enb-et0 || exit 82
for enb_port in ` + plannedPortNumbers(h) + `; do
  enb_listeners=$(ss -H -lntup "sport = :$enb_port") || exit 80
  test -z "$enb_listeners" || exit 82
done
`
}

func networkOperationError(err error) error {
	if err == nil {
		return nil
	}
	var exit remoteExitError
	if errors.As(err, &exit) {
		switch exit.code {
		case 80:
			return errors.New("EasyTier requires Linux amd64, Docker Compose, TUN, iproute2, procps, tar, ping, timeout, flock and appropriate sudo permissions")
		case 81:
			return errors.New("existing EasyTier installation or managed directory detected; no service was taken over or overwritten")
		case 82:
			return errors.New("EasyTier address, route or listener/RPC port conflicts with the host; no firewall or routes were changed")
		case 83:
			return errors.New("EasyTier image acquisition or configuration validation failed; no existing service was changed")
		case 84:
			return errors.New("EasyTier startup failed; installation retained at ~/enb/easytier for inspection")
		}
		return errors.New("EasyTier remote operation failed; inspect prerequisites and retained installation; remote output was hidden")
	}
	return err
}

func InspectNetworkHost(ctx context.Context, p Profile, h NetworkHost, n Network) error {
	if _, err := plannedListeners(h); err != nil {
		return err
	}
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	return inspectNetworkClient(ctx, c, p, h, n)
}

func inspectNetworkClient(ctx context.Context, c *ssh.Client, p Profile, h NetworkHost, n Network) error {
	if _, err := plannedListeners(h); err != nil {
		return err
	}
	if err := networkOperationError(run(ctx, c, p, networkPreflightScript(h, n), "")); err != nil {
		return err
	}
	out := &boundedBuffer{limit: 256 << 10}
	if err := runOutput(ctx, c, p, "set -eu; ip -4 route show table all", "", out); err != nil {
		return errors.New("could not inspect host routes before EasyTier deployment")
	}
	return validateNetworkRoutes(out.String(), n.CIDR)
}

func validateNetworkRoutes(report, cidr string) error {
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return errors.New("invalid EasyTier address range")
	}
	for _, line := range strings.Split(report, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		target := fields[0]
		if target == "local" || target == "broadcast" || target == "unreachable" || target == "blackhole" || target == "prohibit" || target == "throw" || target == "unicast" {
			if len(fields) < 2 {
				return errors.New("unsupported host route report")
			}
			target = fields[1]
		}
		if target == "default" || target == "0.0.0.0/0" {
			continue
		}
		route, err := netip.ParsePrefix(target)
		if err != nil {
			if a, e := netip.ParseAddr(target); e == nil && a.Is4() {
				route = netip.PrefixFrom(a, 32)
			} else {
				return errors.New("unsupported host route report; deployment stopped")
			}
		}
		if route.Overlaps(prefix) {
			return errors.New("EasyTier address range overlaps an existing host route; choose a non-overlapping network before deployment")
		}
	}
	return nil
}

func NetworkDocuments(n Network, h NetworkHost) (string, string, error) {
	listeners, err := ManagedListeners(h)
	if err != nil {
		return "", "", err
	}
	secret, err := secretcrypt.Open(n.Secret)
	if err != nil || secret == "" {
		return "", "", errors.New("network secret unavailable; read-only networks cannot deploy members")
	}
	prefix, err := netip.ParsePrefix(n.CIDR)
	a, addrErr := netip.ParseAddr(h.IPv4)
	if err != nil || addrErr != nil || !prefix.Contains(a) || !hostLabel.MatchString(h.Hostname) {
		return "", "", errors.New("invalid managed EasyTier network or host")
	}
	// Marshal TOML instead of concatenating untrusted secrets into syntax.
	doc := map[string]any{
		"instance_name": "enb", "instance_id": h.ID, "hostname": h.Hostname,
		"ipv4": fmt.Sprintf("%s/%d", h.IPv4, prefix.Bits()), "dhcp": false,
		"listeners":        listeners,
		"network_identity": map[string]string{"network_name": n.Name, "network_secret": secret},
		"flags":            map[string]any{"dev_name": "enb-et0", "enable_encryption": true, "enable_exit_node": false, "relay_network_whitelist": "", "disable_upnp": true, "accept_dns": false},
	}
	peers := []map[string]string{}
	for _, p := range n.Peers {
		if !validatePeerURI(p) {
			return "", "", errors.New("invalid network entry point")
		}
		peers = append(peers, map[string]string{"uri": p})
	}
	doc["peer"] = peers
	if n.Template != "" {
		text, err := secretcrypt.Open(n.Template)
		if err != nil {
			return "", "", errors.New("template decryption failed")
		}
		advanced, err := DecodeNetworkTOML(text)
		if err != nil {
			return "", "", err
		}
		if err := rejectHiddenCredentials(advanced); err != nil {
			return "", "", err
		}
		prepareDeploymentTemplate(advanced)
		// Keep authentication pins for entry points that remain in the network
		// plan. New URIs cannot silently inherit another peer's public key.
		if entries, ok := advanced["peer"].([]any); ok {
			for _, entry := range entries {
				p := entry.(map[string]any)
				for _, peer := range peers {
					if p["uri"] == peer["uri"] {
						if key, ok := p["peer_public_key"].(string); ok {
							peer["peer_public_key"] = key
						}
					}
				}
			}
		}
		// Per-host identity, addresses and listeners always come from the plan.
		for key, value := range advanced {
			switch key {
			case "instance_id", "instance_name", "hostname", "ipv4", "dhcp", "listeners", "network_identity", "peer":
				continue
			case "flags":
				defaults := doc["flags"].(map[string]any)
				for k, v := range value.(map[string]any) {
					defaults[k] = v
				}
				continue
			}
			doc[key] = value
		}
		flags, _ := doc["flags"].(map[string]any)
		if flags == nil {
			flags = map[string]any{}
		}
		flags["dev_name"] = "enb-et0"
		flags["no_tun"] = false
		doc["flags"] = flags
	}
	// Validate the marshalled form too (Go-generated arrays use []string, while
	// TOML decoding uses []any). Never hand a silently ignored field to upstream.
	config, err := toml.Marshal(doc)
	if err != nil {
		return "", "", errors.New("could not render EasyTier configuration")
	}
	decoded, err := DecodeNetworkTOML(string(config))
	if err != nil {
		return "", "", err
	}
	if err := validateServicePorts(decoded, h); err != nil {
		return "", "", err
	}
	compose := fmt.Sprintf(`services:
  easytier:
    image: %s
    platform: linux/amd64
    entrypoint: ["/usr/local/bin/easytier-core"]
    command: ["--config-file", "/config/network.toml", "--disable-env-parsing", "--rpc-portal", "127.0.0.1:%d", "--rpc-portal-whitelist", "127.0.0.1/32", "--console-log-level", "error"]
    restart: unless-stopped
    network_mode: host
    cap_add: [NET_ADMIN]
    devices: ["/dev/net/tun:/dev/net/tun"]
    volumes: ["./network.toml:/config/network.toml:ro"]
    logging:
      driver: none
`, EasyTierImage, h.RPCPort)
	return compose, string(config), nil
}

func networkPayload(n Network, h NetworkHost) ([]byte, error) {
	compose, config, err := NetworkDocuments(n, h)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	tw := tar.NewWriter(&buffer)
	for _, f := range []struct{ name, body string }{{"compose.yaml", compose}, {"network.toml", config}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0600, Size: int64(len(f.body))}); err != nil {
			return nil, err
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func networkDeployScript(h NetworkHost, n Network) string {
	return networkPreflightScript(h, n) + `
umask 077
mkdir -p "$enb_parent"
exec 9< "$enb_parent"
flock -n 9 || exit 81
` + networkPreflightScript(h, n) + `
enb_stage=$(mktemp -d "$enb_parent/.easytier-install.XXXXXXXX")
trap 'rm -rf -- "$enb_stage"' EXIT
tar -xf - -C "$enb_stage" --no-same-owner
chmod 600 "$enb_stage/compose.yaml" "$enb_stage/network.toml"
docker compose -p enb-managed-easytier -f "$enb_stage/compose.yaml" config --quiet || exit 83
timeout -s TERM -k 5 180 docker compose -p enb-managed-easytier -f "$enb_stage/compose.yaml" pull || exit 83
` + pinnedImageGuard(EasyTierImage) + `
timeout -s TERM -k 5 30 docker run --rm --platform linux/amd64 --network none --log-driver none --entrypoint /usr/local/bin/easytier-core -v "$enb_stage/network.toml:/config/network.toml:ro" ` + EasyTierImage + ` --config-file /config/network.toml --disable-env-parsing --check-config || exit 83
# Keep the directory even if startup/verification fails. Never overwrite on retry.
test ! -e "$enb_target"
mv -T -n "$enb_stage" "$enb_target"
test ! -e "$enb_stage" || exit 81
trap - EXIT
timeout -s TERM -k 5 60 docker compose -p enb-managed-easytier -f "$enb_target/compose.yaml" up -d --pull never || exit 84
enb_id=$(docker compose -p enb-managed-easytier -f "$enb_target/compose.yaml" ps --status running -q easytier)
test -n "$enb_id"
test "$(docker inspect -f '{{.Config.Image}}' "$enb_id")" = ` + quote(EasyTierImage) + `
test "$(docker inspect -f '{{.Image}}' "$enb_id")" = "$(docker image inspect -f '{{.Id}}' ` + quote(EasyTierImage) + `)"
` + pinnedImageGuard(EasyTierImage) + `
`
}

func DeployNetworkHost(ctx context.Context, p Profile, h NetworkHost, n Network) error {
	payload, err := networkPayload(n, h)
	if err != nil {
		return err
	}
	p, err = BootstrapProfile(ctx, p)
	if err != nil {
		return err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := inspectNetworkClient(ctx, c, p, h, n); err != nil {
		return err
	}
	return networkOperationError(runStream(ctx, c, p, networkDeployScript(h, n), bytes.NewReader(payload), io.Discard))
}

// DiscoverNetworkHost always executes a fixed CLI inside the owned container.
// Raw verbose output can contain the entire secret configuration: bound it,
// decode only the existing allowlist, and never return remote stderr/logs.
func DiscoverNetworkHost(ctx context.Context, p Profile, h NetworkHost, n Network) (Discovery, error) {
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return Discovery{}, err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return Discovery{}, err
	}
	defer c.Close()
	return discoverNetworkClient(ctx, c, p, h, n)
}

func networkContainerScript(h NetworkHost) string {
	if h.ContainerID != "" {
		return adoptedContainerScript(h)
	}
	return `set -eu
case "$1" in /*) ;; *) exit 1;; esac
enb_home=$(cd -P "$1" && pwd)
enb_target="$enb_home/enb/easytier"
test ! -L "$enb_home/enb"
test ! -L "$enb_target"
enb_ids=$(docker ps -q --filter label=com.docker.compose.project=enb-managed-easytier --filter label=com.docker.compose.service=easytier)
test "$(printf '%s\n' "$enb_ids" | wc -l)" -eq 1
test -n "$enb_ids"
enb_id="$enb_ids"
test "$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$enb_id")" = "$enb_target"
test "$(docker inspect -f '{{.Config.Image}}' "$enb_id")" = ` + quote(EasyTierImage) + `
`
}

func discoverNetworkClient(ctx context.Context, c *ssh.Client, p Profile, h NetworkHost, n Network) (Discovery, error) {
	out := &boundedBuffer{limit: 4 << 20}
	instance := h.InstanceName
	if instance == "" {
		instance = "enb"
	}
	err := runOutput(ctx, c, p, networkContainerScript(h)+`docker exec "$enb_id" /usr/local/bin/easytier-cli -p 127.0.0.1:`+strconv.Itoa(h.RPCPort)+` -o json -v --instance-name `+quote(instance)+` route`, "", out)
	if err != nil {
		return Discovery{}, errors.New("managed EasyTier discovery failed; inspect container state, RPC and ownership")
	}
	peers, err := parseManagedRoutes(out.Bytes(), h, n)
	if err != nil {
		return Discovery{}, err
	}
	if len(peers) == 0 || peers[0].IPv4 != h.IPv4 || peers[0].Hostname != h.Hostname {
		return Discovery{}, errors.New("managed EasyTier instance identity does not match the configured host")
	}
	return Discovery{RPC: "ssh:" + h.ID, Instance: "enb", ReadOnly: true, Peers: peers}, nil
}

// The CLI's raw config stays inside this adapter. Verify network identity as
// well as address/hostname, rather than accepting an unrelated same-IP overlay.
func parseManagedRoutes(raw []byte, h NetworkHost, n Network) ([]Peer, error) {
	peers, err := ParseRoutes(raw)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Node struct {
			Config string `json:"config"`
		} `json:"node_info"`
	}
	var cfg struct {
		ID       string `toml:"instance_id"`
		Identity struct {
			Name   string `toml:"network_name"`
			Secret string `toml:"network_secret"`
		} `toml:"network_identity"`
	}
	secret, err := secretcrypt.Open(n.Secret)
	id := h.InstanceID
	if id == "" {
		id = h.ID
	}
	if err != nil || json.Unmarshal(raw, &doc) != nil || toml.Unmarshal([]byte(doc.Node.Config), &cfg) != nil || cfg.ID != id || cfg.Identity.Name != n.Name || secret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(cfg.Identity.Secret)) != 1 {
		return nil, errors.New("managed EasyTier network identity verification failed (configuration details hidden)")
	}
	return peers, nil
}

// A running container is insufficient: require the expected address and an
// ICMP exchange over the TUN with a same-network member. The first seed is
// explicitly reported separately and does not claim end-to-end connectivity.
func VerifyNetworkHost(ctx context.Context, p Profile, h NetworkHost, n Network, seed bool) (Discovery, error) {
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return Discovery{}, err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return Discovery{}, err
	}
	defer c.Close()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		d, err := discoverNetworkClient(ctx, c, p, h, n)
		if err == nil {
			device := h.DeviceName
			if device == "" {
				device = "enb-et0"
			}
			err = run(ctx, c, p, `set -eu; ip -4 -o address show dev `+quote(device)+` | grep -F `+quote(" "+h.IPv4+"/")+` >/dev/null`, "")
		}
		if err == nil {
			if seed && len(d.Peers) == 1 {
				return d, nil
			}
			for _, peer := range d.Peers {
				if peer.Local || peer.IPv4 == "" {
					continue
				}
				a, err := netip.ParseAddr(peer.IPv4)
				if err != nil || !a.Is4() || a.IsLoopback() || a.IsMulticast() || a.IsUnspecified() {
					continue
				}
				device := h.DeviceName
				if device == "" {
					device = "enb-et0"
				}
				if run(ctx, c, p, `set -eu; ping -n -I `+quote(device)+` -c 1 -W 2 `+quote(a.String())+` >/dev/null 2>&1`, "") == nil {
					return d, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return Discovery{}, errors.New("EasyTier started but membership/connectivity was not verified; preserve the original SSH path and inspect ~/enb/easytier before retrying")
		case <-ticker.C:
		}
	}
}
