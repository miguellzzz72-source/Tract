-- +migrate Up
-- Backfill effective_date with created_at for existing transactions where it is NULL
UPDATE tract.transactions
SET effective_date = created_at
WHERE effective_date IS NULL;

-- +migrate Down
-- No rollback needed for data backfill
