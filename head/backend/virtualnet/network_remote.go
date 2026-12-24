package virtualnet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var containerIDPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var devicePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,15}$`)

func adoptedContainerScript(h NetworkHost) string {
	if !containerIDPattern.MatchString(h.ContainerID) || !safeConfigPath(h.ConfigPath) {
		return "exit 1\n"
	}
	return `set -eu
enb_id=` + quote(h.ContainerID) + `
test "$(docker inspect -f '{{.Config.Image}}' "$enb_id")" = ` + quote(EasyTierImage) + `
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$enb_id")" = host
test "$(docker inspect -f '{{.HostConfig.LogConfig.Type}}' "$enb_id")" = none
test "$(docker inspect -f '{{.State.Running}}' "$enb_id")" = true
`
}

func safeConfigPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && strings.HasSuffix(path, ".toml") && !strings.ContainsAny(path, "\x00\r\n") && len(path) < 1024
}

// Docker adoption deliberately pins the full container ID and the existing
// bind-mounted single TOML, not an arbitrary executable/Compose file from input.
func InspectAdoption(ctx context.Context, p Profile, h NetworkHost, n Network, id, path string) (NetworkHost, error) {
	if id == "" && path == "" {
		var err error
		id, path, err = DetectAdoption(ctx, p)
		if err != nil {
			return h, err
		}
	}
	if !containerIDPattern.MatchString(id) || !safeConfigPath(path) {
		return h, errors.New("full Docker container ID and absolute .toml bind path required")
	}
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return h, err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return h, err
	}
	defer c.Close()
	h.ContainerID, h.ConfigPath = id, path
	// Print only the known config file after Docker verifies the mount. Inspect
	// output/environment/command arguments are never returned to the browser.
	script := adoptedContainerScript(h) + `
test "$(docker inspect -f ` + quote(`{{range .Mounts}}{{if eq .Source `+strconv.Quote(path)+`}}{{.Destination}}{{end}}{{end}}`) + ` "$enb_id")" = /config/network.toml
test "$(docker inspect -f '{{json .Config.Cmd}}' "$enb_id")" = ` + quote(fmt.Sprintf(`["--config-file","/config/network.toml","--disable-env-parsing","--rpc-portal","127.0.0.1:%d","--rpc-portal-whitelist","127.0.0.1/32","--console-log-level","error"]`, h.RPCPort)) + `
test "$(docker inspect -f '{{json .Config.Entrypoint}}' "$enb_id")" = '["/usr/local/bin/easytier-core"]'
enb_config=` + quote(path) + `
test -f "$enb_config"; test ! -L "$enb_config"
test "$(stat -c %h "$enb_config")" = 1
test "$(stat -c %s "$enb_config")" -le 65536
cat -- "$enb_config"
`
	out := &boundedBuffer{limit: 64 << 10}
	if runOutput(ctx, c, p, script, "", out) != nil {
		return h, errors.New("unsupported existing Docker layout; requires pinned image, host network, private RPC, disabled logs and a single /config/network.toml bind; nothing changed")
	}
	doc, err := DecodeNetworkTOML(out.String())
	if err != nil {
		return h, err
	}
	h.InstanceID, _ = doc["instance_id"].(string)
	h.InstanceName, _ = doc["instance_name"].(string)
	flags, _ := doc["flags"].(map[string]any)
	h.DeviceName, _ = flags["dev_name"].(string)
	if _, err := uuid.Parse(h.InstanceID); err != nil || h.InstanceName == "" || !devicePattern.MatchString(h.DeviceName) {
		return h, errors.New("existing instance must have a stable UUID, instance name and explicit TUN name")
	}
	text, candidate, err := ValidateHostTOML(out.String(), n, h)
	if err != nil || candidate.IPv4 != h.IPv4 || candidate.Hostname != h.Hostname {
		return h, errors.New("existing TOML identity/address does not match this host and network")
	}
	h.Config = text // caller must encrypt before persistence
	if _, err := discoverNetworkClient(ctx, c, p, h, n); err != nil {
		return h, err
	}
	return h, nil
}

func DetectAdoption(ctx context.Context, p Profile) (string, string, error) {
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return "", "", err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return "", "", err
	}
	defer c.Close()
	out := &boundedBuffer{limit: 128 << 10}
	// Inspect a small allowlist, never environment variables or full Config.
	script := `set -eu
