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
