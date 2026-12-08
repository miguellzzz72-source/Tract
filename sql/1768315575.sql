-- Copyright 2024 Tract Finance Authors.
-- Copyright 2024-2026 Tract Finance Authors.
--
-- Licensed under the Apache License, Version 2.0 (the "License");
-- you may not use this file except in compliance with the License.
-- You may obtain a copy of the License at
--
--     http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing, software
-- distributed under the License is distributed on an "AS IS" BASIS,
-- WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
-- See the License for the specific language governing permissions and
-- limitations under the License.

-- +migrate Up

-- Transactions table indexes
CREATE INDEX IF NOT EXISTS tract_transactions_currency_created_at_idx ON tract.transactions (currency, created_at DESC);
CREATE INDEX IF NOT EXISTS tract_transactions_created_at_source_idx ON tract.transactions (created_at, source);
CREATE INDEX IF NOT EXISTS tract_transactions_created_at_destination_idx ON tract.transactions (created_at, destination);
CREATE INDEX IF NOT EXISTS tract_txn_created_at_not_queued_idx ON tract.transactions (created_at DESC) WHERE status <> 'QUEUED';
CREATE INDEX IF NOT EXISTS tract_txn_currency_created_at_desc_idx ON tract.transactions (currency, created_at DESC) INCLUDE (precision);
CREATE INDEX IF NOT EXISTS idx_transactions_status ON tract.transactions (status);
CREATE INDEX IF NOT EXISTS idx_transactions_currency ON tract.transactions (currency);
CREATE INDEX IF NOT EXISTS idx_transactions_source ON tract.transactions (source);
CREATE INDEX IF NOT EXISTS idx_transactions_destination ON tract.transactions (destination);
CREATE INDEX IF NOT EXISTS idx_transactions_parent_transaction ON tract.transactions (parent_transaction);
CREATE INDEX IF NOT EXISTS idx_transactions_meta_data ON tract.transactions USING gin (meta_data);

-- Balances table indexes
CREATE INDEX IF NOT EXISTS tract_balances_created_at_idx ON tract.balances (created_at DESC);
CREATE INDEX IF NOT EXISTS tract_balances_identity_id_idx ON tract.balances (identity_id);
CREATE INDEX IF NOT EXISTS tract_balances_ledger_id_idx ON tract.balances (ledger_id);
CREATE INDEX IF NOT EXISTS tract_balances_currency_identity_id_idx ON tract.balances (currency, identity_id);

-- Identity table indexes
CREATE INDEX IF NOT EXISTS tract_identity_created_at_idx ON tract.identity (created_at DESC);
CREATE INDEX IF NOT EXISTS tract_identity_country_created_at_idx ON tract.identity (country, created_at DESC);

-- Ledgers table indexes
CREATE INDEX IF NOT EXISTS tract_ledgers_created_at_idx ON tract.ledgers (created_at DESC);

-- +migrate Down

-- Drop transactions table indexes
DROP INDEX IF EXISTS tract.tract_transactions_currency_created_at_idx;
DROP INDEX IF EXISTS tract.tract_transactions_created_at_source_idx;
DROP INDEX IF EXISTS tract.tract_transactions_created_at_destination_idx;
DROP INDEX IF EXISTS tract.tract_txn_created_at_not_queued_idx;
DROP INDEX IF EXISTS tract.tract_txn_currency_created_at_desc_idx;
DROP INDEX IF EXISTS tract.idx_transactions_currency;
DROP INDEX IF EXISTS tract.idx_transactions_source;
DROP INDEX IF EXISTS tract.idx_transactions_destination;
DROP INDEX IF EXISTS tract.idx_transactions_meta_data;

-- Drop balances table indexes
DROP INDEX IF EXISTS tract.tract_balances_created_at_idx;
DROP INDEX IF EXISTS tract.tract_balances_identity_id_idx;
DROP INDEX IF EXISTS tract.tract_balances_ledger_id_idx;
DROP INDEX IF EXISTS tract.tract_balances_currency_identity_id_idx;

-- Drop identity table indexes
DROP INDEX IF EXISTS tract.tract_identity_created_at_idx;
DROP INDEX IF EXISTS tract.tract_identity_country_created_at_idx;

-- Drop ledgers table indexes
DROP INDEX IF EXISTS tract.tract_ledgers_created_at_idx;

