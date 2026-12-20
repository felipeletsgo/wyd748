#!/usr/bin/env bash
# Tests and a backup restore use dedicated disposable databases, never live accounts.
set -euo pipefail
test "$EUID" -eq 0
stage=$(realpath -- "${1:?staging directory is required}")
case "$stage" in /tmp/wyd-deploy-*) ;; *) exit 1 ;; esac
archive=$(realpath -- "${2:?authorized backup archive is required}")
approved_backup=$(realpath -- "${3:?approved backup receipt is required}")
test -f "$archive"
test -f "$approved_backup"
python3 -I -B "$stage/config/verify-release.py" "$stage" full
chmod 700 "$stage/playerportal.test"
status_directory=/var/lib/wyd-go-backup
install -d -m 755 "$status_directory"
exec 9>"$status_directory/.restore.lock"
flock -n 9
existing=$(runuser -u postgres -- psql -X -p 5433 -Atc "SELECT datname FROM pg_database WHERE datname IN ('wyd_portal_validation','wyd_restore_validation')")
if [[ -n "$existing" ]]; then
    echo 'Validation database already exists; refusing overwrite' >&2
    exit 1
fi
validation_url() {
    printf '%s' "$1" | python3 -B -c '
import sys
from urllib.parse import parse_qsl, urlsplit, urlunsplit

error = "Expected a PostgreSQL URI for wydgo without a database or service override"
try:
    uri = urlsplit(sys.stdin.read())
    overrides = any(key.lower() in ("dbname", "database", "service", "servicefile")
                    for key, _ in parse_qsl(uri.query, keep_blank_values=True))
    if uri.scheme not in ("postgres", "postgresql") or uri.path != "/wydgo" or uri.fragment or overrides:
        raise ValueError(error)
except ValueError:
    sys.exit(error)
print(urlunsplit((uri.scheme, uri.netloc, "/" + sys.argv[1], uri.query, "")))
' "$2"
}
set -a
source /etc/wyd-go/game.env
source /etc/wyd-go/player.env
set +a
WYD_TEST_PLAYER_OWNER_URL=$(validation_url "$WYD_DATABASE_URL" wyd_portal_validation)
WYD_TEST_PLAYER_DATABASE_URL=$(validation_url "$WYD_PLAYER_DATABASE_URL" wyd_portal_validation)
WYD_TEST_RESTORE_DATABASE_URL=$(validation_url "$WYD_DATABASE_URL" wyd_restore_validation)
export WYD_TEST_PLAYER_OWNER_URL WYD_TEST_PLAYER_DATABASE_URL WYD_TEST_RESTORE_DATABASE_URL
export WYD_TEST_PLAYER_PRIVILEGES="$stage/config/player-privileges.sql"

# Retain the last success and record a rehearsal only after preflight succeeds.
evidence=$(mktemp -d "$stage/.restore.XXXXXX")
portal_created=false
restore_created=false
cleanup_databases() {
    local failed=0
    if $portal_created; then
        if runuser -u postgres -- dropdb -p 5433 --if-exists wyd_portal_validation; then
            portal_created=false
        else
            failed=1
        fi
    fi
    if $restore_created; then
        if runuser -u postgres -- dropdb -p 5433 --if-exists wyd_restore_validation; then
            restore_created=false
        else
            failed=1
        fi
    fi
    return "$failed"
}
cleanup() {
    local status=$? failed=0
    trap - EXIT
    cleanup_databases || failed=1
    rm -f -- "$evidence/recovery.json" || failed=1
    rmdir -- "$evidence" || failed=1
    if (( status != 0 )); then exit "$status"; fi
    exit "$failed"
}
trap cleanup EXIT
touch "$status_directory/restore.pending"
runuser -u postgres -- createdb -p 5433 -O wyd_game wyd_portal_validation
portal_created=true
runuser -u postgres -- psql -X -p 5433 -d wyd_portal_validation -v ON_ERROR_STOP=1 -c 'REVOKE ALL ON DATABASE wyd_portal_validation FROM PUBLIC; GRANT CONNECT ON DATABASE wyd_portal_validation TO wyd_player;'
run_required() {
    local name=$1 output
    if ! output=$("$stage/playerportal.test" -test.v -test.run "^$name$"); then
        printf '%s\n' "$output" >&2
        return 1
    fi
    if ! awk -v name="$name" '
        $1 == "---" && $3 == name && $2 ~ /^(PASS|SKIP|FAIL):$/ {
            terminal++
            if ($2 == "PASS:") passed++
        }
        END { exit !(terminal == 1 && passed == 1) }
    ' <<< "$output"; then
        printf '%s\nExpected exactly one PASS for %s\n' "$output" "$name" >&2
        return 1
    fi
    printf '%s\n' "$output"
}
run_required TestPlayerDatabaseIntegration
unset WYD_DATABASE_URL WYD_PLAYER_DATABASE_URL WYD_TEST_PLAYER_OWNER_URL WYD_TEST_PLAYER_DATABASE_URL
runuser -u postgres -- createdb -p 5433 -O wyd_game wyd_restore_validation
restore_created=true
started=$(date +%s)
python3 -B "$stage/config/backup_recovery.py" \
    --bin-dir /usr/lib/postgresql/18/bin --port 5433 \
    --command-prefix=runuser --command-prefix=-u --command-prefix=postgres --command-prefix=-- \
    restore wyd_restore_validation "$archive" "$evidence/recovery.json" --approved-receipt "$approved_backup"
result=$(run_required TestRestoredGameDatabase)
printf '%s\n' "$result"
restored=$(sed -n 's/^RESTORED_ACCOUNTS=\([0-9]\+\)$/\1/p' <<< "$result")
[[ "$restored" =~ ^[0-9]+$ ]]
elapsed=$(( $(date +%s) - started ))
printf 'Restore and game store validation took %s seconds\n' "$elapsed"
printf 'Restored accounts: %s\n' "$restored"
cleanup_databases
python3 -B "$stage/config/backup_recovery.py" record "$evidence/recovery.json" "$status_directory" "$restored" "$elapsed"
rm -- "$status_directory/restore.pending"
