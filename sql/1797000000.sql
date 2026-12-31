-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- The findings of a run, put together by what happened: one mistake often leaves two.

-- +migrate Up

-- A case is written once, with the run, and never changes. Whether it is open is read
-- from its findings, which are where decisions are recorded. body holds the words and
-- the rows as they were at the time.
CREATE TABLE IF NOT EXISTS tract.reconciliation_cases (
    run_id            TEXT        NOT NULL REFERENCES tract.reconciliation_runs(id) ON DELETE CASCADE,
    position          INTEGER     NOT NULL,
    owner_id          TEXT        NOT NULL DEFAULT 'default',
    currency          TEXT        NOT NULL,
    precision         INTEGER     NOT NULL,
    unrecorded_minor  NUMERIC     NOT NULL,
    unconfirmed_minor NUMERIC     NOT NULL,
    money_in          BOOLEAN     NOT NULL,
    claimed_in        BOOLEAN     NOT NULL,
    finding_ids       TEXT[]      NOT NULL,
    body              JSONB       NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, position)
);

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_cases;
