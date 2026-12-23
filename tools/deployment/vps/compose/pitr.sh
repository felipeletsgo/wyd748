#!/usr/bin/env bash
# Take a base backup or store the archived WAL of the Compose database.
set -euo pipefail
umask 077

stack=${1:?Supply the absolute Compose file}
environment=${2:?Supply the absolute Compose release environment}
operation=${3:?Use base or ship}
[[ "$operation" == base || "$operation" == ship ]] || { echo 'Use base or ship' >&2; exit 1; }
value() { sed -n "s/^$1=//p" "$environment"; }
spool=$(value WYD_STATE_ROOT)/wal-spool
directory=/var/backups/wyd-go
test -d "$spool"
test -d "$directory"
WYD_WAL_RESERVE_MB=$(value WYD_WAL_RESERVE_MB)
export WYD_WAL_RESERVE_MB
install -d -m 0755 /var/lib/wyd-go-backup
prefix=()
for argument in docker compose --env-file "$environment" -f "$stack" exec -T --user postgres database; do
    prefix+=("--command-prefix=$argument")
done
exec python3 -B /usr/local/lib/wyd-go/backup_pitr.py --user postgres "${prefix[@]}" \
    "$operation" "$spool" "$directory/pitr" /var/lib/wyd-go-backup
