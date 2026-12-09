-- +migrate Up
ALTER TABLE tract.transactions ALTER COLUMN amount TYPE FLOAT USING amount::FLOAT;
ALTER TABLE tract.transactions ADD COLUMN precise_amount BIGINT;
ALTER TABLE tract.transactions ADD COLUMN precision BIGINT DEFAULT 1;
ALTER TABLE tract.transactions ADD COLUMN rate BIGINT DEFAULT 1;


-- +migrate Up
DROP INDEX IF EXISTS tract.idx_unique_indicator_on_non_nulls;


-- +migrate Down
ALTER TABLE tract.transactions ALTER COLUMN amount TYPE BIGINT USING amount::BIGINT;
ALTER TABLE tract.transactions  DROP COLUMN precise_amount;
ALTER TABLE tract.transactions  DROP COLUMN precision;
ALTER TABLE tract.transactions  DROP COLUMN rate;


