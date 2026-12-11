-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Durable handoff for payment provider webhooks. The receiver answers 202 before
-- projecting anything, so the event must survive a crash between "accepted" and
-- "done". Automatic retries of one delivery share (provider, event_id); a manual
-- resend carries a new id, so the projection consumer must be idempotent per
-- (resource, state), not per event.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.payment_webhook_events (
    provider     TEXT        NOT NULL,
    event_id     TEXT        NOT NULL,
    event_type   TEXT        NOT NULL,
    state        TEXT        NOT NULL,
    recognized   BOOLEAN     NOT NULL DEFAULT false,
    resource_ids JSONB       NOT NULL DEFAULT '[]'::jsonb,
    raw          JSONB,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    PRIMARY KEY (provider, event_id)
);

-- Age-out and incident lookup.
CREATE INDEX IF NOT EXISTS payment_webhook_events_received_idx
    ON tract.payment_webhook_events (received_at);

-- What a future projection consumer scans: events not yet processed, oldest first.
CREATE INDEX IF NOT EXISTS payment_webhook_events_pending_idx
    ON tract.payment_webhook_events (processed_at, received_at);

-- +migrate Down

DROP INDEX IF EXISTS tract.payment_webhook_events_pending_idx;
DROP INDEX IF EXISTS tract.payment_webhook_events_received_idx;
DROP TABLE IF EXISTS tract.payment_webhook_events;
