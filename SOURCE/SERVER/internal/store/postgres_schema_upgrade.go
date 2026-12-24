package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// postgresSchemaUpgrades maps a schema version to the DDL that produces the
// next version. Each entry must leave the catalog equal to a new installation.
// Never edit an entry after its release: installed databases already ran it.
var postgresSchemaUpgrades = map[int]string{
	22: `
ALTER TABLE account_leases ADD COLUMN origin_hash bytea
    CHECK (origin_hash IS NULL OR octet_length(origin_hash) = 32);
CREATE INDEX account_leases_origin_idx ON account_leases(origin_hash) WHERE origin_hash IS NOT NULL;`,
	// Version 24 adds the economy history. The opening events make every later
	// sum equal to the balance of the account.
	23: `
ALTER TABLE accounts ADD COLUMN history_gold bigint NOT NULL DEFAULT 0 CHECK (history_gold >= 0);
CREATE TABLE game_events (
    id             bigserial PRIMARY KEY,
    operation_id   uuid NOT NULL,
    ordinal        integer NOT NULL CHECK (ordinal >= 0),
    channel        smallint NOT NULL DEFAULT 0 CHECK (channel >= 0),
    reason         text NOT NULL CHECK (reason <> ''),
    detail         text NOT NULL DEFAULT '',
    kind           text NOT NULL CHECK (kind IN ('opening', 'create', 'destroy', 'quantity', 'split_out', 'split_in',
        'merge_out', 'merge_in', 'transfer_out', 'transfer_in', 'transform_out', 'transform_in',
        'ground_pickup', 'ground_drop', 'ground_expiry', 'ground_lost', 'attributes', 'gold')),
    account_key    text NOT NULL DEFAULT '',
    character_uid  uuid,
    counterpart    text NOT NULL DEFAULT '',
    location       text NOT NULL DEFAULT '',
    item_uid       uuid,
    related_uid    uuid,
    item_index     integer NOT NULL DEFAULT 0 CHECK (item_index BETWEEN 0 AND 65535),
    effects        bytea,
    expires_unix   bigint NOT NULL DEFAULT 0,
    delta          bigint NOT NULL,
    balance_after  bigint NOT NULL CHECK (balance_after >= 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (operation_id, ordinal)
);
CREATE INDEX game_events_item_idx ON game_events(item_uid, id) WHERE item_uid IS NOT NULL;
CREATE INDEX game_events_related_idx ON game_events(related_uid, id) WHERE related_uid IS NOT NULL;
CREATE INDEX game_events_account_idx ON game_events(account_key, id);
CREATE INDEX game_events_time_idx ON game_events USING brin (created_at);
CREATE INDEX game_events_ground_idx ON game_events(channel, id) WHERE kind = 'ground_drop';
UPDATE accounts SET history_gold = COALESCE((payload->>'cargoGold')::bigint, 0)
    + COALESCE((SELECT sum(COALESCE((c->>'gold')::bigint, 0)) FROM jsonb_path_query(payload, '$.chars[*]') c), 0)
    + COALESCE((SELECT sum(COALESCE((c->'character'->>'gold')::bigint, 0)) FROM jsonb_path_query(payload, '$.celestialCapsules[*]') c), 0);
INSERT INTO game_events(operation_id, ordinal, reason, kind, account_key, location, item_uid, item_index, effects, expires_unix, delta, balance_after)
SELECT gen_random_uuid(), 0, 'opening', 'opening', account_key, location, uid, item_index, effects, expires_unix, units, units
FROM (SELECT i.*, CASE WHEN item_index BETWEEN 2300 AND 2389 THEN 1
    WHEN get_byte(effects, 0) = 61 THEN greatest(1, get_byte(effects, 1))
    WHEN get_byte(effects, 2) = 61 THEN greatest(1, get_byte(effects, 3))
    WHEN get_byte(effects, 4) = 61 THEN greatest(1, get_byte(effects, 5)) ELSE 1 END AS units
    FROM item_instances i) stored;
INSERT INTO game_events(operation_id, ordinal, reason, kind, account_key, delta, balance_after)
SELECT gen_random_uuid(), 0, 'opening', 'opening', name_key, history_gold, history_gold FROM accounts WHERE history_gold <> 0;`,
	// Version 25 adds the password function. Copy the text here before a later
	// version changes it.
	24: postgresAccountPasswordFunction,
	// Version 26 adds Donate payments (DOCS/protocol/donate-payments.md).
	25: `
-- Donate payments (DOCS/protocol/donate-payments.md). The website requests an
-- order. The payment process sets its terms, reads the provider and settles it.
-- An order stays when its account is deleted.
CREATE TABLE payment_orders (
    order_id         uuid PRIMARY KEY,
    account_key      text NOT NULL CHECK (account_key <> ''),
    package_id       text NOT NULL CHECK (length(package_id) BETWEEN 1 AND 32),
    locale           text NOT NULL CHECK (locale IN ('en', 'pt')),
    state            text NOT NULL DEFAULT 'requested'
        CHECK (state IN ('requested', 'open', 'paid', 'expired', 'failed', 'review')),
    live             boolean,
    currency         text NOT NULL DEFAULT '',
    amount           bigint NOT NULL DEFAULT 0 CHECK (amount >= 0),
    donate           integer NOT NULL DEFAULT 0 CHECK (donate >= 0),
    reversed_amount  bigint NOT NULL DEFAULT 0,
    reversed_donate  integer NOT NULL DEFAULT 0,
    session_id       text UNIQUE,
    payment_intent   text UNIQUE,
    checkout_url     text NOT NULL DEFAULT '',
    problem          text NOT NULL DEFAULT '',
    attempts         integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    checks           bigint NOT NULL DEFAULT 0 CHECK (checks >= 0),
    next_check_at    timestamptz DEFAULT now(),
    created_at       timestamptz NOT NULL DEFAULT now(),
    paid_at          timestamptz,
    CHECK (reversed_amount BETWEEN 0 AND amount),
    CHECK (reversed_donate BETWEEN 0 AND donate)
);
CREATE INDEX payment_orders_account_idx ON payment_orders(account_key, created_at DESC);
CREATE INDEX payment_orders_due_idx ON payment_orders(next_check_at) WHERE next_check_at IS NOT NULL;

-- Each verified provider event, once. The content stays with the provider.
CREATE TABLE payment_events (
    event_id     text PRIMARY KEY CHECK (length(event_id) BETWEEN 1 AND 255),
    kind         text NOT NULL,
    order_id     uuid NOT NULL REFERENCES payment_orders(order_id) ON DELETE CASCADE,
    received_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payment_events_order_idx ON payment_events(order_id);

ALTER TABLE donate_credits ADD COLUMN payment_order uuid REFERENCES payment_orders(order_id);
ALTER TABLE donate_credits DROP CONSTRAINT donate_credits_amount_check;
ALTER TABLE donate_credits ADD CONSTRAINT donate_credits_amount_check
    CHECK (amount > 0 OR (amount < 0 AND payment_order IS NOT NULL));
CREATE INDEX donate_credits_order_idx ON donate_credits(payment_order) WHERE payment_order IS NOT NULL;
ALTER TABLE donate_ledger DROP CONSTRAINT donate_ledger_kind_check;
ALTER TABLE donate_ledger ADD CONSTRAINT donate_ledger_kind_check
    CHECK (kind IN ('credit', 'purchase', 'coin_use', 'reversal'));
` + postgresPaymentOrderFunction,
	// Version 27 adds password recovery by email and the login address index.
	26: `
CREATE INDEX account_logins_address_idx ON account_logins(client_ip, id DESC) WHERE client_ip <> '';

-- Optional address for password recovery. It leaves with its account.
CREATE TABLE account_emails (
    account_key  text PRIMARY KEY REFERENCES accounts(name_key) ON DELETE CASCADE,
    email        text NOT NULL CHECK (length(email) BETWEEN 6 AND 254),
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_emails_email_idx ON account_emails(email);

-- Recovery links. token_hash and credential are SHA-256 values: the link itself
-- and the password hash that it replaces are never stored here.
CREATE TABLE password_resets (
    token_hash   bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    account_key  text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    credential   bytea NOT NULL CHECK (octet_length(credential) = 32),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX password_resets_account_idx ON password_resets(account_key);
CREATE INDEX password_resets_expiry_idx ON password_resets(expires_at);
` + postgresAccountEmailFunctions,
	// Version 28 adds the history cut. No query used the unique index, and its
	// random values caused most of the write-ahead log of an item change.
	27: `
ALTER TABLE game_events DROP CONSTRAINT game_events_operation_id_ordinal_key;
DROP INDEX game_events_time_idx;
CREATE INDEX game_events_time_idx ON game_events(created_at);
CREATE TABLE game_event_totals (
    account_key    text NOT NULL,
    account_since  timestamptz NOT NULL,
    day            date NOT NULL,
    item_index     integer NOT NULL,
    reason         text NOT NULL,
    kind           text NOT NULL,
    events         bigint NOT NULL CHECK (events > 0),
    delta          bigint NOT NULL,
    first_at       timestamptz NOT NULL,
    last_at        timestamptz NOT NULL,
    PRIMARY KEY (account_key, account_since, day, item_index, reason, kind)
);
CREATE TABLE game_event_cut (
    singleton      boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    short_id       bigint NOT NULL DEFAULT 0,
    long_id        bigint NOT NULL DEFAULT 0,
    removed        bigint NOT NULL DEFAULT 0,
    monthly_before date NOT NULL DEFAULT '1970-01-01',
    completed_at   timestamptz NOT NULL DEFAULT now(),
    audited_at     timestamptz,
    paused_at      timestamptz
);`,
}

