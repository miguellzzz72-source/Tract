-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Who each company is, and what it buys on top of its plan.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.billing_profiles (
    owner_id   TEXT PRIMARY KEY,
    company    TEXT        NOT NULL,
    country    TEXT        NOT NULL,
    tax_id     TEXT        NOT NULL,
    phone      TEXT        NOT NULL,
    segment    TEXT        NOT NULL DEFAULT '',
    customers  TEXT        NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL
);

ALTER TABLE tract.billing_recurrences
    ADD COLUMN IF NOT EXISTS extra_users INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS extra_connections INT NOT NULL DEFAULT 0;

ALTER TABLE tract.billing_subscriptions
    ADD COLUMN IF NOT EXISTS extra_users INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS extra_connections INT NOT NULL DEFAULT 0;

-- +migrate Down

ALTER TABLE tract.billing_subscriptions DROP COLUMN IF EXISTS extra_users, DROP COLUMN IF EXISTS extra_connections;
ALTER TABLE tract.billing_recurrences DROP COLUMN IF EXISTS extra_users, DROP COLUMN IF EXISTS extra_connections;
DROP TABLE IF EXISTS tract.billing_profiles;
