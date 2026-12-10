-- +migrate Up
CREATE INDEX IF NOT EXISTS idx_transactions_status ON tract.transactions (status);
CREATE INDEX IF NOT EXISTS idx_transactions_parent_transaction ON tract.transactions (parent_transaction);

-- +migrate Down
DROP INDEX IF EXISTS tract.idx_transactions_status;
DROP INDEX IF EXISTS tract.idx_transactions_parent_transaction;
