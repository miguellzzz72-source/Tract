-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Splits reconciliation data by account. Every row that exists today belongs to
-- 'default', the only account a self-hosted deployment has, so nothing changes
-- for it. Accounts created by the self-serve signup own their rows by account id.

-- +migrate Up

ALTER TABLE tract.reconciliation_sources          ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_ingests          ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_records          ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_candidates       ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_runs             ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_pairs            ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_exceptions       ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_adjustment_rules ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_adjustment_drafts ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_closes           ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.reconciliation_webhook_events   ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';

-- Two accounts can both have an order PED-1. The row id is derived from the import
-- label and that same external id, so it repeats across accounts too and the
-- primary key needs the owner as much as the unique constraint does.
ALTER TABLE tract.reconciliation_candidates
    DROP CONSTRAINT IF EXISTS reconciliation_candidates_external_id_key;
ALTER TABLE tract.reconciliation_candidates
    ADD CONSTRAINT reconciliation_candidates_owner_external_id_key UNIQUE (owner_id, external_id);
ALTER TABLE tract.reconciliation_candidates
    DROP CONSTRAINT IF EXISTS reconciliation_candidates_pkey;
ALTER TABLE tract.reconciliation_candidates
    ADD CONSTRAINT reconciliation_candidates_pkey PRIMARY KEY (owner_id, id);

-- An event id is the provider's, not ours: the same one arriving at two sources is
-- two deliveries. A source has one owner, so this also separates accounts.
ALTER TABLE tract.reconciliation_webhook_events
    DROP CONSTRAINT IF EXISTS reconciliation_webhook_events_pkey;
ALTER TABLE tract.reconciliation_webhook_events
    ADD CONSTRAINT reconciliation_webhook_events_pkey PRIMARY KEY (source_id, id);

CREATE INDEX IF NOT EXISTS reconciliation_sources_owner_idx
    ON tract.reconciliation_sources (owner_id, name);
CREATE INDEX IF NOT EXISTS reconciliation_ingests_owner_idx
    ON tract.reconciliation_ingests (owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS reconciliation_runs_owner_idx
    ON tract.reconciliation_runs (owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS reconciliation_adjustment_rules_owner_idx
    ON tract.reconciliation_adjustment_rules (owner_id, name);
CREATE INDEX IF NOT EXISTS reconciliation_closes_owner_idx
    ON tract.reconciliation_closes (owner_id, closed_at DESC);
CREATE INDEX IF NOT EXISTS reconciliation_webhook_events_owner_idx
    ON tract.reconciliation_webhook_events (owner_id, received_at);
CREATE INDEX IF NOT EXISTS reconciliation_candidates_owner_window_idx
    ON tract.reconciliation_candidates (owner_id, currency, occurred_at);
DROP INDEX IF EXISTS tract.reconciliation_candidates_window_idx;

-- +migrate Down

-- Dropping the column would hand every account's rows to whoever reads the table
-- next, so the rollback refuses while any account other than 'default' has data.
-- +migrate StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM tract.reconciliation_sources WHERE owner_id <> 'default')
        OR EXISTS (SELECT 1 FROM tract.reconciliation_candidates WHERE owner_id <> 'default')
        OR EXISTS (SELECT 1 FROM tract.reconciliation_adjustment_rules WHERE owner_id <> 'default')
        OR EXISTS (SELECT 1 FROM tract.reconciliation_closes WHERE owner_id <> 'default')
        OR EXISTS (SELECT 1 FROM tract.reconciliation_webhook_events WHERE owner_id <> 'default') THEN
        RAISE EXCEPTION 'reconciliation data of other accounts exists; export or delete it before rolling back account isolation';
    END IF;
END;
$$;
-- +migrate StatementEnd

CREATE INDEX IF NOT EXISTS reconciliation_candidates_window_idx
    ON tract.reconciliation_candidates (currency, occurred_at);
DROP INDEX IF EXISTS tract.reconciliation_candidates_owner_window_idx;
DROP INDEX IF EXISTS tract.reconciliation_webhook_events_owner_idx;
DROP INDEX IF EXISTS tract.reconciliation_closes_owner_idx;
DROP INDEX IF EXISTS tract.reconciliation_adjustment_rules_owner_idx;
DROP INDEX IF EXISTS tract.reconciliation_runs_owner_idx;
DROP INDEX IF EXISTS tract.reconciliation_ingests_owner_idx;
DROP INDEX IF EXISTS tract.reconciliation_sources_owner_idx;

-- The old key allows an event id once. Keep the first delivery of each.
DELETE FROM tract.reconciliation_webhook_events e
    USING tract.reconciliation_webhook_events other
    WHERE e.id = other.id
      AND (other.received_at, other.source_id) < (e.received_at, e.source_id);
ALTER TABLE tract.reconciliation_webhook_events
    DROP CONSTRAINT IF EXISTS reconciliation_webhook_events_pkey;
ALTER TABLE tract.reconciliation_webhook_events
    ADD CONSTRAINT reconciliation_webhook_events_pkey PRIMARY KEY (id);

ALTER TABLE tract.reconciliation_candidates
    DROP CONSTRAINT IF EXISTS reconciliation_candidates_pkey;
ALTER TABLE tract.reconciliation_candidates
    ADD CONSTRAINT reconciliation_candidates_pkey PRIMARY KEY (id);
ALTER TABLE tract.reconciliation_candidates
    DROP CONSTRAINT IF EXISTS reconciliation_candidates_owner_external_id_key;
ALTER TABLE tract.reconciliation_candidates
    ADD CONSTRAINT reconciliation_candidates_external_id_key UNIQUE (external_id);

ALTER TABLE tract.reconciliation_webhook_events   DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_closes           DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_adjustment_drafts DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_adjustment_rules DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_exceptions       DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_pairs            DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_runs             DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_candidates       DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_records          DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_ingests          DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.reconciliation_sources          DROP COLUMN IF EXISTS owner_id;
