-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation, third slice: exceptions.
--
-- A matching run explains most of a statement and leaves a remainder that a
-- human must decide about. This table is that remainder, one row per finding,
-- each with a sentence naming the numbers involved.
--
-- Why its own table instead of a status on a pair: an exception is not always
-- about a pair. "The ledger has a transaction the statement never mentions" has
-- no statement line, so it cannot hang off a pair row. Giving exceptions their
-- own identity also means a finding keeps its own lifecycle — who cleared it,
-- when, and with what reason — independently of whether the pair was confirmed.
--
-- resolution is NOT NULL only in practice: the store refuses to close an
-- exception without a stated reason, because "resolved" with no explanation is
-- indistinguishable from "ignored without looking".

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.reconciliation_exceptions (
    id          TEXT        PRIMARY KEY,
    run_id      TEXT        NOT NULL REFERENCES tract.reconciliation_runs(id) ON DELETE CASCADE,
    source_id   TEXT        NOT NULL,
    kind        TEXT        NOT NULL,
    severity    TEXT        NOT NULL,
    record_id   TEXT        REFERENCES tract.reconciliation_records(id) ON DELETE CASCADE,
    external_id TEXT,
    internal_ids TEXT[]     NOT NULL DEFAULT '{}',
    amount_minor BIGINT     NOT NULL DEFAULT 0,
    currency    TEXT        NOT NULL DEFAULT '',
    precision   INTEGER     NOT NULL DEFAULT 100,
    explanation TEXT        NOT NULL,
    suggestion  TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'open',
    resolution  TEXT,
    resolved_by TEXT,
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_exceptions_kind_check
        CHECK (kind IN ('missing_in_ledger', 'orphan_in_ledger', 'ambiguous_match',
                        'amount_mismatch', 'date_mismatch')),
    CONSTRAINT reconciliation_exceptions_severity_check
        CHECK (severity IN ('high', 'medium', 'low')),
    CONSTRAINT reconciliation_exceptions_status_check
        CHECK (status IN ('open', 'resolved', 'ignored')),
    -- A closed exception must say what was done and by whom. Enforcing it in
    -- the schema means no code path can leave a half-closed finding behind.
    CONSTRAINT reconciliation_exceptions_closed_needs_reason
        CHECK (status = 'open' OR (resolution IS NOT NULL AND resolved_by IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS reconciliation_exceptions_run_idx
    ON tract.reconciliation_exceptions (run_id, status, severity);

CREATE INDEX IF NOT EXISTS reconciliation_exceptions_record_idx
    ON tract.reconciliation_exceptions (record_id)
    WHERE record_id IS NOT NULL;

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_exceptions;
