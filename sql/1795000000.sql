-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation, correction: a draft now records the account its
-- correction lands in.
--
-- Until now "which line is the ledger side" was answered by position — the
-- first element of the lines array. That made the sign of a correction, and
-- therefore the residual of a signed close, depend on the order two lines
-- happened to be serialised in. A close is a record; its arithmetic must not
-- depend on an array index.
--
-- The column is nullable in practice (empty string for rows written before it
-- existed) because those rows still have to be readable. The Go side falls back
-- to the first line for them and says so in one place. New rows always carry
-- the account, and the backfill below fills in the ones that do not: a draft
-- points at its rule, and the rule names the account, so the answer is
-- recoverable without guessing.

-- +migrate Up

ALTER TABLE tract.reconciliation_adjustment_drafts
    ADD COLUMN IF NOT EXISTS ledger_account TEXT NOT NULL DEFAULT '';

-- Recover the account from the rule each draft was prepared under. A rule that
-- has since been switched off still names its account, so this works for
-- history too.
UPDATE tract.reconciliation_adjustment_drafts AS d
    SET ledger_account = r.ledger_account
    FROM tract.reconciliation_adjustment_rules AS r
    WHERE d.rule_id = r.id
      AND btrim(d.ledger_account) = '';

CREATE INDEX IF NOT EXISTS reconciliation_adjustment_drafts_ledger_idx
    ON tract.reconciliation_adjustment_drafts (ledger_account);

-- +migrate Down

DROP INDEX IF EXISTS tract.reconciliation_adjustment_drafts_ledger_idx;

ALTER TABLE tract.reconciliation_adjustment_drafts
    DROP COLUMN IF EXISTS ledger_account;
