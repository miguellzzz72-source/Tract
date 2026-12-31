-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Every list of ledgers, balances and identities is of one account, newest first. Without
-- these, a small account would read past everybody else's records to find its own.
-- CONCURRENTLY does not hold up writes, and needs notransaction.

-- +migrate Up notransaction

CREATE INDEX CONCURRENTLY IF NOT EXISTS ledgers_owner_created_idx  ON tract.ledgers (owner_id, created_at DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS balances_owner_created_idx ON tract.balances (owner_id, created_at DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS identity_owner_created_idx ON tract.identity (owner_id, created_at DESC);

-- +migrate Down notransaction

DROP INDEX CONCURRENTLY IF EXISTS tract.identity_owner_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS tract.balances_owner_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS tract.ledgers_owner_created_idx;
