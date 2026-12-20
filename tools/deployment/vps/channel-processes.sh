#!/usr/bin/env bash
# Switch between one game process and one process per channel.
set -euo pipefail
test "$EUID" -eq 0
mode=${1:?enable or disable}
source /usr/local/sbin/wyd-release-services
exec 8>>/srv/wyd-go/.release.lock
flock -x -w 30 8
test -f /etc/systemd/system/wyd-game@.service
test -x /usr/local/sbin/wyd-channel-configs
single=(wyd-game)
split=(wyd-game@1 wyd-game@2)
all=("${single[@]}" "${split[@]}")
second=$(python3 -B /usr/local/sbin/wyd-channel-configs --channel2-enabled /etc/wyd-go/server.txt)
case "$mode" in
    enable)
        [[ $second == true ]]
        target=("${split[@]}")
        retire=("${single[@]}")
        ;;
    disable)
        target=("${single[@]}")
        retire=("${split[@]}")
        ;;
    *) echo 'Usage: wyd-channel-processes enable|disable' >&2; exit 1 ;;
esac
capture_units "${all[@]}"
original=()
for unit in "${all[@]}"; do
    if [[ ${prior_active[$unit]} == active ]]; then original+=("$unit"); fi
done
clients=$(ss -Htn state established '( sport = :8281 or sport = :8282 )')
[[ -z $clients ]] || { echo 'Active game connections prevent the switch' >&2; exit 1; }
if [[ $mode == enable ]]; then
    python3 -B /usr/local/sbin/wyd-channel-configs /etc/wyd-go/server.txt /etc/wyd-go
fi

recover_mode() {
    local result=$1 recovery_failed=0 unit
    trap - EXIT INT TERM
    set +e
    for unit in "${all[@]}"; do
        if [[ ${prior_active[$unit]} != active ]]; then recover_step systemctl stop "$unit"; fi
    done
    restore_units "${all[@]}"
    verify_units "${all[@]}"
    if [[ "${original[*]}" == 'wyd-game' || "${original[*]}" == 'wyd-game@1 wyd-game@2' ]]; then
        recover_step wait_release_ready 30 "$second" false "${original[@]}"
    fi
    if (( recovery_failed )); then echo 'Channel switch recovery incomplete' >&2; exit 2; fi
    echo 'Channel switch failed. Verified original unit state.' >&2
    exit "$result"
}
trap 'recover_mode $?' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
systemctl disable --now "${retire[@]}"
systemctl enable --now "${target[@]}"
wait_release_ready 30 "$second" false "${target[@]}"
for unit in "${retire[@]}"; do
    state=$(systemctl is-active "$unit") || :
    [[ $state == inactive ]]
done
trap - EXIT INT TERM
echo "Game processes ready: ${target[*]}"
