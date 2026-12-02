ALTER TABLE cash_wallet_movements
    ADD COLUMN IF NOT EXISTS currency CHAR(3) NOT NULL DEFAULT 'RUB';
ALTER TABLE cash_wallet_movements
    DROP CONSTRAINT IF EXISTS cash_wallet_movements_currency_check;
ALTER TABLE cash_wallet_movements
    ADD CONSTRAINT cash_wallet_movements_currency_check CHECK (currency IN ('RUB','USD','EUR','JPY','CNY'));

CREATE TABLE IF NOT EXISTS cash_wallet_currency_wallets (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    currency CHAR(3) NOT NULL CHECK (currency IN ('USD','EUR','JPY','CNY')),
    initial_balance NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (initial_balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(user_id,currency)
);
CREATE INDEX IF NOT EXISTS cash_wallet_currency_movements_idx
    ON cash_wallet_movements(user_id,currency,operation_date DESC,id DESC);
