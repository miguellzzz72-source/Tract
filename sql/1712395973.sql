-- +migrate Up
ALTER TABLE tract.balances ADD COLUMN inflight_balance BIGINT DEFAULT 0 NOT NULL;;
ALTER TABLE tract.balances ADD COLUMN inflight_credit_balance BIGINT DEFAULT 0 NOT NULL;
ALTER TABLE tract.balances ADD COLUMN inflight_debit_balance BIGINT DEFAULT 0 NOT NULL;

-- +migrate Down
ALTER TABLE tract.balances DROP COLUMN IF EXISTS inflight_balance;
ALTER TABLE tract.balances DROP COLUMN IF EXISTS inflight_credit_balance;
ALTER TABLE tract.balances DROP COLUMN IF EXISTS inflight_debit_balance;
