#!/usr/bin/env bash
# Restore one logical backup in a disposable PostgreSQL container without a network.
# Compare each table with the source snapshot. Never open the production database.
set -euo pipefail
umask 077

image=${1:?Supply the PostgreSQL image digest of production}
archive=$(realpath -- "${2:?Supply the backup archive}")
approved=$(realpath -- "${3:?Supply the approved backup receipt}")
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
programs=${WYD_BACKUP_PROGRAMS:-/usr/local/lib/wyd-go}
status=${WYD_BACKUP_STATUS:-/var/lib/wyd-go-backup}
name=wyd-restore-check
test -s "$archive"
test -s "$approved"
[[ -f "$programs/backup_recovery.py" ]] || { echo "Missing $programs/backup_recovery.py. Set WYD_BACKUP_PROGRAMS" >&2; exit 1; }
install -d -m 0755 "$status"
exec 9>"$status/.restore.lock"
flock -n 9 || { echo 'Another rehearsal is active' >&2; exit 1; }
if docker container inspect "$name" >/dev/null 2>&1; then
    echo "Container $name already exists. Inspect it and remove it first" >&2
    exit 1
fi

work=$(mktemp -d)
created=false
cleanup() {
    if $created; then docker rm --force --volumes "$name" >/dev/null || true; fi
    rm -rf -- "$work"
}
trap cleanup EXIT
for variable in POSTGRES_PASSWORD WYD_GAME_PASSWORD WYD_PLAYER_PASSWORD WYD_PAYMENT_PASSWORD; do
    printf '%s=%s\n' "$variable" "$(openssl rand -hex 32)"
done > "$work/database.env"
touch "$status/restore.pending"
started=$(date +%s)
created=true
docker run --detach --name "$name" --network none --memory 1g --cpus 1 --env-file "$work/database.env" \
    --volume "$here/database-init.sh:/docker-entrypoint-initdb.d/20-wyd.sh:ro" "$image" >/dev/null
inside() { docker exec --interactive --user postgres "$name" "$@"; }
# The initialization server has no TCP listener. The final server has one.
ready=false
for ((attempt = 0; attempt < 60; attempt++)); do
    if inside pg_isready --quiet --host 127.0.0.1; then ready=true; break; fi
    sleep 1
done
$ready || { docker logs --tail 40 "$name" >&2; echo 'The disposable database did not start' >&2; exit 1; }
inside createdb --owner wyd_game wyd_restore_validation
prefix=()
for argument in docker exec --interactive --user postgres "$name"; do prefix+=("--command-prefix=$argument"); done
python3 -B "$programs/backup_recovery.py" --user postgres "${prefix[@]}" \
    restore wyd_restore_validation "$archive" "$work/recovery.json" --approved-receipt "$approved"
# The game role must own its tables. A restore with another owner cannot start the server.
accounts=$(inside psql --username postgres --dbname wyd_restore_validation -XqAt -v ON_ERROR_STOP=1 <<'SQL'
SELECT count(*) = 0 AS owned FROM pg_tables WHERE schemaname = 'public' AND tableowner <> 'wyd_game' \gset
\if :owned
SET ROLE wyd_game;
SELECT count(*) FROM accounts;
\endif
SQL
)
[[ "$accounts" =~ ^[0-9]+$ ]] || { echo 'A restored table does not belong to wyd_game' >&2; exit 1; }
elapsed=$(($(date +%s) - started))
python3 -B "$programs/backup_recovery.py" record "$work/recovery.json" "$status" "$accounts" "$elapsed"
rm -- "$status/restore.pending"
echo "Restored and compared $(basename -- "$archive"): $accounts accounts in $elapsed seconds"
