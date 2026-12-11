-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Closes the webhook loop: a scheduled worker projects payment_webhook_events
-- into one state per provider resource. The read model never moves money; it
-- only says what the provider last told us about each object.
--
-- attempts/last_error give the projection a poison-event quarantine: an event
-- that always fails must eventually stop being retried, or oldest-first batches
-- would starve newer events forever.

-- +migrate Up

ALTER TABLE tract.payment_webhook_events
    ADD COLUMN IF NOT EXISTS attempts   INT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_error TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS tract.payment_states (
    provider    TEXT        NOT NULL,
    resource_id TEXT        NOT NULL,
    state       TEXT        NOT NULL,
    event_type  TEXT        NOT NULL,
    event_id    TEXT        NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, resource_id)
);

CREATE INDEX IF NOT EXISTS payment_states_updated_idx
    ON tract.payment_states (updated_at);

-- +migrate Down

DROP INDEX IF EXISTS tract.payment_states_updated_idx;
DROP TABLE IF EXISTS tract.payment_states;

ALTER TABLE tract.payment_webhook_events
    DROP COLUMN IF EXISTS last_error,
    DROP COLUMN IF EXISTS attempts;
