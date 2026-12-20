#!/usr/bin/env bash
# Installs a release built by Build-VpsRelease.ps1 over an existing deployment.
# Activate against a compatible PostgreSQL database. Backup and rollback
# preserve account data, the schema version and /var/lib/wyd-go state.
# PIN migration requires an explicit --migrate-admin-pin flag and a backup. A
# service restarts only when its files or configuration changed. A failed
# Caddy validation or readiness check starts verified recovery.
set -euo pipefail
umask 022
test "$EUID" -eq 0
migrate_pin=false
game_only=false
case "${2:-}" in
    '') ;;
    --migrate-admin-pin) migrate_pin=true ;;
    --game-only) game_only=true ;;
    *) echo 'Unknown release option' >&2; exit 1 ;;
esac
stage=$(realpath -- "${1:?staging directory is required}")
[[ "$stage" =~ ^/tmp/wyd-deploy-[A-Za-z0-9-]+$ ]] || { echo 'Invalid staging directory' >&2; exit 1; }
mode=full
if [[ $game_only == true ]]; then mode=game-only; fi
python3 -I -B "$stage/config/verify-release.py" "$stage" "$mode"
# Retention takes the same lock before reading or removing releases.
exec 8>>/srv/wyd-go/.release.lock
flock -x -w 30 8
test -L /srv/wyd-go/current
test -f /etc/wyd-go/game.env
test -f /etc/wyd-go/player.env
# Channel-process mode (W9): the game runs as wyd-game@1 and wyd-game@2 with
# configurations derived from server.txt by channel-configs.py.
channel_processes=false
if systemctl is-enabled --quiet wyd-game@1.service 2>/dev/null; then channel_processes=true; fi
game_units() { if [ "$channel_processes" = true ]; then echo wyd-game@1 wyd-game@2; else echo wyd-game; fi; }
cd "$stage"
previous_second=$(python3 -B config/channel-configs.py --channel2-enabled /etc/wyd-go/server.txt)
if [[ $channel_processes == true ]]; then previous_second=true; fi
if [ "$game_only" = true ]; then
    # Preserve every installed setting and all non-game components. This mode
    # accepts only the game binary and its complete, explicitly packaged data.
    if tar -tzf release.tar.gz | grep -Ev '^game/($|data(/.*)?$|data-layout\.version$|wyd-server$)'; then
        echo 'Game-only archive contains an unexpected path' >&2
        exit 1
    fi
    if tar -tzvf release.tar.gz | grep -Eq '^[lh]'; then
        echo 'Game-only archive must not contain links' >&2
        exit 1
    fi
    if tar -tzf release.tar.gz | grep -Eq '(^/|(^|/)\.\.(/|$))'; then
        echo 'Game-only archive contains an unsafe path' >&2
        exit 1
    fi
    previous=$(readlink -f /srv/wyd-go/current)
    python3 -B "$stage/config/check-game-only-layout.py" \
        --installed-game "$previous/game" --config /etc/wyd-go/server.txt --archive release.tar.gz
    connections=$(timeout -s KILL 3s ss -Htn state established '( sport = :8281 or sport = :8282 )')
    test -z "$connections"
    systemctl start wyd-backup.service
    stamp=$(date -u +%Y%m%dT%H%M%SZ)
    release="/srv/wyd-go/releases/$stamp"
    test ! -e "$release"
    install -d -m 755 "$release"
    cp -a "$previous/." "$release/"
    # This is a fresh, inactive checkout. Replace its population as a whole so
    # deleted local templates cannot survive from the previous release.
    [[ "$release" =~ ^/srv/wyd-go/releases/[0-9]{8}T[0-9]{6}Z$ ]]
    test "$release" != "$previous"
    rm -rf -- "$release/game/data"
    tar -xzf release.tar.gz -C "$release" --no-same-owner
    chmod -R u=rwX,go=rX "$release/game/data"
    chmod 755 "$release/game/wyd-server"
    test -s "$release/game/wyd-server"
    test -s "$release/game/data/spawns/NPCGener.txt"
    source "$stage/config/game-release-activation.sh"
    connections=$(timeout -s KILL 3s ss -Htn state established '( sport = :8281 or sport = :8282 )')
    test -z "$connections"
    activate_game_release /srv/wyd-go/current "$release" "$previous" "$previous_second"
    rm -rf -- "$stage"
    printf 'Game release %s is live; previous: %s. Other services and configuration preserved.\n' "$release" "$previous"
    exit 0
