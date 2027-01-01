-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- The assistants, like Claude or ChatGPT, that people let read their account. Codes and tokens
-- are kept as hashes, and go with the connection, which goes with the person.

-- +migrate Up

CREATE TABLE IF NOT EXISTS tract.console_assistants (
    assistant_id TEXT PRIMARY KEY,
    user_id      TEXT        NOT NULL REFERENCES tract.console_users (user_id) ON DELETE CASCADE,
    client_id    TEXT        NOT NULL,
    client_name  TEXT        NOT NULL,
    via_sso      BOOLEAN     NOT NULL DEFAULT FALSE,
    connected_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS console_assistants_user_idx ON tract.console_assistants (user_id);

CREATE TABLE IF NOT EXISTS tract.console_assistant_secrets (
    secret_hash  TEXT PRIMARY KEY,
    assistant_id TEXT        NOT NULL REFERENCES tract.console_assistants (assistant_id) ON DELETE CASCADE,
    kind         TEXT        NOT NULL CHECK (kind IN ('code', 'access', 'refresh')),
    redirect_uri TEXT        NOT NULL DEFAULT '',
    challenge    TEXT        NOT NULL DEFAULT '',
    expires_at   TIMESTAMPTZ NOT NULL,
    spent_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS console_assistant_secrets_assistant_idx ON tract.console_assistant_secrets (assistant_id);

-- +migrate Down

DROP TABLE IF EXISTS tract.console_assistant_secrets;
DROP TABLE IF EXISTS tract.console_assistants;
