#!/usr/bin/env bash
# Installs one launcher patch uploaded by Publish-ClientPatch.ps1. The ZIP is
# installed first and update.htm is replaced last, so the launcher never
# reads a listed patch that is missing. The previous list is kept.
set -euo pipefail
umask 022
test "$EUID" -eq 0
stage=$(realpath -- "${1:?staging directory is required}")
zip_name=${2:?patch name is required}
sha256=${3:?patch SHA-256 is required}
[[ "$stage" =~ ^/tmp/wyd-patch-[0-9]{5}-[0-9a-f]{32}$ ]] || { echo 'Invalid staging directory' >&2; exit 1; }
[[ "$zip_name" =~ ^patch-[0-9]{5}\.zip$ ]]
[[ "$stage" == "/tmp/wyd-patch-${zip_name:6:5}-"* ]]
[[ "$sha256" =~ ^[0-9a-f]{64}$ ]]
root=/srv/wyd-go/patch
install -d -m 755 "$root"
# Serialize validation, installation and the feed update.
exec 9>"$root/.publish.lock"
flock -w 15 -x 9
python3 -B "$stage/publish-patch.py" "$root" "$stage/$zip_name" "$sha256"
