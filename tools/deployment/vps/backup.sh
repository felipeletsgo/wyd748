#!/usr/bin/env bash
set -euo pipefail
umask 077

directory=/var/backups/wyd-go
test -d "$directory"
exec 9>"$directory/.backup.lock"
flock -n 9
install -d -m 0755 /var/lib/wyd-go-backup
exec python3 -B /usr/local/lib/wyd-go/backup_recovery.py \
    --bin-dir /usr/lib/postgresql/18/bin --port 5433 \
    --command-prefix=runuser --command-prefix=-u --command-prefix=postgres --command-prefix=-- \
    capture wydgo "$directory" /var/lib/wyd-go-backup
