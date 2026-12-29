-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- People who sign in to the console with an email and a password, and the sessions
-- they hold. Every existing deployment starts with no user: the first one is created
-- with the master key.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.console_users (
    user_id       TEXT PRIMARY KEY,
    email         TEXT NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('owner', 'finance', 'viewer')),
    -- An owner that is neither form would act as the operator, because only the
    -- acct_ prefix tells an account apart from it.
    owner_id      TEXT NOT NULL DEFAULT 'default'
        CHECK (owner_id = 'default' OR owner_id LIKE 'acct\_%'),
    disabled_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS console_users_email_key
    ON tract.console_users (lower(email));
CREATE INDEX IF NOT EXISTS console_users_owner_idx
    ON tract.console_users (owner_id, created_at);

-- token_hash is the SHA-256 of the cookie. A copy of this table signs nobody in.
CREATE TABLE IF NOT EXISTS tract.console_sessions (
    token_hash  TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES tract.console_users (user_id) ON DELETE CASCADE,
    csrf_token  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS console_sessions_user_idx
    ON tract.console_sessions (user_id);
CREATE INDEX IF NOT EXISTS console_sessions_expires_idx
    ON tract.console_sessions (expires_at);

-- +migrate Down

DROP TABLE IF EXISTS tract.console_sessions;
DROP TABLE IF EXISTS tract.console_users;
