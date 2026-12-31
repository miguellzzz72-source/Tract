-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Every list of transactions is of one account, newest first. See 1797800000.sql.

-- +migrate Up notransaction

CREATE INDEX CONCURRENTLY IF NOT EXISTS transactions_owner_created_idx ON tract.transactions (owner_id, created_at DESC);

-- +migrate Down notransaction

DROP INDEX CONCURRENTLY IF EXISTS tract.transactions_owner_created_idx;
