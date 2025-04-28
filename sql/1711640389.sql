-- +migrate Up
ALTER TABLE tract.balances ADD COLUMN version INTEGER DEFAULT 1 NOT NULL;

-- +migrate Down
ALTER TABLE tract.balances DROP COLUMN IF EXISTS version;
