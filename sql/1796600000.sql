-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Who created an API key in the console. Their keys are revoked when that person is
-- deactivated, stops being an owner or gets a new password from somebody else. NULL is a
-- key created with the master key, with another key or by a signup.

-- +migrate Up

ALTER TABLE tract.api_keys ADD COLUMN IF NOT EXISTS created_by TEXT;

CREATE INDEX IF NOT EXISTS idx_api_keys_created_by
    ON tract.api_keys (created_by) WHERE created_by IS NOT NULL;

-- +migrate Down

DROP INDEX IF EXISTS tract.idx_api_keys_created_by;
ALTER TABLE tract.api_keys DROP COLUMN IF EXISTS created_by;
