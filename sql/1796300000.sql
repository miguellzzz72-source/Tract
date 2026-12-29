-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Self-serve accounts. An account id is the billing owner: API keys,
-- subscriptions and usage rows reference it, so there is no separate user
-- table to keep in sync. Email is stored lowercased and unique.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.billing_accounts (
    account_id  TEXT PRIMARY KEY,
    email       TEXT NOT NULL,
    name        TEXT NOT NULL DEFAULT '',
    company     TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS billing_accounts_email_key
    ON tract.billing_accounts (email);

-- +migrate Down

DROP TABLE IF EXISTS tract.billing_accounts;
