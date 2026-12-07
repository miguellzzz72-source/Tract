-- Licensed under the Apache License, Version 2.0.
--
-- A definition is identified by (id, version), not by id alone.
--
-- The first cut of the workflow schema gave workflow_definitions a primary key
-- on id, which silently capped every definition at one row: publishing version 2
-- overwrote version 1, and a run recorded against version 1 could no longer be
-- explained — let alone re-executed — once version 2 existed. The version
-- column was decorative.
--
-- This migration makes the pair the key, and points runs at the exact version
-- they executed. The graph a run reads can never change under it again.

-- +migrate Up

ALTER TABLE tract.workflow_runs
    DROP CONSTRAINT IF EXISTS workflow_runs_definition_id_fkey;

ALTER TABLE tract.workflow_definitions
    DROP CONSTRAINT IF EXISTS workflow_definitions_pkey;

ALTER TABLE tract.workflow_definitions
    ADD CONSTRAINT workflow_definitions_pkey PRIMARY KEY (id, version);

ALTER TABLE tract.workflow_runs
    ADD CONSTRAINT workflow_runs_definition_version_fkey
    FOREIGN KEY (definition_id, definition_version)
    REFERENCES tract.workflow_definitions (id, version);

-- +migrate Down

ALTER TABLE tract.workflow_runs
    DROP CONSTRAINT IF EXISTS workflow_runs_definition_version_fkey;

-- Collapsing back to one row per id keeps the newest version of each family.
DELETE FROM tract.workflow_definitions older
WHERE EXISTS (
    SELECT 1
    FROM tract.workflow_definitions newer
    WHERE newer.id = older.id
      AND newer.version > older.version
);

ALTER TABLE tract.workflow_definitions
    DROP CONSTRAINT IF EXISTS workflow_definitions_pkey;

ALTER TABLE tract.workflow_definitions
    ADD CONSTRAINT workflow_definitions_pkey PRIMARY KEY (id);

ALTER TABLE tract.workflow_runs
    ADD CONSTRAINT workflow_runs_definition_id_fkey
    FOREIGN KEY (definition_id) REFERENCES tract.workflow_definitions (id);
