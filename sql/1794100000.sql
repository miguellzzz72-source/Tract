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
