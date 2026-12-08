-- Licensed under the Apache License, Version 2.0.
--
-- Automatic reconciliation: one row per provider webhook delivery.
--
-- The provider retries a delivery up to seven times over eighteen hours, and it
-- repeats the same id on every retry. Without a record of what has already been
-- handled, each retry would trigger another pull — which is survivable, because
-- the pull is idempotent, but it turns one event into seven pulls of the same
-- window and makes the log unreadable.
--
-- The id is the primary key rather than a unique index on a surrogate: the
-- provider's identifier is the thing being deduplicated, and making it the key
-- means the database enforces the rule instead of a check that a future code path
-- could forget.
--
-- A manual resend arrives with a NEW id, so this table cannot deduplicate it.
-- That case is covered by the pull's own idempotency, which is keyed on the
-- statement's transaction id — two different mechanisms for two different
-- problems, and both are needed.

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