for id in $(docker ps -q --no-trunc); do
 test "$(docker inspect -f '{{.Config.Image}}' "$id")" = ` + quote(EasyTierImage) + ` || continue
 docker inspect -f '{"id":{{json .Id}},"mounts":{{json .Mounts}}}' "$id"
done
`
	if runOutput(ctx, c, p, script, "", out) != nil {
		return "", "", errors.New("could not inspect Docker candidates")
	}
	return parseAdoptionCandidates(out.String())
}

func parseAdoptionCandidates(report string) (string, string, error) {
	var id, path string
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(report), "\n") {
		if line == "" {
			continue
		}
		var candidate struct {
			ID     string                                       `json:"id"`
			Mounts []struct{ Type, Source, Destination string } `json:"mounts"`
		}
		if json.Unmarshal([]byte(line), &candidate) != nil {
			return "", "", errors.New("invalid Docker candidate report")
		}
		for _, mount := range candidate.Mounts {
			if containerIDPattern.MatchString(candidate.ID) && mount.Type == "bind" && mount.Destination == "/config/network.toml" && safeConfigPath(mount.Source) {
				id, path = candidate.ID, mount.Source
				count++
			}
		}
	}
	if count != 1 {
		return "", "", errors.New("automatic adoption needs exactly one supported Docker candidate; otherwise specify its full container ID and TOML path")
	}
	return id, path, nil
}

func networkConfigGuard(h NetworkHost) string {
	script := networkContainerScript(h)
	if h.ContainerID != "" {
		script += "enb_config=" + quote(h.ConfigPath) + "\n"
	} else {
		script += "enb_config=\"$enb_target/network.toml\"\n"
	}
	return script + `
