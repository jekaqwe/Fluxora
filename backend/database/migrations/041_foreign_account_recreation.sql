-- Ignore soft-deleted foreign accounts when enforcing one account per bank/currency.
-- This allows users to recreate an account after deleting the previous one.
CREATE OR REPLACE FUNCTION fluxora_enforce_unique_foreign_account_currency()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.structure_type = 'foreign' AND NEW.status = 'active' AND NEW.deleted_at IS NULL THEN
        PERFORM 1 FROM users WHERE id = NEW.user_id FOR UPDATE;

        IF EXISTS (
            SELECT 1
              FROM accounts
             WHERE user_id = NEW.user_id
               AND structure_type = 'foreign'
               AND currency = NEW.currency
               AND bank_name IS NOT DISTINCT FROM NEW.bank_name
               AND status = 'active'
               AND deleted_at IS NULL
               AND id <> COALESCE(NEW.id, 0)
        ) THEN
            RAISE EXCEPTION 'A user can have only one active foreign account per bank and currency'
                USING ERRCODE = '23505';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;
