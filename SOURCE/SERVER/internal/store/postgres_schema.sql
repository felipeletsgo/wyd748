CREATE TABLE IF NOT EXISTS schema_migrations (
    version      integer PRIMARY KEY,
    applied_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS accounts (
    name_key       text PRIMARY KEY,
    payload        jsonb NOT NULL,
    version        bigint NOT NULL DEFAULT 1,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    history_gold   bigint NOT NULL DEFAULT 0 CHECK (history_gold >= 0),
    CHECK (name_key = lower(name_key)),
    CHECK (name_key <> '')
);

CREATE TABLE IF NOT EXISTS character_names (
    name_key      text PRIMARY KEY,
    account_key   text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    CHECK (name_key = lower(name_key)),
    CHECK (name_key <> '')
);

CREATE INDEX IF NOT EXISTS character_names_account_idx
    ON character_names(account_key);

CREATE TABLE IF NOT EXISTS characters (
    character_uid uuid PRIMARY KEY,
    account_key   text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    slot          smallint NOT NULL CHECK (slot BETWEEN 0 AND 3),
    name_key      text NOT NULL,
    evolution     text NOT NULL DEFAULT '',
    mortal_uid    uuid REFERENCES characters(character_uid) ON DELETE SET NULL,
    UNIQUE (account_key, slot),
    CHECK (name_key = lower(name_key)),
    CHECK (name_key <> '')
);

CREATE INDEX IF NOT EXISTS characters_account_idx ON characters(account_key);
CREATE INDEX IF NOT EXISTS characters_name_idx ON characters(name_key);

CREATE TABLE IF NOT EXISTS item_instances (
    uid            uuid PRIMARY KEY,
    account_key    text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    location       text NOT NULL,
    item_index     integer NOT NULL CHECK (item_index BETWEEN 1 AND 65535),
    effects        bytea NOT NULL CHECK (octet_length(effects) = 6),
    activated_unix bigint NOT NULL DEFAULT 0 CHECK (activated_unix >= 0),
    expires_unix   bigint NOT NULL DEFAULT 0 CHECK (expires_unix >= 0),
    CONSTRAINT item_instances_timed_window_check CHECK (
        (activated_unix = 0 AND expires_unix = 0) OR
        (activated_unix > 0 AND expires_unix >= activated_unix)
    ),
    UNIQUE (account_key, location)
);

CREATE INDEX IF NOT EXISTS item_instances_account_idx
    ON item_instances(account_key);

CREATE TABLE IF NOT EXISTS guild_state (
    singleton   boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS character_states (
    character_uid uuid PRIMARY KEY
        REFERENCES characters(character_uid) ON DELETE CASCADE,
    payload       jsonb NOT NULL,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- Premium shop (DOCS/protocol/premium-shop.md). The donate balance lives in
-- the account payload; these tables hold the staff catalog, the credit inbox
-- written by the staff panel or the web platform, and the balance ledger.
CREATE TABLE IF NOT EXISTS premium_shop (
    singleton   boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    version     bigint NOT NULL CHECK (version > 0),
    entries     jsonb NOT NULL,
    updated_by  text NOT NULL DEFAULT '',
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS donate_credits (
    id          bigserial PRIMARY KEY,
    account_key text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    amount      integer NOT NULL CHECK (amount > 0),
    reason      text NOT NULL CHECK (reason <> ''),
    source      text NOT NULL CHECK (source IN ('staff', 'web')),
    actor       text NOT NULL DEFAULT '',
    request_id  text UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    applied_at  timestamptz
);

CREATE INDEX IF NOT EXISTS donate_credits_pending_idx
    ON donate_credits(account_key) WHERE applied_at IS NULL;

CREATE TABLE IF NOT EXISTS donate_ledger (
    id            bigserial PRIMARY KEY,
    account_key   text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    delta         bigint NOT NULL CHECK (delta <> 0),
    balance_after bigint NOT NULL CHECK (balance_after >= 0),
    kind          text NOT NULL CHECK (kind IN ('credit', 'purchase', 'coin_use')),
    item_index    integer NOT NULL DEFAULT 0,
    item_uid      text NOT NULL DEFAULT '',
    credit_id     bigint REFERENCES donate_credits(id),
    character     text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS donate_ledger_account_idx
    ON donate_ledger(account_key, id DESC);

-- Security-only counters. No passwords, tokens, raw addresses or account names.
CREATE TABLE IF NOT EXISTS web_auth_limits (
 key text PRIMARY KEY CHECK (length(key) BETWEEN 1 AND 160),
 attempts integer NOT NULL CHECK (attempts > 0),
 expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS web_auth_limits_expiry_idx ON web_auth_limits(expires_at);
