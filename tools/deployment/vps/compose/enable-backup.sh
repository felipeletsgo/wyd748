#!/usr/bin/env bash
# Turn on the backups in Google Drive. Stop both channels first, because the database restarts one time.
# Run it again to install newer programs. The private recovery key must never enter this host.
set -euo pipefail
umask 077

fail() { echo "backup: $1" >&2; exit 1; }
usage='Use: enable-backup.sh <compose.yaml> <release.env>'
[[ $(id -u) == 0 ]] || fail 'root is required'
stack=${1:?$usage}
environment=${2:?$usage}
[[ $# == 2 ]] || fail "$usage"
for name in WYD_IMAGE WYD_STATE_ROOT WYD_POSTGRES_IMAGE COMPOSE_PROJECT_NAME COMPOSE_PROFILES COMPOSE_FILE \
    WYD_WAL_ARCHIVE WYD_WAL_ARCHIVE_TIMEOUT WYD_WAL_RESERVE_MB; do
    [[ -z ${!name+x} ]] || fail "unset the shell override $name"
done
[[ -f "$stack" && -f "$environment" && ! -L "$environment" ]] || fail 'missing Compose file or release environment'
state=$(sed -n 's/^WYD_STATE_ROOT=//p' "$environment")
[[ -d "$state/private" && ! -L "$state/private" ]] || fail 'expected one prepared WYD_STATE_ROOT'
for program in age zstd python3 docker; do
    command -v "$program" >/dev/null || fail "install $program"
done
dc() { docker compose --env-file "$environment" -f "$stack" "$@" </dev/null; }

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
for unit in wyd-backup wyd-base-backup wyd-wal; do
    grep -qF " $stack $environment" "$here/$unit.service" || fail "use the two paths in $unit.service"
done

archiving=$(sed -n 's/^WYD_WAL_ARCHIVE=//p' "$environment")
if [[ "$archiving" != on ]]; then
    running=$(dc ps --status running --services) || fail 'Docker did not list the services'
    [[ "$running" != *channel* ]] || fail 'stop both channels in the staff panel first'
fi

root=${WYD_BACKUP_ROOT:-}
private=$root/etc/wyd-go
programs=$root/usr/local/lib/wyd-go
units=$root/etc/systemd/system
[[ -d "$private" ]] || install -d -m 0700 "$private"
install -d -m 0700 "$root/var/backups/wyd-go"
install -d -m 0755 "$root/var/lib/wyd-go-backup" "$programs"
install -d -m 0700 -o 999 -g 999 "$state/wal-spool"
install -m 0644 "$here/../backup_recovery.py" "$here/../backup_drive.py" "$here/../backup_pitr.py" "$programs/"
install -m 0755 "$here/backup.sh" "$root/usr/local/sbin/wyd-compose-backup"
install -m 0755 "$here/pitr.sh" "$root/usr/local/sbin/wyd-compose-pitr"
install -m 0644 "$here/wyd-backup.service" "$here/../wyd-backup.timer" "$here/wyd-base-backup.service" \
    "$here/wyd-base-backup.timer" "$here/wyd-wal.service" "$here/wyd-wal.timer" "$units/"
systemctl daemon-reload

recipients=$private/backup-recipients.txt
if [[ ! -s "$recipients" ]]; then
    { set +x; } 2>/dev/null
    printf 'Public recovery key (age1...): ' >&2
    # Do not show the value. It can be the private key by mistake.
    IFS= read -rs key || fail 'no value received'
    printf '\n' >&2
    [[ "$key" =~ ^age1[0-9a-z]{58}$ ]] || fail 'the public key starts with age1. Never enter the private key here'
    printf '%s\n' "$key" > "$recipients"
    unset key
fi
if [[ ! -s "$private/drive-backup.json" ]]; then
    python3 -B "$programs/backup_drive.py" --credential "$private/drive-backup.json" connect || fail 'Google Drive is not connected'
fi
systemctl start wyd-backup.service || fail 'the first backup failed. Read journalctl -u wyd-backup.service'

if [[ "$archiving" != on ]]; then
    staged=$(mktemp "$environment.XXXXXX")
    previous=$(mktemp "$environment.XXXXXX")
    trap 'rm -f -- "$staged" "$previous"' EXIT
    cat -- "$environment" > "$previous"
    {
        sed '/^WYD_WAL_/d;$a\' "$environment"
        printf 'WYD_WAL_ARCHIVE=on\nWYD_WAL_ARCHIVE_TIMEOUT=300\nWYD_WAL_RESERVE_MB=3072\n'
    } > "$staged"
    for file in "$staged" "$previous"; do
        chown --reference="$environment" -- "$file"
        chmod --reference="$environment" -- "$file"
    done
    mv -f -- "$staged" "$environment"
    if ! dc up -d --no-deps --pull never --wait database; then
        mv -f -- "$previous" "$environment"
        dc up -d --no-deps --pull never --wait database || fail 'the database did not start. Read docker logs wyd-database-1'
        fail 'the database refused the archive settings. The previous settings are active again'
    fi
fi
# Start the shipment first. It empties the spool also when the base backup fails.
systemctl enable --now wyd-wal.timer wyd-backup.timer wyd-base-backup.timer
systemctl start wyd-base-backup.service || fail 'the base backup failed. Read journalctl -u wyd-base-backup.service'
echo 'The backups are on. If the channels are stopped, use start-channels.sh. Then restore one copy on another computer'
