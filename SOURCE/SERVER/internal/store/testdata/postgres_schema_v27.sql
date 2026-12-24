-- Schema version 27, with its functions. Do not edit: upgrade tests start here.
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
-- narrow read model for the website. Never grant the private sidecar table.
-- Unsupported versions or malformed counters are NULL, not invented zeroes.
CREATE OR REPLACE VIEW player_character_progression WITH (security_barrier=true) AS
SELECT s.character_uid, c.account_key, s.updated_at,
 CASE WHEN payload->'version'='1'::jsonb AND payload->>'version'='1'
       AND (payload->'specialCoins' IS NULL OR payload->'specialCoins'='null'::jsonb
            OR jsonb_typeof(payload->'specialCoins')='object')
 THEN CASE
   WHEN payload->'specialCoins'->'fame' IS NULL OR payload->'specialCoins'->'fame'='null'::jsonb THEN 0::bigint
   WHEN jsonb_typeof(payload->'specialCoins'->'fame')='number'
        AND payload->'specialCoins'->>'fame' ~ '^[0-9]{1,10}$'
   THEN CASE WHEN (payload->'specialCoins'->>'fame')::numeric <= 4294967295
             THEN (payload->'specialCoins'->>'fame')::bigint END
 END END AS fame
FROM character_states s JOIN characters c ON c.character_uid=s.character_uid;
-- staff operations (DOCS/server/staff-operations.md). Sanctions are an
-- append-only history: revocation stamps the row and expiry is computed from
-- expires_at, so the active state is never a separately mutable flag.
CREATE TABLE IF NOT EXISTS account_sanctions (
    id               bigserial PRIMARY KEY,
    account_key      text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind IN ('ban', 'mute')),
    reason           text NOT NULL CHECK (reason <> ''),
    actor            text NOT NULL CHECK (actor <> ''),
    duration_minutes integer NOT NULL CHECK (duration_minutes BETWEEN 0 AND 525600),
    request_id       text NOT NULL UNIQUE,
    created_at       timestamptz NOT NULL DEFAULT now(),
    expires_at       timestamptz,
    revoked_at       timestamptz,
    revoked_by       text NOT NULL DEFAULT '',
    revoke_reason    text NOT NULL DEFAULT '',
    CHECK ((duration_minutes = 0) = (expires_at IS NULL)),
    CHECK ((revoked_at IS NULL) = (revoked_by = ''))
);

CREATE INDEX IF NOT EXISTS account_sanctions_account_idx
    ON account_sanctions(account_key, id DESC);
CREATE INDEX IF NOT EXISTS account_sanctions_live_idx
    ON account_sanctions(account_key, kind) WHERE revoked_at IS NULL;

