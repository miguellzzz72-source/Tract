# Tract

A double-entry ledger engine for teams that need money movement to be correct, auditable, and boring.

Tract is a headless service: it exposes an HTTP API and a background worker, and stores every financial fact in PostgreSQL. There is no UI. You bring the product; Tract keeps the books.

---

## What Tract is, and what it is not

**It is** the system of record for balances and value movement. It enforces double-entry invariants, serializes concurrent writes, and keeps an immutable history of what happened.

**It is not** a payment processor. Tract does not talk to banks, card networks, or PSPs. It records intent and state; something else moves the money.

**It is not** a database. It runs on PostgreSQL and uses it directly — your data stays queryable with SQL, your existing backup and HA tooling keep working.

---

## Guarantees

These are the properties the engine defends, not features layered on top.

| Guarantee | How it is enforced |
|---|---|
| Money is never a float | `big.Int` amounts plus an explicit `precision`, end to end |
| A transfer either fully applies or does not apply | Transaction, balance updates, and lineage outbox in one SQL transaction |
| Concurrent writes cannot interleave | Distributed lock with lexicographic key ordering, plus optimistic locking on a `version` column |
| History cannot be rewritten | PostgreSQL trigger rejects updates to transaction data |
| Tampering is detectable | Optional SHA-256 hash chain, verifiable offline with `tract verify-chain` |
| Retries cannot double-charge | `reference` is unique; a replay returns `409 TXN_DUPLICATE_REFERENCE` |
| Every balance always sums to zero | Double-entry postings, verified by the test suite |

Transaction lifecycle:

```
QUEUED ──► APPLIED ──► VOID
   │           ▲
   └─► REJECTED│
INFLIGHT ──► COMMIT
SCHEDULED ──► (applies at scheduled time)
```

`INFLIGHT` is authorization semantics: value is held, then committed or voided — the same shape as a card pre-authorization.

---

## Quick start (Docker)

```bash
git clone https://github.com/miguellzzz72-source/tract.git
cd tract
docker compose -f docker-compose.dev.yaml up -d
```

This builds the image locally, starts PostgreSQL, Redis, the API server, and the worker, and applies migrations.

```bash
curl http://127.0.0.1:5001/health
# {"status":"UP"}
```

Queue dashboard: http://127.0.0.1:5004/monitoring
Traces (Jaeger): http://127.0.0.1:16686

To stop: `docker compose -f docker-compose.dev.yaml down`

---

## First transaction

Create a ledger and two balances:

```bash
curl -s -X POST http://127.0.0.1:5001/ledgers \
  -H 'Content-Type: application/json' \
  -d '{"name":"demo"}'
# {"ledger_id":"ldg_..."}

curl -s -X POST http://127.0.0.1:5001/balances \
  -H 'Content-Type: application/json' \
  -d '{"ledger_id":"ldg_...","currency":"USD","precision":100}'
# {"balance_id":"bln_alice", ...}

curl -s -X POST http://127.0.0.1:5001/balances \
  -H 'Content-Type: application/json' \
  -d '{"ledger_id":"ldg_...","currency":"USD","precision":100}'
# {"balance_id":"bln_bob", ...}
```

Fund the first balance from an external counterparty. Tract has no magic `@World` account — you model the outside world as a balance that goes negative, which keeps the ledger balanced:

```bash
curl -s -X POST http://127.0.0.1:5001/transactions \
  -H 'Content-Type: application/json' \
  -d '{
    "amount": 100,
    "precision": 100,
    "currency": "USD",
    "source": "bln_external",
    "destination": "bln_alice",
    "reference": "funding-001",
    "allow_overdraft": true,
    "skip_queue": true
  }'
```

Then move value between accounts:

```bash
curl -s -X POST http://127.0.0.1:5001/transactions \
  -H 'Content-Type: application/json' \
  -d '{
    "amount": 25,
    "precision": 100,
    "currency": "USD",
    "source": "bln_alice",
    "destination": "bln_bob",
    "reference": "transfer-001",
    "skip_queue": true
  }'
```

Check the result:

```bash
curl -s http://127.0.0.1:5001/balances/bln_alice
```

