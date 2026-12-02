-- Allow one foreign-currency account per bank and currency, rather than
-- restricting each user to a single account in a given currency globally.
CREATE OR REPLACE FUNCTION fluxora_enforce_unique_foreign_account_currency()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.structure_type = 'foreign' AND NEW.status = 'active' THEN
        PERFORM 1 FROM users WHERE id = NEW.user_id FOR UPDATE;

        IF EXISTS (
            SELECT 1
              FROM accounts
             WHERE user_id = NEW.user_id
               AND structure_type = 'foreign'
               AND currency = NEW.currency
               AND bank_name IS NOT DISTINCT FROM NEW.bank_name
               AND status = 'active'
               AND id <> COALESCE(NEW.id, 0)
        ) THEN
            RAISE EXCEPTION 'A user can have only one active foreign account per bank and currency'
                USING ERRCODE = '23505';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS accounts_unique_foreign_currency ON accounts;
CREATE TRIGGER accounts_unique_foreign_currency
BEFORE INSERT OR UPDATE OF user_id, structure_type, currency, bank_name, status
ON accounts FOR EACH ROW
EXECUTE FUNCTION fluxora_enforce_unique_foreign_account_currency();
