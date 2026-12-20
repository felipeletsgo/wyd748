#!/usr/bin/env bash
# Helper sourced by update-release.sh after archive validation.

source "$(dirname "${BASH_SOURCE[0]}")/release-services.sh"

wait_game_release() {
    local -a units
    read -r -a units <<<"$(game_units)"
    wait_release_ready "$2" "$1" true "${units[@]}"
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
