#!/usr/bin/env bash
# Prepare an empty state directory for the Compose deployment. Does not start services.
set -euo pipefail
umask 077

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
root=${1:?Supply an unused absolute state path}
release=${2:?Supply the expanded release directory}
inventory=${3:?Supply the verified SrvCont.htm inventory directory}
patch_root=/srv/wyd-go/patch
[[ $(id -u) == 0 && "$root" =~ ^/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+$ ]]
[[ ! -e "$root" && ! -L "$root" ]] || { echo 'State directory already exists' >&2; exit 1; }
[[ -d "$release/web" && -f "$release/web/register/index.html" ]]
test -s "$patch_root/update.htm"
test -s "$inventory/SrvCont.htm"
python3 -B "$here/../publish-patch.py" --verify-feed "$patch_root"
printf 'Turnstile secret for the WYD origin: ' >&2
IFS= read -rs turnstile
printf '\n' >&2
[[ "$turnstile" =~ ^[A-Za-z0-9_-]{20,256}$ && ! "$turnstile" =~ ^[123]x0+AA$ ]] || {
    echo 'A valid Turnstile secret is required to start the staff panel and player API' >&2
    exit 1
}

mkdir -- "$root"
chmod 0755 "$root"
install -d -m 0700 "$root/private"
install -d -m 0755 "$root/config"
install -d -m 0755 -o 10048 -g 10048 "$root/guilds"
install -d -m 0755 -o 10049 -g 10049 "$root/guildmarks"
install -d -m 0700 -o 10048 -g 10048 "$root/channel1" "$root/channel2"
install -d -m 0750 -o 10050 -g 10050 "$root/proxy"
install -d -m 0755 -o root -g 10048 "$root/log-reader"
# Compose mounts the spool also without WAL archiving. PostgreSQL must own it.
install -d -m 0700 -o 999 -g 999 "$root/wal-spool"
install -m 0644 -o 10048 -g 10048 /dev/null "$root/guilds/Guilds.txt"
cp -R -- "$release/web" "$root/web"
chmod -R u=rwX,go=rX "$root/web"
install -m 0644 "$inventory/SrvCont.htm" "$root/web/SrvCont.htm"

game=$(openssl rand -hex 32)
player=$(openssl rand -hex 32)
payment=$(openssl rand -hex 32)
admin=$(openssl rand -hex 32)
printf 'POSTGRES_PASSWORD=%s\nWYD_GAME_PASSWORD=%s\nWYD_PLAYER_PASSWORD=%s\nWYD_PAYMENT_PASSWORD=%s\n' "$admin" "$game" "$player" "$payment" > "$root/private/database.env"
printf 'WYD_DATABASE_URL=postgres://wyd_game:%s@database:5432/wydgo?sslmode=disable\n' "$game" > "$root/private/game.env"
cp -- "$root/private/game.env" "$root/private/channel1.env"
printf 'WYD_PLAYER_DATABASE_URL=postgres://wyd_player:%s@database:5432/wydgo?sslmode=disable\n' "$player" > "$root/private/player.env"
printf 'PGHOST=database\nPGDATABASE=wydgo\nPGUSER=wyd_game\nPGPASSWORD=%s\n' "$game" > "$root/private/grants.env"
for role in channel1 player; do printf 'WYD_TURNSTILE_SECRET=%s\n' "$turnstile" >> "$root/private/$role.env"; done
unset game player payment admin turnstile
python3 "$here/../admin-pin.py" "$root/private/channel1.env" >/dev/null
python3 "$here/../channel-configs.py" "$here/../server.txt" "$root/config"
for config in "$root/config/server-ch1.txt" "$root/config/server-ch2.txt"; do
    sed -i '/^debug_address[[:space:]]*=/d' "$config"
    printf '\ndebug_address=127.0.0.1:6060\n' >> "$config"
done
chmod 0644 "$root/config/server-ch1.txt" "$root/config/server-ch2.txt"
install -m 0640 -g 10048 "$here/../staff.json" "$root/config/staff.json"
install -m 0644 "$here/../payment-packages.json" "$root/config/payment-packages.json"

sed -e "s|/var/lib/wyd-go-public|$root/guilds|g" \
    -e "s|/var/lib/wyd-go-guildmark|$root/guildmarks|g" \
    -e "s|/srv/wyd-go/current/web|$root/web|g" \
    -e "s|127.0.0.1:8082|unix/$root/proxy/staff.sock|g" \
    -e "s|127.0.0.1:8083|unix/$root/proxy/player.sock|g" \
    -e "s|127.0.0.1:8084|unix/$root/proxy/payment.sock|g" \
    "$here/../wyd-site.caddy" > "$root/config/wyd-site.caddy"
chmod 0644 "$root/config/wyd-site.caddy"
printf 'Prepared WYD state in %s\n' "$root"
