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
