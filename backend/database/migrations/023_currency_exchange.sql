-- Enable cross-currency transfers with immutable rate snapshots.
ALTER TABLE transactions
    ADD COLUMN IF NOT EXISTS exchange_rate_date DATE;

ALTER TABLE transactions
    DROP CONSTRAINT IF EXISTS transactions_operation_type_check,
    DROP CONSTRAINT IF EXISTS transactions_transfer_shape,
    DROP CONSTRAINT IF EXISTS transactions_transfer_accounts_distinct;

ALTER TABLE transactions
    ADD CONSTRAINT transactions_operation_type_check
        CHECK (operation_type IN ('income', 'expense', 'transfer', 'debt_payment', 'exchange')),
    ADD CONSTRAINT transactions_transfer_shape
        CHECK (
            (operation_type = 'transfer' AND transfer_account_id IS NOT NULL
                AND (transfer_account_id <> account_id
                    OR (product_id IS NOT NULL AND transfer_product_id IS NOT NULL AND product_id <> transfer_product_id)))
            OR (operation_type = 'debt_payment' AND transfer_account_id IS NOT NULL)
            OR (operation_type = 'exchange' AND transfer_account_id IS NOT NULL AND transfer_account_id <> account_id)
            OR (operation_type IN ('income', 'expense') AND transfer_account_id IS NULL)
        ),
    ADD CONSTRAINT transactions_transfer_accounts_distinct
        CHECK (
            operation_type IN ('debt_payment', 'exchange')
            OR transfer_account_id IS NULL
            OR transfer_account_id <> account_id
            OR (product_id IS NOT NULL AND transfer_product_id IS NOT NULL AND product_id <> transfer_product_id)
        ),
    ADD CONSTRAINT transactions_exchange_shape
        CHECK (
            operation_type <> 'exchange'
            OR (
                source_amount IS NOT NULL AND source_amount > 0
                AND destination_amount IS NOT NULL AND destination_amount > 0
                AND exchange_rate IS NOT NULL AND exchange_rate > 0
                AND exchange_rate_date IS NOT NULL
                AND source_currency IS NOT NULL AND destination_currency IS NOT NULL
                AND source_currency <> destination_currency
                AND ((source_currency = 'RUB' AND destination_currency IN ('USD','EUR','JPY','CNY'))
                  OR (destination_currency = 'RUB' AND source_currency IN ('USD','EUR','JPY','CNY')))
            )
        );

CREATE INDEX IF NOT EXISTS transactions_exchange_rate_date_idx
    ON transactions (exchange_rate_date)
    WHERE operation_type = 'exchange';
