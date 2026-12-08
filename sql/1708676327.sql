-- Copyright 2024 Tract Finance Authors.
-- Copyright 2024-2026 Tract Finance Authors.
--
-- Licensed under the Apache License, Version 2.0 (the "License");
-- you may not use this file except in compliance with the License.
-- You may obtain a copy of the License at
--
--     http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing, software
-- distributed under the License is distributed on an "AS IS" BASIS,
-- WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
-- See the License for the specific language governing permissions and
-- limitations under the License.

-- +migrate Up
CREATE SCHEMA IF NOT EXISTS tract;

-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.ledgers
(
    id         SERIAL PRIMARY KEY,
    name       TEXT,
    ledger_id  TEXT      NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    meta_data  JSONB
);

-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.identity
(
    id                SERIAL PRIMARY KEY,
    identity_id       TEXT      NOT NULL UNIQUE,
    first_name        TEXT      NOT NULL,
    last_name         TEXT      NOT NULL,
    other_names       TEXT,
    gender            TEXT,
    dob               DATE,
    email_address     TEXT,
    phone_number      TEXT,
    nationality       TEXT,
    street            TEXT,
    country           TEXT,
    state             TEXT,
    organization_name TEXT,
    category          TEXT,
    identity_type     TEXT,
    post_code         TEXT,
    city              TEXT,
    created_at        TIMESTAMP NOT NULL DEFAULT NOW(),
    meta_data         JSONB
);

-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.balances
(
    id                  SERIAL PRIMARY KEY,
    balance_id          TEXT      NOT NULL UNIQUE,
    indicator           TEXT,
    balance             BIGINT    NOT NULL,
    credit_balance      BIGINT    NOT NULL,
    debit_balance       BIGINT    NOT NULL,
    currency            TEXT      NOT NULL,
    currency_multiplier BIGINT    NOT NULL,
    ledger_id           TEXT      NOT NULL REFERENCES tract.LEDGERS (ledger_id),
    identity_id         TEXT REFERENCES tract.IDENTITY (identity_id),
    created_at          TIMESTAMP NOT NULL DEFAULT NOW(),
    modification_ref    TEXT,
    meta_data           JSONB
);

-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.accounts
(
    id          SERIAL PRIMARY KEY,
    account_id  TEXT      NOT NULL UNIQUE,
    name        TEXT      NOT NULL,
    number      TEXT      NOT NULL UNIQUE,
    bank_name   TEXT      NOT NULL,
    currency    TEXT      NOT NULL,
    created_at  TIMESTAMP NOT NULL DEFAULT NOW(),
    ledger_id   TEXT      NOT NULL REFERENCES tract.LEDGERS (ledger_id),
    identity_id TEXT      NOT NULL REFERENCES tract.IDENTITY (identity_id),
    balance_id  TEXT      NOT NULL REFERENCES tract.BALANCES (balance_id),
    meta_data   JSONB
);

-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.balance_monitors
(
    id            SERIAL PRIMARY KEY,
    monitor_id    TEXT      NOT NULL UNIQUE,
    balance_id    TEXT      NOT NULL REFERENCES tract.BALANCES (balance_id),
    field         TEXT      NOT NULL CHECK (field IN ('debit_balance', 'credit_balance', 'balance')),
    operator      TEXT      NOT NULL CHECK (operator IN ('>', '<', '>=', '<=', '=')),
    value         BIGINT    NOT NULL,
    description   TEXT,
    call_back_url TEXT,
    created_at    TIMESTAMP NOT NULL DEFAULT NOW()
);

-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.transactions
(
    id             SERIAL PRIMARY KEY,
    transaction_id TEXT      NOT NULL UNIQUE,
    source         TEXT,
    destination    TEXT,
    description    TEXT,
    reference      TEXT,
    amount         BIGINT,
    currency       TEXT,
    status         TEXT,
    hash         TEXT,
    created_at     TIMESTAMP NOT NULL DEFAULT NOW(),
    scheduled_for  TIMESTAMP,
    meta_data      JSONB,
    CONSTRAINT fk_source_balance FOREIGN KEY (source) REFERENCES tract.balances (balance_id),
    CONSTRAINT fk_destination_balance FOREIGN KEY (destination) REFERENCES tract.balances (balance_id)
);

-- +migrate Up
CREATE INDEX idx_transactions_reference ON tract.transactions (reference);
CREATE INDEX idx_balances_indicator ON tract.balances (indicator);
CREATE UNIQUE INDEX idx_unique_indicator_on_non_nulls ON tract.balances (indicator) WHERE indicator IS NOT NULL;

-- +migrate Up
INSERT INTO tract.ledgers (name, ledger_id, created_at, meta_data)
VALUES ('General Ledger', 'general_ledger_id', NOW(), '{}')
ON CONFLICT (ledger_id) DO NOTHING;


-- +migrate Down
DROP INDEX IF EXISTS tract.idx_transactions_reference;
DROP INDEX IF EXISTS tract.idx_balances_indicator;
DROP TABLE IF EXISTS tract.transactions CASCADE;
DROP TABLE IF EXISTS tract.balance_monitors CASCADE;
DROP TABLE IF EXISTS tract.accounts CASCADE;
DROP TABLE IF EXISTS tract.balances CASCADE;
DROP TABLE IF EXISTS tract.identity CASCADE;
DROP TABLE IF EXISTS tract.ledgers CASCADE;
