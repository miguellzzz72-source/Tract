-- Licensed under the Apache License, Version 2.0.
--
-- Let a matching run describe the records it could NOT explain.
--
-- Until now a run stored only its proposals, so an operator could see "1
-- unmatched" and had no way to find out which line that was. A count says how
-- much of the statement is open; it does not say which question to ask.
--
-- An unmatched record is stored as a pair with no ledger side: internal_ids is
-- an empty array and the score is zero. That keeps one row per record, which is
-- what makes a run a complete statement of what happened to every line, and it
-- is the list the exception panel reads.
--
-- The status check has to grow to accept it. Dropping and recreating the
-- constraint is safe here: no existing row uses the new value, so nothing can
-- fail the re-validation.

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