-- Staff panel audit history. Credentials, PINs and tokens are never written.
CREATE TABLE IF NOT EXISTS staff_audit (
    id          bigserial PRIMARY KEY,
    created_at  timestamptz NOT NULL DEFAULT now(),
    actor       text NOT NULL DEFAULT '',
    action      text NOT NULL CHECK (action <> ''),
    result      text NOT NULL CHECK (result <> ''),
    request_id  text NOT NULL DEFAULT '',
    client_ip   text NOT NULL DEFAULT '',
    method      text NOT NULL DEFAULT '',
    path        text NOT NULL DEFAULT '',
    details     jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS staff_audit_actor_idx ON staff_audit(actor, id DESC);
CREATE INDEX IF NOT EXISTS staff_audit_action_idx ON staff_audit(action, id DESC);
-- account investigation (DOCS/server/staff-operations.md). One row per
-- admitted game login, kept 90 days by the staff panel writer.
CREATE TABLE IF NOT EXISTS account_logins (
    id          bigserial PRIMARY KEY,
    account_key text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    client_ip   text NOT NULL DEFAULT '',
    channel     smallint NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS account_logins_account_idx ON account_logins(account_key, id DESC);
CREATE INDEX IF NOT EXISTS account_logins_address_idx ON account_logins(client_ip, id DESC) WHERE client_ip <> '';

-- Staff actions name their target account under one of two detail keys.
CREATE INDEX IF NOT EXISTS staff_audit_target_idx
    ON staff_audit ((COALESCE(details->>'target_account', details->>'account')), id DESC);
-- staff case notes on the account page (DOCS/server/staff-operations.md).
-- Append-only: a correction is a new note. bug_refs holds BUG-NNN register IDs.
CREATE TABLE IF NOT EXISTS account_notes (
    id          bigserial PRIMARY KEY,
    account_key text NOT NULL REFERENCES accounts(name_key) ON DELETE CASCADE,
    actor       text NOT NULL CHECK (actor <> ''),
    body        text NOT NULL CHECK (length(body) BETWEEN 3 AND 2000),
    bug_refs    text[] NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS account_notes_account_idx ON account_notes(account_key, id DESC);
-- Active NPC templates are keyed by channel; inactive source templates stay in files.
CREATE TABLE IF NOT EXISTS npc_definitions (
    channel_id      smallint NOT NULL CHECK (channel_id BETWEEN 1 AND 255),
    npc_key         text NOT NULL CHECK (length(npc_key) BETWEEN 1 AND 64),
    npc_name        text NOT NULL CHECK (length(npc_name) BETWEEN 1 AND 64),
    source_json     jsonb NOT NULL CHECK (jsonb_typeof(source_json) = 'object'),
    definition_json jsonb NOT NULL CHECK (jsonb_typeof(definition_json) = 'object'),
    source_hash     text NOT NULL CHECK (length(source_hash) = 64),
    active          boolean NOT NULL DEFAULT true,
    version         bigint NOT NULL CHECK (version BETWEEN 1 AND 4294967295),
    overridden      boolean NOT NULL DEFAULT false,
    updated_by      text NOT NULL DEFAULT '',
    updated_at      timestamptz NOT NULL DEFAULT now(),
    reason          text NOT NULL DEFAULT '',
    PRIMARY KEY (channel_id, npc_key),
    CONSTRAINT npc_definitions_exact_name_check CHECK (npc_key = npc_name),
    CHECK (overridden OR definition_json = source_json)
);

CREATE INDEX IF NOT EXISTS npc_definitions_active_name_idx
    ON npc_definitions(channel_id, npc_name) WHERE active;

CREATE TABLE IF NOT EXISTS npc_definition_revisions (
    id              bigserial PRIMARY KEY,
    channel_id      smallint NOT NULL CHECK (channel_id BETWEEN 1 AND 255),
    npc_key         text NOT NULL,
    npc_name        text NOT NULL,
    version         bigint NOT NULL CHECK (version BETWEEN 2 AND 4294967295),
    definition_json jsonb NOT NULL CHECK (jsonb_typeof(definition_json) = 'object'),
    actor           text NOT NULL CHECK (actor <> ''),
    reason          text NOT NULL CHECK (reason <> ''),
    restored_source boolean NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT npc_definition_revisions_exact_name_check CHECK (npc_key = npc_name)
);

CREATE INDEX IF NOT EXISTS npc_definition_revisions_channel_id_idx
    ON npc_definition_revisions(channel_id, id);

CREATE TABLE IF NOT EXISTS instance_runtime_state (
    channel     smallint NOT NULL CHECK (channel BETWEEN 1 AND 255),
    runtime_id  text NOT NULL CHECK (length(runtime_id) BETWEEN 1 AND 160),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel, runtime_id)
);
CREATE TABLE IF NOT EXISTS instance_channel_state (
    channel     smallint PRIMARY KEY CHECK (channel BETWEEN 1 AND 255),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS guild_rows (
    guild_id    integer PRIMARY KEY CHECK (guild_id BETWEEN 1 AND 65535),
    payload     jsonb NOT NULL,
    name_key    text GENERATED ALWAYS AS (lower(btrim(payload->>'name'))) STORED,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS guild_rows_name_key_idx ON guild_rows(name_key);
CREATE TABLE IF NOT EXISTS guild_registry_state (
    singleton   boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);-- allowlisted public guild snapshot. Accounts, join dates, war internals,
-- credentials and character payloads never become privileges of the web role.
CREATE OR REPLACE VIEW player_public_guilds WITH (security_barrier=true) AS
SELECT CASE WHEN octet_length(payload::text) <= 8388608 THEN
    jsonb_build_object('version', payload->'version', 'guilds', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'id', g->'id', 'name', g->'name',
            'kingdom', COALESCE(g->'kingdom','0'::jsonb),
            'fame', COALESCE(g->'fame','0'::jsonb),
            'ally', COALESCE(g->'ally','0'::jsonb),
            'warTarget', COALESCE(g->'warTarget','0'::jsonb),
            'createdAt', g->'createdAt',
            'members', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                'name', m->'character', 'rank', m->'rank'))
                FROM jsonb_array_elements(g->'members') m),'[]'::jsonb)))
        FROM jsonb_array_elements(COALESCE(NULLIF(payload->'guilds','null'::jsonb),'[]'::jsonb)) g
    ),'[]'::jsonb)) END AS projection, updated_at
