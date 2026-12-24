#!/usr/bin/env bash
# Set the email service of the password recovery. Run it again to replace the key.
# Only the player API and its relay restart. This script never shows the key.
{ set +x; } 2>/dev/null
set -euo pipefail
umask 077
unset key

fail() { echo "email: $1" >&2; exit 1; }
usage='Use: enable-email.sh <compose.yaml> <release.env> <sender address> [host:port user]'
[[ $(id -u) == 0 ]] || fail 'root is required'
stack=${1:?$usage}
environment=${2:?$usage}
sender=${3:?$usage}
address=${4:-smtp.resend.com:587}
user=${5:-resend}
[[ $# == 3 || $# == 5 ]] || fail "$usage"
for name in WYD_IMAGE WYD_STATE_ROOT WYD_POSTGRES_IMAGE COMPOSE_PROJECT_NAME COMPOSE_PROFILES COMPOSE_FILE; do
    [[ -z ${!name+x} ]] || fail "unset the shell override $name"
done
[[ "$sender" =~ ^[a-z0-9._+-]+@[a-z0-9-]+(\.[a-z0-9-]+)+$ ]] || fail 'the sender must be one lowercase address'
[[ "$address" =~ ^[a-z0-9.-]+:[0-9]{2,5}$ ]] || fail 'the service must be host:port'
[[ "$user" =~ ^[A-Za-z0-9._+@-]+$ ]] || fail 'the user name has an unsupported character'

[[ -f "$stack" && -f "$environment" && ! -L "$environment" ]] || fail 'missing Compose file or release environment'
state=$(sed -n 's/^WYD_STATE_ROOT=//p' "$environment")
[[ -d "$state/private" && ! -L "$state/private" ]] || fail 'expected one prepared WYD_STATE_ROOT'
player=$state/private/player.env
[[ -f "$player" && ! -L "$player" ]] || fail 'player.env must be a regular file'
dc() { docker compose --env-file "$environment" -f "$stack" "$@" </dev/null; }

printf 'Key of the email service: ' >&2
IFS= read -rs key || fail 'no value received'
printf '\n' >&2
# Compose gives a meaning to other characters, for example $ and #.
[[ "$key" =~ ^[A-Za-z0-9_-]{16,250}$ ]] || fail 'the key must have 16 or more letters, digits, - or _'

staged=$(mktemp "$state/private/.player-env-XXXXXX")
previous=$(mktemp "$state/private/.player-env-XXXXXX")
trap 'rm -f -- "$staged" "$previous"' EXIT
cat -- "$player" > "$previous"
{
    sed '/^WYD_SMTP_/d;$a\' "$player"
    printf 'WYD_SMTP_ADDRESS=%s\nWYD_SMTP_USERNAME=%s\nWYD_SMTP_PASSWORD=%s\nWYD_SMTP_FROM=WYD <%s>\n' "$address" "$user" "$key" "$sender"
} > "$staged"
unset key
for file in "$staged" "$previous"; do
    chown --reference="$player" -- "$file"
    chmod --reference="$player" -- "$file"
done
mv -f -- "$staged" "$player"

# The relay shares the network namespace of the player container. A new player container needs a new relay.
restart() {
    local service
    for service in player player-socket; do
        dc up -d --no-deps --pull never --force-recreate --wait --wait-timeout 60 "$service" || return 1
    done
}
# Read the complete log first. A pipe to grep -q can stop the writer and hide a refusal.
accepted() {
    local log
    log=$(dc logs --no-log-prefix player 2>&1) && [[ "$log" != *'password recovery is off'* ]]
}
if ! restart || ! accepted; then
    mv -f -- "$previous" "$player"
    restart || fail 'the player API did not start. Read journalctl CONTAINER_TAG=wyd-compose-player'
    fail 'the settings were refused. The previous settings are active again'
fi
echo 'Password recovery is on. Complete one recovery with your own account to check the delivery'
