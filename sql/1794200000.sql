-- +migrate Up

ALTER TABLE tract.workflow_definitions
    DROP CONSTRAINT IF EXISTS workflow_definitions_name_version_key;

-- +migrate Down

-- Restoring the constraint can fail if duplicate names were created while it
-- was absent, which is exactly why it is being removed. The Down path is
-- therefore best-effort and leaves the table usable either way.
ALTER TABLE tract.workflow_definitions
    DROP CONSTRAINT IF EXISTS workflow_definitions_name_version_key;

ALTER TABLE tract.workflow_definitions
    ADD CONSTRAINT workflow_definitions_name_version_key
        UNIQUE (name, version);
