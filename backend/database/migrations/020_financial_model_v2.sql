-- Financial model v2: account groups, independent products, credit limits and cash wallet.
-- Existing account and transaction records are retained. Legacy balances are
-- represented by a default debit product so the transition does not lose value.

ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS structure_type VARCHAR(20) NOT NULL DEFAULT 'ordinary',
    ADD COLUMN IF NOT EXISTS icon VARCHAR(40) NOT NULL DEFAULT 'wallet',
    ADD COLUMN IF NOT EXISTS color VARCHAR(20) NOT NULL DEFAULT '#64748b',
    ADD COLUMN IF NOT EXISTS status VARCHAR(12) NOT NULL DEFAULT 'active';

ALTER TABLE accounts
    DROP CONSTRAINT IF EXISTS accounts_currency_check;

ALTER TABLE accounts
    ADD CONSTRAINT accounts_structure_type_check
        CHECK (structure_type IN ('ordinary', 'savings', 'foreign')),
    ADD CONSTRAINT accounts_status_check
        CHECK (status IN ('active', 'archived')),
    ADD CONSTRAINT accounts_currency_code_check
        CHECK (currency ~ '^[A-Z]{3}$');

UPDATE accounts
SET structure_type = CASE
    WHEN account_type = 'savings' THEN 'savings'
    ELSE 'ordinary'
END;

CREATE TABLE IF NOT EXISTS account_products (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    product_type VARCHAR(20) NOT NULL CHECK (product_type IN ('debit_card', 'credit_card')),
    initial_balance NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (initial_balance >= 0),
    credit_limit NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (credit_limit >= 0),
    credit_debt NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (credit_debt >= 0),
    icon VARCHAR(40) NOT NULL DEFAULT 'credit-card',
    color VARCHAR(20) NOT NULL DEFAULT '#64748b',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT account_products_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT account_products_credit_limit_shape CHECK (
        (product_type = 'credit_card') OR (credit_limit = 0 AND credit_debt = 0)
    ),
    CONSTRAINT account_products_debt_within_limit CHECK (credit_debt <= credit_limit),
    CONSTRAINT account_products_account_user_unique UNIQUE (id, account_id, user_id)
);

CREATE INDEX IF NOT EXISTS account_products_user_account_idx
    ON account_products (user_id, account_id, created_at, id);

ALTER TABLE transactions
    ADD COLUMN IF NOT EXISTS product_id BIGINT,
    ADD COLUMN IF NOT EXISTS transfer_product_id BIGINT,
    ADD COLUMN IF NOT EXISTS bank_fee NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (bank_fee >= 0),
    ADD COLUMN IF NOT EXISTS exchange_rate NUMERIC(24, 10),
    ADD COLUMN IF NOT EXISTS source_currency CHAR(3),
    ADD COLUMN IF NOT EXISTS destination_currency CHAR(3),
    ADD COLUMN IF NOT EXISTS source_amount NUMERIC(20, 2),
    ADD COLUMN IF NOT EXISTS destination_amount NUMERIC(20, 2);

ALTER TABLE transactions
    ADD CONSTRAINT transactions_product_fk
        FOREIGN KEY (product_id) REFERENCES account_products(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT transactions_transfer_product_fk
        FOREIGN KEY (transfer_product_id) REFERENCES account_products(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT transactions_exchange_rate_positive
        CHECK (exchange_rate IS NULL OR exchange_rate > 0),
    ADD CONSTRAINT transactions_product_pair_shape
        CHECK (transfer_product_id IS NULL OR transfer_product_id <> product_id);

CREATE INDEX IF NOT EXISTS transactions_product_date_idx
    ON transactions (product_id, operation_date DESC, id DESC)
    WHERE product_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS transactions_transfer_product_date_idx
    ON transactions (transfer_product_id, operation_date DESC, id DESC)
    WHERE transfer_product_id IS NOT NULL;

-- One shared cash wallet per user. Its balance is maintained by wallet movements.
CREATE TABLE IF NOT EXISTS cash_wallets (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    initial_balance NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (initial_balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS cash_wallet_movements (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id BIGINT REFERENCES accounts(id) ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    product_id BIGINT REFERENCES account_products(id) ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    movement_type VARCHAR(20) NOT NULL CHECK (movement_type IN ('withdrawal', 'deposit', 'adjustment')),
    amount NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    operation_date DATE NOT NULL DEFAULT CURRENT_DATE,
    title VARCHAR(160) NOT NULL,
    idempotency_key VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT cash_wallet_movements_user_idempotency_unique UNIQUE (user_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS cash_wallet_movements_user_date_idx
    ON cash_wallet_movements (user_id, operation_date DESC, id DESC);

-- Migrate legacy account balances and history into one debit product per
-- ordinary account. Savings remain account-level balances (the new piggy bank).
INSERT INTO account_products (user_id, account_id, name, product_type, initial_balance)
SELECT a.user_id, a.id, 'Основная карта', 'debit_card', a.initial_balance
FROM accounts a
WHERE a.structure_type = 'ordinary'
  AND NOT EXISTS (SELECT 1 FROM account_products p WHERE p.account_id = a.id);

UPDATE transactions t
SET product_id = (
        SELECT p.id FROM account_products p
        WHERE p.account_id = t.account_id AND p.product_type = 'debit_card'
        ORDER BY p.id LIMIT 1
    ),
    transfer_product_id = (
        SELECT p.id FROM account_products p
        WHERE p.account_id = t.transfer_account_id AND p.product_type = 'debit_card'
        ORDER BY p.id LIMIT 1
    )
WHERE t.product_id IS NULL
  AND EXISTS (
      SELECT 1 FROM account_products p
      WHERE p.account_id = t.account_id AND p.product_type = 'debit_card'
  );

-- Legacy account-level initial balance is now represented by its default product.
UPDATE accounts a
SET initial_balance = 0
WHERE a.structure_type = 'ordinary'
  AND EXISTS (SELECT 1 FROM account_products p WHERE p.account_id = a.id);