test "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/config/network.toml"}}{{.Source}}{{end}}{{end}}' "$enb_id")" = "$enb_config"
test "$(readlink -f "$enb_config")" = "$enb_config"
test -f "$enb_config"; test ! -L "$enb_config"
test "$(stat -c %h "$enb_config")" = 1
test "$(stat -c %s "$enb_config")" -le 65536
`
}

func ReadHostTOML(ctx context.Context, p Profile, h NetworkHost) (string, error) {
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return "", err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return "", err
	}
	defer c.Close()
	out := &boundedBuffer{limit: 64 << 10}
	if runOutput(ctx, c, p, networkConfigGuard(h)+`cat -- "$enb_config"`, "", out) != nil {
		return "", errors.New("could not read owned TOML; remote details hidden")
	}
	if _, err := DecodeNetworkTOML(out.String()); err != nil {
		return "", err
	}
	return out.String(), nil
}

// RemoveNetworkPeerEntries returns the configured entry points that do not
// belong to the removed managed host. Matching is deliberately limited to the
// host's planned address/name and listener ports; arbitrary peer URIs are never
// treated as aliases for a different server.
func RemoveNetworkPeerEntries(peers []string, h NetworkHost, aliases ...string) ([]string, bool) {
	result := make([]string, 0, len(peers))
	changed := false
	for _, peer := range peers {
		if networkPeerMatchesHost(peer, h, aliases...) {
			changed = true
			continue
		}
		result = append(result, peer)
	}
	return result, changed
}

// RemovePeerFromTOML removes every matching entry point from a managed host's
// current file. It keeps all other supported fields, including local identity
// and ACL settings, and validates the generated candidate before returning it.
func RemovePeerFromTOML(text string, h NetworkHost, aliases ...string) (string, bool, error) {
	doc, err := DecodeNetworkTOML(text)
	if err != nil {
		return "", false, err
	}
	entries, ok := doc["peer"].([]any)
	if !ok {
		return text, false, nil
	}
	kept := make([]any, 0, len(entries))
	changed := false
	for _, entry := range entries {
		peer, ok := entry.(map[string]any)
		if !ok {
			return "", false, errors.New("invalid EasyTier peer entry")
		}
		uri, ok := peer["uri"].(string)
		if ok && networkPeerMatchesHost(uri, h, aliases...) {
			changed = true
			continue
		}
		kept = append(kept, peer)
	}
	if !changed {
		return text, false, nil
	}
	doc["peer"] = kept
	candidate, err := encodeNetworkTOML(doc)
	if err != nil {
		return "", false, err
	}
	if _, err := DecodeNetworkTOML(candidate); err != nil {
		return "", false, err
	}
	return candidate, true, nil
}

func networkPeerMatchesHost(raw string, h NetworkHost, aliases ...string) bool {
	u, err := url.Parse(strings.TrimSuffix(strings.TrimSpace(raw), "/"))
	if err != nil || u.Hostname() == "" || u.Port() == "" {
		return false
	}
	port := u.Port()
	ports := map[string]bool{strconv.Itoa(h.ListenPort): true}
	for _, value := range []int{h.WSPort, h.WSSPort, h.QUICPort, h.FakeTCPPort} {
		if value > 0 {
			ports[strconv.Itoa(value)] = true
		}
	}
	if !ports[port] {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == strings.TrimSuffix(strings.ToLower(h.Hostname), ".") || host == strings.ToLower(h.IPv4) {
		return true
	}
	for _, alias := range aliases {
		alias = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(alias)), ".")
		if alias != "" && host == alias {
			return true
		}
		peerIP, peerErr := netip.ParseAddr(host)
		aliasIP, aliasErr := netip.ParseAddr(alias)
		if peerErr == nil && aliasErr == nil && peerIP.Unmap() == aliasIP.Unmap() {
			return true
		}
	}
	return false
}

// networkStopScript is deliberately idempotent. A lost SSH response after a
// successful stop must not make the second removal attempt impossible because
// the owned container is no longer running.
func networkStopScript(h NetworkHost) string {
	if h.ContainerID != "" {
		if !containerIDPattern.MatchString(h.ContainerID) || !safeConfigPath(h.ConfigPath) {
			return "exit 1\n"
		}
		return `set -eu
enb_id=` + quote(h.ContainerID) + `
if ! docker inspect "$enb_id" >/dev/null 2>&1; then exit 0; fi
test "$(docker inspect -f '{{.Config.Image}}' "$enb_id")" = ` + quote(EasyTierImage) + `
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$enb_id")" = host
test "$(docker inspect -f '{{.HostConfig.LogConfig.Type}}' "$enb_id")" = none
test "$(docker inspect -f ` + quote(`{{range .Mounts}}{{if eq .Source `+strconv.Quote(h.ConfigPath)+`}}{{.Destination}}{{end}}{{end}}`) + ` "$enb_id")" = /config/network.toml
if [ "$(docker inspect -f '{{.State.Running}}' "$enb_id")" = true ]; then
  docker stop "$enb_id" >/dev/null 2>&1 || true
fi
test "$(docker inspect -f '{{.State.Running}}' "$enb_id")" = false
`
	}
	return `set -eu