fi
grep -q '^wyd.forjago.com {' config/wyd-site.caddy
second_channel=$(python3 -B config/channel-configs.py --native-topology config/server.txt)
if [[ $channel_processes == true && $second_channel != true ]]; then
    echo 'Switch to single-process mode before disabling channel two.' >&2
    exit 1
fi
bash config/check-registration.sh
connections=$(timeout -s KILL 3s ss -Htn state established '( sport = :8281 or sport = :8282 )')
if [[ -n $connections ]]; then
    echo 'Active game connections prevent a safe release activation' >&2
    exit 1
fi
systemctl start wyd-backup.service

previous=$(readlink -f /srv/wyd-go/current)
stamp=$(date -u +%Y%m%dT%H%M%SZ)
release="/srv/wyd-go/releases/$stamp"
test ! -e "$release"
install -d -m 755 "$release"
tar -xzf release.tar.gz -C "$release" --no-same-owner
# Archives built on Windows carry 0777 directory modes; release trees stay root-owned and read-only.
chmod -R u=rwX,go=rX "$release"
chmod 755 "$release/game/wyd-server" "$release/game/wyd-player-api" "$release/game/wyd-log-reader"

restart_game=false
restart_player=false
game_touched=false
player_touched=false
diff -rq --exclude=wyd-player-api --exclude=wyd-log-reader "$previous/game" "$release/game" >/dev/null || restart_game=true
restart_log_reader=false
cmp -s "$previous/game/wyd-log-reader" "$release/game/wyd-log-reader" || restart_log_reader=true
cmp -s "$previous/game/wyd-player-api" "$release/game/wyd-player-api" || restart_player=true
cmp -s /etc/wyd-go/server.txt config/server.txt || restart_game=true
read -r -a units <<<"$(game_units)"
source config/release-services.sh
source config/release-recovery.sh
restart_timer=false
restart_socket=false
plan_units
save_release_state

switch_to() {
    ln -sfn "$1" /srv/wyd-go/current.new &&
        mv -Tf /srv/wyd-go/current.new /srv/wyd-go/current
}
trap 'recover_release $?' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Public artifacts: the Guilds.txt export and the launcher patch tree. The
# patch list grows with each release, so an existing update.htm is kept.
install -d -o wyd-game -g wyd-game -m 755 /var/lib/wyd-go-public
install -d -o wyd-player -g wyd-player -m 755 /var/lib/wyd-go-guildmark
if [ ! -e /var/lib/wyd-go-public/Guilds.txt ]; then
    install -o wyd-game -g wyd-game -m 644 /dev/null /var/lib/wyd-go-public/Guilds.txt
fi
install -d -m 755 /srv/wyd-go/patch
if [ ! -e /srv/wyd-go/patch/update.htm ]; then
    install -m 644 config/update.htm /srv/wyd-go/patch/update.htm
fi
# Staff panel: capabilities are versioned; the PIN is generated once here and
# never leaves this host (read it with: sudo grep WYD_ADMIN_PIN /etc/wyd-go/game.env).
install -m 640 -g wyd-game config/staff.json /etc/wyd-go/staff.json
pin_options=()
if [ "$migrate_pin" = true ]; then pin_options+=(--migrate); fi
python3 config/admin-pin.py /etc/wyd-go/game.env "${pin_options[@]}"
python3 config/set-turnstile-secret.py --from-player-env
install -m 700 config/set-turnstile-secret.py /usr/local/sbin/wyd-set-turnstile-secret
cmp -s "$backup_root/etc/wyd-go/game.env" /etc/wyd-go/game.env || restart_game=true
install -m 644 config/server.txt /etc/wyd-go/server.txt
install_channel_tools
if [ "$channel_processes" = true ]; then
    python3 config/channel-configs.py /etc/wyd-go/server.txt /etc/wyd-go
    for channel in 1 2; do
        cmp -s "$backup_root/etc/wyd-go/server-ch$channel.txt" "/etc/wyd-go/server-ch$channel.txt" || restart_game=true
    done
