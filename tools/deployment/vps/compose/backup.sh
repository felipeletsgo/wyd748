#!/usr/bin/env bash
set -euo pipefail
umask 077

stack=${1:?Supply the absolute Compose file}
environment=${2:?Supply the absolute Compose release environment}
directory=/var/backups/wyd-go
test -d "$directory"
exec 9>"$directory/.backup.lock"
flock -n 9
WYD_WAL_RESERVE_MB=$(sed -n 's/^WYD_WAL_RESERVE_MB=//p' "$environment")
export WYD_WAL_RESERVE_MB
install -d -m 0755 /var/lib/wyd-go-backup
prefix=()
for argument in docker compose --env-file "$environment" -f "$stack" exec -T --user postgres database; do
    prefix+=("--command-prefix=$argument")
done
exec python3 -B /usr/local/lib/wyd-go/backup_recovery.py --user postgres "${prefix[@]}" \
    capture wydgo "$directory" /var/lib/wyd-go-backup
