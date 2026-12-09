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