fi
install -m 644 config/wyd-game.service config/wyd-player.service config/wyd-backup.service config/wyd-backup.timer /etc/systemd/system/
install -m 700 config/backup.sh /usr/local/sbin/wyd-backup
install -D -m 700 "config/backup_recovery.py" /usr/local/lib/wyd-go/backup_recovery.py
install -D -m 700 "config/backup_offsite.py" /usr/local/lib/wyd-go/backup_offsite.py
install -D -m 700 "config/backup_rotation.py" /usr/local/lib/wyd-go/backup_rotation.py
install -m 644 config/wyd-site.caddy /etc/caddy/wyd-site.caddy
# Install both reader units under the same recovery manifest.
if ! id wyd-log-reader >/dev/null 2>&1; then
    useradd --system --no-create-home --shell /usr/sbin/nologin wyd-log-reader
fi
install -d -m 755 /var/lib/wyd-go-backup
install -m 644 config/wyd-log-reader.service config/wyd-log-reader.socket /etc/systemd/system/
systemctl daemon-reload
if ! caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile; then
    echo 'Caddy validation failed' >&2
    exit 1
fi
# server.txt binds the game listener publicly; admit only its TCP port.
ufw allow 8281/tcp comment 'WYD game' >/dev/null
if [ "$second_channel" = true ]; then
    ufw allow 8282/tcp comment 'WYD channel 2' >/dev/null
fi

switch_to "$release"
# The operator must not disconnect active players to publish a web update.
if [ "$restart_game" = true ]; then
    connections=$(timeout -s KILL 3s ss -Htn state established '( sport = :8281 or sport = :8282 )')
    if [[ -n $connections ]]; then
        echo 'Active game connections prevent a safe restart' >&2
        exit 1
    fi
    game_touched=true
    systemctl restart "${units[@]}"
fi
# The player role may write only security counters, never game account state.
bash config/wait-player-schema.sh
runuser -u postgres -- psql -X -p 5433 -d wydgo -v ON_ERROR_STOP=1 -c \
    'GRANT SELECT, INSERT, UPDATE, DELETE ON public.web_auth_limits TO wyd_player;
     GRANT SELECT ON public.player_character_progression, public.player_public_guilds TO wyd_player;
     GRANT SELECT ON public.player_guild_mark_targets TO wyd_player;'
if [ "$restart_player" = true ]; then player_touched=true; systemctl restart wyd-player; fi
systemctl reload caddy
if [[ $restart_timer == true && ${prior_active[wyd-backup.timer]} == active ]]; then
    timer_touched=true
    systemctl restart wyd-backup.timer
fi
if [[ $restart_socket == true || $restart_log_reader == true ]]; then
    reader_touched=true
    if [[ $restart_socket == true ]]; then
        if [[ ${prior_active[wyd-log-reader.socket]} == active ]]; then
            systemctl stop wyd-log-reader.service
            systemctl restart wyd-log-reader.socket
        elif [[ ${prior_enabled[wyd-log-reader.socket]} == not-found ]]; then
            systemctl enable --now wyd-log-reader.socket
        fi
    fi
    if [[ ${prior_active[wyd-log-reader.service]} == active ]]; then
        systemctl restart wyd-log-reader.service
    fi
fi
wait_release_ready 30 "$second_channel" true "${units[@]}"
trap - EXIT INT TERM
record_verified_recovery_snapshot
rm -rf -- "$stage"
printf 'Release %s is live (game restarted: %s, player API restarted: %s).\n' "$release" "$restart_game" "$restart_player"
