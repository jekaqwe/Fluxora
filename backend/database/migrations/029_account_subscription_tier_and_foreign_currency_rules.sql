-- Store the account entitlement tier separately from authentication data.
-- New users remain on Standard until a trusted subscription flow upgrades them.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS subscription_tier VARCHAR(20) NOT NULL DEFAULT 'standard';

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_subscription_tier_check;

ALTER TABLE users
    ADD CONSTRAINT users_subscription_tier_check
        CHECK (subscription_tier IN ('standard', 'premium'));

-- An active foreign account is unique per currency for each user.
-- Locking the owner row serializes concurrent inserts without changing
-- historical account records.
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
               AND status = 'active'
               AND id <> COALESCE(NEW.id, 0)
        ) THEN
            RAISE EXCEPTION 'A user can have only one active foreign account per currency'
                USING ERRCODE = '23505';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS accounts_unique_foreign_currency ON accounts;
CREATE TRIGGER accounts_unique_foreign_currency
BEFORE INSERT OR UPDATE OF user_id, structure_type, currency, status
ON accounts FOR EACH ROW
EXECUTE FUNCTION fluxora_enforce_unique_foreign_account_currency();
