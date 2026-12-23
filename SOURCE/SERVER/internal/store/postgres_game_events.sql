-- Append-only item and gold history (DOCS/server/staff-operations.md, WP8).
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
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (operation_id, ordinal)
);
CREATE INDEX IF NOT EXISTS game_events_item_idx ON game_events(item_uid, id) WHERE item_uid IS NOT NULL;
CREATE INDEX IF NOT EXISTS game_events_related_idx ON game_events(related_uid, id) WHERE related_uid IS NOT NULL;
CREATE INDEX IF NOT EXISTS game_events_account_idx ON game_events(account_key, id);
CREATE INDEX IF NOT EXISTS game_events_time_idx ON game_events USING brin (created_at);
CREATE INDEX IF NOT EXISTS game_events_ground_idx ON game_events(channel, id) WHERE kind = 'ground_drop';
