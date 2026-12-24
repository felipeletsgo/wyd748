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
