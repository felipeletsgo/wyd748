#!/usr/bin/env bash
# Wait for the authoritative migration before granting player API privileges.
set -euo pipefail

wait_seconds=${1:-20}
[[ "$wait_seconds" =~ ^[1-9][0-9]{0,2}$ ]] || { echo 'Invalid schema wait timeout' >&2; exit 2; }
deadline=$((SECONDS + wait_seconds))
last='PostgreSQL did not return the schema state'
probe_output=$(mktemp)
trap 'rm -f -- "$probe_output"' EXIT
while (( SECONDS < deadline )); do
    remaining=$((deadline - SECONDS))
    if (( remaining > 2 )); then remaining=2; fi
    if timeout -s KILL "${remaining}s" runuser -u postgres -- \
        psql -X -qAt -p 5433 -d wydgo -v ON_ERROR_STOP=1 >"$probe_output" 2>&1 <<'SQL'
WITH required(name, kinds) AS (VALUES
    ('accounts', 'rp'),
    ('web_auth_limits', 'rp'),
    ('player_character_progression', 'v'),
    ('player_public_guilds', 'v'),
    ('player_guild_mark_targets', 'v')
)
SELECT coalesce(string_agg('public.' || required.name, ', ' ORDER BY required.name), 'ready')
FROM required
LEFT JOIN pg_class relation ON relation.oid = to_regclass('public.' || required.name)
WHERE relation.oid IS NULL OR strpos(required.kinds, relation.relkind::text) = 0;
SQL
    then
        IFS= read -r -n 300 result < "$probe_output" || true
        if [[ $result == ready ]]; then exit 0; fi
        last="Missing or invalid relations: $result"
    else
        code=$?
        IFS= read -r -n 300 result < "$probe_output" || true
        last="PostgreSQL schema probe failed or timed out ($code). $result"
    fi
    if (( SECONDS < deadline )); then sleep 1; fi
done
printf 'Player API schema was not ready after %ss. %s\n' "$wait_seconds" "$last" >&2
exit 1
