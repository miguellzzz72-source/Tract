-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.api_keys (
   id         SERIAL PRIMARY KEY,
   api_key_id TEXT NOT NULL UNIQUE,
   key        TEXT NOT NULL UNIQUE,
   name       TEXT NOT NULL,
   owner_id   TEXT NOT NULL,
   scopes     TEXT[] NOT NULL DEFAULT '{}',
   expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
   created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
   last_used_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
   is_revoked BOOLEAN NOT NULL DEFAULT FALSE,
   revoked_at TIMESTAMP WITH TIME ZONE
);

-- +migrate Up
CREATE INDEX IF NOT EXISTS idx_api_keys_owner_id ON tract.api_keys(owner_id);
CREATE INDEX IF NOT EXISTS idx_api_keys_key ON tract.api_keys(key);

-- +migrate Down
DROP TABLE IF EXISTS tract.api_keys;
DROP INDEX IF EXISTS idx_api_keys_owner_id;
DROP INDEX IF EXISTS idx_api_keys_key;