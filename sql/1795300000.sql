-- Licensed under the Apache License, Version 2.0.
--
-- The ledger side, imported rather than assumed.
--
-- Until now the candidates came from Tract's own transaction ledger. That works
-- for a client who keeps the books here and not for one who keeps them in an ERP —
-- which is most of them, and is the side of the reconciliation that nobody can copy
-- quickly. These rows are the ERP's entries, in the shape the matcher needs.
--
-- It is deliberately not a second double-entry ledger. The matcher needs five facts
-- per entry — identity, amount, currency, instant, reference — and importing a full
-- chart of accounts would be modelling somebody else's product. This table holds
-- what the match reads and nothing else.
--
-- external_id is unique because an ERP export gets imported again: last month's file
-- usually contains last month and a bit of the one before. Re-importing must update
-- nothing and report "already known" instead of doubling the ledger.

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
