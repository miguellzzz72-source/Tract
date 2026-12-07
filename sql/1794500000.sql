-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation, second slice: matching runs and the pairs they
-- propose.
--
-- A run is stored rather than recomputed because a close is an audit. Months
-- later someone has to be able to see what the matcher saw and what it decided,
-- against the ledger as it was. Recomputing would answer a different question:
-- what the matcher would decide today, against books that have moved.
--
-- A pair is a proposal, not a posting. Nothing here touches the ledger. The
-- status column is the whole lifecycle: matched / review / ambiguous are the
-- matcher's opinion, confirmed / rejected are a human's. Keeping both in one
-- column with an explicit transition rule is what makes "who approved this"
-- answerable.
--
-- internal_ids is TEXT[] because one external record can be explained by
-- several ledger entries: a provider pays out one settled amount that nets many
-- captures. Storing that as N rows would lose the fact that they are one
-- explanation, and the score belongs to the explanation.
--
-- amount_diff_minor is signed and exact. It is the residue a human is being
-- asked to accept: zero for an exact match, the fee for a netted settlement.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.reconciliation_runs (
    id              TEXT        PRIMARY KEY,
    source_id       TEXT        NOT NULL REFERENCES tract.reconciliation_sources(id) ON DELETE CASCADE,
    ingest_id       TEXT        REFERENCES tract.reconciliation_ingests(id) ON DELETE SET NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    config          JSONB       NOT NULL DEFAULT '{}'::jsonb,
    matched         INTEGER     NOT NULL DEFAULT 0,
    review          INTEGER     NOT NULL DEFAULT 0,
    ambiguous       INTEGER     NOT NULL DEFAULT 0,
    unmatched       INTEGER     NOT NULL DEFAULT 0,
    record_count    INTEGER     NOT NULL DEFAULT 0,
    candidate_count INTEGER     NOT NULL DEFAULT 0,
    error           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ,
    CONSTRAINT reconciliation_runs_status_check
        CHECK (status IN ('pending', 'running', 'completed', 'failed'))
);

CREATE INDEX IF NOT EXISTS reconciliation_runs_source_created_idx
    ON tract.reconciliation_runs (source_id, created_at DESC);

CREATE INDEX IF NOT EXISTS reconciliation_runs_status_idx
    ON tract.reconciliation_runs (status)
    WHERE status IN ('pending', 'running');

CREATE TABLE IF NOT EXISTS tract.reconciliation_pairs (
    id                TEXT        PRIMARY KEY,
    run_id            TEXT        NOT NULL REFERENCES tract.reconciliation_runs(id) ON DELETE CASCADE,
    source_id         TEXT        NOT NULL,
    record_id         TEXT        NOT NULL REFERENCES tract.reconciliation_records(id) ON DELETE CASCADE,
    external_id       TEXT        NOT NULL DEFAULT '',
    internal_ids      TEXT[]      NOT NULL,
    score             INTEGER     NOT NULL,
    status            TEXT        NOT NULL,
    signals           JSONB       NOT NULL DEFAULT '[]'::jsonb,
    amount_diff_minor BIGINT      NOT NULL DEFAULT 0,
    time_diff_ns      BIGINT      NOT NULL DEFAULT 0,
    grouped           BOOLEAN     NOT NULL DEFAULT false,
    reviewed_by       TEXT,
    reviewed_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_pairs_status_check
        CHECK (status IN ('matched', 'review', 'ambiguous', 'confirmed', 'rejected')),
    -- A record has at most one proposal per run. Two proposals for one record
    -- would make the counts lie about how much of the statement is explained.
    CONSTRAINT reconciliation_pairs_run_record_key UNIQUE (run_id, record_id)
);

CREATE INDEX IF NOT EXISTS reconciliation_pairs_run_score_idx
    ON tract.reconciliation_pairs (run_id, score DESC);

CREATE INDEX IF NOT EXISTS reconciliation_pairs_run_status_idx
    ON tract.reconciliation_pairs (run_id, status);

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_pairs;
DROP TABLE IF EXISTS tract.reconciliation_runs;