`amount` is the value in major currency units; `precision` is the number of minor-unit subdivisions (`100` = cents). With `"skip_queue": true` the transaction is applied synchronously and the response already says `APPLIED`. Without it, the API returns `QUEUED` and the worker applies it — the parent record stays `QUEUED` while an internal `_q` record carries the applied state.

---

## Configuration

Tract reads `./tract.json` by default (`--config` to change it). Every field also has a `TRACT_*` environment variable.

```json
{
  "project_name": "Tract",
  "data_source": { "dns": "postgres://user:pass@127.0.0.1:5432/tract?sslmode=disable" },
  "redis": { "dns": "127.0.0.1:6379" },
  "server": {
    "port": "5001",
    "secure": true,
    "secret_key": "change-me",
    "metrics_bearer_token": "change-me-too"
  },
  "transaction": {
    "hash_chain": { "enabled": true, "poll_interval": 2000000000, "trailing_delay": 2000000000 }
  }
}
```

Notes that cost time to discover:

- `data_source.dns` and `redis.dns` are **required**; the server refuses to start without them.
- `server.secure: false` (the default) disables authentication entirely — convenient locally, never in production.
- When `secure` is on, `metrics_bearer_token` is **mandatory**, otherwise `/monitoring` and `/metrics` return `AUTH_METRICS_DISABLED`.
- Durations are **nanoseconds as integers** (`2s` → `2000000000`). A string like `"2s"` fails to parse.
- Typesense is optional. Leave `typesense.dns` empty and search features are skipped.
- Redis must run with `maxmemory-policy noeviction`; Asynq depends on it.

Authentication uses the `X-Tract-Key` header. The master key is `server.secret_key`; per-key access is issued through `/api-keys` with `resource:action` scopes.

---

## CLI

```
tract start                 start the HTTP API
tract workers               start the async worker + monitoring server
tract migrate up|down       apply or roll back migrations (41 total)
tract verify-chain          replay and verify the transaction hash chain
```

`verify-chain` is the audit tool. It walks the sealed chain and reports the first divergence:

```
chain verified: 10 transactions sealed, head 0ab6d505...b063d at seq 10
chain BROKEN at seq 5 (txn txn_8ffd...): recomputed hash does not match stored chain_hash
```

---

## Architecture

```
        HTTP API (:5001)                workers (:5004)
              │                              │
              └──────────┬───────────────────┘
                         │
                 ┌───────▼────────┐
                 │  ledger engine │  locks, invariants, postings
                 └───┬────────┬───┘
                     │        │
              PostgreSQL     Redis + Asynq
              (source of     (20 sharded queues,
               truth)         keyed by source balance)
```

- 70 REST routes across ledgers, balances, transactions, identities, accounts, reconciliation, and monitors.
- 41 SQL migrations, all in the `tract` schema. The schema name is currently hardcoded in `database/db.go` and `cmd/migrate.go`.
- Observability is optional: OpenTelemetry traces, Prometheus metrics, and a Jaeger endpoint, all off unless configured.

---

## Running the tests

```bash
go test ./...
```

Tests use `miniredis` and `sqlmock`, so no external services or Docker are required.

On a machine with limited memory, build and test with reduced parallelism — the Go compiler otherwise exhausts the Windows commit limit:

```bash
GOGC=20 GOMAXPROCS=2 go test -p 1 ./...
```

Building the binary, note that the repository root is a **library** (`package tract`); the entrypoint lives in `./cmd`:

```bash
go build -buildvcs=false -o tract ./cmd
```

---

## Known limitations

Stated plainly, because they matter when evaluating this for production:

- **Single-tenant by design.** There is no `tenant_id` and no row-level isolation. One deployment serves one organization. Isolation is per database.
- **No admin UI.** The only bundled web surface is the Asynq queue dashboard. On Windows that dashboard's HTML routes return `400 unexpected path prefix` because `asynqmon` uses `filepath.Abs` on a URL path; the JSON API under `/monitoring/api/*` works.
- **No built-in licensing or plan enforcement.** The project is Apache-2.0 with no feature gating.
- **Reconciliation and search are optional paths** and are not exercised by the default quick start.
- **`server.ssl` is off by default.** Do not expose the API port directly to the internet without a reverse proxy.

---

## License

Apache License 2.0 — see [LICENSE.md](LICENSE.md).

Copyright notices retained in individual source files are part of the license terms and must be preserved in redistributions.
