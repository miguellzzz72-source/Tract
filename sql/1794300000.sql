-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation, first slice: sources, ingests and normalized
-- records.
--
-- These tables are new and independent. The existing reconciliation pipeline
-- (tract.reconciliations, tract.matches, tract.unmatched,
-- tract.external_transactions) keeps working untouched — the point of this
-- layer is to add the missing half, not to replace the half that ships.
--
-- Two design decisions are encoded in the schema:
--
--   amount_minor BIGINT, not NUMERIC/float. A record's amount is an exact
--   integer in minor units with an explicit precision. Reconciliation is
--   arithmetic over money; a float anywhere in the path turns "the totals do
--   not match" into a rounding mystery nobody can debug.
--
--   UNIQUE (source_id, external_id). Providers retry, webhooks duplicate and
--   operators re-upload the same statement. Identity is the provider's own id
--   for the transaction, and a repeat is skipped rather than inserted twice.
--   This constraint is what makes an ingest safe to run twice.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.reconciliation_sources (
    id          TEXT        PRIMARY KEY,
    name        TEXT        NOT NULL,
    kind        TEXT        NOT NULL,
    config      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    currency    TEXT        NOT NULL,
    precision   INTEGER     NOT NULL,
    active      BOOLEAN     NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push')),
    CONSTRAINT reconciliation_sources_precision_check
        CHECK (precision > 0)
);

CREATE INDEX IF NOT EXISTS reconciliation_sources_active_idx
    ON tract.reconciliation_sources (active, name);

CREATE TABLE IF NOT EXISTS tract.reconciliation_ingests (
    id             TEXT        PRIMARY KEY,
    source_id      TEXT        NOT NULL
        REFERENCES tract.reconciliation_sources (id) ON DELETE CASCADE,
    status         TEXT        NOT NULL,
    window_start   TIMESTAMPTZ,
    window_end     TIMESTAMPTZ,
    record_count   INTEGER     NOT NULL DEFAULT 0,
    skipped_count  INTEGER     NOT NULL DEFAULT 0,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at    TIMESTAMPTZ,

    CONSTRAINT reconciliation_ingests_status_check
        CHECK (status IN ('pending', 'running', 'completed', 'failed'))
);

CREATE INDEX IF NOT EXISTS reconciliation_ingests_source_idx
    ON tract.reconciliation_ingests (source_id, created_at DESC);

CREATE TABLE IF NOT EXISTS tract.reconciliation_records (
    id           TEXT        PRIMARY KEY,
    ingest_id    TEXT        NOT NULL
        REFERENCES tract.reconciliation_ingests (id) ON DELETE CASCADE,
    source_id    TEXT        NOT NULL
        REFERENCES tract.reconciliation_sources (id) ON DELETE CASCADE,
    external_id  TEXT        NOT NULL,
    reference    TEXT        NOT NULL DEFAULT '',
    -- Signed minor units: a debit from the account is negative, a credit is
    -- positive. BIGINT because a record is one transaction, never an aggregate.
    amount_minor BIGINT      NOT NULL,
    precision    INTEGER     NOT NULL,
    currency     TEXT        NOT NULL,
    description  TEXT        NOT NULL DEFAULT '',
    occurred_at  TIMESTAMPTZ NOT NULL,
    raw          JSONB,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT reconciliation_records_source_external_key
        UNIQUE (source_id, external_id),
    CONSTRAINT reconciliation_records_precision_check
        CHECK (precision > 0)
);

CREATE INDEX IF NOT EXISTS reconciliation_records_ingest_idx
    ON tract.reconciliation_records (ingest_id, occurred_at);

CREATE INDEX IF NOT EXISTS reconciliation_records_source_time_idx
    ON tract.reconciliation_records (source_id, occurred_at);

-- Matching looks records up by reference, and the empty string is the common
-- case for records that have none, so those are excluded from the index.
CREATE INDEX IF NOT EXISTS reconciliation_records_reference_idx
    ON tract.reconciliation_records (reference)
    WHERE reference <> '';

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_records;
DROP TABLE IF EXISTS tract.reconciliation_ingests;
DROP TABLE IF EXISTS tract.reconciliation_sources;
