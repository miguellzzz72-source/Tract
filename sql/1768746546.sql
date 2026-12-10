-- +migrate Up

-- Add fund lineage tracking columns to balances table
ALTER TABLE tract.balances ADD COLUMN IF NOT EXISTS track_fund_lineage BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE tract.balances ADD COLUMN IF NOT EXISTS allocation_strategy TEXT NOT NULL DEFAULT 'FIFO';

-- Create lineage_mappings table to track relationships between main balances and shadow balances
CREATE TABLE IF NOT EXISTS tract.lineage_mappings (
    id SERIAL PRIMARY KEY,
    balance_id TEXT NOT NULL,
    provider TEXT NOT NULL,
    shadow_balance_id TEXT NOT NULL,
    aggregate_balance_id TEXT NOT NULL,
    identity_id TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(balance_id, provider)
);

-- Create indexes for efficient lookups
CREATE INDEX IF NOT EXISTS idx_lineage_mappings_balance_id ON tract.lineage_mappings(balance_id);
CREATE INDEX IF NOT EXISTS idx_lineage_mappings_shadow_balance_id ON tract.lineage_mappings(shadow_balance_id);
CREATE INDEX IF NOT EXISTS idx_lineage_mappings_provider ON tract.lineage_mappings(provider);

-- +migrate Down

-- Drop indexes
DROP INDEX IF EXISTS tract.idx_lineage_mappings_balance_id;
DROP INDEX IF EXISTS tract.idx_lineage_mappings_shadow_balance_id;
DROP INDEX IF EXISTS tract.idx_lineage_mappings_provider;

-- Drop lineage_mappings table
DROP TABLE IF EXISTS tract.lineage_mappings;

-- Remove columns from balances table
ALTER TABLE tract.balances DROP COLUMN IF EXISTS track_fund_lineage;
ALTER TABLE tract.balances DROP COLUMN IF EXISTS allocation_strategy;
