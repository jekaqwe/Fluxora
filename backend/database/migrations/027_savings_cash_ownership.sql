-- A cash movement must not be relabelled with another user's ID to bypass
-- the savings-account cash restriction and create a cross-owner ledger row.

CREATE OR REPLACE FUNCTION fluxora_enforce_savings_cash_rules()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    account_structure TEXT;
    account_status TEXT;
    account_owner BIGINT;
BEGIN
    IF NEW.account_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT structure_type, status, user_id
      INTO account_structure, account_status, account_owner
      FROM accounts
     WHERE id = NEW.account_id;

    IF NOT FOUND THEN
        RETURN NEW;
    END IF;

    IF account_owner IS DISTINCT FROM NEW.user_id THEN
        RAISE EXCEPTION 'Cash movements must reference an account owned by the movement user'
            USING ERRCODE = '23514';
    END IF;

    IF account_structure = 'savings' AND account_status = 'active' THEN
        RAISE EXCEPTION 'Savings accounts cannot be used for cash-wallet movements'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS cash_wallet_savings_rules ON cash_wallet_movements;
CREATE TRIGGER cash_wallet_savings_rules
BEFORE INSERT OR UPDATE OF user_id, account_id
ON cash_wallet_movements
FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_savings_cash_rules();
