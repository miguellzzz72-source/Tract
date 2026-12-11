-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Adds the Stripe connector to the reconciliation source kinds. A new Go
-- constant is not enough: this CHECK constraint is what the database enforces,
-- and a kind that exists only in Go fails at insert with a 500 after every unit
-- test has passed against the in-memory store.

-- +migrate Up

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push', 'abacatepay', 'stripe'));

-- +migrate Down

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push', 'abacatepay'));