case "$1" in /*) ;; *) exit 1;; esac
enb_home=$(cd -P "$1" && pwd)
test ! -L "$enb_home/enb"
enb_target="$enb_home/enb/easytier"
test ! -L "$enb_target"
enb_ids=$(docker ps -aq --filter label=com.docker.compose.project=enb-managed-easytier)
for enb_id in $(docker ps -aq --filter label=com.docker.compose.project); do
  enb_dir=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$enb_id")
  enb_project=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$enb_id")
  if [ "$enb_dir" = "$enb_target" ] && [ "$enb_project" != enb-managed-easytier ]; then exit 1; fi
done
for enb_id in $enb_ids; do
  test "$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$enb_id")" = "$enb_target"
  test "$(docker inspect -f '{{.Config.Image}}' "$enb_id")" = ` + quote(EasyTierImage) + `
done
if [ ! -e "$enb_target" ]; then
  for enb_id in $enb_ids; do docker rm -f "$enb_id" >/dev/null 2>&1 || exit 1; done
  test -z "$(docker ps -aq --filter label=com.docker.compose.project=enb-managed-easytier)"
  exit 0
fi
test -f "$enb_target/compose.yaml"
test ! -L "$enb_target/compose.yaml"
if [ -z "$enb_ids" ]; then exit 0; fi
test "$(docker compose -p enb-managed-easytier -f "$enb_target/compose.yaml" config --services)" = easytier
docker compose -p enb-managed-easytier -f "$enb_target/compose.yaml" down --remove-orphans
test -z "$(docker ps -aq --filter label=com.docker.compose.project=enb-managed-easytier)"
`
}

// StopNetworkHost is intentionally the last remote action. Its caller keeps
// the Head records and credentials until this idempotent stop succeeds.
func StopNetworkHost(ctx context.Context, p Profile, h NetworkHost) error {
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := run(ctx, c, p, networkStopScript(h), ""); err != nil {
		return errors.New("could not stop the managed EasyTier instance; verify the target manually")
	}
	return nil
}

// A transaction has a remote watchdog: lost Head/SSH connections do not leave
// an unverified new config running indefinitely. Backups remain mode 0600.
type ConfigTransaction struct {
	ID      string
	Host    NetworkHost
	Profile Profile
}

func transactionDirectory(id string) string {
	if parsed, err := uuid.Parse(id); err != nil || parsed.String() != id {
		return "exit 1\n"
	}
	return `case "$1" in /*) ;; *) exit 1;; esac
enb_home=$(cd -P "$1" && pwd)
test ! -L "$enb_home/enb"
enb_tx="$enb_home/enb/.et-edit-` + id + `"
test ! -L "$enb_tx"
`
}

func BeginHostConfig(ctx context.Context, p Profile, h NetworkHost, expected, text string) (ConfigTransaction, error) {
	return BeginHostConfigTransaction(ctx, ConfigTransaction{ID: uuid.NewString(), Host: h, Profile: p}, expected, text)
}

func BeginHostConfigTransaction(ctx context.Context, tx ConfigTransaction, expected, text string) (ConfigTransaction, error) {
	p, h := tx.Profile, tx.Host
	if len(expected) != 64 || len(text) > 64<<10 {
		return tx, errors.New("expected configuration digest required")
	}
	if _, err := DecodeNetworkTOML(text); err != nil {
		return tx, err
	}
	p, err := BootstrapProfile(ctx, p)
	if err != nil {
		return tx, err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return tx, err
	}
	defer c.Close()
	script := hostConfigApplyScript(h, tx.ID, expected)
	if err := run(ctx, c, p, script, text); err != nil {
		_ = FinishHostConfig(context.WithoutCancel(ctx), tx, false)
		return tx, errors.New("TOML validation/apply failed; rollback requested; inspect retained transaction if SSH was lost")
	}
	return tx, nil
}

func hostConfigApplyScript(h NetworkHost, id, expected string) string {
	return networkConfigGuard(h) + transactionDirectory(id) + `
umask 077
mkdir -p "$enb_home/enb"
mkdir "$enb_tx"
exec 9< "$enb_home/enb"
flock -n 9
test ! -e "$enb_home/enb/.et-edit-active"
enb_tx_ready=no
trap 'if [ "$enb_tx_ready" = no ]; then rm -rf -- "$enb_tx"; fi' EXIT
test "$(sha256sum "$enb_config" | cut -d' ' -f1)" = ` + quote(expected) + `
cat > "$enb_tx/candidate.toml"
test "$(stat -c %s "$enb_tx/candidate.toml")" -le 65536
timeout -k 5 30 docker run --rm --network none --log-driver none --entrypoint /usr/local/bin/easytier-core -v "$enb_tx/candidate.toml:/config/network.toml:ro" ` + EasyTierImage + ` --config-file /config/network.toml --disable-env-parsing --check-config >/dev/null 2>&1
cp -p -- "$enb_config" "$enb_tx/previous.toml"
chmod 600 "$enb_tx/previous.toml" "$enb_tx/candidate.toml"
printf '%s\n' "$enb_config" > "$enb_tx/path"
printf '%s\n' "$enb_id" > "$enb_tx/container"
cat > "$enb_tx/rollback.sh" <<'ENB_ROLLBACK'
#!/bin/sh
set -eu
tx=$1
test ! -e "$tx/committed" || exit 0
test ! -e "$tx/rolled-back" || exit 0
test "$(cat "$(dirname "$tx")/.et-edit-active")" = "$tx"
config=$(cat "$tx/path")
id=$(cat "$tx/container")
test -f "$config"; test ! -L "$config"
test "$(docker inspect -f '{{.Config.Image}}' "$id")" = ` + quote(EasyTierImage) + `
test "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/config/network.toml"}}{{.Source}}{{end}}{{end}}' "$id")" = "$config"
if docker inspect -f '{{.State.Running}}' "$id" >/dev/null 2>&1; then
  timeout -k 5 20 docker stop "$id" >/dev/null 2>&1 || test "$(docker inspect -f '{{.State.Running}}' "$id")" = false
fi
cat "$tx/previous.toml" > "$config"
chmod 600 "$config"
timeout -k 5 30 docker start "$id" >/dev/null 2>&1
touch "$tx/rolled-back"
rm -f -- "$(dirname "$tx")/.et-edit-active"
ENB_ROLLBACK
chmod 700 "$enb_tx/rollback.sh"
nohup sh -c 'sleep 900; exec 9< "$1/.."; flock -x 9; exec sh "$1/rollback.sh" "$1"' enb "$enb_tx" </dev/null >/dev/null 2>&1 9>&- &
printf '%s\n' "$enb_tx" > "$enb_home/enb/.et-edit-active"
enb_tx_ready=yes
trap - EXIT
timeout -k 5 20 docker stop "$enb_id" >/dev/null
# Keep the inode: replacing a bind-mounted file would leave the old inode mounted.
cat "$enb_tx/candidate.toml" > "$enb_config"
chmod 600 "$enb_config"
timeout -k 5 30 docker start "$enb_id" >/dev/null
`
}

func FinishHostConfig(ctx context.Context, tx ConfigTransaction, commit bool) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	p, err := BootstrapProfile(ctx, tx.Profile)
	if err != nil {
		return err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	script := "set -eu\n" + transactionDirectory(tx.ID) + `exec 9< "$enb_home/enb"; flock -x 9
`
	if commit {
		script = "set -eu\n" + networkConfigGuard(tx.Host) + transactionDirectory(tx.ID) + `exec 9< "$enb_home/enb"; flock -x 9
`
		script += `exec 8< "$enb_tx"; flock -x 8
test ! -e "$enb_tx/rolled-back"
test -f "$enb_tx/previous.toml"
test -f "$enb_tx/candidate.toml"
test "$(cat "$enb_home/enb/.et-edit-active")" = "$enb_tx"
test "$(sha256sum "$enb_config" | cut -d' ' -f1)" = "$(sha256sum "$enb_tx/candidate.toml" | cut -d' ' -f1)"
test "$(docker inspect -f '{{.State.Running}}' "$enb_id")" = true
touch "$enb_tx/committed"
rm -f -- "$enb_home/enb/.et-edit-active"
`
	} else {
		script += `sh "$enb_tx/rollback.sh" "$enb_tx"`
	}
	if run(ctx, c, p, script, "") != nil {
		return errors.New("could not finalize remote TOML transaction; watchdog will attempt rollback unless already committed")
	}
	return nil
}

func PrepareHostEnvironment(ctx context.Context, p Profile, h NetworkHost, install, firewall bool) error {
	if !install && !firewall {
		return errors.New("select an environment operation")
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
	script := `set -eu
test "$(uname -s)" = Linux
test "$(id -u)" = 0
`
	if install {
		// Use signed distribution repositories, never curl | sh or a mutable
		// remote installer. Refuse replacing an existing Docker installation.
		script += `
if ! command -v docker >/dev/null; then
  . /etc/os-release
  case "$ID" in
    debian|ubuntu) export DEBIAN_FRONTEND=noninteractive; timeout -k 10 180 apt-get update; timeout -k 10 300 apt-get install -y docker.io docker-compose-v2 iproute2 iputils-ping procps util-linux;;
    fedora) timeout -k 10 300 dnf install -y moby-engine docker-compose-plugin iproute iputils procps-ng util-linux;;
    *) exit 1;;
  esac
  systemctl enable --now docker
fi
docker compose version >/dev/null
docker info >/dev/null
`
	}
	if firewall {
		// Do not enable a disabled firewall, flush rules, change policy or touch SSH.
		ports, err := listenerFirewallScript(h)
		if err != nil {
			return err
		}
		script += ports
	}
	if run(ctx, c, p, script, "") != nil {
		return errors.New("environment preparation failed or unsupported OS/firewall; partial package/rule changes may remain; cloud security groups are not modified")
	}
	return nil
}

func listenerFirewallScript(h NetworkHost) (string, error) {
	listeners, err := plannedListeners(h)
	if err != nil {
		return "", err
	}
	ufw, firewalld := "", ""
	for _, l := range listeners {
		port := strconv.Itoa(l.Port) + "/" + l.Transport
		ufw += "  ufw allow " + port + " comment 'ENB EasyTier'\n"
		firewalld += "  firewall-cmd --add-port=" + port + "\n  firewall-cmd --permanent --add-port=" + port + "\n"
	}
	return `
if command -v ufw >/dev/null && ufw status | grep -q '^Status: active'; then
` + ufw + `elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
` + firewalld + `else
  exit 1
fi
`, nil
}

func ValidateCandidateAddress(n Network, h NetworkHost, hosts []NetworkHost) error {
	prefix, err := netip.ParsePrefix(n.CIDR)
	a, e := netip.ParseAddr(h.IPv4)
	if err != nil || e != nil || !usableNetworkIP(prefix, a) {
		return errors.New("invalid planned member address")
	}
	for _, other := range hosts {
		if other.ID != h.ID && other.IPv4 == h.IPv4 {
			return errors.New("address already reserved by another host")
		}
	}
	return nil
}

func InspectHostEnvironment(ctx context.Context, p Profile, h NetworkHost, install, firewall bool) error {
	if firewall {
		if _, err := plannedListeners(h); err != nil {
			return err
		}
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
	script := `set -eu
test "$(uname -s)" = Linux
test "$(id -u)" = 0
command -v timeout >/dev/null
`
	if install {
		script += `
. /etc/os-release
case "$ID" in
 debian|ubuntu) command -v apt-get >/dev/null;;
 fedora) command -v dnf >/dev/null;;
 *) exit 1;;
esac
command -v systemctl >/dev/null
`
	}
	if firewall {
		script += `
if command -v ufw >/dev/null && ufw status | grep -q '^Status: active'; then :
elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then :
else exit 1; fi
`
	}
	if run(ctx, c, p, script, "") != nil {
		return errors.New("unsupported OS/privileges or no active UFW/firewalld; no changes made")
	}
	return nil
}
