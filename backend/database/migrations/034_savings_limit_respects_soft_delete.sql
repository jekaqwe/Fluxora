-- A soft-deleted savings account must release the one-active-savings-account slot.
-- Migration 030 introduced accounts.deleted_at; update the original guard so its
-- database-level check matches the API's active-account limit query.
CREATE OR REPLACE FUNCTION fluxora_enforce_single_active_savings_account()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.structure_type = 'savings' AND NEW.status = 'active' AND NEW.deleted_at IS NULL THEN
        PERFORM 1 FROM users WHERE id = NEW.user_id FOR UPDATE;
        IF EXISTS (
            SELECT 1 FROM accounts
             WHERE user_id = NEW.user_id
               AND structure_type = 'savings'
               AND status = 'active'
               AND deleted_at IS NULL
               AND id <> NEW.id
        ) THEN
            RAISE EXCEPTION 'A user can have only one active savings account'
                USING ERRCODE = '23505';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS accounts_single_active_savings ON accounts;
CREATE TRIGGER accounts_single_active_savings
BEFORE INSERT OR UPDATE OF structure_type, status, deleted_at
ON accounts FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_single_active_savings_account();
