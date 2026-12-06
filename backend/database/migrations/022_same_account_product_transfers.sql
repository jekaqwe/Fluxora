-- Allow transfers between distinct products within the same ordinary account.
ALTER TABLE transactions
    DROP CONSTRAINT IF EXISTS transactions_transfer_shape,
    DROP CONSTRAINT IF EXISTS transactions_transfer_accounts_distinct;

ALTER TABLE transactions
    ADD CONSTRAINT transactions_transfer_shape
        CHECK (
            (operation_type = 'transfer' AND transfer_account_id IS NOT NULL
                AND (transfer_account_id <> account_id
                    OR (product_id IS NOT NULL AND transfer_product_id IS NOT NULL AND product_id <> transfer_product_id)))
            OR (operation_type = 'debt_payment' AND transfer_account_id IS NOT NULL)
            OR (operation_type IN ('income', 'expense') AND transfer_account_id IS NULL)
        ),
    ADD CONSTRAINT transactions_transfer_accounts_distinct
        CHECK (
            operation_type = 'debt_payment'
            OR transfer_account_id IS NULL
            OR transfer_account_id <> account_id
            OR (product_id IS NOT NULL AND transfer_product_id IS NOT NULL AND product_id <> transfer_product_id)
        );
