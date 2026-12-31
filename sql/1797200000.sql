-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Payments that moved no money yet: waiting, overdue, on their way, or refused.

-- +migrate Up

-- Each pull replaces every row of its source, so a charge that was cancelled goes away by
-- not being there. as_of is when the provider said so. Once a payment has lines in the
-- statement, they are what counts.
CREATE TABLE IF NOT EXISTS tract.reconciliation_open_payments (
    source_id    TEXT        NOT NULL REFERENCES tract.reconciliation_sources (id) ON DELETE CASCADE,
    payment_id   TEXT        NOT NULL,
    currency     TEXT        NOT NULL,
    precision    INTEGER     NOT NULL,
    owner_id     TEXT        NOT NULL,
    status       TEXT        NOT NULL CHECK (status IN ('pending', 'overdue', 'receivable', 'failed')),
    amount_minor BIGINT      NOT NULL,
    reference    TEXT        NOT NULL DEFAULT '',
    description  TEXT        NOT NULL DEFAULT '',
    method       TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL,
    due_at       TIMESTAMPTZ,
    as_of        TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (source_id, payment_id, currency, precision)
);

CREATE INDEX IF NOT EXISTS reconciliation_open_payments_owner_idx
    ON tract.reconciliation_open_payments (owner_id, source_id);

-- +migrate Down

DROP TABLE IF EXISTS tract.reconciliation_open_payments;
