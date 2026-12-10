-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.reconciliation_webhook_events (
    id          TEXT        PRIMARY KEY,
    source_id   TEXT        NOT NULL,
    event       TEXT        NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Listing what a source received is the first thing anyone does when a payment
-- "did not arrive": it distinguishes "the provider never called" from "we ignored
-- it".
CREATE INDEX IF NOT EXISTS reconciliation_webhook_events_source_idx
    ON tract.reconciliation_webhook_events (source_id, received_at DESC);

-- Housekeeping. Eighteen hours of retries is the longest the provider needs a
-- row; keeping a month makes an incident investigation possible without keeping
-- the table forever.
CREATE INDEX IF NOT EXISTS reconciliation_webhook_events_received_idx
    ON tract.reconciliation_webhook_events (received_at);

-- +migrate Down

DROP INDEX IF EXISTS tract.reconciliation_webhook_events_received_idx;
DROP INDEX IF EXISTS tract.reconciliation_webhook_events_source_idx;
DROP TABLE IF EXISTS tract.reconciliation_webhook_events;
