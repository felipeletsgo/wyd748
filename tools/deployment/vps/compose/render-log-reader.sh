#!/usr/bin/env bash
# Generate both overrides before installation. Never change active units.
set -euo pipefail
umask 077
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
state=${1:?Supply the prepared Compose state directory}
image=${2:?Supply the local WYD_IMAGE reference}
output=${3:?Supply a new output directory}
fail() { echo "log-reader: $1" >&2; exit 1; }
[[ "$state" =~ ^/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+$ ]] || fail 'invalid state path'
[[ -d "$state/log-reader" && ! -L "$state/log-reader" ]] || fail 'missing socket directory'
identity=$(docker image inspect --format '{{.Config.User}}' -- "$image")
[[ "$identity" == 10048:10048 ]] || fail 'unexpected game image identity'
uid=${identity%:*}
gid=${identity#*:}
[[ $(stat -c '%u:%g:%a' -- "$state/log-reader") == "0:$gid:755" ]] || fail 'unexpected socket directory ownership or mode'
account=$(getent passwd "$uid" | cut -d: -f1)
group=$(getent group "$gid" | cut -d: -f1)
[[ "$account" =~ ^[a-z_][a-z0-9_-]*$ && "$group" =~ ^[a-z_][a-z0-9_-]*$ ]] || fail 'invalid host names'
[[ $(id -u "$account") == "$uid" && $(id -g "$account") == "$gid" ]] || fail 'host account mismatch'
[[ $(getent group "$group" | cut -d: -f3) == "$gid" ]] || fail 'host group mismatch'
mkdir -- "$output"
for kind in service socket; do
    name=log-reader.$kind.conf
    sed -e "s|@ACCOUNT@|$account|g" -e "s|@GROUP@|$group|g" -e "s|@STATE@|$state|g" \
        "$here/$name.in" > "$output/$name"
    chmod 644 "$output/$name"
done
