-- Licensed under the Apache License, Version 2.0.
--
-- Durable workflow orchestration for financial operations.
--
-- Three tables carry the whole engine:
--   workflow_definitions : immutable, versioned graphs (the "what")
--   workflow_runs        : one execution of a definition (the "which")
--   workflow_steps       : append-only journal of every attempt (the "what happened")
--
-- The journal is the durability mechanism. A worker that dies mid-run leaves a
-- row behind, and the next worker resumes from the last non-terminal step. No
-- replay, no determinism requirement.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.workflow_definitions (
    id          TEXT        PRIMARY KEY,
    name        TEXT        NOT NULL,
    version     INTEGER     NOT NULL,
    status      TEXT        NOT NULL DEFAULT 'draft',
    graph       JSONB       NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT workflow_definitions_status_check
        CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT workflow_definitions_version_check
        CHECK (version > 0),
    CONSTRAINT workflow_definitions_name_version_key
        UNIQUE (name, version)
);

CREATE TABLE IF NOT EXISTS tract.workflow_runs (
    id                  TEXT        PRIMARY KEY,
    definition_id       TEXT        NOT NULL REFERENCES tract.workflow_definitions (id),
    definition_version  INTEGER     NOT NULL,
    status              TEXT        NOT NULL DEFAULT 'pending',
    input               JSONB       NOT NULL DEFAULT '{}'::jsonb,
    context             JSONB       NOT NULL DEFAULT '{}'::jsonb,
    current_node        TEXT,
    error               TEXT,
    locked_until        TIMESTAMPTZ,
    locked_by           TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at         TIMESTAMPTZ,

    CONSTRAINT workflow_runs_status_check CHECK (status IN (
        'pending', 'running', 'completed', 'failed',
        'compensating', 'compensated', 'cancelled'
    ))
);

-- Claiming a run is a lease: workers take rows whose lock has expired. This is
-- what makes recovery work without depending on Redis, which is volatile.
CREATE INDEX IF NOT EXISTS idx_workflow_runs_claimable
    ON tract.workflow_runs (status, locked_until);

CREATE INDEX IF NOT EXISTS idx_workflow_runs_definition
    ON tract.workflow_runs (definition_id, created_at DESC);

CREATE TABLE IF NOT EXISTS tract.workflow_steps (
    id               BIGSERIAL   PRIMARY KEY,
    run_id           TEXT        NOT NULL REFERENCES tract.workflow_runs (id) ON DELETE CASCADE,
    node_id          TEXT        NOT NULL,
    attempt          INTEGER     NOT NULL DEFAULT 1,
    status           TEXT        NOT NULL DEFAULT 'running',
    output           JSONB,
    error            TEXT,
    idempotency_key  TEXT        NOT NULL,
    started_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at      TIMESTAMPTZ,

    CONSTRAINT workflow_steps_status_check CHECK (status IN (
        'running', 'succeeded', 'failed', 'compensated'
    )),

    -- A node may be attempted many times; the journal keeps every attempt.
    -- What prevents double-posting is not this table but the unique constraint
    -- on transactions.reference, which the executor uses as its idempotency
    -- key. Keeping these two concerns separate is deliberate.
    CONSTRAINT workflow_steps_run_node_attempt_key UNIQUE (run_id, node_id, attempt)
);

CREATE INDEX IF NOT EXISTS idx_workflow_steps_idempotency
    ON tract.workflow_steps (idempotency_key);

CREATE INDEX IF NOT EXISTS idx_workflow_steps_run
    ON tract.workflow_steps (run_id, id);

-- +migrate Down

DROP TABLE IF EXISTS tract.workflow_steps;
DROP TABLE IF EXISTS tract.workflow_runs;
DROP TABLE IF EXISTS tract.workflow_definitions;
