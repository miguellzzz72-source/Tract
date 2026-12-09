-- +migrate Up
ALTER TABLE tract.balance_monitors ADD COLUMN precision FLOAT;
ALTER TABLE tract.balance_monitors ADD COLUMN precise_value BIGINT;

-- +migrate Down
ALTER TABLE tract.balance_monitors  DROP COLUMN precision;
ALTER TABLE tract.balance_monitors  DROP COLUMN precise_value;