var errPostgresSchemaInUse = errors.New("store: a game process still uses the database; stop every channel before the schema upgrade")

// upgradePostgresSchemaTx runs every pending upgrade in the caller's
// transaction. The caller holds the schema lock and validates the result, so a
// failure at any step leaves the previous version and its data unchanged.
//
// The operator names the installed version. A restart therefore cannot change
// a database that has no verified backup.
func upgradePostgresSchemaTx(ctx context.Context, tx schemaTx, installed, upgradeFrom int) error {
	if installed > postgresSchemaVersion {
		return fmt.Errorf("schema v%d is newer than this binary, which requires v%d", installed, postgresSchemaVersion)
	}
	for version := installed; version < postgresSchemaVersion; version++ {
		if postgresSchemaUpgrades[version] == "" {
			return fmt.Errorf("schema v%d; this binary requires v%d in a new database", installed, postgresSchemaVersion)
		}
	}
	if upgradeFrom != installed {
		return fmt.Errorf("schema v%d; this binary requires v%d. Take a verified backup, then authorize the upgrade from v%d",
			installed, postgresSchemaVersion, installed)
	}
	live, err := gameProcessConnected(ctx, tx, AccountLeaseStaleAfter)
	if err != nil {
		return err
	}
	if live {
		return errPostgresSchemaInUse
	}
	log.Printf("PostgreSQL schema upgrade v%d to v%d started. Do not stop this process", installed, postgresSchemaVersion)
	// A forgotten transaction must not hold the upgrade for its full time limit.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '30s'`); err != nil {
		return err
	}
	for version := installed; version < postgresSchemaVersion; version++ {
		if _, err := tx.Exec(ctx, postgresSchemaUpgrades[version]); err != nil {
			return fmt.Errorf("upgrade schema v%d to v%d: %w", version, version+1, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, version+1); err != nil {
			return err
		}
	}
	return nil
}

// gameProcessConnected finds a channel that can still write. Such a channel
// has prepared statements and code for the old version. A process without a
// heartbeat counts while it holds a connection older than the given time.
// Another channel that starts now has only new connections and waits.
func gameProcessConnected(ctx context.Context, tx schemaTx, after time.Duration) (live bool, err error) {
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_processes
			WHERE heartbeat_at >= clock_timestamp() - make_interval(secs => $1))
		OR EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
			AND application_name LIKE $2 AND application_name <> current_setting('application_name')
			AND backend_start < clock_timestamp() - make_interval(secs => $1))`,
		after.Seconds(), gameInstanceApplicationPrefix+"%").Scan(&live)
	return live, err
}
