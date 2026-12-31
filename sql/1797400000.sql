-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Plans sold by Pix straight to the operator's key: who is charged, and each charge.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.billing_recurrences (
    recurrence_id TEXT PRIMARY KEY,
    owner_id      TEXT        NOT NULL,
    plan_id       TEXT        NOT NULL,
    interval      TEXT        NOT NULL,
    amount_cents  BIGINT      NOT NULL CHECK (amount_cents > 0),
    payer_name    TEXT        NOT NULL,
    payer_email   TEXT        NOT NULL,
    first_due     TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL,
    ended_at      TIMESTAMPTZ
);

-- One at a time, or somebody who clicks twice pays twice.
CREATE UNIQUE INDEX IF NOT EXISTS billing_recurrences_open_key
    ON tract.billing_recurrences (owner_id) WHERE ended_at IS NULL;

-- charge_id goes inside the Pix code. claimed_at is when the customer said they paid, and
-- settled_by who in the operator's account confirmed it.
CREATE TABLE IF NOT EXISTS tract.billing_charges (
    charge_id     TEXT PRIMARY KEY,
    recurrence_id TEXT        NOT NULL REFERENCES tract.billing_recurrences (recurrence_id) ON DELETE CASCADE,
    due           TIMESTAMPTZ NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'paid', 'returned')),
    claimed_at    TIMESTAMPTZ,
    settled_at    TIMESTAMPTZ,
    settled_by    TEXT        NOT NULL DEFAULT '',
    reminded_at   TIMESTAMPTZ,
    UNIQUE (recurrence_id, due)
);

-- +migrate Down

DROP TABLE IF EXISTS tract.billing_charges;
DROP TABLE IF EXISTS tract.billing_recurrences;
