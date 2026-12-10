-- +migrate Up

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push', 'abacatepay'));

-- +migrate Down

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

-- A row of a kind the old constraint rejects would make the rollback fail halfway,
-- so the down migration refuses to run rather than leaving the table without a
-- constraint at all.
ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push'));
