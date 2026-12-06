ALTER TABLE recurring_operations
    ADD COLUMN IF NOT EXISTS product_id BIGINT REFERENCES account_products(id) ON DELETE SET NULL;

-- Preserve existing schedules where the account has one unambiguous debit card.
UPDATE recurring_operations r
SET product_id = (
    SELECT p.id
    FROM account_products p
    WHERE p.user_id = r.user_id
      AND p.account_id = r.account_id
      AND p.product_type = 'debit_card'
    ORDER BY p.id
    LIMIT 1
)
WHERE r.product_id IS NULL
  AND EXISTS (
      SELECT 1
      FROM accounts a
      WHERE a.id = r.account_id
        AND a.user_id = r.user_id
        AND a.structure_type = 'ordinary'
  )
  AND (
      SELECT COUNT(*)
      FROM account_products p
      WHERE p.user_id = r.user_id
        AND p.account_id = r.account_id
        AND p.product_type = 'debit_card'
  ) = 1;

-- Schedules that cannot safely run without a valid RUB funding endpoint are paused.
UPDATE recurring_operations r
SET status = 'paused', updated_at = NOW()
WHERE r.status = 'active'
  AND (
      r.account_id IS NULL
      OR NOT EXISTS (
          SELECT 1
          FROM accounts a
          WHERE a.id = r.account_id
            AND a.user_id = r.user_id
            AND a.status = 'active'
            AND a.currency = 'RUB'
            AND (
                (a.structure_type = 'savings' AND r.product_id IS NULL)
                OR
                (a.structure_type = 'ordinary' AND EXISTS (
                    SELECT 1
                    FROM account_products p
                    WHERE p.id = r.product_id
                      AND p.user_id = r.user_id
                      AND p.account_id = r.account_id
                      AND p.product_type = 'debit_card'
                ))
            )
      )
  );

CREATE INDEX IF NOT EXISTS recurring_operations_product_idx
    ON recurring_operations (product_id)
    WHERE product_id IS NOT NULL;
