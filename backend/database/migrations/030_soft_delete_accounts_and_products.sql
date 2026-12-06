-- Soft-delete accounts and products to preserve all linked transaction and cash history.
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE account_products ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS accounts_user_active_idx
    ON accounts (user_id, created_at, id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS account_products_account_active_idx
    ON account_products (user_id, account_id, created_at, id) WHERE deleted_at IS NULL;
