-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Which line of the operator's bank statement paid each charge.

-- +migrate Up

-- A fingerprint of the line, not the line. The same statement read twice, or two that
-- overlap, cannot pay two charges with one deposit.
ALTER TABLE tract.billing_charges ADD COLUMN IF NOT EXISTS bank_line TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS billing_charges_bank_line_key
    ON tract.billing_charges (bank_line) WHERE bank_line <> '';

-- +migrate Down

DROP INDEX IF EXISTS tract.billing_charges_bank_line_key;
ALTER TABLE tract.billing_charges DROP COLUMN IF EXISTS bank_line;
