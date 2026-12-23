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
