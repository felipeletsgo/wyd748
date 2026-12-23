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
