-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Which rows of a statement could not be read. The error column only summarizes the
-- first few; an ingest from before this keeps that summary and an empty list.

-- +migrate Up

ALTER TABLE tract.reconciliation_ingests
    ADD COLUMN IF NOT EXISTS rejected JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE tract.reconciliation_ingests
    ADD COLUMN IF NOT EXISTS rejected_count INTEGER NOT NULL DEFAULT 0;

-- +migrate Down

ALTER TABLE tract.reconciliation_ingests DROP COLUMN IF EXISTS rejected_count;
ALTER TABLE tract.reconciliation_ingests DROP COLUMN IF EXISTS rejected;
