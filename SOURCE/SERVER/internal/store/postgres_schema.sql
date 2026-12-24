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

-- Donate payments (DOCS/protocol/donate-payments.md). The website requests an
-- order. The payment process sets its terms, reads the provider and settles it.
-- An order stays when its account is deleted.
CREATE TABLE IF NOT EXISTS payment_orders (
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
CREATE INDEX IF NOT EXISTS payment_orders_account_idx ON payment_orders(account_key, created_at DESC);
CREATE INDEX IF NOT EXISTS payment_orders_due_idx ON payment_orders(next_check_at) WHERE next_check_at IS NOT NULL;

-- Each verified provider event, once. The content stays with the provider.
CREATE TABLE IF NOT EXISTS payment_events (
    event_id     text PRIMARY KEY CHECK (length(event_id) BETWEEN 1 AND 255),
    kind         text NOT NULL,
    order_id     uuid NOT NULL REFERENCES payment_orders(order_id) ON DELETE CASCADE,
    received_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS payment_events_order_idx ON payment_events(order_id);

CREATE TABLE IF NOT EXISTS donate_credits (
    id          bigserial PRIMARY KEY,
    account_key text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    amount      integer NOT NULL,
    reason      text NOT NULL CHECK (reason <> ''),
    source      text NOT NULL CHECK (source IN ('staff', 'web')),
    actor       text NOT NULL DEFAULT '',
    request_id  text UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    applied_at  timestamptz,
    -- A refund or dispute removes Donate that this order gave.
    payment_order uuid REFERENCES payment_orders(order_id),
    CONSTRAINT donate_credits_amount_check CHECK (amount > 0 OR (amount < 0 AND payment_order IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS donate_credits_pending_idx
    ON donate_credits(account_key) WHERE applied_at IS NULL;

CREATE INDEX IF NOT EXISTS donate_credits_order_idx
    ON donate_credits(payment_order) WHERE payment_order IS NOT NULL;

CREATE TABLE IF NOT EXISTS donate_ledger (
    id            bigserial PRIMARY KEY,
    account_key   text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    delta         bigint NOT NULL CHECK (delta <> 0),
    balance_after bigint NOT NULL CHECK (balance_after >= 0),
    kind          text NOT NULL CHECK (kind IN ('credit', 'purchase', 'coin_use', 'reversal')),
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

-- Optional address for password recovery. It leaves with its account.
CREATE TABLE IF NOT EXISTS account_emails (
    account_key  text PRIMARY KEY REFERENCES accounts(name_key) ON DELETE CASCADE,
    email        text NOT NULL CHECK (length(email) BETWEEN 6 AND 254),
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS account_emails_email_idx ON account_emails(email);

-- Recovery links. token_hash and credential are SHA-256 values: the link itself
-- and the password hash that it replaces are never stored here.
CREATE TABLE IF NOT EXISTS password_resets (
    token_hash   bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    account_key  text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    credential   bytea NOT NULL CHECK (octet_length(credential) = 32),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS password_resets_account_idx ON password_resets(account_key);
CREATE INDEX IF NOT EXISTS password_resets_expiry_idx ON password_resets(expires_at);
