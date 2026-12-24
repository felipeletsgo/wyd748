-- Item and gold history (DOCS/server/staff-operations.md, WP8). The game only
-- adds rows. Only the history cut (economy_cut.go) removes them, and it adds
-- their sums to game_event_totals in the same transaction.
-- It has no foreign key: the events of a deleted account remain.
CREATE TABLE IF NOT EXISTS game_events (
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
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS game_events_item_idx ON game_events(item_uid, id) WHERE item_uid IS NOT NULL;
CREATE INDEX IF NOT EXISTS game_events_related_idx ON game_events(related_uid, id) WHERE related_uid IS NOT NULL;
CREATE INDEX IF NOT EXISTS game_events_account_idx ON game_events(account_key, id);
CREATE INDEX IF NOT EXISTS game_events_time_idx ON game_events(created_at);
CREATE INDEX IF NOT EXISTS game_events_ground_idx ON game_events(channel, id) WHERE kind = 'ground_drop';

-- Sums of the removed events. Detail and sums together equal the balance of the
-- account. account_since is accounts.created_at, or 1970-01-01 when the events
-- belong to a removed account: a new account can take its name.
-- day is a UTC day. An old row holds one month, and day is then its first day.
CREATE TABLE IF NOT EXISTS game_event_totals (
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

-- Progress of the history cut, in one row. The cut examined every event up to
-- short_id and long_id with its two rules. completed_at is the end of the last
-- complete run. The next audit continues at audited_at, also after a restart.
-- paused_at stops the cut: an audit found a difference, and only an operator
-- clears the value.
CREATE TABLE IF NOT EXISTS game_event_cut (
    singleton      boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    short_id       bigint NOT NULL DEFAULT 0,
    long_id        bigint NOT NULL DEFAULT 0,
    removed        bigint NOT NULL DEFAULT 0,
    monthly_before date NOT NULL DEFAULT '1970-01-01',
    completed_at   timestamptz NOT NULL DEFAULT now(),
    audited_at     timestamptz,
    paused_at      timestamptz
);
