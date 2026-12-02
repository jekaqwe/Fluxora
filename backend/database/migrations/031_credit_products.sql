-- Dedicated credit accounts linked to the debt ledger.
ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_structure_type_check;
ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_account_type_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_account_type_check CHECK (account_type IN ('cash','bank','card','savings','other','credit'));
ALTER TABLE accounts ADD CONSTRAINT accounts_structure_type_check CHECK (structure_type IN ('ordinary','savings','foreign','credit'));
CREATE TABLE IF NOT EXISTS credit_products (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 account_id BIGINT NOT NULL UNIQUE REFERENCES accounts(id) ON DELETE NO ACTION,
 debt_id BIGINT NOT NULL UNIQUE REFERENCES debts(id) ON DELETE NO ACTION,
 product_type VARCHAR(32) NOT NULL CHECK (product_type IN ('cash_loan','credit_card','refinancing','mortgage','auto_loan','education_loan','pos_installment','secured_real_estate','overdraft','microloan')),
 bank_name VARCHAR(100) NOT NULL,
 principal NUMERIC(20,2) NOT NULL CHECK (principal>0),
 monthly_payment NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (monthly_payment>=0),
 overdue_amount NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (overdue_amount>=0),
 penalty_amount NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (penalty_amount>=0),
 interest_amount NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (interest_amount>=0),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS credit_products_user_bank_idx ON credit_products(user_id,bank_name);
