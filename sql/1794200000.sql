-- Licensed under the Apache License, Version 2.0.
--
-- Drop UNIQUE (name, version) from workflow_definitions.
--
-- The constraint was incoherent with the identity model the engine actually
-- uses. A workflow is identified by id; name is the label a human reads in the
-- studio and in the CLI. Uniqueness on (name, version) enforced neither
-- reading: it forbade two unrelated workflows from both being called "payment"
-- at v1, while happily allowing two different families to use the same name at
-- different versions. Nothing in the code looks a workflow up by name — the CLI
-- mints a fresh wfd_ id when a file omits one — so the constraint could only
-- ever reject a legitimate create, and it did so as a 500 because no handler
-- mapped the unique violation to a client error.
--
-- Dropping it does not weaken any invariant: identity is still PRIMARY KEY
-- (id, version), and published versions are still immutable via the guarded
-- UPDATE in SaveDefinition.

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
