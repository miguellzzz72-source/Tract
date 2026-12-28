-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Commercial layer: subscriptions, monthly usage counters and webhook
-- idempotency for the hosted billing module. One row per account; an account
-- with no row is on the free plan rather than "missing data".

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.billing_subscriptions (
    owner_id              TEXT PRIMARY KEY,
    subscription_id       TEXT NOT NULL,
    plan_id               TEXT NOT NULL,
    interval              TEXT NOT NULL,
    status                TEXT NOT NULL,
    provider              TEXT NOT NULL DEFAULT '',
    provider_ref          TEXT NOT NULL DEFAULT '',
    trial_ends_at         TIMESTAMPTZ,
    current_period_start  TIMESTAMPTZ,
    current_period_end    TIMESTAMPTZ,
    cancel_at_period_end  BOOLEAN NOT NULL DEFAULT FALSE,
    manage_url            TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS tract.billing_usage (
    owner_id   TEXT NOT NULL,
    period     TEXT NOT NULL,
    lines      BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (owner_id, period)
);

CREATE TABLE IF NOT EXISTS tract.billing_webhook_events (
    provider    TEXT NOT NULL,
    event_id    TEXT NOT NULL,
    event_type  TEXT NOT NULL DEFAULT '',
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (provider, event_id)
);

-- +migrate Down

DROP TABLE IF EXISTS tract.billing_webhook_events;
DROP TABLE IF EXISTS tract.billing_usage;
DROP TABLE IF EXISTS tract.billing_subscriptions;
