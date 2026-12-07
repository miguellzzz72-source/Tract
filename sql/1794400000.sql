-- Licensed under the Apache License, Version 2.0.
--
-- Persist whether a reconciliation was a dry run.
--
-- model.Reconciliation has carried an IsDryRun field since the pipeline was
-- written, and the engine honours it — a dry run records matches but posts
-- nothing. The flag itself was never stored: there is no column, and no
-- statement writes it. So after a restart, or through GET /reconciliation/:id,
-- a simulation is indistinguishable from a reconciliation that actually
-- touched the ledger.
--
-- For an audit trail that is the wrong way round. The expensive mistake is not
-- "we forgot we simulated"; it is someone reading a dry run as evidence that
-- money was applied. The column defaults to false so every existing row keeps
-- its current meaning, and the read path starts reporting the truth.

-- +migrate Up

ALTER TABLE tract.reconciliations
    ADD COLUMN IF NOT EXISTS is_dry_run BOOLEAN NOT NULL DEFAULT false;

-- +migrate Down

ALTER TABLE tract.reconciliations
    DROP COLUMN IF EXISTS is_dry_run;
