-- +migrate Up

ALTER TABLE tract.reconciliations
    ADD COLUMN IF NOT EXISTS is_dry_run BOOLEAN NOT NULL DEFAULT false;

-- +migrate Down

ALTER TABLE tract.reconciliations
    DROP COLUMN IF EXISTS is_dry_run;
