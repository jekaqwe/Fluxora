-- Store both CBR RUB reference rates for every exchange.
-- exchange_rate is the effective number of destination units per source unit.

ALTER TABLE transactions
    ADD COLUMN IF NOT EXISTS exchange_source_rate_rub NUMERIC(24,10),
    ADD COLUMN IF NOT EXISTS exchange_destination_rate_rub NUMERIC(24,10);

UPDATE transactions
SET exchange_source_rate_rub = CASE
        WHEN source_currency = 'RUB' THEN 1
        ELSE exchange_rate
    END,
    exchange_destination_rate_rub = CASE
        WHEN destination_currency = 'RUB' THEN 1
        ELSE exchange_rate
    END
WHERE operation_type = 'exchange'
  AND (exchange_source_rate_rub IS NULL OR exchange_destination_rate_rub IS NULL);

UPDATE transactions
SET exchange_rate = exchange_source_rate_rub / NULLIF(exchange_destination_rate_rub, 0)
WHERE operation_type = 'exchange'
  AND exchange_source_rate_rub IS NOT NULL
  AND exchange_destination_rate_rub IS NOT NULL;

ALTER TABLE transactions
    DROP CONSTRAINT IF EXISTS transactions_exchange_shape,
    ADD CONSTRAINT transactions_exchange_shape
        CHECK (
            operation_type <> 'exchange'
            OR (
                source_amount IS NOT NULL AND source_amount > 0
                AND destination_amount IS NOT NULL AND destination_amount > 0
                AND exchange_rate IS NOT NULL AND exchange_rate > 0
                AND exchange_source_rate_rub IS NOT NULL AND exchange_source_rate_rub > 0
                AND exchange_destination_rate_rub IS NOT NULL AND exchange_destination_rate_rub > 0
                AND exchange_rate_date IS NOT NULL
                AND source_currency IS NOT NULL
                AND destination_currency IS NOT NULL
                AND source_currency IN ('RUB','USD','EUR','JPY','CNY')
                AND destination_currency IN ('RUB','USD','EUR','JPY','CNY')
                AND source_currency <> destination_currency
            )
        );

ALTER TABLE transactions
    DROP CONSTRAINT IF EXISTS transactions_exchange_rate_positive,
    ADD CONSTRAINT transactions_exchange_rate_positive
        CHECK (
            (exchange_rate IS NULL OR exchange_rate > 0)
            AND (exchange_source_rate_rub IS NULL OR exchange_source_rate_rub > 0)
            AND (exchange_destination_rate_rub IS NULL OR exchange_destination_rate_rub > 0)
        );
