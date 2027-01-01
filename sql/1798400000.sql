-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Where the systems of an account want to hear about it, and what was sent to them.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.account_webhooks (
    webhook_id    TEXT PRIMARY KEY,
    owner_id      TEXT        NOT NULL,
    url           TEXT        NOT NULL,
    description   TEXT        NOT NULL DEFAULT '',
    events        TEXT[]      NOT NULL,
    active        BOOLEAN     NOT NULL DEFAULT TRUE,
    -- The signing secret, sealed like the credentials of the sources.
    secret        TEXT        NOT NULL,
    gave_up_at    TIMESTAMPTZ,
    failing_since TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS account_webhooks_owner_idx ON tract.account_webhooks (owner_id);

CREATE TABLE IF NOT EXISTS tract.account_webhook_deliveries (
    seq         BIGINT GENERATED ALWAYS AS IDENTITY,
    delivery_id TEXT PRIMARY KEY,
    webhook_id  TEXT        NOT NULL REFERENCES tract.account_webhooks (webhook_id) ON DELETE CASCADE,
    event_id    TEXT        NOT NULL,
    event       TEXT        NOT NULL,
    status      TEXT        NOT NULL CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts    INTEGER     NOT NULL DEFAULT 0,
    response    INTEGER     NOT NULL DEFAULT 0,
    problem     TEXT        NOT NULL DEFAULT '',
    next_at     TIMESTAMPTZ,
    last_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL,
    -- TEXT and not JSONB: the signature is over these very bytes.
    payload     TEXT        NOT NULL
);
CREATE INDEX IF NOT EXISTS account_webhook_deliveries_list_idx ON tract.account_webhook_deliveries (webhook_id, seq DESC);
CREATE INDEX IF NOT EXISTS account_webhook_deliveries_pending_idx ON tract.account_webhook_deliveries (next_at) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS account_webhook_deliveries_created_idx ON tract.account_webhook_deliveries (created_at);

-- +migrate Down

DROP TABLE IF EXISTS tract.account_webhook_deliveries;
DROP TABLE IF EXISTS tract.account_webhooks;
