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
