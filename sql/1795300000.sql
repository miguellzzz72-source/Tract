-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.reconciliation_candidates (
    id          TEXT        PRIMARY KEY,
    external_id TEXT        NOT NULL,
    -- Signed, in minor units at `precision`. A debit is negative: the sign is the
    -- direction, and storing the direction separately invites the two to disagree.
    amount_minor NUMERIC(38, 0) NOT NULL,
    currency    TEXT        NOT NULL,
    precision   INTEGER     NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    reference   TEXT        NOT NULL DEFAULT '',
    description TEXT        NOT NULL DEFAULT '',
    -- Which import produced the row. Useful when a client sends a corrected file
    -- and someone has to work out which entries came from where.
    import_label TEXT       NOT NULL DEFAULT '',
    imported_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT reconciliation_candidates_external_id_key UNIQUE (external_id),
    CONSTRAINT reconciliation_candidates_precision_check CHECK (precision > 0)
);

-- The matcher asks for a currency in a window, and nothing else.
CREATE INDEX IF NOT EXISTS reconciliation_candidates_window_idx
    ON tract.reconciliation_candidates (currency, occurred_at);

-- +migrate Down

DROP INDEX IF EXISTS tract.reconciliation_candidates_window_idx;
DROP TABLE IF EXISTS tract.reconciliation_candidates;
