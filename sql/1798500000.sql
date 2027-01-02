-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- A statement that arrives in pieces: each pass asks which run speaks for the other pieces, and
-- answers what they still have open. See reconciliation/pieces.go.

-- +migrate Up

CREATE INDEX IF NOT EXISTS reconciliation_runs_ingest_idx
    ON tract.reconciliation_runs (ingest_id, created_at DESC) WHERE status = 'completed';
CREATE INDEX IF NOT EXISTS reconciliation_exceptions_missing_idx
    ON tract.reconciliation_exceptions (source_id) WHERE status = 'open' AND kind = 'orphan_in_ledger';

-- +migrate Down

DROP INDEX IF EXISTS tract.reconciliation_exceptions_missing_idx;
DROP INDEX IF EXISTS tract.reconciliation_runs_ingest_idx;
