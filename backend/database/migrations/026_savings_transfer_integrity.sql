-- Close database-level gaps for transfers that touch an active savings account.
-- The HTTP layer already validates these rules; this trigger protects direct SQL,
-- CSV writers, and future integrations from cross-user or structurally invalid transfers.

CREATE OR REPLACE FUNCTION fluxora_enforce_savings_transaction_rules()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    source_structure TEXT;
    source_status TEXT;
    source_currency TEXT;
    source_owner BIGINT;
    destination_structure TEXT;
    destination_status TEXT;
    destination_currency TEXT;
    destination_owner BIGINT;
BEGIN
    SELECT structure_type, status, currency, user_id
      INTO source_structure, source_status, source_currency, source_owner
      FROM accounts
     WHERE id = NEW.account_id;

    IF NEW.transfer_account_id IS NOT NULL THEN
        SELECT structure_type, status, currency, user_id
          INTO destination_structure, destination_status, destination_currency, destination_owner
          FROM accounts
         WHERE id = NEW.transfer_account_id;
    END IF;

    IF (source_structure = 'savings' AND source_status = 'active')
       OR (destination_structure = 'savings' AND destination_status = 'active') THEN

        IF NEW.operation_type <> 'transfer' OR NEW.transfer_account_id IS NULL THEN
            RAISE EXCEPTION 'Savings accounts support transfers between own accounts only'
                USING ERRCODE = '23514';
        END IF;

        IF source_owner IS DISTINCT FROM NEW.user_id
           OR destination_owner IS DISTINCT FROM NEW.user_id THEN
            RAISE EXCEPTION 'Savings transfers must use accounts owned by the transaction user'
                USING ERRCODE = '23514';
        END IF;

        IF source_status IS DISTINCT FROM 'active'
           OR destination_status IS DISTINCT FROM 'active' THEN
            RAISE EXCEPTION 'Savings transfers require active source and destination accounts'
                USING ERRCODE = '23514';
        END IF;

        IF source_currency IS DISTINCT FROM destination_currency THEN
            RAISE EXCEPTION 'Savings transfers must use accounts with the same currency'
                USING ERRCODE = '23514';
        END IF;

        IF source_structure NOT IN ('ordinary', 'savings')
           OR destination_structure NOT IN ('ordinary', 'savings') THEN
            RAISE EXCEPTION 'Savings transfers are supported only between ordinary and savings accounts'
                USING ERRCODE = '23514';
        END IF;

        IF source_structure = 'savings' AND NEW.product_id IS NOT NULL THEN
            RAISE EXCEPTION 'Savings accounts cannot have source products'
                USING ERRCODE = '23514';
        END IF;

        IF destination_structure = 'savings' AND NEW.transfer_product_id IS NOT NULL THEN
            RAISE EXCEPTION 'Savings accounts cannot have destination products'
                USING ERRCODE = '23514';
        END IF;

        IF source_structure = 'ordinary' AND (
            NEW.product_id IS NULL OR NOT EXISTS (
                SELECT 1
                  FROM account_products p
                 WHERE p.id = NEW.product_id
                   AND p.account_id = NEW.account_id
                   AND p.user_id = NEW.user_id
                   AND p.product_type = 'debit_card'
            )
        ) THEN
            RAISE EXCEPTION 'Transfers from ordinary accounts require their own debit-card product'
                USING ERRCODE = '23514';
        END IF;

        IF destination_structure = 'ordinary' AND (
            NEW.transfer_product_id IS NULL OR NOT EXISTS (
                SELECT 1
                  FROM account_products p
                 WHERE p.id = NEW.transfer_product_id
                   AND p.account_id = NEW.transfer_account_id
                   AND p.user_id = NEW.user_id
                   AND p.product_type = 'debit_card'
            )
        ) THEN
            RAISE EXCEPTION 'Transfers to ordinary accounts require their own debit-card product'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS transactions_savings_rules ON transactions;
CREATE TRIGGER transactions_savings_rules
BEFORE INSERT OR UPDATE OF user_id, account_id, transfer_account_id, product_id, transfer_product_id, operation_type
ON transactions
FOR EACH ROW EXECUTE FUNCTION fluxora_enforce_savings_transaction_rules();
