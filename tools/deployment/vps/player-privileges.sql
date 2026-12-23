-- Run as the database owner after the game installs its schema.
-- No game-state UPDATE, DELETE, DDL, or unrelated table privileges are granted.
-- The password function is the only write to an existing account.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO wyd_player;
GRANT SELECT, INSERT ON public.accounts TO wyd_player;
-- Security counters are writable; gameplay accounts remain protected.
GRANT SELECT, INSERT, UPDATE, DELETE ON public.web_auth_limits TO wyd_player;
GRANT SELECT ON public.player_character_progression TO wyd_player;
GRANT SELECT ON public.player_public_guilds TO wyd_player;
GRANT SELECT ON public.player_guild_mark_targets TO wyd_player;

-- The function runs with the rights of its owner. Grant it only while that is
-- the owner of accounts, never a superuser that restored or replaced it.
DO $$
DECLARE change oid := to_regprocedure('public.wyd_change_account_password(text,text,text)');
BEGIN
    IF change IS NULL THEN
        RAISE EXCEPTION 'The game schema has no password function. Start the current game server first.';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_proc p JOIN pg_class c ON c.oid = 'public.accounts'::regclass
        WHERE p.oid = change AND p.prosecdef AND p.proowner = c.relowner
          AND p.proconfig = ARRAY['search_path=pg_catalog, pg_temp']) THEN
        RAISE EXCEPTION 'The password function has an unexpected owner or search_path';
    END IF;
END $$;
REVOKE ALL ON FUNCTION public.wyd_change_account_password(text,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.wyd_change_account_password(text,text,text) TO wyd_player;

CREATE OR REPLACE FUNCTION public.wyd_check_player_registration()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE empty_cargo jsonb;
BEGIN
    IF current_user <> 'wyd_player' THEN RETURN NEW; END IF;
    SELECT jsonb_agg(jsonb_build_object('index',0)) INTO empty_cargo
        FROM generate_series(1,128);
    IF NEW.name_key IS DISTINCT FROM lower(NEW.payload->>'name')
       OR (NEW.payload->>'name') IS NULL
       OR (NEW.payload->>'name') !~ '^[A-Za-z0-9]{4,12}$'
       OR coalesce(length(NEW.payload->>'passwordHash'),0) NOT BETWEEN 32 AND 512
       OR (NEW.payload->>'passwordHash') !~ '^pbkdf2-sha256[$]600000[$][A-Za-z0-9+/]{22}[$][A-Za-z0-9+/]{43}$'
       OR NEW.payload->'chars' IS DISTINCT FROM '[]'::jsonb
       OR NEW.payload->'cargo' IS DISTINCT FROM empty_cargo
       OR coalesce(NEW.payload->'donate','0'::jsonb) <> '0'::jsonb
       OR coalesce(NEW.payload->'cargoGold','0'::jsonb) <> '0'::jsonb
       OR coalesce(NEW.payload->'celestialCapsules','[]'::jsonb) <> '[]'::jsonb
       OR NEW.payload - ARRAY['name','passwordHash','chars','cargo','donate','cargoGold','celestialCapsules'] <> '{}'::jsonb
       OR NEW.version <> 1
       OR NEW.history_gold <> 0 THEN -- The economy history starts from this value.
        RAISE EXCEPTION 'Registration requires an empty account' USING ERRCODE='23514';
    END IF;
    -- Generate these identities on the database side. The registration role
    -- cannot choose an item, its quantity, the timer, or an existing UID.
    NEW.payload := jsonb_set(NEW.payload, '{cargo}', jsonb_build_array(
        jsonb_build_object('index',3980,'uid',replace(gen_random_uuid()::text,'-','')),
        jsonb_build_object('index',3314,'uid',replace(gen_random_uuid()::text,'-',''),
            'eff',jsonb_build_array(61,5,111,1,0,0)),
        jsonb_build_object('index',3915,'uid',replace(gen_random_uuid()::text,'-',''),
            'eff',jsonb_build_array(111,1,106,1,0,0))
    ) || (empty_cargo - 2 - 1 - 0));
    RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER wyd_player_registration BEFORE INSERT ON public.accounts
    FOR EACH ROW EXECUTE FUNCTION public.wyd_check_player_registration();
