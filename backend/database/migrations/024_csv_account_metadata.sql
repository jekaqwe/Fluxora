-- Store bank identity from imported statements so repeated imports can
-- resolve the same external account instead of creating duplicates.
ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS bank_name VARCHAR(80),
    ADD COLUMN IF NOT EXISTS external_account_key VARCHAR(160);

CREATE UNIQUE INDEX IF NOT EXISTS accounts_user_bank_external_key_uidx
    ON accounts (user_id, lower(bank_name), external_account_key)
    WHERE bank_name IS NOT NULL
      AND external_account_key IS NOT NULL
      AND length(trim(external_account_key)) > 0;
