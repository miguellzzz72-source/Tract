-- +migrate Up
ALTER TABLE tract.balances ADD COLUMN version INTEGER DEFAULT 1 NOT NULL;
