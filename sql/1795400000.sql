-- +migrate Up

ALTER TABLE tract.reconciliation_exceptions
    ADD COLUMN IF NOT EXISTS resolved_by_key TEXT NOT NULL DEFAULT '';

ALTER TABLE tract.reconciliation_closes
    ADD COLUMN IF NOT EXISTS closed_by_key TEXT NOT NULL DEFAULT '';

-- +migrate Down

ALTER TABLE tract.reconciliation_exceptions DROP COLUMN IF EXISTS resolved_by_key;
ALTER TABLE tract.reconciliation_closes DROP COLUMN IF EXISTS closed_by_key;
