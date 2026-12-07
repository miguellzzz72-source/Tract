-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation, third slice, part two: prepared adjustment entries.
--
-- A finding says what is wrong. An adjustment draft says what to do about it,
-- in the only form that can be posted: two lines that sum to zero, dated to the
-- day the money moved. The draft is never posted by this module — it is a
-- proposal with a named approver attached.
--
-- Three things stand between a draft and money, and each of them is a column or
-- a constraint here rather than a convention in code:
--
--   * A rule. ledger_account and offset_account come from the client's chart of
--     accounts, so they cannot be inferred. No rule, no draft.
--   * A ceiling. max_amount is stored as text, not numeric, because it is
--     compared against an exact integer at the source's own precision and a
--     numeric column would invite a float comparison somewhere downstream.
--   * Named approvers. approvers is a non-empty array; approval is authorised by
--     the rule and re-checked when it happens.
--
-- reconciliation_adjustment_drafts_live_idx is the constraint that matters most.
-- It allows at most one draft per finding that is not rejected, which makes
-- double-booking a single difference impossible even if two API processes race:
-- the second insert loses on the index rather than producing a second approved
-- entry.

-- +migrate Up

-- A finding now carries the date the money moved. It is what dates a prepared
-- entry: a correction belongs to the period of the transaction it corrects, not
-- to the day someone reconciled it, and posting a January finding in February
-- moves the discrepancy instead of clearing it.
ALTER TABLE tract.reconciliation_exceptions
    ADD COLUMN IF NOT EXISTS occurred_at TIMESTAMPTZ;

-- Existing rows predate the column. Their run time is the best evidence
-- available for them, and it is recorded here rather than guessed silently.
UPDATE tract.reconciliation_exceptions
    SET occurred_at = created_at
    WHERE occurred_at IS NULL;

ALTER TABLE tract.reconciliation_exceptions
    ALTER COLUMN occurred_at SET NOT NULL;

CREATE TABLE IF NOT EXISTS tract.reconciliation_adjustment_rules (
    id             TEXT        PRIMARY KEY,
    name           TEXT        NOT NULL,
    source_id      TEXT,
    kind           TEXT        NOT NULL,
    ledger_account TEXT        NOT NULL,
    offset_account TEXT        NOT NULL,
    memo           TEXT,
    max_amount     TEXT        NOT NULL,
    approvers      TEXT[]      NOT NULL DEFAULT '{}',
    active         BOOLEAN     NOT NULL DEFAULT true,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Only money differences can be booked. An ambiguity or a late settlement
    -- is a question about which transaction this is; an entry would answer a
    -- different question and leave the real one open.
    CONSTRAINT reconciliation_adjustment_rules_kind_check
        CHECK (kind IN ('missing_in_ledger', 'orphan_in_ledger', 'amount_mismatch')),
    -- Two identical sides produce an entry that nets to zero and adjusts
    -- nothing, which is worse than refusing: it looks like work was done.
    CONSTRAINT reconciliation_adjustment_rules_distinct_accounts
        CHECK (ledger_account <> offset_account),
    -- A rule nobody may approve only produces dead drafts.
    CONSTRAINT reconciliation_adjustment_rules_needs_approvers
        CHECK (array_length(approvers, 1) >= 1),
    CONSTRAINT reconciliation_adjustment_rules_needs_ceiling
        CHECK (btrim(max_amount) <> '')
);

CREATE INDEX IF NOT EXISTS reconciliation_adjustment_rules_lookup_idx
    ON tract.reconciliation_adjustment_rules (kind, active);

CREATE TABLE IF NOT EXISTS tract.reconciliation_adjustment_drafts (
    id            TEXT        PRIMARY KEY,
    exception_id  TEXT        NOT NULL REFERENCES tract.reconciliation_exceptions(id) ON DELETE CASCADE,
    run_id        TEXT        NOT NULL,
    source_id     TEXT        NOT NULL,
    rule_id       TEXT        NOT NULL,
    kind          TEXT        NOT NULL,
    currency      TEXT        NOT NULL DEFAULT '',
    precision     INTEGER     NOT NULL DEFAULT 100,
    amount_minor  BIGINT      NOT NULL,
    -- The entry's lines, as JSON with string amounts. A JSON number is a float
    -- to every client that reads it, and this is the one place where a float
    -- would be catastrophic: these are the amounts that get posted.
    lines         JSONB       NOT NULL,
    memo          TEXT        NOT NULL DEFAULT '',
    posting_date  DATE        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'draft',
    prepared_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    approved_by   TEXT,
    approved_at   TIMESTAMPTZ,
    rejection     TEXT,
    rejected_by   TEXT,
    rejected_at   TIMESTAMPTZ,
    CONSTRAINT reconciliation_adjustment_drafts_status_check
        CHECK (status IN ('draft', 'approved', 'rejected')),
    -- An approval without a signature is not an approval, and a rejection
    -- without a reason leaves the next person with nothing to work from.
    CONSTRAINT reconciliation_adjustment_drafts_decided_check
        CHECK ((status <> 'approved' OR (approved_by IS NOT NULL AND approved_at IS NOT NULL))
           AND (status <> 'rejected' OR (rejection IS NOT NULL AND rejected_by IS NOT NULL)))
);

-- One live draft per finding. Rejected drafts are history and stay; everything
-- else blocks a second one.
CREATE UNIQUE INDEX IF NOT EXISTS reconciliation_adjustment_drafts_live_idx
    ON tract.reconciliation_adjustment_drafts (exception_id)
    WHERE status <> 'rejected';

CREATE INDEX IF NOT EXISTS reconciliation_adjustment_drafts_run_idx
    ON tract.reconciliation_adjustment_drafts (run_id, status);

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_adjustment_drafts;
DROP TABLE IF EXISTS tract.reconciliation_adjustment_rules;

ALTER TABLE tract.reconciliation_exceptions
    DROP COLUMN IF EXISTS occurred_at;
