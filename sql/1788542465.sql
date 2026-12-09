-- AlertCondition.Value is a float64 and is the human-readable threshold that
-- pairs with precision, but the column was a BIGINT: a monitor on "balance <
-- 100.50" failed at the database and surfaced as a 500. precise_value carries
-- the value the ledger actually compares against, so widening this column
-- changes no evaluation, it only stops rejecting thresholds the API accepts.

-- +migrate Up
ALTER TABLE tract.balance_monitors ALTER COLUMN value TYPE DOUBLE PRECISION;

-- +migrate Down
ALTER TABLE tract.balance_monitors ALTER COLUMN value TYPE BIGINT USING ROUND(value);
