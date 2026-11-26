#!/usr/bin/env bash
# Helper sourced by update-release.sh after archive validation.

game_http_ready() {
    local port=$1 body
    body=$(curl --fail --silent --show-error --max-time 3 \
        -H 'Host: wyd.forjago.com' "http://127.0.0.1:$port/readyz" 2>/dev/null) || return 1
    if [ "$port" = 8082 ]; then
        grep -Eq '^[[:space:]]*\{[[:space:]]*"status"[[:space:]]*:[[:space:]]*"ready"[[:space:]]*\}[[:space:]]*$' <<<"$body"
    else
        grep -Eq '"status"[[:space:]]*:[[:space:]]*"ready"' <<<"$body"
    fi
}

wait_game_release() {
    local second_channel=$1 deadline=$((SECONDS + $2))
    while (( SECONDS < deadline )); do
        if game_active &&
            game_http_ready 8082 && game_http_ready 8083 &&
            ss -Hlnt '( sport = :8281 )' | grep -q LISTEN &&
            { [ "$second_channel" = false ] || ss -Hlnt '( sport = :8282 )' | grep -q LISTEN; }; then
            return 0
        fi
        sleep 1
    done
    printf 'Game release readiness timed out (game processes, ports 8082 and 8083, game listeners).\n' >&2
    return 1
}

switch_game_release() {
    local current=$1 target=$2
    ln -sfn -- "$target" "$current.new" && mv -Tf -- "$current.new" "$current"
}

activate_game_release() {
    local current=$1 release=$2 previous=$3 second_channel=$4 wait_seconds=${5:-30}
    local units
    read -r -a units <<<"$(game_units)"
    if ! switch_game_release "$current" "$release"; then
        echo 'Game release symlink activation failed' >&2
        return 1
    fi
    if systemctl restart "${units[@]}" && wait_game_release "$second_channel" "$wait_seconds"; then
        return 0
    fi
    if ! switch_game_release "$current" "$previous"; then
        echo "Game activation failed and rollback symlink could not be restored to $previous" >&2
    elif systemctl restart "${units[@]}" && wait_game_release "$second_channel" "$wait_seconds"; then
        echo "Game activation failed; restored $previous" >&2
    else
        echo "Restored the previous symlink to $previous; the previous game failed readiness" >&2
    fi
    return 1
}
