-- Enforce the savings-account contract across every write path.
-- Historical rows are left untouched; the guards apply to new and changed records.

CREATE OR REPLACE FUNCTION fluxora_enforce_savings_transaction_rules()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    source_structure TEXT;
    source_status TEXT;
    destination_structure TEXT;
    destination_status TEXT;
BEGIN
    SELECT structure_type, status INTO source_structure, source_status
      FROM accounts WHERE id = NEW.account_id AND user_id = NEW.user_id;

    IF source_structure = 'savings' AND source_status = 'active' THEN
        IF NEW.operation_type <> 'transfer' THEN
            RAISE EXCEPTION 'Savings accounts support transfers between own accounts only' USING ERRCODE = '23514';
        END IF;
        IF NEW.product_id IS NOT NULL THEN
            RAISE EXCEPTION 'Savings accounts cannot have source products' USING ERRCODE = '23514';
        END IF;
    END IF;

    IF NEW.transfer_account_id IS NOT NULL THEN
        SELECT structure_type, status INTO destination_structure, destination_status
          FROM accounts WHERE id = NEW.transfer_account_id AND user_id = NEW.user_id;
        IF destination_structure = 'savings' AND destination_status = 'active' THEN
            IF NEW.operation_type <> 'transfer' THEN
                RAISE EXCEPTION 'Savings accounts support transfers between own accounts only' USING ERRCODE = '23514';
            END IF;
            IF NEW.transfer_product_id IS NOT NULL THEN
                RAISE EXCEPTION 'Savings accounts cannot have destination products' USING ERRCODE = '23514';
            END IF;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS transactions_savings_rules ON transactions;
CREATE TRIGGER transactions_savings_rules
BEFORE INSERT OR UPDATE OF account_id, transfer_account_id, product_id, transfer_product_id, operation_type
ON transactions FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_savings_transaction_rules();


CREATE OR REPLACE FUNCTION fluxora_enforce_savings_cash_rules()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    account_structure TEXT;
    account_status TEXT;
BEGIN
    IF NEW.account_id IS NULL THEN RETURN NEW; END IF;
    SELECT structure_type, status INTO account_structure, account_status
      FROM accounts WHERE id = NEW.account_id AND user_id = NEW.user_id;
    IF account_structure = 'savings' AND account_status = 'active' THEN
        RAISE EXCEPTION 'Savings accounts cannot be used for cash-wallet movements' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS cash_wallet_savings_rules ON cash_wallet_movements;
CREATE TRIGGER cash_wallet_savings_rules
BEFORE INSERT OR UPDATE OF account_id
ON cash_wallet_movements FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_savings_cash_rules();


CREATE OR REPLACE FUNCTION fluxora_enforce_savings_recurring_rules()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    account_structure TEXT;
    account_status TEXT;
BEGIN
    IF NEW.account_id IS NULL THEN RETURN NEW; END IF;
    SELECT structure_type, status INTO account_structure, account_status
      FROM accounts WHERE id = NEW.account_id AND user_id = NEW.user_id;
    IF account_structure = 'savings' AND account_status = 'active' THEN
        RAISE EXCEPTION 'Savings accounts cannot be used for recurring income or expense operations' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS recurring_operations_savings_rules ON recurring_operations;
CREATE TRIGGER recurring_operations_savings_rules
BEFORE INSERT OR UPDATE OF account_id, operation_type
ON recurring_operations FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_savings_recurring_rules();


CREATE OR REPLACE FUNCTION fluxora_enforce_account_product_structure()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    account_structure TEXT;
BEGIN
    SELECT structure_type INTO account_structure
      FROM accounts WHERE id = NEW.account_id AND user_id = NEW.user_id;
    IF account_structure IS DISTINCT FROM 'ordinary' THEN
        RAISE EXCEPTION 'Only ordinary accounts can contain banking products' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS account_products_structure_rules ON account_products;
CREATE TRIGGER account_products_structure_rules
BEFORE INSERT OR UPDATE OF account_id
ON account_products FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_account_product_structure();


-- Keep the one-active-savings-account limit safe even for concurrent or
-- non-HTTP writers. Existing historical accounts are not modified.
CREATE OR REPLACE FUNCTION fluxora_enforce_single_active_savings_account()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.structure_type = 'savings' AND NEW.status = 'active' THEN
        PERFORM 1 FROM users WHERE id = NEW.user_id FOR UPDATE;
        IF EXISTS (
            SELECT 1 FROM accounts
             WHERE user_id = NEW.user_id
               AND structure_type = 'savings'
               AND status = 'active'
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
BEFORE INSERT OR UPDATE OF structure_type, status
ON accounts FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_single_active_savings_account();
