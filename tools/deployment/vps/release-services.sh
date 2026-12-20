#!/usr/bin/env bash
# Shared by initial installation, release activation and channel changes.
release_probe() {
    local remaining=$((deadline - SECONDS))
    (( remaining > 0 )) || return 124
    if (( remaining > 3 )); then remaining=3; fi
    timeout -s KILL "${remaining}s" "$@"
}

release_http() {
    local port=$1 body
    body=$(release_probe curl --fail --silent --show-error --max-time 3 --max-filesize 1024 \
        -H 'Host: wyd.forjago.com' "http://127.0.0.1:$port/readyz") || return 1
    local ws='[[:space:]]*' status version
    status="\"status\"${ws}:${ws}\"ready\""
    version="\"version\"${ws}:${ws}1"
    if [[ $port == 8083 ]]; then
        status="($status${ws},${ws}$version|$version${ws},${ws}$status)"
    fi
    [[ $body =~ ^${ws}\{${ws}${status}${ws}\}${ws}$ ]]
}

release_ready() {
    local second=$1 portal=$2 unit listeners
    shift 2
    for unit in "$@"; do release_probe systemctl is-active --quiet "$unit" || return 1; done
    release_http 8082 || return 1
    if [[ $portal == true ]]; then
        release_probe systemctl is-active --quiet wyd-player || return 1
        release_http 8083 || return 1
    fi
    listeners=$(release_probe ss -Hlnt '( sport = :8281 )') || return 1
    [[ $listeners == *LISTEN* ]] || return 1
    if [[ $second == true ]]; then
        listeners=$(release_probe ss -Hlnt '( sport = :8282 )') || return 1
        [[ $listeners == *LISTEN* ]] || return 1
    fi
    return 0
}

wait_release_ready() {
    local deadline=$((SECONDS + $1))
    shift
    while (( SECONDS < deadline )); do
        if release_ready "$@"; then return 0; fi
        if (( SECONDS < deadline )); then sleep 1; fi
    done
    echo "Readiness timed out for $*" >&2
    return 1
}

# Keep enabled state separate from current activity.
declare -A prior_enabled=() prior_active=()
capture_units() {
    local unit state
    for unit in "$@"; do
        state=$(systemctl is-enabled "$unit" 2>/dev/null) || :
        if [[ -z $state && $(systemctl show -p LoadState --value "$unit") == not-found ]]; then state=not-found; fi
        case "$state" in
            enabled|disabled|static|not-found) prior_enabled[$unit]=$state ;;
            *) echo "Cannot snapshot $unit enablement ($state)" >&2; return 1 ;;
        esac
        state=$(systemctl is-active "$unit" 2>/dev/null) || :
        case "$state" in
            active|inactive|failed|unknown) prior_active[$unit]=$state ;;
            *) echo "Cannot snapshot $unit activity ($state)" >&2; return 1 ;;
        esac
    done
}

recover_step() {
    local status
    "$@" && return 0
    status=$?
    printf 'Recovery failed (%d): %s\n' "$status" "$*" >&2
    recovery_failed=1
    return 0
}

restore_units() {
    local unit
    for unit in "$@"; do
        case ${prior_enabled[$unit]} in
            enabled) recover_step systemctl enable "$unit" ;;
            disabled) recover_step systemctl disable "$unit" ;;
        esac
        if [[ ${prior_active[$unit]} == active ]]; then
            recover_step systemctl start "$unit"
        fi
    done
}

verify_units() {
    local unit enabled active
    for unit in "$@"; do
        enabled=$(systemctl is-enabled "$unit" 2>/dev/null) || :
        if [[ -z $enabled && $(systemctl show -p LoadState --value "$unit") == not-found ]]; then enabled=not-found; fi
        active=$(systemctl is-active "$unit" 2>/dev/null) || :
        if [[ $enabled != "${prior_enabled[$unit]}" ||
            ( $active == active && ${prior_active[$unit]} != active ) ||
            ( $active != active && ${prior_active[$unit]} == active ) ||
            ! $active =~ ^(active|inactive|failed|unknown)$ ]]; then
            echo "Unverified unit $unit ($enabled, $active)" >&2
            recovery_failed=1
        fi
    done
}

install_channel_tools() {
    install -m 644 config/wyd-game@.service /etc/systemd/system/
    install -m 755 config/channel-configs.py /usr/local/sbin/wyd-channel-configs
    install -m 700 config/channel-processes.sh /usr/local/sbin/wyd-channel-processes
    install -m 700 config/release-services.sh /usr/local/sbin/wyd-release-services
}
