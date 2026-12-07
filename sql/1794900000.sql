-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation, fourth slice: the close.
--
-- A close is the moment a reconciliation stops being a working document and
-- becomes a record. It is one immutable row per run: the numbers as they stood,
-- the findings that were open when somebody signed, and who signed.
--
-- Four decisions are embodied in this table rather than in application code:
--
--   * UNIQUE (run_id). One run, one close. A second insert loses on the index
--     instead of overwriting a signed statement — closing a run twice does not
--     correct the first close, it erases it, and the first signature goes with
--     it.
--
--   * The five amounts are NUMERIC, not BIGINT. They are aggregates: no single
--     amount can exceed int64, but a sum of them can. NUMERIC is exact and
--     unbounded, so the column cannot wrap where the Go value did not.
--
--   * The period is DATE, not TIMESTAMPTZ. A close covers days. Storing an
--     instant invites a reader in another timezone to see the period start a day
--     early, and a period that shifts by a day is a different period.
--
--   * open_exception_ids and approved_adjustment_ids are stored alongside the
--     counts they explain. A count is a claim; the list behind it is what lets
--     somebody check the claim months later, after the findings have been
--     resolved and the pairs have aged.
--
-- The residual is the number that gives this table its point. It is
-- difference − adjustments: the part of the disagreement that nothing has
-- explained. It is required to be non-zero-and-noted or zero-and-silent, and the
-- CHECK below is what stops a close being signed over an unexplained gap without
-- a sentence saying why.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.reconciliation_closes (
    id             TEXT        PRIMARY KEY,
    run_id         TEXT        NOT NULL,
    source_id      TEXT        NOT NULL,
    currency       TEXT        NOT NULL DEFAULT '',
    precision      INTEGER     NOT NULL DEFAULT 100,

    -- The days the statement covers, widened to whole days.
    period_start   DATE        NOT NULL,
    period_end     DATE        NOT NULL,

    -- The arithmetic the closer accepted, in minor units at `precision`.
    statement_total  NUMERIC   NOT NULL,
    ledger_total     NUMERIC   NOT NULL,
    difference       NUMERIC   NOT NULL,
    adjustment_total NUMERIC   NOT NULL,
    residual         NUMERIC   NOT NULL,

    -- What the run looked like at the instant of the close.
    matched        INTEGER     NOT NULL DEFAULT 0,
    review         INTEGER     NOT NULL DEFAULT 0,
    ambiguous      INTEGER     NOT NULL DEFAULT 0,
    unmatched      INTEGER     NOT NULL DEFAULT 0,

    exceptions_total   INTEGER NOT NULL DEFAULT 0,
    exceptions_open    INTEGER NOT NULL DEFAULT 0,
    exceptions_high    INTEGER NOT NULL DEFAULT 0,
    exceptions_medium  INTEGER NOT NULL DEFAULT 0,
    exceptions_low     INTEGER NOT NULL DEFAULT 0,

    adjustments_draft    INTEGER NOT NULL DEFAULT 0,
    adjustments_approved INTEGER NOT NULL DEFAULT 0,
    adjustments_rejected INTEGER NOT NULL DEFAULT 0,

    open_exception_ids      TEXT[] NOT NULL DEFAULT '{}',
    approved_adjustment_ids TEXT[] NOT NULL DEFAULT '{}',

    note       TEXT        NOT NULL DEFAULT '',
    closed_by  TEXT        NOT NULL,
    closed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    status     TEXT        NOT NULL DEFAULT 'closed',

    -- There is no state machine here. A close is signed or it does not exist;
    -- a "pending close" is a run that has not been closed.
    CONSTRAINT reconciliation_closes_status_check
        CHECK (status = 'closed'),

    -- A period that ends before it starts is a typo that would make every later
    -- query about it meaningless.
    CONSTRAINT reconciliation_closes_period_check
        CHECK (period_end >= period_start),

    -- The residual is defined, not stored independently. Enforcing the
    -- definition here means a row whose numbers were edited after signing is
    -- refused by the database, not merely discouraged by the writer.
    CONSTRAINT reconciliation_closes_residual_check
        CHECK (residual = difference - adjustment_total),

    -- Closing over a gap without saying why is how a reconciliation becomes a
    -- formality. Zero may be silent; anything else must carry a sentence.
    CONSTRAINT reconciliation_closes_note_check
        CHECK (residual = 0 OR btrim(note) <> ''),

    -- A close nobody signed is not a record.
    CONSTRAINT reconciliation_closes_signed_check
        CHECK (btrim(closed_by) <> ''),

    CONSTRAINT reconciliation_closes_precision_check
        CHECK (precision >= 1)
);

-- One run, one close. This is the constraint the whole table is built around.
CREATE UNIQUE INDEX IF NOT EXISTS reconciliation_closes_run_idx
    ON tract.reconciliation_closes (run_id);

CREATE INDEX IF NOT EXISTS reconciliation_closes_source_idx
    ON tract.reconciliation_closes (source_id, closed_at DESC);

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_closes;
