-- +migrate Up
ALTER TABLE tract.balances ADD CONSTRAINT unique_indicator_currency UNIQUE (indicator, currency);

-- +migrate Down
ALTER TABLE tract.balances DROP CONSTRAINT IF EXISTS unique_indicator_currency;
