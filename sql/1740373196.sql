-- +migrate Up
CREATE TABLE IF NOT EXISTS tract.balance_snapshots
(
    id                      SERIAL PRIMARY KEY,
    balance_id              TEXT      NOT NULL REFERENCES tract.balances (balance_id),
    ledger_id              TEXT      NOT NULL REFERENCES tract.ledgers (ledger_id),
    balance                 BIGINT    NOT NULL,
    credit_balance         BIGINT    NOT NULL,
    debit_balance          BIGINT    NOT NULL,
    inflight_balance       BIGINT    NOT NULL,
    inflight_credit_balance BIGINT    NOT NULL,
    inflight_debit_balance  BIGINT    NOT NULL,
    currency               TEXT      NOT NULL,
    snapshot_time          TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at             TIMESTAMP NOT NULL,
    last_tx_id             TEXT,
    meta_data              JSONB
);

-- +migrate Up
CREATE INDEX idx_balance_snapshots_balance_id ON tract.balance_snapshots(balance_id);
CREATE INDEX idx_balance_snapshots_snapshot_time ON tract.balance_snapshots(snapshot_time);
CREATE INDEX idx_balance_snapshots_ledger_time ON tract.balance_snapshots(ledger_id, snapshot_time);

-- +migrate Down
DROP INDEX IF EXISTS tract.idx_balance_snapshots_ledger_time;
DROP INDEX IF EXISTS tract.idx_balance_snapshots_snapshot_time;
DROP INDEX IF EXISTS tract.idx_balance_snapshots_balance_id;
DROP TABLE IF EXISTS tract.balance_snapshots;