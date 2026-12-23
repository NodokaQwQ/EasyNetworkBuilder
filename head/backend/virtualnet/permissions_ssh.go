package virtualnet

import (
	"context"
	"fmt"
	"strconv"
)

// The original Compose, token, environment, ports and snapshots stay untouched.
// An explicit override is used on every subsequent managed resume.
func ApplyNodePermissions(ctx context.Context, p Profile, policy Policy) error {
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	return run(ctx, c, p, nodePermissionsScript(policy), "")
}

func nodePermissionsScript(policy Policy) string {
	// Revalidate even when called outside the RPC layer.
	if policy.NodeImage != "" && !imageDigest.MatchString(policy.NodeImage) {
		return "exit 1"
	}
	override := fmt.Sprintf("    command: [\"--disable-auto-update\", \"--enable-remote-control=%t\", %s]\n", policy.NodeAllowlist() != "none", strconv.Quote("--remote-permissions="+policy.NodeAllowlist()))
	sidecarOverride := fmt.Sprintf("    command: [\"--disable-auto-update\", \"--enable-remote-control=%t\", %s, \"--sidecar-socket\", \"/run/enb/node-sidecar.sock\"]\n", policy.NodeAllowlist() != "none", strconv.Quote("--remote-permissions="+policy.NodeAllowlist()))
	check := ""
	if policy.NodeContainers {
		mount := "    volumes:\n      - type: bind\n        source: /var/run/docker.sock\n        target: /var/run/docker.sock\n        bind:\n          create_host_path: false\n"
		override += mount
		sidecarOverride += mount
		check = `test -S /var/run/docker.sock
docker run --rm --pull never --network none --read-only "$enb_image" --help | grep -q -- '--host-containers-supported'`
	}
	return `set -eu
` + loginDeploymentPaths + `
test -d "$enb_target"
test -f "$enb_target/compose.yaml"
test ! -L "$enb_target/compose.yaml"
test ! -L "$enb_target/.env"
test ! -L "$enb_target/permissions.yaml"
test ! -L "$enb_target/node-version.yaml"
` + managedProjectGuard + managedServicesGuard + `
command -v flock >/dev/null
exec 9< "$enb_parent"
flock -n 9
test ! -L "$enb_parent"
test ! -L "$enb_target"
test -d "$enb_target/nodemgt"
test ! -L "$enb_target/nodemgt"
cd "$enb_target"
` + nodeUpdateCompose + `
test "$(enb_check_services docker compose -p enb-managed-node -f compose.yaml)" = ok
test "$(enb_check_services enb_compose)" = ok
umask 077
enb_config=$(mktemp "$enb_target/.permissions-check.XXXXXXXX")
trap 'rm -f -- "$enb_config"' EXIT
# Validate exactly one image in both the base and the effective configuration.
# Check the complete output before shell substitution can trim blank lines.
enb_read_image() {
  "$@" config --images > "$enb_config" || return 1
  LC_ALL=C awk -v allow_sidecar="$enb_sidecar_service" -F: '
    NF == 2 && $1 ~ /^((docker[.]io\/)?nodokaqwq\/(enb|enb-node)@)?sha256$/ && length($2) == 64 && $2 ~ /^[0-9a-f]+$/ {if (image == "") image=$0; count++; next}
    {invalid=1}
    END {if (NR < 1 || image == "" || invalid || (count > 1 && allow_sidecar != "yes")) exit 1; print image}
  ' "$enb_config"
}
enb_sidecar_service=$(enb_compose config --services | awk '$0 == "node-sidecar" { print "yes"; exit }')
enb_read_image docker compose -p enb-managed-node -f compose.yaml >/dev/null
enb_image=$(enb_read_image enb_compose)
enb_requested=` + quote(policy.NodeImage) + `
if [ -n "$enb_requested" ]; then enb_image=$enb_requested; fi
# Only the known deployment command may be replaced. Refuse hand-edited runtime
# arguments rather than silently removing them from an existing installation.
docker compose -p enb-managed-node -f compose.yaml config --format json > "$enb_config"
awk '{config=config $0} END {
  gsub(/[[:space:]]/, "", config)
  plain = "\"command\":[\"--disable-auto-update\"]"
  sidecar = "\"command\":[\"--disable-auto-update\",\"--sidecar-socket\",\"/run/enb/node-sidecar.sock\"]"
  if (index(config, plain) == 0 && index(config, sidecar) == 0) exit 1
}' "$enb_config"
rm -f -- "$enb_config"
case "$enb_image" in
  sha256:*)
    # Relay and rollback IDs are local only, never registry references.
    enb_id=$(docker image inspect -f '{{.Id}}' "$enb_image")
    test "$enb_id" = "$enb_image" ;;
  *) docker image inspect "$enb_image" >/dev/null 2>&1 || docker pull "$enb_image" ;;
esac
# Fail closed BEFORE replacing configuration: old Agents ignore no permissions.
docker run --rm --pull never --network none --read-only "$enb_image" --help | grep -q -- '--remote-permissions'
` + check + `
enb_override=$(mktemp "$enb_target/.permissions.XXXXXXXX")
trap 'rm -f -- "$enb_override"' EXIT
if [ "$enb_sidecar_service" = yes ]; then
  printf 'services:\n  node:\n    image: %s\n%s' "$enb_image" ` + quote(sidecarOverride) + ` > "$enb_override"
else
  printf 'services:\n  node:\n    image: %s\n%s' "$enb_image" ` + quote(override) + ` > "$enb_override"
fi
docker compose -p enb-managed-node -f compose.yaml -f "$enb_override" config --quiet
test "$(enb_check_services docker compose -p enb-managed-node -f compose.yaml -f "$enb_override")" = ok
mv -- "$enb_override" permissions.yaml
if [ -n "$enb_requested" ] && [ -f node-version.yaml ]; then
  enb_override=$(mktemp "$enb_target/.node-version.XXXXXXXX")
  printf 'services:\n  node:\n    image: %s\n' "$enb_image" > "$enb_override"
  mv -- "$enb_override" node-version.yaml
fi
enb_services=$(enb_compose config --services)
enb_compose up -d --no-deps --force-recreate --pull never $enb_services
test -n "$(enb_compose ps --status running -q node)"
`
}
