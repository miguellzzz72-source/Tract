-- Licensed under the Apache License, Version 2.0.
--
-- Allows the abacatepay source kind.
--
-- The kind was added to the Go validation and the connector when the provider
-- adapter was written, but not to the database constraint that had been created
-- three migrations earlier. Nothing caught it: the tests use the in-memory store,
-- which has no constraints, and the local database predated the check.
--
-- The end-to-end run on a fresh database caught it on the first attempt, as a 500
-- when creating a provider source — which is to say, as the onboarding failing for
-- every new customer while every test was green.
--
-- The constraint is dropped and recreated rather than widened in place: Postgres
-- has no ALTER for a check expression, and naming it explicitly is what lets this
-- migration replace exactly the one it means to.

-- +migrate Up

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push', 'abacatepay'));

-- +migrate Down

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

-- A row of a kind the old constraint rejects would make the rollback fail halfway,
-- so the down migration refuses to run rather than leaving the table without a
-- constraint at all.
ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push'));
