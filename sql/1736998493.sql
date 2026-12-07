-- +migrate Up
ALTER TABLE tract.transactions ALTER COLUMN rate TYPE FLOAT;

-- +migrate Down
ALTER TABLE tract.transactions ALTER COLUMN rate TYPE BIGINT;
