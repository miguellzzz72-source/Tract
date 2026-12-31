-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Which payment each line of a provider's statement belongs to, and what it is of it.

-- +migrate Up

-- payment_id is the provider's own identifier. It is empty for a line that belongs to no
-- payment, like a payout, and for every line of a bank.
ALTER TABLE tract.reconciliation_records
    ADD COLUMN IF NOT EXISTS payment_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS movement   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS method     TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS reconciliation_records_payment_idx
    ON tract.reconciliation_records (owner_id, source_id, payment_id)
    WHERE payment_id <> '';

-- What the latest run said about one line.
CREATE INDEX IF NOT EXISTS reconciliation_pairs_record_idx
    ON tract.reconciliation_pairs (record_id);

-- +migrate Down

DROP INDEX IF EXISTS tract.reconciliation_pairs_record_idx;
DROP INDEX IF EXISTS tract.reconciliation_records_payment_idx;
ALTER TABLE tract.reconciliation_records
    DROP COLUMN IF EXISTS method,
    DROP COLUMN IF EXISTS movement,
    DROP COLUMN IF EXISTS payment_id;
