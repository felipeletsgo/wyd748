#!/usr/bin/env bash
# Start both game channels and the staff relay from the selected release.
# With --boot, keep the channels stopped after a completed staff shutdown.
set -euo pipefail

stack=${1:?Supply the absolute Compose file}
environment=${2:?Supply the absolute Compose release environment}
mode=${3:-}
[[ -z "$mode" || "$mode" == --boot ]] || { echo 'Use --boot or no third argument' >&2; exit 1; }
dc() { docker compose --env-file "$environment" -f "$stack" "$@"; }

if [[ "$mode" == --boot ]]; then
    dc up -d --no-recreate --pull never --wait --wait-timeout 60 database
    for channel in 1 2; do
        container=$(dc ps -aq "channel$channel")
        [[ -n "$container" ]] || continue
        started=$(docker inspect --format '{{.State.StartedAt}}' "$container")
        # An operator start after the shutdown supersedes the completed plan.
        held=$(dc exec -T --user postgres database psql -X -At -v ON_ERROR_STOP=1 -d wydgo -c \
            "SELECT count(*) FROM game_maintenance WHERE mode='shutdown' AND $channel=ANY(completed) AND execute_at>'$started'::timestamptz")
        if [[ "$held" != 0 ]]; then
            echo "Staff shutdown completed on channel $channel. Both channels stay stopped"
            exit 0
        fi
    done
fi
dc up -d --no-recreate --pull never --wait --wait-timeout 125 channel1 channel2 staff-socket
