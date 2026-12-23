#!/usr/bin/env bash
# Configure and start only the payment profile. Run it again to replace the keys.
# The channels and the player API keep running. This script never shows a secret.
{ set +x; } 2>/dev/null
set -euo pipefail
umask 077
unset key webhook password entry

fail() { echo "payments: $1" >&2; exit 1; }
usage='Use: enable-payments.sh <compose.yaml> <release.env> live | test <account,account>'
[[ $(id -u) == 0 ]] || fail 'root is required'
stack=${1:?$usage}
environment=${2:?$usage}
mode=${3:?$usage}
accounts=${4:-}
[[ $# -le 4 ]] || fail "$usage"
for name in WYD_IMAGE WYD_STATE_ROOT WYD_POSTGRES_IMAGE COMPOSE_PROJECT_NAME COMPOSE_PROFILES COMPOSE_FILE; do
    [[ -z ${!name+x} ]] || fail "unset the shell override $name"
done
case "$mode" in
    test) [[ "$accounts" =~ ^[A-Za-z0-9]{4,12}(,[A-Za-z0-9]{4,12})*$ ]] ||
        fail 'test mode requires account names, separated by commas' ;;
    live) [[ -z "$accounts" ]] || fail 'live mode does not accept test accounts' ;;
    *) fail "$usage" ;;
esac

[[ -f "$stack" && -f "$environment" && ! -L "$environment" ]] || fail 'missing Compose file or release environment'
state=$(sed -n 's/^WYD_STATE_ROOT=//p' "$environment")
image=$(sed -n 's/^WYD_IMAGE=//p' "$environment")
[[ -n "$image" && "$image" != *$'\n'* ]] || fail 'expected one WYD_IMAGE setting'
[[ -d "$state/private" && ! -L "$state/private" ]] || fail 'expected one prepared WYD_STATE_ROOT'
[[ ! -L "$state/private/payment.env" ]] || fail 'payment.env must be a regular file'
profile=$(sed -n '/^COMPOSE_PROFILES=/p' "$environment")
case "$profile" in
    ''|COMPOSE_PROFILES=|COMPOSE_PROFILES=payments) ;;
    *) fail 'unsupported COMPOSE_PROFILES setting' ;;
esac
packages=$state/config/payment-packages.json
[[ -f "$packages" && ! -L "$packages" ]] || fail "missing package file $packages"
python3 -I -B - "$packages" <<'PY' || fail 'the package file needs mode 0644, valid JSON, version 1 and one package or more'
import json, os, sys
try:
    with open(sys.argv[1], encoding="utf-8") as stream:
        value = json.load(stream)
    ok = value["version"] == 1 and isinstance(value["packages"], list) and value["packages"]
    ok = ok and os.stat(sys.argv[1]).st_mode & 4
except (OSError, ValueError, KeyError, TypeError):
    ok = False
sys.exit(0 if ok else 1)
PY
dc() { docker compose --env-file "$environment" -f "$stack" --profile payments "$@" </dev/null; }
docker run --rm --pull never --network none --entrypoint test "$image" -x wyd-payment-api </dev/null ||
    fail 'the selected image has no payment executable'

read_secret() {
    printf '%s: ' "$1" >&2
    IFS= read -rs entry || fail 'no value received'
    printf '\n' >&2
}
read_secret "Provider key (rk_${mode}_ or sk_${mode}_)"
key=$entry
[[ "$key" =~ ^[rs]k_${mode}_[A-Za-z0-9]{12,250}$ ]] || fail "the key must start with rk_${mode}_ or sk_${mode}_"
# One provider webhook has one address. Without a webhook for this site, the service reads each order on a schedule.
read_secret 'Webhook secret of this site (whsec_), or Enter without a webhook'
webhook=$entry
[[ -z "$webhook" || "$webhook" =~ ^whsec_[A-Za-z0-9+/=_-]{14,250}$ ]] || fail 'the webhook secret must be empty or start with whsec_'
unset entry

password=$(openssl rand -hex 32)
[[ "$password" =~ ^[0-9a-f]{64}$ ]] || fail 'password generation failed'
staged=$(mktemp "$state/private/.payment-env-XXXXXX")
selected=''
trap 'rm -f -- "$staged" ${selected:+"$selected"}' EXIT
{
    printf 'WYD_PAYMENT_DATABASE_URL=postgres://wyd_payment:%s@database:5432/wydgo?sslmode=disable\n' "$password"
    printf 'WYD_STRIPE_KEY=%s\nWYD_STRIPE_WEBHOOK_SECRET=%s\nWYD_PAYMENT_MODE=%s\n' "$key" "$webhook" "$mode"
    [[ "$mode" == live ]] || printf 'WYD_PAYMENT_TEST_ACCOUNTS=%s\n' "$accounts"
} > "$staged"
chmod 0600 "$staged"
unset key webhook

# Send the password through stdin. Keep the statement out of the database log.
{
    printf "\\\\set password '%s'\n" "$password"
    cat <<'SQL'
SET log_statement = 'none';
SET log_min_error_statement = 'panic';
SET log_min_duration_statement = -1;
BEGIN;
SELECT 'CREATE ROLE wyd_payment' WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'wyd_payment') \gexec
ALTER ROLE wyd_payment LOGIN PASSWORD :'password' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
ALTER ROLE wyd_payment SET statement_timeout = '5s';
ALTER ROLE wyd_payment SET idle_in_transaction_session_timeout = '5s';
GRANT CONNECT ON DATABASE wydgo TO wyd_payment;
COMMIT;
SQL
} | docker compose --env-file "$environment" -f "$stack" exec -T --user postgres database \
    psql -X -q -v ON_ERROR_STOP=1 -d wydgo >/dev/null || fail 'the database role was not changed'
unset password
mv -f -- "$staged" "$state/private/payment.env"

dc run --rm --no-deps -T payment-grants >/dev/null || fail 'the privileges failed. Start the current game release first'
for service in payment payment-socket; do
    if ! dc up -d --no-deps --pull never --force-recreate --wait --wait-timeout 60 "$service"; then
        dc stop payment-socket payment || true
        fail 'the service did not start and is stopped. Read journalctl CONTAINER_TAG=wyd-compose-payment'
    fi
done
# Select the profile for later Compose commands and for recover.py.
if [[ "$profile" != COMPOSE_PROFILES=payments ]]; then
    selected=$(mktemp "$(dirname -- "$environment")/.release-env-XXXXXX")
    { sed '/^COMPOSE_PROFILES=/d;$a\' "$environment"; echo 'COMPOSE_PROFILES=payments'; } > "$selected"
    chown --reference="$environment" -- "$selected"
    chmod --reference="$environment" -- "$selected"
    mv -f -- "$selected" "$environment"
fi
echo "The payment service runs in $mode mode"
