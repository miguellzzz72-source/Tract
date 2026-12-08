-- Licensed under the Apache License, Version 2.0.
--
-- Records which credential stood behind a decision.
--
-- Until now a resolution carried `resolved_by` and a close carried `closed_by`,
-- both typed by the caller. That is an attestation — a person declaring "I checked
-- this" — and it is worth keeping: it is the human's intent, and no credential can
-- express it.
--
-- What it is not is verifiable. Nothing stopped a caller from signing as somebody
-- else, and an auditor reading `resolved_by = 'Ana'` had no way to tell a claim
-- from a fact.
--
-- So both facts are recorded, and the record says which is which. `resolved_by`
-- stays the declaration; `resolved_by_key` is the API key that made the call, when
-- the deployment uses named keys. Empty means the caller authenticated with the
-- master key, which belongs to the operator and names nobody — that gap is now
-- visible in the row instead of hidden behind a plausible name.
--
-- The columns are nullable-free with an empty default so the migration does not
-- rewrite history: an old row simply has nothing to say about the credential, which
-- is the truth.

-- +migrate Up

ALTER TABLE tract.reconciliation_exceptions
    ADD COLUMN IF NOT EXISTS resolved_by_key TEXT NOT NULL DEFAULT '';

ALTER TABLE tract.reconciliation_closes
    ADD COLUMN IF NOT EXISTS closed_by_key TEXT NOT NULL DEFAULT '';

-- +migrate Down

ALTER TABLE tract.reconciliation_exceptions DROP COLUMN IF EXISTS resolved_by_key;
ALTER TABLE tract.reconciliation_closes DROP COLUMN IF EXISTS closed_by_key;
