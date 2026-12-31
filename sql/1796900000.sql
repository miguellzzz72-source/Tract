-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- The second factor of a sign-in: a code from an authenticator app, or a recovery code
-- when the phone is gone.

-- +migrate Up

-- factor_secret and factor_pending are sealed like provider credentials. The pending one
-- becomes the secret when the person proves that the app has it. factor_step is the last
-- 30-second step a code was accepted for, so that no code works twice.
ALTER TABLE tract.console_users
    ADD COLUMN IF NOT EXISTS factor_secret    TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS factor_pending   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS factor_step      BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS second_factor_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS tract.console_recovery_codes (
    user_id    TEXT NOT NULL REFERENCES tract.console_users (user_id) ON DELETE CASCADE,
    code_hash  TEXT NOT NULL,
    PRIMARY KEY (user_id, code_hash)
);

-- +migrate Down

DROP TABLE IF EXISTS tract.console_recovery_codes;
ALTER TABLE tract.console_users
    DROP COLUMN IF EXISTS second_factor_at,
    DROP COLUMN IF EXISTS factor_step,
    DROP COLUMN IF EXISTS factor_pending,
    DROP COLUMN IF EXISTS factor_secret;
