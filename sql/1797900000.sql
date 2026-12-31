-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Accounts write transactions of their own. A ledger says whose it is in its id, and the
-- server reads it from there: every balance names its ledger, so nothing else is looked up.

-- +migrate Up

-- Not valid, so that ledgers created before this are not checked.
ALTER TABLE tract.ledgers ADD CONSTRAINT ledgers_id_names_owner CHECK (
    COALESCE(substring(ledger_id FROM '^ldg_(acct_[^_]+)_'), 'default') = owner_id) NOT VALID;

-- +migrate Down

ALTER TABLE tract.ledgers DROP CONSTRAINT IF EXISTS ledgers_id_names_owner;
