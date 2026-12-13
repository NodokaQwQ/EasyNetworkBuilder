#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 4 ]]; then
    printf 'Usage: bash scripts/package-head.sh EXPORTED_DIRECTORY OUTPUT_DIRECTORY VERSION COMMIT\n' >&2
    exit 2
fi

payload=$1
output=$2
version=$3
revision=$4
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
archive=enb-head-linux-amd64.tar.gz

[[ $("$payload/enb-head" version) == "$version ($revision)" ]] || {
    printf 'Head binary does not match the requested version and revision.\n' >&2
    exit 1
}

mkdir -p -- "$output"
tar -C "$payload" --sort=name --owner=0 --group=0 --numeric-owner -czf "$output/$archive" enb-head enb-head.service enb-native-updater.service enb-updater.py licenses
(cd "$output" && sha256sum "$archive" > "$archive.sha256")
install -m 0755 "$root/deploy/native/install-head.sh" "$output/install-head.sh"
