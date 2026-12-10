-- +migrate Up
ALTER TABLE tract.external_transactions ALTER COLUMN currency TYPE TEXT;
ALTER TABLE tract.external_transactions ALTER COLUMN amount TYPE NUMERIC;

-- +migrate Down
ALTER TABLE tract.external_transactions ALTER COLUMN currency TYPE VARCHAR(3);
ALTER TABLE tract.external_transactions ALTER COLUMN amount TYPE NUMERIC(12, 2);

