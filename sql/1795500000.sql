-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- The pair review gets the same two facts as the exception resolution and the
-- close (1795400000): `reviewed_by` stays the declaration — the person saying
-- "I checked this pair" — and `reviewed_by_key` is the credential that made the
-- call, when the deployment uses named keys. Empty means the master key, which
-- belongs to the operator and names nobody.
--
-- Approving a pair is the same act as resolving a finding: it decides what the
-- books say. Recording only the typed name left that decision as unverifiable as
-- the other two were before 1795400000.

-- +migrate Up

ALTER TABLE tract.reconciliation_pairs
    ADD COLUMN IF NOT EXISTS reviewed_by_key TEXT NOT NULL DEFAULT '';

-- +migrate Down

ALTER TABLE tract.reconciliation_pairs DROP COLUMN IF EXISTS reviewed_by_key;
