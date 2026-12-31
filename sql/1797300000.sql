-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Corporate sign-in: each account may let its people in through its own OpenID Connect
-- provider, for the email domain it proved to own.

-- +migrate Up

-- client_secret is sealed like the provider credentials. A domain counts only once a DNS
-- record proved it, and then for one account: that is what sends a person to a provider.
CREATE TABLE IF NOT EXISTS tract.console_sso (
    owner_id           TEXT PRIMARY KEY,
    issuer             TEXT        NOT NULL,
    client_id          TEXT        NOT NULL,
    client_secret      TEXT        NOT NULL,
    domain             TEXT        NOT NULL,
    domain_token       TEXT        NOT NULL,
    domain_verified_at TIMESTAMPTZ,
    -- What somebody nobody registered becomes on their first sign-in. Empty lets in only
    -- who is registered. It is never owner.
    default_role       TEXT        NOT NULL DEFAULT '' CHECK (default_role IN ('', 'finance', 'viewer')),
    required           BOOLEAN     NOT NULL DEFAULT FALSE,
    tested_at          TIMESTAMPTZ,
    revision           BIGINT      NOT NULL DEFAULT 1,
    created_at         TIMESTAMPTZ NOT NULL,
    updated_at         TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS console_sso_domain_key
    ON tract.console_sso (domain) WHERE domain_verified_at IS NOT NULL;

-- The provider's own identifier for a person. The email only finds them the first time:
-- it can change, and be given to somebody else.
CREATE TABLE IF NOT EXISTS tract.console_sso_identities (
    owner_id   TEXT        NOT NULL REFERENCES tract.console_sso (owner_id) ON DELETE CASCADE,
    subject    TEXT        NOT NULL,
    user_id    TEXT        NOT NULL UNIQUE REFERENCES tract.console_users (user_id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (owner_id, subject)
);

-- Sign-ins that left for the provider and did not come back yet.
CREATE TABLE IF NOT EXISTS tract.console_sso_logins (
    state_hash   TEXT PRIMARY KEY,
    browser_hash TEXT        NOT NULL,
    owner_id     TEXT        NOT NULL REFERENCES tract.console_sso (owner_id) ON DELETE CASCADE,
    nonce        TEXT        NOT NULL,
    verifier     TEXT        NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS console_sso_logins_expires_idx ON tract.console_sso_logins (expires_at);

ALTER TABLE tract.console_sessions ADD COLUMN IF NOT EXISTS via_sso BOOLEAN NOT NULL DEFAULT FALSE;

-- +migrate Down

ALTER TABLE tract.console_sessions DROP COLUMN IF EXISTS via_sso;
DROP TABLE IF EXISTS tract.console_sso_logins;
DROP TABLE IF EXISTS tract.console_sso_identities;
DROP TABLE IF EXISTS tract.console_sso;
