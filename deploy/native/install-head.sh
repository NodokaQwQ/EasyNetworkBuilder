#!/usr/bin/env bash
set -euo pipefail
umask 022

usage() {
    printf 'Usage: sudo bash install-head.sh [--version X.Y.Z]\n'
}

fail() {
    printf 'ENB Head: %s\n' "$*" >&2
    exit 1
}

if [[ $# == 1 && $1 == --help ]]; then
    usage
    exit 0
fi

version_pattern='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
if [[ $# != 0 && ( $# != 2 || $1 != --version || ! $2 =~ $version_pattern ) ]]; then
    usage >&2
    exit 2
fi
version=${2:-}

[[ $(uname -s) == Linux && $(uname -m) == x86_64 ]] || fail 'Supported platform: Linux/amd64.'
[[ $EUID == 0 ]] || fail 'Run with sudo.'
[[ -d /run/systemd/system ]] || fail 'This installer requires systemd.'
for tool in curl flock sha256sum systemctl python3 getent groupadd; do
    command -v "$tool" >/dev/null || fail "Required command missing: $tool"
done
python3 -c 'import sys; sys.exit(sys.version_info < (3, 10))' || fail 'The bundled updater requires Python 3.10 or later.'

if [[ -z $version ]]; then
    command -v python3 >/dev/null || fail 'Automatic version selection requires Python 3; alternatively pass --version X.Y.Z.'
    version=$(curl --proto '=https' --proto-redir '=https' -fLSs --retry 3 --max-time 30 \
        https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/head-stable.json | python3 -c '
import json, re, sys
catalog = json.load(sys.stdin)
assert catalog["schema"] == 1 and catalog["component"] == "head"
pattern = re.compile(r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$")
releases = [item for item in catalog["releases"]
            if isinstance(item, dict) and item.get("channel") == "stable" and item.get("platform") == "linux/amd64"
            and not item.get("prerelease") and not item.get("deprecated")
            and item.get("installable", True) is not False
            and pattern.fullmatch(item.get("version", ""))]
assert releases
releases.sort(key=lambda item: tuple(map(int, item["version"].split("."))), reverse=True)
assert len({item["version"] for item in releases}) == len(releases)
print(releases[0]["version"])
') || fail 'Could not read the stable Head release catalog.'
    [[ $version =~ $version_pattern ]] || fail 'Invalid stable Head version.'
fi

install_dir=/opt/enb-head
unit=enb-head.service
unit_file=/etc/systemd/system/$unit
updater_unit=enb-native-updater.service
updater_unit_file=/etc/systemd/system/$updater_unit
state_dir=/var/lib/enb-head
url=http://127.0.0.1:28777

exec 9>/run/enb-head-install.lock
flock -n 9 || fail 'Another ENB Head installer is running.'

start_updater() {
    if [[ ! -f $install_dir/enb-native-updater.json ]]; then
        python3 "$install_dir/enb-updater.py" --native-config
    fi
    systemctl enable --now "$updater_unit"
    for ((attempt = 0; attempt < 30; attempt++)); do
        if systemctl is-active --quiet "$updater_unit" && curl -fsS --unix-socket /run/enb-updater/control.sock --max-time 2 -o /dev/null http://localhost/status; then
            return
        fi
        sleep 1
    done
    fail "Head is installed; updater needs attention. Check journalctl -u $updater_unit, then retry."
}

start_head() {
    systemctl daemon-reload
    systemctl enable --now "$unit"
    for ((attempt = 0; attempt < 30; attempt++)); do
        if systemctl is-active --quiet "$unit" && \
            curl -fsS --noproxy '*' --max-time 2 "$url/api/install/status" -o /dev/null; then
            start_updater
            printf 'ENB Head %s is running at %s\nUpdater: %s\nLogs: journalctl -u %s -u %s\n' "$version" "$url" "$updater_unit" "$unit" "$updater_unit"
            return
        fi
        sleep 1
    done
    fail "Service files and data are preserved. Check journalctl -u $unit, then retry."
}

load_state=$(systemctl show --property=LoadState --value "$unit")
if [[ -d $install_dir && ! -L $install_dir && -x $install_dir/enb-head && -f $install_dir/.installed-version && -f $install_dir/enb-updater.py && -f $install_dir/$updater_unit && -f $unit_file && ! -L $unit_file && -f $updater_unit_file && ! -L $updater_unit_file ]] &&
    cmp -s "$install_dir/enb-head.service" "$unit_file" && cmp -s "$install_dir/$updater_unit" "$updater_unit_file"; then
    [[ $(<"$install_dir/.installed-version") == "$version" ]] || fail 'Another version is installed. Back up the data and upgrade manually.'
    start_head
    exit 0
fi

[[ $load_state == not-found && ! -e $unit_file && ! -L $unit_file && ! -e $updater_unit_file && ! -L $updater_unit_file && ! -e $install_dir && ! -L $install_dir && ! -e $state_dir && ! -L $state_dir && ! -e /var/lib/enb-native-updater && ! -e /run/enb-updater ]] ||
    fail 'An existing service or installation was found; no files were replaced.'
if (exec 3<>/dev/tcp/127.0.0.1/28777) 2>/dev/null; then
    fail "$url is already in use. Stop the conflicting service before installing."
fi

release=https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/download/head-v$version
archive=enb-head-linux-amd64.tar.gz
download=$(mktemp -d)
staged_files=
staged_unit=
installed=false
registered=false
head_linked=false
updater_linked=false
cleanup() {
    local result=$?
    if ((result != 0)) && [[ $registered == false ]]; then
        if [[ $head_linked == true ]]; then rm -f -- "$unit_file"; fi
        if [[ $updater_linked == true ]]; then rm -f -- "$updater_unit_file"; fi
        if [[ $installed == true ]]; then rm -rf -- "$install_dir"; fi
    fi
    if [[ -n $staged_files ]]; then
        rm -rf -- "$staged_files"
    fi
    if [[ -n $staged_unit ]]; then
        rm -f -- "$staged_unit"
    fi
    rm -rf -- "$download"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

curl --proto '=https' --proto-redir '=https' -fLSs --retry 3 --max-time 180 "$release/$archive" -o "$download/$archive" ||
    fail "Head $version has no downloadable Linux/amd64 archive at $release."
curl --proto '=https' --proto-redir '=https' -fLSs --retry 3 --max-time 30 "$release/$archive.sha256" -o "$download/$archive.sha256"
checksum=$(<"$download/$archive.sha256")
checksum_pattern='^([0-9a-f]{64})[[:blank:]]+enb-head-linux-amd64\.tar\.gz$'
[[ $checksum =~ $checksum_pattern ]] || fail 'Invalid release checksum file.'
printf '%s  %s\n' "${BASH_REMATCH[1]}" "$download/$archive" | sha256sum --check --status || fail 'Archive checksum does not match.'

curl --proto '=https' --proto-redir '=https' -fLSs --retry 3 --max-time 30 \
    https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/head-stable.json \
    -o "$download/head-stable.json" || fail 'Could not read the stable Head release catalog.'
expected_hash=$(python3 - "$download/head-stable.json" "$version" <<'PY'
import json, re, sys
catalog = json.loads(open(sys.argv[1], encoding="utf-8").read())
pattern = re.compile(r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$")
hash_pattern = re.compile(r"^[A-Za-z0-9._-]{7,100}$")
assert catalog.get("schema") == 1 and catalog.get("component") == "head"
matches = [item for item in catalog.get("releases", [])
           if isinstance(item, dict) and item.get("channel") == "stable"
           and item.get("platform") == "linux/amd64"
           and not item.get("prerelease") and not item.get("deprecated")
           and item.get("installable", True) is not False
           and item.get("version") == sys.argv[2]
           and pattern.fullmatch(item.get("version", ""))
           and hash_pattern.fullmatch(item.get("hash", ""))]
assert len(matches) == 1
print(matches[0]["hash"])
PY
) || fail 'Requested version is not one unique stable Linux/amd64 release.'

staged_files=$(mktemp -d /opt/.enb-head-install.XXXXXX)
python3 - "$download/$archive" "$staged_files" <<'PY'
import pathlib, sys, tarfile

archive_path = pathlib.Path(sys.argv[1])
root = pathlib.Path(sys.argv[2]).resolve()
seen = set()
total = 0
with tarfile.open(archive_path, "r:gz") as archive:
    members = archive.getmembers()
    for member in members:
        name = member.name
        parts = pathlib.PurePosixPath(name).parts
        target = (root / pathlib.Path(*parts)).resolve()
        if (not name or pathlib.PurePosixPath(name).is_absolute() or ".." in parts
                or target != root and root not in target.parents or name in seen):
            raise SystemExit("unsafe path in release archive")
        seen.add(name)
        if member.issym() or member.islnk() or not (member.isdir() or member.isfile()):
            raise SystemExit("unsupported entry in release archive")
        if member.isfile():
            total += member.size
            if member.size > 256 * 1024 * 1024 or total > 512 * 1024 * 1024:
                raise SystemExit("release archive expands beyond the allowed size")
    for member in members:
        target = root.joinpath(*pathlib.PurePosixPath(member.name).parts)
        if member.isdir():
            target.mkdir(parents=True, exist_ok=True)
            target.chmod(0o755)
            continue
        source = archive.extractfile(member)
        if source is None:
            raise SystemExit("release archive entry is unreadable")
        target.parent.mkdir(parents=True, exist_ok=True)
        with source, target.open("xb") as destination:
            while chunk := source.read(1024 * 1024):
                destination.write(chunk)
        target.chmod(0o755 if target.name in {"enb-head", "enb-updater.py"} else 0o644)
PY
[[ -f $staged_files/enb-head && ! -L $staged_files/enb-head && -x $staged_files/enb-head && -f $staged_files/$unit && ! -L $staged_files/$unit ]] || fail 'Release archive is incomplete.'
[[ -f $staged_files/enb-updater.py && ! -L $staged_files/enb-updater.py && -f $staged_files/$updater_unit && ! -L $staged_files/$updater_unit ]] || fail 'This release has no bundled updater; use a release that includes native updater support.'
if ! python3 - "$staged_files/enb-head" "$version" "$expected_hash" <<'PY'
import subprocess, sys
expected = f"{sys.argv[2]} ({sys.argv[3]})"
actual = subprocess.run([sys.argv[1], "version"], check=True, capture_output=True,
                        text=True, timeout=15).stdout.strip()
if actual != expected:
    raise SystemExit("native executable version/hash mismatch")
print(actual)
PY
then
    fail 'Native executable version/hash mismatch.'
fi
printf '%s\n' "$version" > "$staged_files/.installed-version"
getent group enb-updater >/dev/null || groupadd --system enb-updater

chmod 0755 "$staged_files"
mv -T --no-clobber -- "$staged_files" "$install_dir"
[[ ! -e $staged_files ]] || fail 'The installation directory already exists.'
installed=true
# Link the completed unit atomically without replacing an existing unit file.
staged_unit=$(mktemp /etc/systemd/system/.enb-head-install.XXXXXX)
install -m 0644 "$install_dir/$unit" "$staged_unit"
ln -T -- "$staged_unit" "$unit_file"
head_linked=true
rm -f -- "$staged_unit"
staged_unit=$(mktemp /etc/systemd/system/.enb-head-install.XXXXXX)
install -m 0644 "$install_dir/$updater_unit" "$staged_unit"
ln -T -- "$staged_unit" "$updater_unit_file"
updater_linked=true
registered=true

start_head
