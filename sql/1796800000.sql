-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Links sent by email: to confirm an address, and to choose a new password. An address
-- is confirmed by whoever opens either kind of link.

-- +migrate Up

ALTER TABLE tract.console_users
    ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ;

-- token_hash is the SHA-256 of what the link carries. A copy of this table opens nothing.
CREATE TABLE IF NOT EXISTS tract.console_links (
    token_hash  TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES tract.console_users (user_id) ON DELETE CASCADE,
    purpose     TEXT NOT NULL CHECK (purpose IN ('reset', 'verify')),
    expires_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS console_links_user_idx
    ON tract.console_links (user_id, purpose);
CREATE INDEX IF NOT EXISTS console_links_expires_idx
    ON tract.console_links (expires_at);

-- +migrate Down

DROP TABLE IF EXISTS tract.console_links;
ALTER TABLE tract.console_users DROP COLUMN IF EXISTS verified_at;
