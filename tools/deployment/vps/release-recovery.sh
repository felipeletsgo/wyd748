#!/usr/bin/env bash
# Full native release only. Keep the snapshot outside both release trees.
declare -A saved_kind=()
release_files=(
    /etc/wyd-go/{server.txt,server-ch1.txt,server-ch2.txt,game.env,player.env,staff.json}
    /etc/caddy/wyd-site.caddy
    /etc/systemd/system/{wyd-game.service,wyd-game@.service,wyd-player.service,wyd-backup.service,wyd-backup.timer,wyd-log-reader.service,wyd-log-reader.socket}
    /usr/local/sbin/{wyd-channel-configs,wyd-channel-processes,wyd-release-services,wyd-set-turnstile-secret,wyd-backup}
    /usr/local/lib/wyd-go/{backup_recovery.py,backup_offsite.py,backup_rotation.py}
)
reader_units=(wyd-log-reader.socket wyd-log-reader.service)
release_units=("${units[@]}" wyd-player wyd-backup.timer "${reader_units[@]}")
reader_touched=false
timer_touched=false

plan_units() {
    local game_unit=wyd-game.service
    if [[ $channel_processes == true ]]; then game_unit=wyd-game@.service; fi
    cmp -s "/etc/systemd/system/$game_unit" "config/$game_unit" || restart_game=true
    cmp -s /etc/systemd/system/wyd-player.service config/wyd-player.service || restart_player=true
    cmp -s /etc/systemd/system/wyd-log-reader.service config/wyd-log-reader.service || restart_log_reader=true
    cmp -s /etc/systemd/system/wyd-log-reader.socket config/wyd-log-reader.socket || restart_socket=true
    cmp -s /etc/systemd/system/wyd-backup.timer config/wyd-backup.timer || restart_timer=true
}

save_release_state() {
    local path unit
    backup_root="/etc/wyd-go/recovery-$stamp"
    mkdir -m 700 "$backup_root"
    capture_units "${release_units[@]}"
    for unit in "${units[@]}" wyd-player; do
        [[ ${prior_active[$unit]} == active ]] || { echo "Expected active $unit before update" >&2; return 1; }
    done
    printf '%s\n' "$previous" > "$backup_root/previous"
    for unit in "${release_units[@]}"; do
        printf '%s %s %s\n' "$unit" "${prior_enabled[$unit]}" "${prior_active[$unit]}" >> "$backup_root/units"
    done
    for path in "${release_files[@]}"; do
        if [[ -e $path || -L $path ]]; then
            [[ -f $path && ! -L $path ]] || { echo "Unexpected release file type: $path" >&2; return 1; }
            mkdir -p "$backup_root${path%/*}"
            cp -a -- "$path" "$backup_root$path"
            saved_kind[$path]=file
            printf 'file %s\n' "$path" >> "$backup_root/manifest"
        else
            saved_kind[$path]=absent
            printf 'absent %s\n' "$path" >> "$backup_root/manifest"
        fi
    done
}

restore_release_files() {
    local path saved
    for path in "${release_files[@]}"; do
        saved="$backup_root$path"
        case "${saved_kind[$path]}" in
            file)
                recover_step cp -a --remove-destination -- "$saved" "$path"
                recover_step cmp -s "$saved" "$path"
                if [[ $(stat -c '%u:%g:%a:%y' "$saved") != "$(stat -c '%u:%g:%a:%y' "$path")" ]]; then
                    echo "Metadata mismatch: $path" >&2
                    recovery_failed=1
                fi
                ;;
            absent) recover_step rm -f -- "$path" ;;
            *) recovery_failed=1 ;;
        esac
    done
}

verify_process() {
    local pid
    pid=$(timeout -s KILL 3s systemctl show --value -p MainPID "$1") || return 1
    [[ $pid =~ ^[1-9][0-9]*$ ]] && cmp -s "/proc/$pid/exe" "$previous/game/$2"
}

recover_release() {
    local result=$1 recovery_failed=0 unit
    trap - EXIT INT TERM
    set +e
    echo "Activation failed ($result). Recovering $previous" >&2
    if [[ $reader_touched == true ]]; then
        recover_step systemctl stop wyd-log-reader.service wyd-log-reader.socket
        if [[ ${prior_enabled[wyd-log-reader.socket]} != enabled ]]; then
            recover_step systemctl disable wyd-log-reader.socket
        fi
    fi
    if [[ $timer_touched == true ]]; then recover_step systemctl stop wyd-backup.timer; fi
    if [[ $player_touched == true ]]; then recover_step systemctl stop wyd-player; fi
    if [[ $game_touched == true ]]; then recover_step systemctl stop "${units[@]}"; fi
    recover_step switch_to "$previous"
    restore_release_files
    recover_step systemctl daemon-reload
    if [[ $game_touched == true ]]; then restore_units "${units[@]}"; fi
    if [[ $player_touched == true ]]; then restore_units wyd-player; fi
    if [[ $timer_touched == true ]]; then restore_units wyd-backup.timer; fi
    if [[ $reader_touched == true ]]; then restore_units "${reader_units[@]}"; fi
    recover_step systemctl reload caddy
    recover_step wait_release_ready 30 "$previous_second" true "${units[@]}"
    verify_units "${release_units[@]}"
    [[ $(readlink -f /srv/wyd-go/current) == "$previous" ]] || recovery_failed=1
    for unit in "${units[@]}"; do recover_step verify_process "$unit" wyd-server; done
    recover_step verify_process wyd-player wyd-player-api
    if [[ ${prior_active[wyd-log-reader.service]} == active ]]; then
        recover_step verify_process wyd-log-reader.service wyd-log-reader
    fi
    if (( recovery_failed )); then
        echo "Recovery incomplete. Inspect $backup_root" >&2
        exit 2
    fi
    record_verified_recovery_snapshot
    echo "Verified recovery of $previous" >&2
    exit "$result"
}

record_verified_recovery_snapshot() {
    if ! touch -- "$backup_root/verified"; then
        echo "Cannot mark verified recovery snapshot: $backup_root" >&2
    fi
}
