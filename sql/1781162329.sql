-- The chainer's scan index covers all rows until they are sealed, so build it
-- CONCURRENTLY (requires notransaction) to avoid locking the transactions table
-- on large installs. In steady state it holds only the last few seconds of
-- rows, so the poll query never degrades as the table grows.

-- +migrate Up notransaction
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_transactions_unchained
    ON tract.transactions (id) WHERE chain_seq IS NULL;

-- +migrate Down notransaction
DROP INDEX CONCURRENTLY IF EXISTS tract.idx_transactions_unchained;
