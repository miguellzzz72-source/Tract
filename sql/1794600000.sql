-- +migrate Up

ALTER TABLE tract.reconciliation_pairs
    DROP CONSTRAINT IF EXISTS reconciliation_pairs_status_check;

ALTER TABLE tract.reconciliation_pairs
    ADD CONSTRAINT reconciliation_pairs_status_check
    CHECK (status IN ('matched', 'review', 'ambiguous', 'confirmed', 'rejected', 'unmatched'));

-- +migrate Down

UPDATE tract.reconciliation_pairs SET status = 'review' WHERE status = 'unmatched';

ALTER TABLE tract.reconciliation_pairs
    DROP CONSTRAINT IF EXISTS reconciliation_pairs_status_check;

ALTER TABLE tract.reconciliation_pairs
    ADD CONSTRAINT reconciliation_pairs_status_check
    CHECK (status IN ('matched', 'review', 'ambiguous', 'confirmed', 'rejected'));
