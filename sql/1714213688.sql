-- +migrate Up
ALTER TABLE tract.transactions ADD COLUMN parent_transaction TEXT;

-- +migrate Down
ALTER TABLE tract.transactions  DROP COLUMN parent_transaction;