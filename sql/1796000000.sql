-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Records how many pairs the matcher accepted without a human in the loop.
-- `matched` counts every pair, including human-confirmed ones, so the pilot
-- report's "automatic match rate" could otherwise pass 95% on a run where an
-- operator confirmed every single pair by hand. Existing closes default to 0:
-- under-claiming automation is the honest reading of a snapshot that never
-- recorded the distinction.

-- +migrate Up

ALTER TABLE tract.reconciliation_closes
    ADD COLUMN IF NOT EXISTS auto_matched INTEGER NOT NULL DEFAULT 0;

-- +migrate Down

ALTER TABLE tract.reconciliation_closes
    DROP COLUMN IF EXISTS auto_matched;
