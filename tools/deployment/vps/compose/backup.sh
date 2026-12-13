#!/usr/bin/env bash
set -euo pipefail
umask 077

stack=${1:?Supply the absolute Compose file}
environment=${2:?Supply the absolute Compose release environment}
directory=/var/backups/wyd-go
test -d "$directory"
exec 9>"$directory/.backup.lock"
flock -n 9
archive="$directory/wydgo-$(date -u +%Y%m%dT%H%M%SZ).dump"
test ! -e "$archive"
partial=$(mktemp "$directory/.wydgo.XXXXXX")
trap 'rm -f -- "$partial"' EXIT
compose=(docker compose --env-file "$environment" -f "$stack")
"${compose[@]}" exec -T --user postgres database pg_dump -U postgres -Fc wydgo > "$partial"
"${compose[@]}" exec -T --user postgres database pg_restore --list < "$partial" >/dev/null
mv -- "$partial" "$archive"

install -d -m 0755 /var/lib/wyd-go-backup
bytes=$(stat -c %s -- "$archive")
checksum=$(sha256sum -- "$archive" | cut -d' ' -f1)
printf '{"at":"%s","archive":"%s","bytes":%s,"sha256":"%s"}\n' \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(basename -- "$archive")" "$bytes" "$checksum" > /var/lib/wyd-go-backup/status.json.partial
chmod 0644 /var/lib/wyd-go-backup/status.json.partial
mv -- /var/lib/wyd-go-backup/status.json.partial /var/lib/wyd-go-backup/status.json
printf 'WYD Compose database backup completed.\n'
