-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Adds the Mercado Pago and Pagar.me connectors to the reconciliation source
-- kinds. The Go validation accepts them; this CHECK constraint is what the
-- database enforces, and a kind missing here fails at insert with a 500 after
-- every in-memory test has passed.

-- +migrate Up

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push', 'abacatepay', 'stripe', 'mercadopago', 'pagarme'));

-- +migrate Down

ALTER TABLE tract.reconciliation_sources
    DROP CONSTRAINT IF EXISTS reconciliation_sources_kind_check;

ALTER TABLE tract.reconciliation_sources
    ADD CONSTRAINT reconciliation_sources_kind_check
        CHECK (kind IN ('file', 'http', 'push', 'abacatepay', 'stripe'));
