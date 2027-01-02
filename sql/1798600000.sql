-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- The phones and browsers where people take the notice of the day.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.console_devices (
    device_id     TEXT PRIMARY KEY,
    user_id       TEXT        NOT NULL REFERENCES tract.console_users (user_id) ON DELETE CASCADE,
    owner_id      TEXT        NOT NULL,
    name          TEXT        NOT NULL,
    show_money    BOOLEAN     NOT NULL,
    -- One browser is one row, whoever uses it. The address itself is sealed, and so is the secret.
    endpoint_hash TEXT        NOT NULL UNIQUE,
    endpoint      TEXT        NOT NULL,
    browser_key   TEXT        NOT NULL,
    secret        TEXT        NOT NULL,
    last_day      TEXT        NOT NULL DEFAULT '',
    last_sent_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS console_devices_user_idx ON tract.console_devices (user_id);
CREATE INDEX IF NOT EXISTS console_devices_owner_idx ON tract.console_devices (owner_id, last_day);

-- What signs the notices of this deployment, sealed. The devices only take them from it.
CREATE TABLE IF NOT EXISTS tract.console_notice_key (
    only_one    BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (only_one),
    private_key TEXT NOT NULL
);

-- +migrate Down

DROP TABLE IF EXISTS tract.console_notice_key;
DROP TABLE IF EXISTS tract.console_devices;
