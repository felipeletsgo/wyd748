#!/bin/sh
# The official PostgreSQL image runs this on an empty data volume.
(
    set -eu
    psql -X -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres <<'SQL'
\getenv game_password WYD_GAME_PASSWORD
\getenv player_password WYD_PLAYER_PASSWORD
\getenv payment_password WYD_PAYMENT_PASSWORD
CREATE ROLE wyd_game LOGIN PASSWORD :'game_password' NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE wyd_player LOGIN PASSWORD :'player_password' NOSUPERUSER NOCREATEDB NOCREATEROLE;
-- An earlier database.env has no payment password. The role still exists, because
-- a restored backup can grant to it. enable-payments.sh then sets the password.
CREATE ROLE wyd_payment NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
\if :{?payment_password}
ALTER ROLE wyd_payment LOGIN PASSWORD :'payment_password';
\endif
CREATE DATABASE wydgo OWNER wyd_game;
REVOKE ALL ON DATABASE wydgo FROM PUBLIC;
GRANT CONNECT ON DATABASE wydgo TO wyd_player, wyd_payment;
ALTER ROLE wyd_player SET statement_timeout = '3s';
ALTER ROLE wyd_player SET idle_in_transaction_session_timeout = '5s';
ALTER ROLE wyd_payment SET statement_timeout = '5s';
ALTER ROLE wyd_payment SET idle_in_transaction_session_timeout = '5s';
SQL
)
