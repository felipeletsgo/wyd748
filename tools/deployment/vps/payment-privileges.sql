-- Run as the database owner after the game installs its schema.
-- The payment process cannot read or change an account, an item or the ledger.
-- It gives Donate only through the credit inbox (DOCS/protocol/donate-payments.md).
GRANT USAGE ON SCHEMA public TO wyd_payment;
GRANT SELECT ON public.payment_orders TO wyd_payment;
GRANT UPDATE (state, live, currency, amount, donate, reversed_amount, reversed_donate, session_id, payment_intent,
    checkout_url, problem, attempts, checks, next_check_at, paid_at) ON public.payment_orders TO wyd_payment;
GRANT SELECT, INSERT ON public.payment_events TO wyd_payment;
GRANT SELECT (id, amount, payment_order) ON public.donate_credits TO wyd_payment;
GRANT INSERT (account_key, amount, reason, source, actor, request_id, payment_order) ON public.donate_credits TO wyd_payment;
GRANT USAGE ON SEQUENCE public.donate_credits_id_seq TO wyd_payment;

-- A credit of this role must belong to an order, and its account must agree.
-- The credits of one order never exceed its Donate or fall below zero.
CREATE OR REPLACE FUNCTION public.wyd_check_payment_credit()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF session_user <> 'wyd_payment' THEN RETURN NEW; END IF;
    -- Two inserts for one order must see each other.
    PERFORM 1 FROM public.payment_orders WHERE order_id = NEW.payment_order FOR UPDATE;
    IF NEW.source <> 'web' OR NOT EXISTS (
        SELECT 1 FROM public.payment_orders o WHERE o.order_id = NEW.payment_order AND o.account_key = NEW.account_key
          AND NEW.amount + (SELECT COALESCE(sum(c.amount), 0) FROM public.donate_credits c WHERE c.payment_order = o.order_id)
              BETWEEN 0 AND o.donate) THEN
        RAISE EXCEPTION 'A payment credit must agree with its order' USING ERRCODE='23514';
    END IF;
    -- A deleted account loses its credits, but its orders stay. A later account
    -- with the same name must not receive them.
    IF NOT EXISTS (SELECT 1 FROM public.payment_orders o JOIN public.accounts a ON a.name_key = o.account_key
        WHERE o.order_id = NEW.payment_order AND a.created_at <= o.created_at) THEN
        RAISE EXCEPTION 'The account of the order does not exist' USING ERRCODE='23503';
    END IF;
    RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.wyd_check_payment_credit() FROM PUBLIC;
CREATE OR REPLACE TRIGGER wyd_payment_credit BEFORE INSERT ON public.donate_credits
    FOR EACH ROW EXECUTE FUNCTION public.wyd_check_payment_credit();

-- A refund or a dispute bans the account of the donation. The ban and the new
-- reversal commit together. The staff can revoke it. The same reversal then
-- does not ban again, but a larger one adds a ban. Each ban needs its own revocation.
CREATE OR REPLACE FUNCTION public.wyd_ban_reversed_payment()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    INSERT INTO public.account_sanctions(account_key, kind, reason, actor, duration_minutes, request_id)
        SELECT a.name_key, 'ban', 'Donation refunded or disputed: order ' || NEW.order_id, 'stripe', 0,
            'payment-' || NEW.order_id || '-' || NEW.checks
        FROM public.accounts a
        WHERE a.name_key = NEW.account_key AND a.created_at <= NEW.created_at
        ON CONFLICT (request_id) DO NOTHING;
    RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION public.wyd_ban_reversed_payment() FROM PUBLIC;
CREATE OR REPLACE TRIGGER wyd_payment_reversal_ban AFTER UPDATE OF reversed_amount ON public.payment_orders
    FOR EACH ROW WHEN (NEW.reversed_amount > OLD.reversed_amount) EXECUTE FUNCTION public.wyd_ban_reversed_payment();

-- A banned account cannot start a donation. The website knows this error code.
CREATE OR REPLACE FUNCTION public.wyd_refuse_banned_order()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    -- Wait for a deletion of the account. An order that starts during the deletion
    -- could otherwise look newer than the next account with the same name.
    PERFORM 1 FROM public.accounts WHERE name_key = NEW.account_key FOR KEY SHARE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'The account of the order does not exist' USING ERRCODE='23503';
    END IF;
    IF EXISTS (SELECT 1 FROM public.account_sanctions s WHERE s.account_key = NEW.account_key AND s.kind = 'ban'
        AND s.revoked_at IS NULL AND (s.expires_at IS NULL OR s.expires_at > now())) THEN
        RAISE EXCEPTION 'The account is banned' USING ERRCODE='WYBAN';
    END IF;
    RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.wyd_refuse_banned_order() FROM PUBLIC;
CREATE OR REPLACE TRIGGER wyd_payment_order_ban BEFORE INSERT ON public.payment_orders
    FOR EACH ROW EXECUTE FUNCTION public.wyd_refuse_banned_order();