FROM guild_state WHERE singleton=true;

-- Mark decisions must see committed guild rows even before the directory export.
-- Expose only the guild and public roster. Exclude account keys and private state.
CREATE OR REPLACE VIEW player_guild_mark_targets WITH (security_barrier=true) AS
SELECT guild_id, CASE WHEN octet_length(payload::text) <= 8388608 THEN
    jsonb_build_object(
        'id', guild_id, 'name', payload->'name',
        'kingdom', COALESCE(payload->'kingdom','0'::jsonb),
        'fame', COALESCE(payload->'fame','0'::jsonb),
        'incarnation', payload->'incarnation', 'createdAt', payload->'createdAt',
        'members', (SELECT jsonb_agg(jsonb_build_object(
            'name', m->'character', 'rank', m->'rank'))
            FROM jsonb_array_elements(payload->'members') m
            JOIN character_names c ON c.name_key=lower(m->>'character')
                AND c.account_key=lower(m->>'account')))
    END AS projection
FROM guild_rows;

CREATE TABLE IF NOT EXISTS game_processes (
    process      text PRIMARY KEY CHECK (length(process) BETWEEN 1 AND 80),
    started_at   timestamptz NOT NULL DEFAULT now(),
    heartbeat_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS account_leases (
    account_key text PRIMARY KEY CHECK (length(account_key) BETWEEN 1 AND 64),
    process     text NOT NULL CHECK (length(process) BETWEEN 1 AND 80),
    channel     smallint NOT NULL CHECK (channel BETWEEN 0 AND 255),
    session     bigint NOT NULL,
    claimed_at  timestamptz NOT NULL DEFAULT now(),
    origin_hash bytea CHECK (origin_hash IS NULL OR octet_length(origin_hash) = 32)
);
CREATE INDEX IF NOT EXISTS account_leases_process_idx ON account_leases(process);
CREATE INDEX IF NOT EXISTS account_leases_origin_idx ON account_leases(origin_hash) WHERE origin_hash IS NOT NULL;
CREATE TABLE IF NOT EXISTS channel_tickets (
    token_hash       bytea PRIMARY KEY CHECK (length(token_hash) = 32),
    account_key      text NOT NULL CHECK (length(account_key) BETWEEN 1 AND 64),
    channel          smallint NOT NULL CHECK (channel BETWEEN 1 AND 255),
    slot             smallint NOT NULL CHECK (slot BETWEEN 0 AND 3),
    expires_at       timestamptz NOT NULL,
    consumed_by      text,
    consumed_session bigint,
    reserved_by text,
    reserved_session bigint
);
CREATE UNIQUE INDEX IF NOT EXISTS channel_tickets_pending_idx
    ON channel_tickets(account_key) WHERE consumed_by IS NULL;
CREATE TABLE IF NOT EXISTS channel_messages (
    id         bigserial PRIMARY KEY,
    source     text NOT NULL CHECK (length(source) BETWEEN 1 AND 80),
    target     smallint NOT NULL DEFAULT 0 CHECK (target BETWEEN 0 AND 255),
    kind       text NOT NULL CHECK (length(kind) BETWEEN 1 AND 40),
    payload    jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS channel_messages_created_idx ON channel_messages(created_at);
CREATE TABLE IF NOT EXISTS game_maintenance (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    revision bigint NOT NULL DEFAULT 0,
    plan_id bigint NOT NULL DEFAULT 0,
    phase text NOT NULL DEFAULT 'idle' CHECK (phase IN ('idle','scheduled','cancelled','draining','finished')),
    mode text NOT NULL DEFAULT '',
    execute_at timestamptz,
    actor text NOT NULL DEFAULT '',
    reason text NOT NULL DEFAULT '',
    channels smallint[] NOT NULL DEFAULT '{}',
    completed smallint[] NOT NULL DEFAULT '{}',
    CHECK (phase NOT IN ('scheduled','draining') OR
        (execute_at IS NOT NULL AND mode IN ('shutdown','restart') AND cardinality(channels)>0))
);
INSERT INTO game_maintenance (singleton) VALUES (true) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS game_maintenance_operations (
    actor text NOT NULL,
    operation_id text NOT NULL,
    fingerprint text NOT NULL,
    code text NOT NULL,
    PRIMARY KEY (actor, operation_id)
);-- Append-only item and gold history (DOCS/server/staff-operations.md, WP8).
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
-- The website role has no UPDATE privilege on accounts. This function is its
-- only write to an existing account, and it replaces only the password hash.
-- It exists only in a schema version whose every game binary keeps the stored
-- hash when it saves an account. Do not install it in an older version.
--
-- The website verifies the current password. current_hash is an optimistic
-- check: a change that another request already replaced returns false.
-- player-privileges.sql grants EXECUTE to wyd_player.
DO $install$
DECLARE
    game_schema text := current_schema();
    game_owner  text;
BEGIN
    SELECT pg_get_userbyid(c.relowner) INTO STRICT game_owner
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = game_schema AND c.relname = 'accounts';
    EXECUTE format($create$
CREATE FUNCTION %1$I.wyd_change_account_password(account_key text, current_hash text, new_hash text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $body$
BEGIN
    IF new_hash IS NULL OR new_hash = current_hash
       OR new_hash !~ '^pbkdf2-sha256[$]600000[$][A-Za-z0-9+/]{22}[$][A-Za-z0-9+/]{43}$' THEN
        RAISE EXCEPTION 'Password change requires a new password hash' USING ERRCODE='23514';
    END IF;
    -- updated_at stays the time of the last game save, which the profile shows.
    -- version also stays: the first game save of a website account has version 2
    -- and records the starter items in the economy history.
    UPDATE %1$I.accounts
        SET payload = jsonb_set(payload, '{passwordHash}', to_jsonb(new_hash), false)
        WHERE name_key = account_key AND payload->>'passwordHash' = current_hash;
    RETURN FOUND;
END $body$
$create$, game_schema);
    EXECUTE format('ALTER FUNCTION %I.wyd_change_account_password(text,text,text) OWNER TO %I', game_schema, game_owner);
    EXECUTE format('REVOKE ALL ON FUNCTION %I.wyd_change_account_password(text,text,text) FROM PUBLIC', game_schema);
END $install$;
-- The website role has no write privilege on payment_orders. This function is
-- its only way to start an order. It cannot set a price, a state or a credit.
-- player-privileges.sql grants EXECUTE to wyd_player.
--
-- The result is NULL when the account does not exist or has too many orders.
DO $install$
DECLARE
    game_schema text := current_schema();
    game_owner  text;
BEGIN
    SELECT pg_get_userbyid(c.relowner) INTO STRICT game_owner
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = game_schema AND c.relname = 'payment_orders';
    EXECUTE format($create$
CREATE FUNCTION %1$I.wyd_request_payment_order(account text, package text, language text)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $body$
DECLARE
    created uuid;
BEGIN
    IF package !~ '^[a-z0-9-]{1,32}$' THEN
        RAISE EXCEPTION 'Invalid package' USING ERRCODE = '22023';
    END IF;
    -- Two requests of one account must see each other.
    PERFORM pg_advisory_xact_lock(hashtextextended('payment:' || account, 0));
    IF NOT EXISTS (SELECT 1 FROM %1$I.accounts WHERE name_key = account)
       OR (SELECT count(*) >= 10 OR count(*) FILTER (WHERE state IN ('requested', 'open')) >= 2
           FROM %1$I.payment_orders
           WHERE account_key = account AND created_at > now() - interval '24 hours') THEN
        RETURN NULL;
    END IF;
    INSERT INTO %1$I.payment_orders(order_id, account_key, package_id, locale)
        VALUES (gen_random_uuid(), account, package, language)
        RETURNING order_id INTO created;
    RETURN created;
END $body$
$create$, game_schema);
    EXECUTE format('ALTER FUNCTION %I.wyd_request_payment_order(text,text,text) OWNER TO %I', game_schema, game_owner);
    EXECUTE format('REVOKE ALL ON FUNCTION %I.wyd_request_payment_order(text,text,text) FROM PUBLIC', game_schema);
END $install$;
-- Password recovery by email. The website role reads neither table. These
-- functions are its only access, and player-privileges.sql grants them.
--
-- An address is optional and unverified. Its only use is the recovery message.
DO $install$
DECLARE
    game_schema text := current_schema();
    game_owner  text;
    signature   text;
BEGIN
    SELECT pg_get_userbyid(c.relowner) INTO STRICT game_owner
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = game_schema AND c.relname = 'accounts';

    -- Only the transaction that created the account can add its address.
    EXECUTE format($create$
CREATE FUNCTION %1$I.wyd_set_registration_email(account text, address text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $body$
BEGIN
    IF address IS NULL OR address !~ '^[a-z0-9._%%+-]{1,64}@([a-z0-9-]{1,63}[.])+[a-z0-9-]{2,63}$' THEN
        RAISE EXCEPTION 'Invalid email address' USING ERRCODE='23514';
    END IF;
    INSERT INTO %1$I.account_emails(account_key, email)
        SELECT name_key, address FROM %1$I.accounts WHERE name_key = account AND created_at = now()
        ON CONFLICT (account_key) DO NOTHING;
    RETURN FOUND;
END $body$
$create$, game_schema);

    -- One link for each account of the address, oldest first. Later accounts of
    -- another person with the same address cannot remove the links of the owner.
    EXECUTE format($create$
CREATE FUNCTION %1$I.wyd_request_password_reset(address text, token_hashes bytea[])
RETURNS TABLE (account_name text, token_number integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $body$
BEGIN
    DELETE FROM %1$I.password_resets r WHERE r.expires_at <= now();
    RETURN QUERY
        WITH owned AS (
            SELECT a.name_key, a.payload->>'name' AS shown, sha256(convert_to(a.payload->>'passwordHash', 'UTF8')) AS stored,
                   row_number() OVER (ORDER BY a.created_at, a.name_key)::integer AS number
            FROM %1$I.account_emails e JOIN %1$I.accounts a ON a.name_key = e.account_key
            WHERE e.email = address
        ), created AS (
            INSERT INTO %1$I.password_resets(token_hash, account_key, credential, expires_at)
                SELECT token_hashes[o.number], o.name_key, o.stored, now() + interval '30 minutes'
                FROM owned o WHERE o.number <= cardinality(token_hashes)
                RETURNING account_key
        )
        SELECT o.shown, o.number FROM owned o JOIN created c ON c.account_key = o.name_key ORDER BY o.number;
END $body$
$create$, game_schema);

    -- The account of a usable link, or NULL. A password change ends all links.
    EXECUTE format($create$
CREATE FUNCTION %1$I.wyd_password_reset_account(token bytea)
RETURNS text LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $body$
    SELECT a.payload->>'name' FROM %1$I.password_resets r JOIN %1$I.accounts a ON a.name_key = r.account_key
        WHERE r.token_hash = token AND r.expires_at > now()
          AND r.credential = sha256(convert_to(a.payload->>'passwordHash', 'UTF8'))
$body$
$create$, game_schema);

    -- Use a link once. The result is NULL when the link is not usable.
    EXECUTE format($create$
CREATE FUNCTION %1$I.wyd_complete_password_reset(token bytea, new_hash text)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $body$
DECLARE
    used  record;
    shown text;
BEGIN
    IF new_hash IS NULL OR new_hash !~ '^pbkdf2-sha256[$]600000[$][A-Za-z0-9+/]{22}[$][A-Za-z0-9+/]{43}$' THEN
        RAISE EXCEPTION 'Password reset requires a new password hash' USING ERRCODE='23514';
    END IF;
    DELETE FROM %1$I.password_resets r WHERE r.token_hash = token
        RETURNING r.account_key, r.credential, r.expires_at INTO used;
    IF NOT FOUND OR used.expires_at <= now() THEN
        RETURN NULL;
    END IF;
    -- updated_at and version stay, as in wyd_change_account_password.
    UPDATE %1$I.accounts a
        SET payload = jsonb_set(a.payload, '{passwordHash}', to_jsonb(new_hash), false)
        WHERE a.name_key = used.account_key
          AND sha256(convert_to(a.payload->>'passwordHash', 'UTF8')) = used.credential
        RETURNING a.payload->>'name' INTO shown;
    RETURN shown;
END $body$
$create$, game_schema);

    FOREACH signature IN ARRAY ARRAY['wyd_set_registration_email(text,text)', 'wyd_request_password_reset(text,bytea[])',
                                     'wyd_password_reset_account(bytea)', 'wyd_complete_password_reset(bytea,text)'] LOOP
        EXECUTE format('ALTER FUNCTION %I.%s OWNER TO %I', game_schema, signature, game_owner);
        EXECUTE format('REVOKE ALL ON FUNCTION %I.%s FROM PUBLIC', game_schema, signature);
    END LOOP;
END $install$;
