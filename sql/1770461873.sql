-- +migrate Up
-- Add key_prefix column for efficient lookup with bcrypt hashing
ALTER TABLE tract.api_keys ADD COLUMN IF NOT EXISTS key_prefix VARCHAR(16);

-- Create index on key_prefix for efficient lookup
CREATE INDEX IF NOT EXISTS idx_api_keys_key_prefix ON tract.api_keys(key_prefix);

-- +migrate Down
DROP INDEX IF EXISTS idx_api_keys_key_prefix;
ALTER TABLE tract.api_keys DROP COLUMN IF EXISTS key_prefix;
