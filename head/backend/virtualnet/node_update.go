package virtualnet

import (
	"context"
	"errors"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/releasefeed"
	"regexp"
	"strings"
)

// Only actually published, reviewed Node images belong here. This is deliberately
// independent of mutable node-latest and of the Head release channel.
type NodeRelease = releasefeed.Release

var updateID = regexp.MustCompile(`^[a-f0-9]{32}$`)

// Separate image-only override: never replace the user's command/permissions.
// POSIX sh function keeps overrides consistently ordered before the command.
const nodeUpdateCompose = `
enb_compose() {
  if [ -f permissions.yaml ]; then
    if [ -f node-version.yaml ]; then docker compose -p enb-managed-node -f compose.yaml -f permissions.yaml -f node-version.yaml "$@";
    else docker compose -p enb-managed-node -f compose.yaml -f permissions.yaml "$@"; fi
  else
    if [ -f node-version.yaml ]; then docker compose -p enb-managed-node -f compose.yaml -f node-version.yaml "$@";
    else docker compose -p enb-managed-node -f compose.yaml "$@"; fi
  fi
}
`

func NodeUpdate(ctx context.Context, p Profile, release NodeRelease, id, action string) error {
	script, err := nodeUpdateScript(release, id, action)
	if err != nil {
		return err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	return run(ctx, c, p, script, "")
}

func nodeUpdateScript(release NodeRelease, id, action string) (string, error) {
	if !updateID.MatchString(id) {
		return "", errors.New("invalid update transaction")
	}
	validated := release
	if configIDPattern.MatchString(release.Image) {
		validated.Image = "docker.io/nodokaqwq/enb-node@sha256:" + strings.Repeat("0", 64)
	}
	if err := validated.Validate("node"); err != nil {
		return "", err
	}
	script := "set -eu\numask 077\nenb_update_transaction=yes\n" + loginDeploymentPaths + managedProjectGuard + `
test -d "$enb_target/nodemgt"
for enb_file in compose.yaml .env permissions.yaml node-version.yaml node-version.yaml.tmp nodemgt; do test ! -L "$enb_target/$enb_file"; done
command -v flock >/dev/null
command -v timeout >/dev/null
exec 9< "$enb_parent"
flock -n 9
cd "$enb_target"
` + nodeUpdateCompose + `
enb_backup="$enb_target/.enb-update-` + id + `"
enb_marker="$enb_target/.enb-update-active"
test ! -L "$enb_marker"
test ! -L "$enb_backup"
`
	switch action {
	case "prepare":
		script += `test ! -e "$enb_marker"
test ! -e "$enb_backup"
test "$(enb_compose config --services)" = node
` + managedComposeImageGuard("enb_compose") + `
test "$(uname -m)" = x86_64
test -z "$(find nodemgt -type l -print -quit)"
test -z "$(find nodemgt ! -type f ! -type d -print -quit)"
enb_id=$(enb_compose ps --status running -q node)
test -n "$enb_id"
enb_mounts=$(docker inspect -f '{{range .Mounts}}{{if .RW}}{{.Type}} {{.Source}} {{.Destination}}{{println}}{{end}}{{end}}' "$enb_id")
enb_expected="bind $enb_target/nodemgt /app/nodemgt"
enb_socket="bind /var/run/docker.sock /var/run/docker.sock"
if printf '%s\n' "$enb_mounts" | grep -qxF "$enb_socket"; then
  test "$(printf '%s\n' "$enb_mounts" | grep -vxF "$enb_socket")" = "$enb_expected"
else
  test "$enb_mounts" = "$enb_expected"
fi
enb_old=$(docker inspect -f '{{.Image}}' "$enb_id")
case "$enb_old" in sha256:*) ;; *) exit 1;; esac
test "$(docker inspect -f '{{.State.Running}}' "$enb_id")" = true
case ` + quote(release.Image) + ` in
  sha256:*) docker image inspect ` + quote(release.Image) + ` >/dev/null 2>&1 ;;
  *) if ! docker image inspect ` + quote(release.Image) + ` >/dev/null 2>&1; then timeout -s TERM -k 5 180 docker pull --platform linux/amd64 ` + quote(release.Image) + `; fi ;;
esac
` + pinnedImageGuard(release.Image) + `
if printf '%s\n' "$enb_mounts" | grep -qxF "$enb_socket"; then
  docker run --rm --network none --read-only ` + quote(release.Image) + ` --help | grep -q -- '--host-containers-supported'
fi
test "$(docker image inspect -f '{{.Os}}/{{.Architecture}}' ` + quote(release.Image) + `)" = linux/amd64
docker run --rm --network none --read-only ` + quote(release.Image) + ` --help | grep -q -- '--remote-permissions'
enb_size=$(du -sk nodemgt | awk '{print $1}')
enb_free=$(df -Pk . | awk 'END {print $4}')
test "$enb_free" -gt "$((enb_size * 3 + 262144))"
mkdir "$enb_backup"
printf 'services:\n  node:\n    image: %s\n' "$enb_old" > "$enb_backup/old-image.yaml"
if [ -f node-version.yaml ]; then cp -p node-version.yaml "$enb_backup/version.original"; fi
cp -p compose.yaml "$enb_backup/compose.original"
if [ -f .env ]; then cp -p .env "$enb_backup/env.original"; fi
if [ -f permissions.yaml ]; then cp -p permissions.yaml "$enb_backup/permissions.original"; fi
cat > "$enb_backup/rollback.sh" <<'ENB_NODE_ROLLBACK'
#!/bin/sh
set -eu
enb_backup=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
enb_target=$(CDPATH= cd -- "$enb_backup/.." && pwd)
cd "$enb_target"
enb_compose() {
  if [ -f permissions.yaml ]; then
    if [ -f node-version.yaml ]; then docker compose -p enb-managed-node -f compose.yaml -f permissions.yaml -f node-version.yaml "$@";
    else docker compose -p enb-managed-node -f compose.yaml -f permissions.yaml "$@"; fi
  else
    if [ -f node-version.yaml ]; then docker compose -p enb-managed-node -f compose.yaml -f node-version.yaml "$@";
    else docker compose -p enb-managed-node -f compose.yaml "$@"; fi
  fi
}
enb_marker="$enb_target/.enb-update-active"
if [ ! -e "$enb_marker" ]; then exit 0; fi
test "$(cat "$enb_marker")" = ` + quote(id) + `
test ! -e "$enb_backup/committed"
test ! -e "$enb_backup/rolled-back"
if [ ! -e "$enb_backup/complete" ]; then
  enb_compose up -d --no-deps --pull never node
  test -n "$(enb_compose ps --status running -q node)"
  mv "$enb_marker" "$enb_backup/rolled-back"
  exit 0
fi
enb_compose stop -t 30 node || test -z "$(enb_compose ps --status running -q node)"
test -z "$(enb_compose ps --status running -q node)"
test ! -e "$enb_backup/failed-nodemgt"
mv nodemgt "$enb_backup/failed-nodemgt"
cp -a "$enb_backup/nodemgt" nodemgt
cp -p "$enb_backup/old-image.yaml" node-version.yaml
enb_compose up -d --no-deps --pull never node
test -n "$(enb_compose ps --status running -q node)"
mv "$enb_marker" "$enb_backup/rolled-back"
sync
ENB_NODE_ROLLBACK
chmod 700 "$enb_backup/rollback.sh"
nohup sh -c 'sleep 900; exec 9< "$1/../.."; flock -x 9; exec sh "$1/rollback.sh"' enb "$enb_backup" </dev/null >/dev/null 2>&1 9>&- &
printf '%s' ` + quote(id) + ` > "$enb_marker"
sync
enb_compose stop -t 30 node
test "$(docker inspect -f '{{.State.Running}}' "$enb_id")" = false
cp -a nodemgt "$enb_backup/nodemgt"
sync
touch "$enb_backup/complete"
sync
printf 'services:\n  node:\n    image: %s\n' ` + quote(release.Image) + ` > node-version.yaml.tmp
mv node-version.yaml.tmp node-version.yaml
enb_compose up -d --no-deps --force-recreate --pull never node
test -n "$(enb_compose ps --status running -q node)"
enb_id=$(enb_compose ps --status running -q node)
test "$(docker inspect -f '{{.Image}}' "$enb_id")" = "$(docker image inspect -f '{{.Id}}' ` + quote(release.Image) + `)"
` + pinnedImageGuard(release.Image) + `
`
	case "rollback":
		script += `if [ ! -e "$enb_marker" ]; then exit 0; fi
test "$(cat "$enb_marker")" = ` + quote(id) + `
test -f "$enb_backup/old-image.yaml"
enb_compose stop -t 30 node
test -z "$(enb_compose ps --status running -q node)"
if [ -f "$enb_backup/complete" ]; then
  test ! -e "$enb_backup/failed-nodemgt"
  mv nodemgt "$enb_backup/failed-nodemgt"
  cp -a "$enb_backup/nodemgt" nodemgt
fi
cp -p "$enb_backup/old-image.yaml" node-version.yaml
enb_compose up -d --no-deps --force-recreate --pull never node
test -n "$(enb_compose ps --status running -q node)"
`
	case "commit":
		script += `test "$(cat "$enb_marker")" = ` + quote(id) + `
enb_id=$(enb_compose ps --status running -q node)
test -n "$enb_id"
test "$(docker inspect -f '{{.Image}}' "$enb_id")" = "$(docker image inspect -f '{{.Id}}' ` + quote(release.Image) + `)"
mv "$enb_marker" "$enb_backup/committed"
enb_old=$(sed -n 's/^    image: //p' "$enb_backup/old-image.yaml")
if [ -n "$enb_old" ] && [ "$enb_old" != "$(docker inspect -f '{{.Image}}' "$enb_id")" ]; then
  docker image rm "$enb_old" >/dev/null 2>&1 || true
fi
rm -rf "$enb_backup" || true
sync
`
	case "finish_rollback":
		script += `if [ ! -e "$enb_marker" ]; then exit 0; fi
test "$(cat "$enb_marker")" = ` + quote(id) + `
mv "$enb_marker" "$enb_backup/rolled-back"
docker image rm ` + quote(release.Image) + ` >/dev/null 2>&1 || true
rm -rf "$enb_backup" || true
sync
`
	default:
		return "", errors.New("invalid update action")
	}
	return script, nil
}

func managedComposeImageGuard(command string) string {
	return `enb_images=$(` + command + ` config --images)
test -n "$enb_images"
test "$(printf '%s\n' "$enb_images" | wc -l)" -eq 1
printf '%s\n' "$enb_images" | awk '
  NF != 1 { exit 1 }
  { n=split($0, parts, ":"); if (n != 2 || parts[1] !~ /^((docker[.]io\/)?nodokaqwq\/(enb|enb-node)@)?sha256$/ || length(parts[2]) != 64 || parts[2] !~ /^[0-9a-f]+$/) exit 1 }
'
`
}

// The effective Compose image has already passed managedComposeImageGuard.
func managedImageReadyGuard() string {
	return `case "$enb_images" in
  sha256:*) test "$(docker image inspect -f '{{.Id}}' "$enb_images")" = "$enb_images" ;;
  *) enb_digest=${enb_images##*@}
     docker image inspect -f '{{join .RepoDigests "\n"}}' "$enb_images" | awk -F@ -v expected="$enb_digest" '$2 == expected { found=1 } END { exit !found }' ;;
esac
test "$(docker image inspect -f '{{.Os}}/{{.Architecture}}' "$enb_images")" = linux/amd64
`
}

// pinnedImageGuard checks the registry digest recorded by Docker after pull.
// A successful pull alone does not prove that a cached local reference still
// resolves to the immutable manifest selected by the release catalog.
func pinnedImageGuard(image string) string {
	if configIDPattern.MatchString(image) {
		return `test "$(docker image inspect -f '{{.Id}}' ` + quote(image) + `)" = ` + quote(image) + `
test "$(docker image inspect -f '{{.Os}}/{{.Architecture}}' ` + quote(image) + `)" = linux/amd64
`
	}
	_, digest, ok := strings.Cut(image, "@")
	if !ok || !configIDPattern.MatchString(digest) {
		return "exit 1\n"
	}
	return `enb_repo_digests=$(docker image inspect -f '{{join .RepoDigests "\n"}}' ` + quote(image) + `)
enb_expected_digest=` + quote(digest) + `
printf '%s\n' "$enb_repo_digests" | awk -F@ -v expected="$enb_expected_digest" '$2 == expected { found=1 } END { exit !found }'
test "$(docker image inspect -f '{{.Os}}/{{.Architecture}}' ` + quote(image) + `)" = linux/amd64
`
}
