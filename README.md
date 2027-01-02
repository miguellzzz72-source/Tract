<p align="center">
  <img src="assets/banner.png" alt="tract — financial infrastructure, built for scale" width="100%">
</p>

<h1 align="center">tract</h1>

<p align="center">
  <b>Reconciliation for marketplaces and payment service providers.</b><br>
  Every movement lands in a double-entry ledger that stays correct, auditable, and boring.
</p>

<p align="center">
  <a href="https://github.com/miguellzzz72-source/Tract/actions/workflows/go.yml"><img src="https://github.com/miguellzzz72-source/Tract/actions/workflows/go.yml/badge.svg" alt="Build and Test"></a>
  <a href="LICENSE.md"><img src="https://img.shields.io/badge/license-BSL--1.1-orange" alt="BSL-1.1"></a>
  <img src="https://img.shields.io/badge/Go-1.25-00ADD8" alt="Go 1.25">
  <img src="https://img.shields.io/badge/PostgreSQL-16%2B-336791" alt="PostgreSQL 16+">
</p>

<p align="center">
  <a href="assets/tract-motion.mp4"><img src="assets/tract-motion.webp" alt="38-second motion graphic (PT-BR): five providers feed one ledger, every statement line finds its pair with an explanation, what has no entry in the books stays flagged, the day closes, and the whole thing runs on your own server" width="100%"></a>
</p>

<p align="center"><sub>38-second overview (PT-BR, silent loop) — <a href="assets/tract-motion.mp4">open the MP4 with sound</a>.</sub></p>

<p align="center">
  <a href="assets/tract-launch-film.mp4"><img src="assets/tract-launch-film.webp" alt="Tract product launch film — every movement accounted for" width="100%"></a>
</p>

<p align="center"><sub>Product launch film (58 s, 1080p, silent loop) — <a href="assets/tract-launch-film.mp4">watch with sound</a>.</sub></p>

Tract ingests provider statements, matches them against your ledger with an explanation for every match, isolates what does not reconcile, and closes the day with a signed, immutable snapshot. Underneath it is a headless service — an HTTP API, a background worker, and PostgreSQL for every financial fact.

- [x] **Double-entry ledger.** `big.Int` money, immutable history, optional hash chain. [Guarantees](#guarantees)
- [x] **Durable workflow engine.** Journal, retry, compensation, resumable after a kill. [Workflows](#workflows)
  - [x] **Financial DSL.** A workflow compiles and validates before it touches money.
  - [x] **Visual studio.** The same definition, edited as a graph, at `/studio`.
- [x] **Automatic reconciliation.** [Reconciliation](#reconciliation)
  - [x] **Universal ingest.** File, pull connector, or webhook — same normalized shape.
  - [x] **Matching with an explanation.** Every pair says why it matched.
  - [x] **Exceptions as findings,** not counts.
  - [x] **The cause, with its proof.** A deposit that pays three sales, two digits swapped, a fee, a refund: proved, likely or not given.
  - [x] **Resolution that prepares an entry,** and never posts one.
  - [x] **A signed daily close.** Immutable snapshot, not a recomputation.
- [x] **Payment provider connectivity.** One normalized `Provider` contract, errors classified, webhooks verified. [AbacatePay adapter](docs/connectivity-abacatepay.md)
- [x] **Operational surface.** OpenAPI contract, Prometheus metrics, OpenTelemetry traces, CLI.

---

## What Tract is, and what it is not

**It is** the system of record for balances and value movement. It enforces double-entry invariants, serializes concurrent writes, and keeps an immutable history of what happened.

**It is not** a payment processor or custodian of funds. Payment workflows can connect to a supported provider such as AbacatePay; the provider moves the money while Tract records the request, external identifiers, and normalized state.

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
git clone https://github.com/miguellzzz72-source/Tract.git
cd tract
docker compose -f docker-compose.dev.yaml up -d
```

This builds the image locally, starts PostgreSQL, Redis, the API server, and the worker, and applies migrations.

```bash
curl http://127.0.0.1:5004/health
# {"status":"UP"}
```

Console: http://127.0.0.1:5004/app/ (the first visit asks for the master key, `server.secret_key` in `tract.json`)
Queue dashboard: http://127.0.0.1:5001/monitoring
Traces (Jaeger): http://127.0.0.1:16686

To stop: `docker compose -f docker-compose.dev.yaml down`

---

## Documentation

| Document | What it covers |
|---|---|
| [openapi/tract.yaml](openapi/tract.yaml) | the HTTP contract, generated from the real route table |
| [GUIA-ONBOARDING.md](GUIA-ONBOARDING.md) | from `docker compose` to a first reconciliation and a signed close, with the error code each failure produces |
| [COMO-RODAR-TRACT.md](COMO-RODAR-TRACT.md) | local run guide, including the Windows pitfalls |
| [docs/connectivity-abacatepay.md](docs/connectivity-abacatepay.md) | provider adapter: endpoints, state mapping, error taxonomy |
| [docs/metrics.md](docs/metrics.md) | metric names and labels |
| [docs/metadata-webhooks.md](docs/metadata-webhooks.md) | metadata and webhook payloads |
| [docs/mcp.md](docs/mcp.md) | read-only MCP server: let a model read and explain the ledger |
| [docs/webhooks.md](docs/webhooks.md) | telling the systems of an account what happened in it, and how to check that it was Tract |
| [docs/assistants.md](docs/assistants.md) | Claude and ChatGPT reading an account, with the consent of somebody in it |

## Repository layout

| Path | What lives there |
|---|---|
| `api/` | HTTP layer — routes, handlers, middleware, request and response models |
| `cmd/` | the binary: `server`, `worker`, `migrate`, `verify-chain`, `workflow`, `dsl` |
| `dsl/` | the financial DSL — compile, static validation, ledger facts |
| `workflow/` | the durable engine — definition, validator, executor, journal, store |
| `reconciliation/` | ingest, matching, exceptions, resolution, close |
| `internal/` | provider adapters, `netguard`, cache, metrics, tracing, workflow activities |
| `sql/` | migrations, in order |
| `web/` | the workflow studio served at `/studio` |
| `console/` | the web console served at `/app` |
| `openapi/` | the HTTP contract |

## Community & support

- **[GitHub Issues](https://github.com/miguellzzz72-source/Tract/issues)** — bugs, errors, questions and requests.
- **Security** — report privately to the maintainer instead of opening an issue.

---

## First transaction

Create a ledger and two balances:

```bash
curl -s -X POST http://127.0.0.1:5004/ledgers \
  -H 'Content-Type: application/json' \
  -d '{"name":"demo"}'
# {"ledger_id":"ldg_..."}

curl -s -X POST http://127.0.0.1:5004/balances \
  -H 'Content-Type: application/json' \
  -d '{"ledger_id":"ldg_...","currency":"USD","precision":100}'
# {"balance_id":"bln_alice", ...}

curl -s -X POST http://127.0.0.1:5004/balances \
  -H 'Content-Type: application/json' \
  -d '{"ledger_id":"ldg_...","currency":"USD","precision":100}'
# {"balance_id":"bln_bob", ...}
```

Fund the first balance from an external counterparty. Tract has no magic `@World` account — you model the outside world as a balance that goes negative, which keeps the ledger balanced:

```bash
curl -s -X POST http://127.0.0.1:5004/transactions \
  -H 'Content-Type: application/json' \
  -d '{
    "amount": 100,
    "precision": 100,
    "currency": "USD",
    "source": "bln_external",
    "destination": "bln_alice",
    "reference": "funding-001",
    "description": "aporte inicial",
    "allow_overdraft": true,
    "skip_queue": true
  }'
```

Then move value between accounts:

```bash
curl -s -X POST http://127.0.0.1:5004/transactions \
  -H 'Content-Type: application/json' \
  -d '{
    "amount": 25,
    "precision": 100,
    "currency": "USD",
    "source": "bln_alice",
    "destination": "bln_bob",
    "reference": "transfer-001",
    "description": "transferencia entre contas",
    "skip_queue": true
  }'
```

Check the result:

```bash
curl -s http://127.0.0.1:5004/balances/bln_alice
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
    "port": "5004",
    "secure": true,
    "secret_key": "change-me",
    "bind_address": "",
    "metrics_bearer_token": "change-me-too"
  },
  "transaction": {
    "hash_chain": { "enabled": true, "poll_interval": 2000000000, "trailing_delay": 2000000000 }
  }
}
```

Notes that cost time to discover:

- `data_source.dns` and `redis.dns` are **required**; the server refuses to start without them.
- `server.secure: true` requires `server.secret_key`: it is the master key, and on a fresh database it is the only credential that can create the first API key. Starting without it is refused rather than leaving the deployment locked out.
- `server.secure: false` (the default) disables authentication entirely — convenient locally, never in production. Insecure mode binds to **127.0.0.1** by default; exposing it on the network requires `server.bind_address` (e.g. `"0.0.0.0"`) and is logged as a warning at start-up.
- When `secure` is on, `metrics_bearer_token` is **mandatory**, otherwise `/monitoring` and `/metrics` return `AUTH_METRICS_DISABLED`.
- Durations are **nanoseconds as integers** (`2s` → `2000000000`). A string like `"2s"` fails to parse.
- Outbound webhooks (`/hooks`) must target a public http(s) host. Loopback, private, link-local, multicast and unspecified addresses are refused at registration and again at dial time, and every redirect hop is re-validated. A webhook URL is stored once and called forever, which is the shape of an SSRF bug. The same policy applies to the notification Slack and webhook URLs. These requests dial the destination directly: `HTTP_PROXY`/`HTTPS_PROXY` from the environment are deliberately ignored, because behind a proxy the dial-time check sees only the proxy's address and the destination would go unchecked.
- `notification.allow_private_targets` (default `false`) opens loopback and private addresses for those notification URLs. It exists for a local receiver in development; leave it off in production.
- Typesense is optional. Leave `typesense.dns` empty and search features are skipped.
- Redis must run with `maxmemory-policy noeviction`; Asynq depends on it.

Authentication uses the `X-Tract-Key` header. The master key is `server.secret_key`; per-key access is issued through `/api-keys` with `resource:action` scopes. People sign in to [the console](#the-console) instead.

---

## CLI

```
tract start                 start the HTTP API
tract workers               start the async worker + monitoring server
tract migrate up|down       apply or roll back migrations (all files in sql/)
tract verify-chain          replay and verify the transaction hash chain
tract workflow run <file>   execute a definition once and print its journal
tract workflow worker       claim and execute pending runs
tract workflow validate <f> validate a definition offline (no database)
tract reconcile <a> <b>     reconcile two files locally (no database)
tract license keygen        generate an Ed25519 key pair for offline licenses
tract license issue         sign a license token for an owner and plan
tract license verify        verify a license token offline
```

`verify-chain` is the audit tool. It walks the sealed chain and reports the first divergence:

```
chain verified: 10 transactions sealed, head 0ab6d505...b063d at seq 10
chain BROKEN at seq 5 (txn txn_8ffd...): recomputed hash does not match stored chain_hash
```

---

## Architecture

```
        HTTP API (:5004)                workers (:5001)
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

- REST routes across ledgers, balances, transactions, identities, accounts, reconciliation, monitors, and workflows. The full, current contract — paths, methods, auth and request/response schemas — is in [openapi/tract.yaml](openapi/tract.yaml), and a test fails if a route and the spec disagree.
- SQL migrations live in `sql/`, all in the `tract` schema. The schema name is currently hardcoded in `database/db.go` and `cmd/migrate.go`.
- Observability is optional: OpenTelemetry traces, Prometheus metrics, and a Jaeger endpoint, all off unless configured.

A durable workflow engine (`workflow/`, CLI `tract workflow`) runs on top of the ledger. See the design document below for the rationale and the build order.

AbacatePay payment activities and configuration are documented in the [payment connectivity guide](docs/connectivity-abacatepay.md).

---

## Workflows

A workflow is a graph stored as data, executed by a worker, and journaled step by step. It is the layer that turns a ledger into an operations platform: money movement that survives a crash, retries, and human intervention, with an audit trail.

### The lifecycle

```
POST /workflows                 define, always as version 1 draft
PUT  /workflows/:id             edit a draft (?version=, latest by default)
POST /workflows/:id/versions    open version N+1 (copies the graph)
POST /workflows/:id/publish     draft -> active, and only then it can run
POST /workflows/:id/archive     active -> archived, still readable by old runs
```

A published version is immutable. Changing a flow that already moved money means publishing the next version — the run that executed version 3 keeps pointing at version 3, so its journal never describes a graph that no longer exists.

Two consequences worth knowing before you build on this:

- **A run with no `?version=` executes the newest _active_ version**, not the newest version. Opening the editor creates a draft; if "newest" meant "newest version", merely starting to edit a workflow would take it out of service for every caller that omits the version.
- **`?status=active` reports the live version of each workflow**, even while a newer draft exists. The filter selects which version represents the workflow instead of discarding the workflow, so a live flow never disappears from an operational listing because someone opened the editor.

Cancellation stops the *next* node — the executor re-reads the run between nodes — and it is refused while a run is compensating, because interrupting a reversal halfway leaves money moved with no counterpart.

### Running it

```bash
curl -s -X POST http://127.0.0.1:5004/workflows \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "marketplace_payment",
    "nodes": [
      {"id":"start","type":"trigger"},
      {"id":"settle","type":"action","activity":"ledger.transfer","compensate":"ledger.refund",
       "config":{"source":"@buyer","destinations":[
         {"identifier":"@seller","distribution":"85%"},
         {"identifier":"@platform","distribution":"15%"}]}}
    ],
    "edges": [{"from":"start","to":"settle"}]
  }'
# -> 201 {"workflow_id":"wfd_...","version":1,"status":"draft"}

curl -s -X POST http://127.0.0.1:5004/workflows/$WFD/publish -H "X-Tract-Key: $TRACT_KEY"

curl -s -X POST http://127.0.0.1:5004/workflows/$WFD/runs \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{"input":{"amount":1000,"precision":100,"currency":"BRL"},"execute":"inline"}'
# -> 201 {"run_id":"wfr_...","status":"completed"}
```

`execute` is `inline` (run inside the request, useful in development) or `async` (default: the API records intent with `202`, a worker claims it). Either way the run takes a lease first, so a worker cannot race the request.

Inspect what happened — the journal is one row per attempt, append-only:

```bash
curl -s http://127.0.0.1:5004/workflow-runs/$RUN/steps -H "X-Tract-Key: $TRACT_KEY"
```

| Route | Purpose |
|---|---|
| `GET /workflows` | one version per workflow; `?status=` picks which one represents it |
| `GET /workflows/:id` | one version (`?version=`), latest by default |
| `GET /workflows/:id/versions` | version history, newest first |
| `GET /workflow-runs` | runs, filterable by `workflow_id` and `status` |
| `GET /workflow-runs/:id` | run state and context |
| `GET /workflow-runs/:id/steps` | the journal |
| `POST /workflow-runs/:id/cancel` | stop future nodes (does not undo; that is compensation) |
| `POST /workflow-runs/:id/resume` | drop a stale lease so a worker picks it up now |
| `POST /workflows/validate` | analyse a graph without persisting it |
| `GET /workflow-activities` | the activities a definition may call |

### Why it cannot double-post

`idempotency_key = run_id:node_id`, with **no attempt number**. A retry after a crash reuses the same key, the ledger rejects the duplicate with `409 TXN_DUPLICATE_REFERENCE`, and the executor treats that as success. The journal records every attempt; the ledger allows exactly one posting. The workflow layer never needs to solve exactly-once — it inherits it.

### Visual editor

`web/` is a React + React Flow editor served at `/studio`:

```bash
cd web && npm install && npm run build     # outputs web/dist
tract start                                # -> http://127.0.0.1:5004/studio/
```

It edits the same JSON the API stores, validates against the server on every change (no duplicated rule set in JavaScript), and shows the journal of any run. If the build output is somewhere else, point `TRACT_STUDIO_DIR` at it.

---

## Reconciliation

A reconciliation module (`reconciliation/`, routes under `/reconciliation/sources` and `/reconciliation/ingests`) ingests external transaction data — bank statements, PSP exports, provider webhooks — into one normalized shape. It is additive: every route that existed before is untouched, and a client that integrates with today's Tract keeps working exactly as it does.

Every way in ends in one normalized shape:

| Kind | Who initiates | Route |
|---|---|---|
| `file` | an operator uploads CSV, TSV, JSON, OFX, XLSX or XLS | `POST /reconciliation/sources/:id/upload` |
| `http` | Tract pulls from the provider | `POST /reconciliation/sources/:id/pull` |
| `push` | the provider posts to us | `POST /reconciliation/sources/:id/records` |
| `abacatepay`, `stripe`, `mercadopago`, `pagarme`, `asaas` | Tract pulls using the provider's own shape; the client supplies one credential | `POST /reconciliation/connect/<provider>` |

### Examples that run with one command

[`examples/`](examples/) starts Tract with Docker and runs a digital wallet, a marketplace split or a Pix reconciliation against it:

```bash
cd examples && docker compose run --rm wallet
```

### Try it in two minutes: `tract reconcile`

No PostgreSQL, no Redis, no config file, no account, no Go toolchain. Grab the binary for your platform from [Releases](https://github.com/miguellzzz72-source/Tract/releases) and run it against two files:

```bash
tract reconcile extrato.ofx livro.csv
```

The same engine also compiles to WebAssembly (`cmd/reconcile-wasm`) so a browser page can run the reconciliation without a server; nothing is uploaded. [Try it in your browser](https://tractledger.pages.dev/try/) with the sample files or your own. The browser build enables reference-backed grouping (`allow_groups`) by default because the page has no flags; the CLI keeps it behind `--groups`.

To build it yourself instead:

```bash
go build -buildvcs=false -o tract ./cmd
./tract reconcile extrato.ofx livro.csv
```

It reads two files - statement and ledger - and writes `reconciliation-report.html`: a standalone report, in Portuguese or with `--lang en` in English, with the matches, the evidence behind each pair and every finding. Pairs that need review keep the full evidence prose; auto-confirmed pairs are listed in a compact table (signal labels and weights, with the full detail in `--json`). It runs the **same** pure-domain matcher and exception detector as the server (`Match`, `DetectExceptions`, `OrphansInPeriod`), so the local report cannot disagree with the product about whether a line matches or why it is missing.

- **`--lang en` writes the report in English**, reads dollars unless `--currency` or the file says otherwise, and finds the order of a date such as `01/04/2026` in the file itself. When no date in the file settles it, the file is refused with a question and `--dates dmy` or `--dates mdy` answers it. In Portuguese the day always comes first.
- **Formats are detected from content first**, then extension: OFX (SGML or XML), XLSX, XLS, PDF (statement only), CSV/TSV, JSON. Brazilian headers (`Data`, `Valor (R$)`, `Descrição`, `Histórico`, …), `;` / `,` / tab delimiters and Windows-1252/UTF-16 encodings are handled without configuration; `--statement-map` / `--ledger-map` (`canonical=column`) and `--statement-records-path` / `--ledger-records-path` cover anything else. The first worksheet of an `.xlsx` or legacy `.xls` (Excel 97-2004/BIFF) workbook is read directly — shared/inline strings, numeric amounts, date cells with built-in or custom formats in the 1900/1904 systems — and fed through the same CSV parser used by the other formats. Statement balance rows such as `SALDO ANTERIOR`, `Saldo disponível` and `SALDO FINAL` are skipped as presentation lines, not matched as transactions.
- **A statement in PDF is read only when it can be proved.** A PDF is a drawing, so its movements count only if they lead from the opening balance to every other balance and total printed in the file. Otherwise the file is refused whole, with the page, the day and the difference; it is never read in part. It takes the usual layouts of Brazilian banks (one amount with a sign, credit and debit apart, `C`/`D` after the number, balances by line or by day, newest first). Files that are only locked against copying open as in any reader. Scans, files that ask for a password or have a page missing, files with two accounts, notes over the page or no balances printed, and card bills are refused, each with its reason. What the balances cannot prove is the description, the day when the file has no balance for each one, and a last line that is missing when nothing printed after it says so. The reader is in `internal/pdftext`, has no dependencies and limits everything it does.
- **Findings are grouped into cases.** A finding is about one row, and one mistake often leaves two. The report opens with the cases ("Valor diferente", "Saiu mais de uma vez", "Registrado, mas não entrou"), each with the rows of both files, and with the money in them; the row by row findings stay below. Findings are only joined when they share the same reference, currency and direction. In `--json` they are `cases` and `case_totals`; `findings` and `--fail-on` do not change.
- **A case says why, when the rows are enough to tell.** Causes are worked out from the two files alone, with no language model, so the same files always give the same ones: a deposit that pays several sales, a fee, a refund, money that came and went back, an amount typed wrong, a sale that may still be paid. Each search counts how many combinations it tried. What would fit by chance less than once in 500 is `proved`, up to one in ten is `likely`, and the rest is not said. `go test ./reconciliation -run TestCausesAreRight -v` measures it on 400 invented months: 3,412 of 3,413 proved causes were right. Real statements have mistakes nobody invented, so this is a test of the method and not a promise about your data.
- **Provider exports.** The Mercado Pago release report ("Relatório de liberações") and the Pagar.me "Extrato" are read by the column names in their documentation. Balance, subtotal and total rows of Mercado Pago are skipped, amounts are read gross, and the report states how much the provider kept in fees. Not checked yet against files exported from a real account.
- **Amount separators are detected per file** (`plain`, `br`, `us`), because `1.500` cannot be guessed safely. `--amount-format` overrides detection. An amount that contradicts the format (`150.00` under `br`) rejects the whole file, here and in uploads, pushes, pulls and ledger imports, because dropping the separator would read it a hundred times too large.
- Useful flags: `-o -` writes HTML to stdout (the summary moves to stderr), `--json relatorio.json` (or `-`) also emits the structured report, and `--fail-on high|medium|low` exits non-zero after writing the report so CI or a cron can gate on findings. `--tolerance`, `--tolerance-percent`, `--window`, `--min-score`, `--auto-score`, `--groups` and `--precision` mirror the server's matching knobs. The first-try defaults are `--tolerance 0.50` plus `--tolerance-percent 4` (covers a fee that is a percentage plus a fixed cent amount, like Pix and card acquiring) and `--window 45d` (covers card credit settling D+30).
- Invalid flags and unreadable files fail before any report is written; the command never touches a database, queue or network.

#### Fees and payout terms: `--contract`

A clean match does not prove the fee was right: a ledger that copies the PSP's fee agrees with it. `--contract` compares the statement with what was agreed:

```bash
tract reconcile extrato.csv livro.csv --contract contrato.json
```

```json
{
  "termos_taxa": ["taxa", "tarifa"],
  "feriados": ["2026-11-02", "2026-11-20"],
  "meios": [
    {"nome": "Pix", "reconhecer": ["pix recebido"], "percentual": "0.99",
     "fixo": "0.00", "minimo": "0.49", "prazo_dias": 1, "dias": "corridos"},
    {"nome": "Cartão de crédito", "reconhecer": ["cartão de crédito"],
     "percentual": "3.99", "fixo": "0.39", "prazo_dias": 30, "dias": "corridos"}
  ]
}
```

The report gains a "Taxas e prazos" section (and `contract` in `--json`) with overcharges, late payouts and undercharges; the terminal summary shows the main totals. These results are not findings: they do not affect severities or `--fail-on`. Without `--contract` the output does not change.

- `reconhecer` is matched against the sale line's description, ignoring case and accents. `termos_taxa` marks the fee lines. Amounts and rates use a decimal point.
- The expected fee is `max(minimo, percentual × gross + fixo)`; a difference of one cent is accepted. The fee is read from the lines that share the sale's reference, and each finding lists the lines that were summed. A fee line that mentions a chargeback, dispute, refund, withdrawal or transfer (`chargeback`, `contestação`, `disputa`, `devolução`, `reembolso`, `saque`, `transferência`) is another event's fee: the sale is left unchecked.
- Terms that change are written as several lines with the same `nome`: `vigencia_inicio` and `vigencia_fim` (`AAAA-MM-DD`) bound the sale date, `parcelas_de` and `parcelas_ate` the number of installments (read from `6x`, `parcela 2/6` or `à vista`). Lines may not overlap. A sale whose date or installments are not certain is left unchecked.
- In the console, "Taxas contratadas" on a source saves the same contract, and each of its runs shows what differs from it. That check is computed when the run is opened, from the contract as it is then; it is not part of the signed close.
- `prazo_dias` is optional (without it only the fee is checked); `dias` is `corridos` (calendar) or `uteis` (business days).
- **The term is counted from the ledger entry's date, which must be the sale date.** A due date on a weekend or holiday rolls to the next business day, and **only the dates listed in `feriados` count as holidays**.
- **The sale and its payout are paired by reference.** If your reference identifies a customer rather than an order, confirm the pair before claiming a delay.
- The late total is a minimum: a payout so late that the matcher cannot confirm the pair is not counted. In BRL files with times, a payout is late only if it is late by both the UTC and the UTC-3 date. Installments (`parcela`, `parc`) are not checked for the term.
- Rows that could not be read may explain a finding: with rejected statement rows no overcharge is reported, and with rejected rows in either file no delay is reported. Those lines are left unchecked.
- Anything that cannot be checked with certainty is reported as not checked, with the reason, never as a charge or a delay. Anticipation fee lines are left unchecked, and so is a fee line without a sale. The HTML report lists every unchecked line; the summary shows how many terms were checked and how many checks were not done.
- The [browser page](https://tractledger.pages.dev/try/) has no contract field yet. The WebAssembly function already accepts it: `tractReconcile(statementName, statementBytes, ledgerName, ledgerBytes, contractJSON)`.

### Money never touches a float

A record's amount is stored as `amount_minor BIGINT` plus an explicit `precision` (a power of ten). It crosses the API boundary as **two strings** — `"amount":"1234.56"` and `"amount_minor":"123456"` — never as a JSON number, because a client that parses numbers into a float would round the one field where rounding silently changes the answer. `shopspring/decimal` appears only at the parse boundary; everything downstream is `big.Int`.

An amount with more decimals than the precision allows is rejected, not rounded. A comma in an undeclared locale is rejected, not guessed — `"1,500"` is 1500 in one convention and 1.5 in another, and a factor-of-a-thousand error is exactly the kind that survives review.

### Presentation noise is not an error

Real exports carry characters that mean nothing numerically but break naive parsers. All of these parse correctly:

| Input | Read as | Why it shows up |
|---|---|---|
| `−0,10` (U+2212) | `-0.10` | Excel substitutes the typographic minus on paste |
| `(450,00)` | `-450.00` | accounting convention for negatives |
| `1 234,56` / `1 234,56` (NBSP) | `1234.56` | pt-BR groups thousands with a space |
| `R$ 1.234,56` | `1234.56` | banks prefix the currency |

The sign is never guessed: `(-1,00)` and `--1` are rejected as ambiguous rather than read as positive or negative.

### OFX is a first-class statement format

OFX is not CSV with different punctuation, so it has its own parser. Both serializations work: the unclosed-tag SGML of OFX 1.x and the XML of OFX 2.x. `DTPOSTED` values with timezone offsets (`20260102120000[-3:BRT]`) are converted to UTC, missing `FITID`s get a deterministic derived id, and `TRNTYPE` only sets the sign when the amount is an unsigned magnitude — a file that already signs `TRNAMT` is never negated twice. Windows-1252 and UTF-16 exports are decoded, unparseable transactions become row errors without losing the good rows, and the specification's dot decimal mark takes precedence over a source's `amount_format` so a `br` CSV source cannot turn an OFX `10.00` into ten thousand. `.ofx` and `.qfx` are accepted by statement upload and ledger import.

### Idempotency

`UNIQUE (source_id, external_id)` plus `INSERT … ON CONFLICT DO NOTHING`. Uploading the same statement twice stores nothing the second time and reports the duplicates as `skipped_count` instead of hiding them. When the provider supplies no id, one is derived from `reference|amount|occurred_at|description` (SHA-256), so re-uploading is still a no-op.

### Partial ingests are the normal case

A statement with 4000 rows and three unparseable ones is a normal month. The 3997 are stored, the three are reported in `ingest.error`, and the ingest is `completed`. Only an ingest that stored **nothing** is `failed` — and it is still addressable at `GET /reconciliation/ingests/:id` afterwards, so the reason survives the request that caused it.

### The pull connector is SSRF-guarded

An `http` source reads any API that answers a `GET` with JSON. `POST /reconciliation/sources/preview` tries one without storing anything and, with `detect`, suggests where the list is, which field is which, how the next page is asked for and which parameters are the dates. A way to ask for the next page is only suggested after the second page came back with other records. The reading goes to the last page or fails whole: a page that repeats, a page that fails or a list that never ends stores nothing, because half a statement looks like a whole one. Amounts in cents are declared (`amount_format: minor`) and never guessed in silence. OAuth sign-in and APIs that only answer a `POST` are not covered; push the records instead.

An `http` source must declare `allowed_hosts`, and `guardURL` additionally refuses any URL that resolves to a loopback, private, link-local, or unspecified address, and any scheme other than http/https. A reconciliation source that can read `127.0.0.1` is a data breach wearing a connector's clothes.

### Connecting a provider is a token, not a configuration

A generic `http` source asks the client to describe someone else's API: a URL, a records path, a field map, an amount format and a sign convention. Getting any of those wrong produces a reconciliation that is quietly wrong. A **provider connector** knows all of it, so the client supplies one thing.

`kind: "abacatepay"` pulls AbacatePay's balance statement (`GET /v2/bank-statement/list`) and normalizes it:

```bash
curl -X POST localhost:5004/reconciliation/sources -H "X-Tract-Key: $KEY" \
  -H 'Content-Type: application/json' -d '{
    "name": "AbacatePay", "kind": "abacatepay", "currency": "BRL", "precision": 100,
    "config": {"headers": {"Authorization": "Bearer SUA_CHAVE"}, "window_days": 1}
  }'

curl -X POST localhost:5004/reconciliation/sources/$ID/pull -H "X-Tract-Key: $KEY"
```

Three properties of that API are why a field map cannot express it, and each one is a way to lose money:

| Property | What a generic source would do | What the connector does |
|---|---|---|
| `amount` is an **integer in centavos** | read `10000` as a decimal and multiply by 100 again: R$ 100,00 becomes R$ 10.000,00 | converts from centavos once, and refuses a precision that cannot hold them |
| the sign lives in **`balanceEffect`**, not in the amount | book every fee as a deposit | `credit` positive, `debit` negative; an unknown value is a rejected row, never a default |
| a transaction carries **several movements** (payment + fee) | collapse them into a net amount and lose the ability to match each against its ledger entry | one record per movement, with `tran_x#0`, `tran_x#1` as identity so a re-ingest is still a no-op |

The statement window is sent as `YYYY-MM-DD` and interpreted by AbacatePay in **America/Sao_Paulo**. Sending a UTC date would shift the period for every transaction between 21:00 and midnight local time. `window_days` (default 1) decides how far back one pull reaches and is stored on the source, because a backfill and a daily run want different answers.

The endpoint is configurable (`TRACT_RECONCILIATION_ABACATEPAY_BASE_URL`) so a sandbox or a stub can stand in for production. It is a **deployment** setting and not a per-source one: a URL a client could choose would be a request the server makes to wherever the client says, which is the definition of SSRF. An endpoint the operator sets at start-up sits at the same trust level as the database URL.

`scripts/abacatepay-stub.py` replays the documented response — integer cents, a sign in `balanceEffect`, two movements per transaction, and a second page behind a cursor — so the pull can be driven end to end without an account. What that proves is that this code does the right thing with the contract it was written against. What it cannot prove is that the contract still matches their API today; only a real key does that.

Pagination is not optional: the API returns at most 100 transactions per page, so a connector that reads one page silently drops the rest of a busy day — and "40 lines" is indistinguishable from "100 lines and 60 lost".

A `200` with `success: false` is treated as a failure, not an empty statement: otherwise an expired token would report "no movement today".

### Mercado Pago, Pagar.me and Asaas

Three more Brazilian connectors follow the same rule — the client pastes one credential, and the provider's URL, pagination, amount convention and payload shape stay ours:

| Kind | Endpoint | Credential | What becomes records |
|---|---|---|---|
| `mercadopago` | `GET https://api.mercadopago.com/v1/payments/search` | `Authorization: Bearer <access token>` | each settled payment as `#gross`, seller-absorbed fees as `#fee`, each approved refund (or the residual refund total) as a negative `#refund` |
| `pagarme` | `GET https://api.pagar.me/core/v5/payables?status=paid` and `GET https://api.pagar.me/core/v5/transfers?status=transferred` | HTTP Basic: `secret_key` as username, empty password | each paid receivable as signed `#gross` in centavos plus a negated `#fee` (sum of `fee`, `anticipation_fee` and `fraud_coverage_fee`); each successful transfer as negative `#gross` and negative `#fee` |
| `asaas` | `GET https://api.asaas.com/v3/financialTransactions` | `access_token: <API key>` | each financial transaction as one signed record in centavos (gross, fee, refund, transfer and other statement entries) |

All connector endpoints are operator-owned settings (`TRACT_RECONCILIATION_MERCADOPAGO_BASE_URL`, `TRACT_RECONCILIATION_PAGARME_BASE_URL`, `TRACT_RECONCILIATION_ASAAS_BASE_URL`) for the same SSRF reason as AbacatePay.

Mercado Pago properties a field map cannot express:

- The window is sent in UTC (`begin_date`/`end_date`, `limit=50`, offset pagination). Payments in `pending`, `in_process`, `authorized`, `rejected`, `cancelled`/`canceled` or `in_mediation` are skipped; settled and unrecognized statuses are kept so the ledger comparison can surface them.
- A payment carries a gross amount, a list of `fee_details` (only fees the **seller** absorbs are booked; `fee_payer: "payer"` is skipped) and a refunds list. Emitting separate records keeps a fee or refund matchable against its own ledger entry instead of collapsing the payment into an unexplained net figure.
- A window with more than 10,000 payments (the offset ceiling) is recursively split in time and boundary duplicates are removed by external id; a window that cannot be split further fails with `ErrTooManyRecords` instead of silently truncating.
- Currency defaults to BRL (`precision: 100`); CLP uses precision `1`, the only Mercado Pago currency without centavos.

Pagar.me properties:

- Pagar.me retired `/core/v5/balance/operations`; the connector reads its two replacements. **Payables** (`status=paid`) are the settled receivables — credits, refunds, chargebacks, reversals and agenda adjustments (`originator_model`); `waiting_funds` and `prepaid` are skipped as not settled. **Transfers** (`status=transferred`) are bank withdrawals; pending, processing, failed and canceled transfers are skipped.
- Payables paginate with `forward_cursor` (returned in `paging.forward_cursor`) and are filtered by `payment_date_since`/`payment_date_until` calendar days covering the half-open window; records are still filtered by the exact instant. Transfers paginate with `cursor` and the `x-cursor-nextpage` response header and are filtered by the funding date (falling back to `date_created`). Both are deduplicated by external id across pages.
- `amount` is integer centavos; payables carry it signed (a refund is negative) and fees are summed and negated as `#fee`. Transfers carry positive `amount` and `fee`; both are booked negated because the money leaves the Pagar.me account. External ids are namespaced (`payable:<id>#gross`, `transfer:<id>#gross`) so the two id spaces cannot collide; the reference is `originator_model_id`, then `charge_id`, then `transaction_id`, then the payable id (transfers use the transfer id).
- `/settlements` is not ingested as extra statement lines: paid payables already carry each receivable (including `settlement_id`), and a settlement batch sums those same payables, so adding both would double-count the balance. `fee_collection` was discontinued and its balance adjustments now arrive as payable rows (`financial_adjustment`, `cross_balance`, `guarantee`, `ownership_assignment`).
- Pagar.me authenticates with HTTP Basic (`base64(secret_key + ":")`). Onboarding accepts either a raw secret key or a `Basic …` header pasted from the dashboard.

Asaas properties:

- The statement endpoint returns one item per financial entry, so a payment and its fee arrive as separate items (`PAYMENT_RECEIVED` and `PAYMENT_FEE`, for example); each becomes one record, and unknown `type` values are kept because the API documents new types may appear.
- `value` is already signed and comes as a JSON number (for example `-5.99` for a fee). It is parsed as a decimal string into minor units, preserving the sign and refusing more decimals than the source precision. Dates are calendar days; the query window is sent in America/Sao_Paulo (`-03:00`).
- Pagination is `offset` + `limit` (max 100) with `hasMore`; offset advances by the number of items returned, and a page claiming `hasMore` without items fails with `ErrTooManyRecords` instead of silently truncating.
- Asaas authenticates with an `access_token` header (never Bearer). Onboarding stores the key there and masks it on output; the default base URL is `https://api.asaas.com` and the sandbox is `https://api-sandbox.asaas.com`.

Onboarding endpoints (the provider is probed before anything is stored, same as AbacatePay):

```bash
curl -X POST localhost:5004/reconciliation/connect/mercadopago -H "X-Tract-Key: $KEY" \
  -H 'Content-Type: application/json' -d '{"token": "APP_USR-...", "currency": "BRL"}'

curl -X POST localhost:5004/reconciliation/connect/pagarme -H "X-Tract-Key: $KEY" \
  -H 'Content-Type: application/json' -d '{"token": "sk_..."}'

curl -X POST localhost:5004/reconciliation/connect/asaas -H "X-Tract-Key: $KEY" \
  -H 'Content-Type: application/json' -d '{"token": "$aact_..."}'
```

### The pull runs on a schedule, not on a click

Everything else in this module assumes somebody asked. A reconciliation that only runs when an operator presses a button is a tool; the product is a reconciliation that has already happened when the client wakes up.

`tract workers` registers an Asynq **Scheduler** that enqueues a pull task on a cron (`TRACT_RECON_PULL_SCHEDULE`, default daily at 06:00). It is a scheduler and not a ticker: the schedule survives a restart, two worker processes do not each run their own copy, and the task lands on a queue with the retry and visibility every other task has.

The run pulls every active pull-capable source, then matches what arrived:

```bash
TRACT_RECON_PULL_SCHEDULE="0 6 * * *"   # five fields: minute hour day month weekday
```

The spec is five fields, not six. Asynq rejects a six-field spec with `expected exactly 5 fields`, and because the error is returned at start-up the process fails loudly instead of waking up to a silent 06:00 that never happens.

Two properties decide whether this is safe to leave running unattended:

| Property | Why |
|---|---|
| One broken source does not stop the others | a client with three connectors and one expired token still gets the other two pulled, and a report that names the failure. Aborting the run on one `401` would mean an expired credential silently stops all reconciliation |
| A pull is not a match | they are separate steps with separate failure modes, and the report keeps them apart: "imported 412 records, then matched" and "imported 412 records, matching failed" are different facts. A failed match does not un-pull the records |

The task returns success even when individual sources fail — the report carries the reason. Retrying the whole task because one client's token expired would re-pull the healthy sources over and over.

An empty ingest is not matched: a run over zero records would be stored as completed and prove nothing.

### The result arrives, instead of waiting to be looked at

A scheduled run that ends in silence is only half a product: the client has to open a screen to find out whether anything is wrong, which means in practice that nobody looks until a month-end panic. When a run has something worth saying, the notice goes out on the channels the deployment already configured — the same webhook and Slack URL used for system notifications, so nobody has to configure a second one:

```json
POST <notification.webhook.url>
{
  "event": "reconciliation.completed",
  "subject": "Conciliação AbacatePay: 1 achado(s) grave(s) para investigar",
  "text": "...",
  "notice": { "run_id": "...", "matched": 10, "unmatched": 2,
              "findings_high": 1, "needs_investigation": [ ... ] }
}
```

JSON and a text body side by side: the JSON lets the client's own alerting route on `findings_high` without parsing a sentence, and the text is what a person reads in Slack.

Three decisions shape it:

| Decision | Why |
|---|---|
| **A quiet day is silent** | if the clean runs also arrive in the inbox, the runs that matter stop being read. `NeedsAttention` gates the send, and it is the only place that decision lives |
| **The list is capped, the count is not** | a reconciliation with 400 open findings is a real outcome (a broken import, a ledger that stopped syncing). Mailing 400 paragraphs helps nobody; the count is complete and the list names the worst 20, ordered by severity then by magnitude |
| **A failed notification is not a failed reconciliation** | the numbers are already stored and the records are already pulled. A bounced webhook is reported in the run's report and changes nothing else. A fan-out succeeds if *any* channel did, so an archived Slack channel does not silence the webhook |

Each finding in the text carries its identifier (`exc_1`), because whoever reads it in a chat needs to be able to refer to it without opening the API to find out which one it is.

A deployment with neither a webhook nor Slack configured gets `nil`: the run happens, the report is logged, and the API is the way to see it. That is a valid configuration, not an error.

### Onboarding is a token, and it proves itself

The generic source route asks for six fields, and a client who gets the amount format or the sign convention wrong does not get an error — they get a reconciliation that is quietly wrong, conclude the product does not work, and leave. Onboarding removes the step: one token, and everything else is a property of the provider rather than a decision they have to make.

```bash
curl -X POST localhost:5004/reconciliation/connect/abacatepay -H "X-Tract-Key: $KEY" \
  -H 'Content-Type: application/json' -d '{"token": "SUA_CHAVE"}'
```

`201` returns the source plus `first_pull` — the same `Notice` the scheduled run would send, so onboarding and the daily run cannot describe the same result differently:

```json
{ "source": { "source_id": "src_...", "kind": "abacatepay", "currency": "BRL", "precision": 100 },
  "first_pull": { "records": 12, "matched": 10, "unmatched": 2, "findings_high": 1, "run_id": "run_..." } }
```

**The order is the point.** The provider is probed *before* anything is stored. A connector that saved first and pulled later would leave behind a source that fails every morning at 06:00, and the client would discover it by noticing that nothing ever arrived — the worst possible way to learn that a token was pasted with a trailing space. A rejected token answers `422 RECON_PROVIDER_REJECTED` and creates nothing.

| Failure | Answer | Why that code |
|---|---|---|
| empty or missing token | `400` | the caller's own input, and it never reaches the network |
| provider refused the credential | `422 RECON_PROVIDER_REJECTED` | send them to their provider dashboard |
| provider unreachable (5xx, timeout) | `502 RECON_PROVIDER_UNREACHABLE` | not their key; a 4xx would have them regenerate one that was fine |

`currency` and `precision` are not configurable here: AbacatePay counts in centavos and quotes in BRL, and letting those be set would reintroduce the factor-of-a-hundred error the connector exists to prevent. A pasted token is also trimmed of a `Bearer` prefix and stray whitespace, because both produce a `401` that reads like a wrong key.

The provider-rejected error is a **separate sentinel** from the one used when a person is not authorised to approve an adjustment. Sharing it made the client read "approver is not authorised by the rule" when their token was wrong — a message that sends them looking in the wrong system. That was found by calling the real AbacatePay API with a bad token, not by a unit test: a stub always agrees with you.

### A webhook triggers a pull; it does not write records

`POST /reconciliation/webhooks/abacatepay/:source_id` accepts the provider's delivery, authenticates it, remembers it and starts a pull.

Refusing to write the money from the event is the design, not a shortcut:

| Reason | What goes wrong otherwise |
|---|---|
| **The same payment arrives twice by two routes** | the pull stores it under the identity the statement gives it (`tran_x#0`); the webhook would store it under the event's identity. Two records for one movement of money, and a reconciliation wrong in the direction nobody checks |
| **The event payload is a different shape per event** | and the provider explicitly extends it. A pull reads the one endpoint whose shape is documented and already tested |

The pull goes through the **queue**, not through a goroutine per event. A hundred payments in a second would otherwise open a hundred concurrent fetches against the provider, exhaust the connection pool and collect the same window a hundred times. The task id is bucketed by minute, so a burst collapses into one pull and the next minute is a fresh one; a `TaskID` conflict means the pull is already queued, which is the desired outcome, not a failure. A failed enqueue is a delay rather than a loss: the event is recorded and the daily schedule covers it.

Without a queue the receiver falls back to pulling in-process, detached from the request. That is correct for one event and wrong for a burst, so the fallback says so in the log instead of passing silently.

The answer arrives **before** the pull runs. The provider allows 30 seconds and stops retrying after a 4xx; processing the statement inline would risk a timeout, and a timeout would be retried six more times over eighteen hours for an event already recorded. The pull runs detached, and losing it is safe: the event is stored and the daily schedule covers anything missed.

**The status code is the retry policy.** The provider retries 5xx and stops on 4xx, so the choice is about what happens next, not about taste:

| Case | Answer | Consequence |
|---|---|---|
| new event | `202` | pull scheduled |
| duplicate (same `id`) | `202` | **success on purpose**: answering "error" to something already handled means the provider retries forever and eventually disables the webhook |
| wrong or missing secret | `401` | no retry — somebody else's traffic, or a rotated secret |
| no secret configured | `503` | **asks for a retry**: the problem is ours, and once it is set the same delivery succeeds. A 4xx here would drop a real payment permanently |
| unknown source | `404` | stops the retries against a URL that will never work |

Old deliveries are pruned daily (`0 4 * * *`, sharing the same scheduler). Thirty days is not for deduplication — the provider retries for eighteen hours — it is for the question that always comes later: "did the payment on the 12th arrive?". Keeping the rows answers it without asking the provider. Without the job the table grows with every payment forever, which is the one part of this module that gets worse on its own with time.

Deduplication is keyed on the source and the envelope's `id`, which is stable across automatic retries — enforced by the primary key of `reconciliation_webhook_events`, so two concurrent deliveries of the same retry cannot both see "new". A **manual resend from the dashboard arrives with a new id**, so that case is covered by the pull's own idempotency instead. Two mechanisms for two problems, and both are needed.

A rejected delivery is **not** recorded, so an attacker cannot pre-register event ids and make the real deliveries look like duplicates.

The secret is compared in constant time, from either `X-Webhook-Secret` or `?webhookSecret=` — the provider sends both, and refusing a delivery over which field the transport kept would be a lost event nobody sees. With no secret configured the receiver **fails closed**: an endpoint that accepts anything when unconfigured is a public reconciliation trigger.

Both proofs are required, and each covers what the other cannot:

| Proof | What it proves | Why it is not enough alone |
|---|---|---|
| `X-Webhook-Secret` (header or query) | the request came from the provider — only they and you know it | says nothing about the body: a proxy or a middlebox can alter it in transit |
| `X-Webhook-Signature` | the body arrived intact — HMAC-SHA256 over the raw bytes, base64 | the key is **public and the same for every account**, so anyone can compute it |

That is not a weakness in their design, it is a division of labour: the signature is an integrity check, the secret is the authentication. A receiver that checked only one of them would be open to a different forgery.

The signature is computed over the **raw body**, before any JSON parsing. Parsing and re-encoding changes spacing and key order, and the signature stops matching — which is the failure the provider's own FAQ leads with, because it is the one everybody hits.

### Two facts about who decided

A resolution and a close carry two names, and the record keeps them apart:

| Field | What it is | Who can check it |
|---|---|---|
| `resolved_by` / `closed_by` | the person's declaration — "I checked this" | nobody; it is an attestation, like a signature on paper |
| `resolved_by_key` / `closed_by_key` | the API key that authenticated the call | the deployment, from its own key list |

Neither replaces the other. A credential proves the call happened; a declaration expresses intent, which no credential can carry. Storing only the first is anonymous automation; storing only the second is a claim. Both together are an audit trail, and an auditor can see which is which — including the case where they disagree.

When the key is named and the caller declares nothing, the key's name is used: a per-person key already identifies the person, and retyping it is friction that buys nothing. With the **master key** there is no name to fall back on, so the declaration stays required and stays unverified — that key belongs to the operator and names nobody, and an empty `*_key` says so in the row instead of hiding behind a plausible name.

### There is a screen

`GET /reconciliation/ui` serves one page: the open findings, each with what happened and what to do about it, a resolve button that demands a reason and a name, and a close button that refuses while something grave is open and says which.

It is a single embedded HTML file with no build step and no framework, because the point is that a finance person can use this without a terminal — and because a page that has to be built is a page that can be missing from a release. It is served without a key (a browser cannot set a header) and carries no data: every number on it comes from the authenticated endpoints.

### The console

`console/` is a React app served at `/app`, in Portuguese. It takes a finance person from a statement to a signed close without a terminal: sources and uploads, the imported book, runs with the evidence behind each pair, findings, closes, API keys, users and, with billing on, the plan.

```bash
cd console && npm install && npm run build
cd .. && tract start                       # -> http://127.0.0.1:5004/app/
```

The Docker image already has it. If the build is somewhere else, point `TRACT_CONSOLE_DIR` at it. Without a build, `/app` is simply not served.

"Usar dados de exemplo" creates a source with seven invented lines and runs it. They are dated January 2020 so that they never meet real entries. The example and the imported book need `TRACT_RECONCILIATION_CANDIDATE_SOURCE=erp`; with the default, `ledger`, statements are compared with Tract's own transactions and the console says so.

Whoever installs Tract signs in with an email and a password. The first user needs the master key, and can only be created while there is no user. The console asks for both on the first visit; over HTTP it is:

```bash
curl -X POST http://127.0.0.1:5004/console/auth/bootstrap \
  -H "X-Tract-Key: $TRACT_SERVER_SECRET_KEY" -H "Content-Type: application/json" \
  -d '{"email":"ana@empresa.com","name":"Ana","password":"at least 12 characters"}'
```

An owner then adds the others, in the console or at `/console/users`. With `billing.signup_enabled`, the console also has a public "Criar conta" screen at `/app/#/criar-conta`; see [Accounts](#accounts).

| Role | Reaches |
|---|---|
| `owner` | reconciliation, billing, API keys and users |
| `finance` | reconciliation; reads billing |
| `viewer` | reads reconciliation |

- A session is a principal with the same `resource:action` scopes an API key has, so permission and account isolation are decided in one place. It never reaches the ledger, workflows, identities, hooks or backups.
- The cookie counts only on requests without `X-Tract-Key`. A request with a key behaves as if the cookie were not there.
- The cookie is `HttpOnly` and `SameSite=Strict`. Over HTTPS (directly, or when the first value of `X-Forwarded-Proto` is `https`) it is also `Secure` and named `__Host-tract_session`; over HTTP it is `tract_session`. If your proxy ends TLS and does not send that header, set `server.secure_cookies` (`TRACT_SERVER_SECURE_COOKIES=true`). Do not set it on plain HTTP: nobody would stay signed in. Every write with it needs the `X-Tract-CSRF` token that sign-in returns. The database holds only the SHA-256 of the cookie.
- A session lasts 12 hours without use and 7 days at most. Signing out ends it; changing the password or deactivating the user ends all of that user's.
- Decisions made in the console are signed with the user's name, and `*_key` reads `console:<email>`. A name sent in the request is ignored: the session already proves who it is.
- To let a person of the console approve adjustments, put their email in the rule's `approvers`. Their name does not count there, because two people can have the same one. API callers still declare an `approver`, as before.
- Wrong passwords are limited per email and address together, so failing on purpose with somebody's email does not lock them out. Much higher limits per address and per email slow down guesses that are spread out. A sign-in that works is never counted, and at most half the processors check passwords at the same time (`503 CONSOLE_BUSY` after five seconds in the queue).
- Anybody may turn on a second factor in "Minha conta": a code from an authenticator app (TOTP). Turning it on ends their other sessions and shows ten recovery codes once. Each code works once. Wrong codes are limited to 20 per hour for each email, whatever the address, and only somebody with the right password can spend them.
- An owner can turn off the factor of a colleague who lost the phone and the recovery codes, and the master key can do it for the operator's account (`PUT /console/users/:id` with `{"second_factor": false}`). Resetting a password by email does not. The only owner of a customer account who loses everything needs whoever runs the server to clear it in the database.
- The secrets are sealed with the same key as the provider credentials (`TRACT_RECON_SECRET_KEY`). If that key is lost or changed, nobody with a second factor can use the app's codes; recovery codes still work.
- Behind a proxy, set `server.trusted_proxies`. Without it every visitor shares one address, and one of them can use up the attempts of all. The server logs a warning when `X-Forwarded-For` arrives and the setting is empty. On a platform whose proxies have no fixed address but always overwrite a header with the visitor's, like `CF-Connecting-IP` behind Cloudflare, set `server.client_ip_header` to it instead.
- An owner may create API keys that last up to one year. Such a key cannot manage other keys. It is revoked when its creator is deactivated, stops being an owner or has the password set by somebody else; the answer lists the revoked keys in `revoked_keys`. Changing one's own password keeps them. For an integration that must not depend on a person, create the key with the master key.
- No API key may have a name that starts with `console:`, which marks a signed-in person in the records.
- Lost the only owner's password? The master key can set a new one: `PUT /console/users/:id` with `{"password":"..."}`.

### The module is observable

A reconciliation that runs unattended has to be visible, because "nothing arrived today" and "the pull has been broken for a week" look identical from the outside. The worker exposes Prometheus metrics on `:5001/metrics`:

| Metric | Attributes |
|---|---|
| `tract_reconciliation_pull_total` | `source`, `result` |
| `tract_reconciliation_pull_duration` | — |
| `tract_reconciliation_records_total` | `source`, `kind` (stored, already_known) |
| `tract_reconciliation_match_total` | `source`, `result` (matched, not_run) |
| `tract_reconciliation_findings_total` | `source`, `severity` |
| `tract_reconciliation_notification_total` | `result` |
| `tract_reconciliation_webhook_total` | `result` (accepted, duplicate, rejected, unavailable) |
| `tract_reconciliation_prune_deleted_total` | — |

Two choices worth naming. The attribute is the source **id**, not its name: a name is editable, and renaming one would split a series in two. And `match_total` counts `not_run` separately from `matched` — records arriving with no matching pass is either a missing ledger or a failed match, and both are worth seeing without reading logs.

The domain does not emit these. It returns a report with a per-source breakdown, and the edges turn that into counters. A reconciliation package that imported a metrics library would be a package that cannot be tested without one.

### The ledger side, by file or by push

`POST /reconciliation/ledger/import` takes a CSV, JSON, OFX, XLSX or XLS file; `POST /reconciliation/ledger/entries` takes entries as they are booked. Same table, same matcher, same idempotency — only the transport differs, because a monthly close and a real-time ERP feed are the same facts at different speeds.

The push is stricter about identity: `external_id` is **required**, while the file import derives one when the file has none. A monthly file is a closed set that gets re-sent whole; a push is an unbounded stream where a repeated entry is indistinguishable from a new one without an identity. Deriving one would silently merge two identical charges booked on the same day — the client would see one entry where it sent two.

Amounts in a push are **signed decimals**, because a ledger entry carries its direction in its sign. A statement line is the opposite: the direction is a separate column and the amount is a magnitude. Getting that backwards is how money out becomes money in.

A ledger **file** that marks its amounts `D`/`C` (or `Débito`/`Crédito`) is refused whole: in the books a debit to the bank account is money in, on the statement it is money out, and nothing in the file says which was meant. Send a signed amount without that column, use `Entrada`/`Saída`, or map `direction` in `field_map` to confirm that debit is money out.

A bad row is rejected with its reason and the rest of the batch is stored, so one malformed entry cannot hide a hundred good ones. A bad `occurred_at` rejects the whole request instead: that is a client bug, and importing the rest would hide it behind a count that looks almost right.

### A source's credential is never returned

A provider connector's bearer token lives in the source's `headers`, and those headers are sent on every pull. They are therefore treated as secret on the way out: `GET /reconciliation/sources` and `GET /reconciliation/sources/:id` return the header **names** with every value replaced by `********`. An operator can see that an `Authorization` header is configured without being able to read it — the response used to carry the token verbatim, which is a credential in the body of a GET.

The other half is what keeps redaction from becoming data loss. A client that reads a source, edits its name and sends the object back is sending the mask, not a new secret. A masked value means **unchanged**, and the stored credential is kept; a real value replaces it, so rotating an expired or leaked token still works. The mask a response emits and the mask an update recognises are the same constant, so a read-modify-write round trip cannot quietly write `********` into a credential that then fails at pull time.

The stored credential is kept only while it goes to the same place. When an update changes `kind`, the scheme, host or port of `url`, or the set of `allowed_hosts`, a masked value answers `400 GEN_VALIDATION_ERROR` and names the headers to send again. Otherwise anybody allowed to edit a source could point it at a server of their own and receive the credential there. This applies to API keys and to the console alike.

This closes the exposure over HTTP. The value is also **sealed at rest**: header values are encrypted with AES-256-GCM and stored as `enc:v1:<base64>`, so a database dump, a backup or a read replica does not contain a usable token.

The key comes from `TRACT_RECON_SECRET_KEY`. Without it the key is derived from `TRACT_TOKENIZATION_SECRET`, and without that nothing is sealed and the process logs a warning — degrading rather than refusing, because a ledger that stops accepting writes after an upgrade would be a worse failure than a plaintext token in a database the operator already controls. The exception is `billing.signup_enabled`: with it on, the server and the workers refuse to start without a key. Both need the same one, because the workers open what the server sealed.

The format is self-describing on purpose. A value without the `enc:v1:` prefix is read as plaintext, so rows written before sealing existed keep working and are sealed on their next write — no data migration, which is just as well because the key lives in the process and not in the database.

A sealed value read by a process with no key is an **error**, not a pass-through. Returning the sealed text would send `enc:v1:...` to the provider as a bearer token, and the resulting 401 would point at the provider instead of at the configuration.

### Matching explains itself

`POST /reconciliation/sources/:id/match` runs one pass over the source's records and stores a **run** with every pair it proposes. Each pair carries the evidence that produced it:

```json
{
  "external_id": "EXT-A-1796661154",
  "internal_ids": ["txn_e2a8c52a-…"],
  "score": 98,
  "status": "matched",
  "amount_diff": "0.00",
  "signals": [
    {"name": "amount",      "points": 60, "detail": "amount 100.00 matches exactly"},
    {"name": "reference",   "points": 20, "detail": "reference \"RECON-A-1796661154\" matches"},
    {"name": "date",        "points": 13, "detail": "16h apart"},
    {"name": "description", "points":  5, "detail": "shares alfa, cliente"}
  ]
}
```

The score is the sum of its signals, always. A pair that says `matched` and nothing else forces an operator to re-derive the reasoning by hand, which is the manual work the product exists to remove.

| Signal | Max | Fires when |
|---|---|---|
| amount | 60 | exact, or scaled down to 50 inside the declared tolerance (a fee); the effective tolerance is the fixed amount plus the percentage of the statement amount |
| reference | 20 | the document reference matches; 12 when one contains the other, because banks truncate |
| date | 15 | linear decay across the window (45 days by default, so a D+30 card settlement still scores 5) |
| description | 5 | shared words, ignoring the ones every row has ("pix", "tarifa", "ted") |
| only | 20 | no reference on the line, and nothing else with the amount in those days on either side |
| group | −5 per extra member | a sum is easier to hit by coincidence the more terms it has; waived when every member carries the record's reference |

Rows of the same statement document share identifier-like numbers found in their descriptions: when a sale line and its fee line carry the same E2E/transaction reference, the order number printed only on the sale line is also available to the fee line, so the fee can match the ledger entry booked under the order reference. Empty references are never grouped, and the inherited number still has to pass the normal amount, reference and window gates.

Three statuses come out of a pass, and they mean different things:

- **`matched`** — score ≥ 85 and no rival came within a point. No human needed. A bank line rarely carries the order number, so the reference has a stand-in: when a line and an entry have the same amount, and both sides have the same number of them on that day or up to three days later, they match with the signal `only`. Three of 79.90 on each side are three pairs. When the counts differ, or the two rows name different orders, they wait for a person. `require_reference` (or `--require-reference`) turns this off. On invented months with no reference at all and 2% of the sales unpaid, 98% of the lines of a shop with varied prices matched this way and none hid a missing payment; with five fixed prices and a busy shop almost nothing does, because the statement does not say enough.
- **`review`** — score ≥ 60 but below 85. A human should look.
- **`ambiguous`** — another *free* candidate scored within one point. The matcher is saying it cannot tell these apart, which is more useful than picking one and looking certain. The local report and JSON list every tied alternative (in the pair's `alternatives`, best-first) so a reviewer can compare them side by side instead of hunting for the rival by hand.

A run stores **one row per record it saw**, including the ones it could not explain: an unmatched record is stored with an empty `internal_ids` and no signals, so `GET /runs/:id/pairs?status=unmatched` answers *which line* is open, not just how many. A count tells an operator the size of the problem; the row tells them what to look at.

A ledger transaction is consumed **once**. The pre-existing engine takes the first internal transaction that satisfies the rules and never marks it used, so two external rows can pair with the same ledger entry and both report matched. That is how a reconciliation closes clean on books that do not balance.

The assignment is a **global greedy pass**: every pair is scored first, then the strongest pair anywhere claims both sides. Scoring record by record and consuming as you go would make the outcome depend on arrival order, and a close has to be reproducible months later. Ties break on amount difference, then time distance, then ids, so two runs over the same data produce the same pairs.

### Grouping: one settlement, many captures

With `allow_groups`, a record that no single transaction explains is matched against a **sum**. A provider pays out one settled amount that nets several captures, or one order is paid in a single credit while the ledger books each item separately; storing that as N separate pairs would lose the fact that they are one explanation. The search is bounded by a node budget so a pathological statement cannot hang the pass, and it prefers the explanation with more evidence, then an exact sum over one that only fits the tolerance, then the smallest group (two rows summing to the target is far less likely to be a coincidence than four).

The sum is not a free-for-all. Same-scheme different references never join a group, and once any member carries the record's document reference only entries carrying it can join. The reference signal fires only when **every** member carries it, and in that case the per-member group penalty is waived, because a member tied by the same document is not a coincidence. An exact-reference group also competes with a single pair that only fits the tolerance (the largest item in a batch can look like a fee on the total), while uncertain single pairs wait until after groups, so a same-amount Pix line without a reference cannot take an item the order needs.

### A pair is a proposal, never a posting

Nothing in the matching path touches the ledger. `POST /reconciliation/pairs/:id/review` records a human decision — `confirmed` or `rejected` — together with a **required** reviewer name, because an approval that does not say who gave it is not an audit trail. The authenticated key is recorded beside the name (`reviewed_by_key`), the same two facts a resolution and a close carry: the declaration says who claims to have checked, the key says what actually authenticated the call. A pair that already carries a decision refuses a second one with `409 RECON_ALREADY_REVIEWED`; the guard lives in the `WHERE` clause so two reviewers clicking at once cannot both succeed.

### Precision is part of the contract

`precise_amount` is minor units at the transaction's own precision, and a record's amount is minor units at the source's. The two may differ: a ledger may keep thousandths and a statement cents. `NormalizeMinor` converts explicitly and refuses to round: an amount that cannot be represented at the target precision is skipped rather than approximated.

### Exceptions are findings, not counts

A run that explains 98% of a statement has still left 2% a human must decide about, and the value is in saying precisely what is wrong with each of those 2%. Every exception carries a kind, a severity and a sentence naming the numbers:

| Kind | Severity | What it means |
|---|---|---|
| `missing_in_ledger` | high | the bank says money moved and the books never heard about it |
| `orphan_in_ledger` | high | the books claim money moved and the statement does not mention it |
| `ambiguous_match` | medium | more than one ledger transaction explains the line equally well |
| `amount_mismatch` | medium | the pair is accepted but the amounts differ — usually a fee somebody must book |
| `date_mismatch` | low | the pair is more than two days apart — usually a late settlement, sometimes a coincidence |

```
statement line "DOC-7" of 999.00 on 2026-12-07 has no ledger transaction inside the matching window
```

`GET /runs/:id/exceptions/summary` gives the open counts by severity for a panel; `?kind=` and `?status=` filter the list. Closing a finding requires a **stated resolution and a named reviewer**, and a closed finding refuses a second decision with `409`. `resolution` is enforced by a database constraint, so no code path can leave a half-closed finding behind — "resolved" with no explanation is indistinguishable from "ignored without looking", and this row is what an auditor reads months later.

Orphans are restricted to the statement's **own** period, widened to whole days. The candidate pool is deliberately padded by the matching window, and treating everything unconsumed as a finding would report next week's transaction as a problem — but the period has to be whole days, because date-only lines parse to midnight and a raw min/max would make a same-day reconciliation cover exactly one instant, hiding every transaction posted later that same day.

Dates in explanations are rendered in **UTC**. Date-only statement lines are stored at UTC midnight, and formatting them in a local zone moves every one of them a day backwards west of Greenwich — a row dated 07/12 reported as 06/12 is the kind of off-by-one that makes an operator stop trusting the whole report.

### Resolution prepares an entry; it never posts one

A finding says what is wrong. An adjustment draft says what to do about it, in the only form that can be posted: **two lines that sum to zero**, dated to the day the money moved, with a named approver attached. This module prepares that entry and stops there. It never writes to the ledger.

That boundary is the design. A reconciler that posts by itself is a program deciding, unattended, that the books were wrong and its own arithmetic was right — which is how most reconciliation incidents start. Three things stand between a draft and money:

| Gate | What it enforces |
|---|---|
| An explicit rule | both accounts, the ceiling and the approvers are named by the client, never inferred. No rule, no draft (`404 RECON_RULE_NOT_FOUND`) |
| A ceiling | `max_amount` per entry. A rule that can move any amount can empty an account after one bad parse (`422 RECON_ADJUSTMENT_TOO_LARGE`) |
| A named approver from the rule's own list | approval is authorised by the rule and re-checked when it happens, so a revoked permission cannot outlive its revocation (`403 RECON_NOT_AUTHORIZED`) |

Only money differences are bookable. `ambiguous_match` and `date_mismatch` are questions about *which* transaction this is, and an entry would answer a different question while leaving the real one open — they are refused with `409`, and a rule cannot even be created for them.

The direction of the correction is derived, not configured, and `ledger_account` is always the account the statement's own money lands in:

| Finding | The entry |
|---|---|
| `missing_in_ledger` | the statement's signed amount, so a 999.00 deposit debits the bank and credits the counterparty |
| `amount_mismatch` | the difference: 248.00 against a 250.00 ledger credits the bank 2.00 and debits the fee |
| `orphan_in_ledger` | the negation, reversing an entry the bank never showed |

Two invariants are enforced twice, in code and in the schema, because both are about money moving twice: an entry must balance, and a finding may have **at most one draft that is not rejected** (a partial unique index). A rejection is history, not a lock — it frees the finding for a better draft, and the reason stays attached to it.

A draft also records **which account the correction lands in** (`ledger_account`), rather than leaving it to be inferred from the first line. That matters downstream: a close finds the ledger side of each approved entry by account, so the sign of a correction — and therefore the residual of a signed record — cannot depend on the order two lines happened to be serialised in. An approved entry whose account matches no line blocks the close instead of contributing zero, because a residual that is wrong and looks authoritative is the one failure a signed record must not have.

An approved draft is still not a posting. Turning it into a journal entry is a separate, deliberate act by a separate caller.

### A close is a signed snapshot, not a recomputation

A close is the moment a reconciliation stops being a working document and becomes a record. It is one immutable row per run: the numbers as they stood, the findings that were still open when somebody signed, and who signed.

Two properties make it worth having rather than recomputing later:

- **It cannot lie.** Every number is copied from the run at the instant of the close and frozen there. A month later the ledger has moved and the pairs have aged; recomputing answers "what would this look like today", which is not the question an auditor asks.
- **It cannot be signed over an open question.** A close refuses while a high-severity finding is unexplained or a pair nobody judged is still waiting, and it names exactly which ones. "Closed" with a 999.00 line nobody looked at is worse than "not closed".

And it states the arithmetic it accepted:

| Number | What it is |
|---|---|
| `statement_total` | every statement line, summed |
| `ledger_total` | the ledger side of every accepted pair, summed |
| `difference` | statement − ledger: what the bank and the books disagree about |
| `adjustment_total` | approved corrections, summed by their ledger side |
| `residual` | `difference − adjustment_total`: the part nobody explained |

A non-zero residual is allowed — provided it arrives with a sentence saying why (`422 RECON_CLOSE_NEEDS_NOTE`, and the refusal already states the amount and all three inputs). Zero may be silent. That is the difference between a formality and a reconciliation: the number sits on the record, in front of whoever signed.

One run has one close, enforced by a unique index on `run_id`. A second signature loses on the index rather than overwriting the first, and the `409` names the close that already exists so the caller can read the record instead of retrying. `residual = difference − adjustment_total` is a **database constraint**, not a convention in code: a snapshot whose numbers do not follow from each other is refused. The period is a `DATE`, because a period that shifts by a day depending on the reader's timezone is a different period. The five amounts are `NUMERIC`, not `BIGINT`, because they are sums — no single amount overflows `int64`, a sum of them can.

```bash
curl -X POST localhost:5004/reconciliation/runs/$RUN/close \
  -H "X-Tract-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"closed_by": "ana@finance"}'

curl localhost:5004/reconciliation/runs/$RUN/close   -H "X-Tract-Key: $KEY"
curl localhost:5004/reconciliation/closes            -H "X-Tract-Key: $KEY"
curl localhost:5004/reconciliation/closes/$CLOSE_ID  -H "X-Tract-Key: $KEY"
```

### Matching is scoped to one ledger

A source reconciles against a single ledger: `config.ledger_id`, defaulting to the seeded `general_ledger_id` when omitted so existing sources keep working. `MatchRun` prefers a provider that implements `LedgerCandidateSource` and loads only that ledger's transactions inside the window — the bundled API does — and the matcher buckets by ledger and currency as a second gate, so a foreign candidate cannot pair even if a custom provider returns it. Records without a ledger stamp inherit the source's ledger; an unstamped candidate is treated as the default ledger, which is what callers that predate the field intended. Without the scope, a deployment with several ledgers in the same currency would match across them, and the same amount in another ledger could hide a real divergence.

---

## Project documents

These are written in Portuguese. They are working documents, not vendored dependencies:

- [ROTEIRO-ONBOARDING-ASSISTIDO.md](ROTEIRO-ONBOARDING-ASSISTIDO.md) — the 30-minute session with a real client: what to run, the six questions, what to write down, and how the answers decide what gets built next.
- [GUIA-ONBOARDING.md](GUIA-ONBOARDING.md) — customer onboarding: from `docker compose` to a first reconciliation and a signed close, with the error codes each failure produces.
- [COMO-RODAR-TRACT.md](COMO-RODAR-TRACT.md) — local run guide, including the Windows-specific pitfalls.

---

## Running the tests

```bash
go test ./...
```

Most tests use `miniredis` and `sqlmock`. Some packages — `api`, `database`, the root package, `internal/search`, `internal/cache`, `internal/lock` — connect to real Postgres, Redis and Typesense. That is why CI starts all three; running the full suite without them produces failures that say nothing about the code.

Those packages assume a passwordless local Postgres by default. To run them against a normal instance, point `TRACT_TEST_POSTGRES_DSN` at it — the `api`, `api/middleware` and `workflow` suites all honour it:

```bash
TRACT_TEST_POSTGRES_DSN="postgres://postgres:secret@127.0.0.1:5432/tract?sslmode=disable" \
  go test ./api/ ./api/middleware/ ./workflow/
```

The workflow engine has an opt-in suite that runs against a real database and proves crash recovery (a worker dies after posting, another claims the run and resumes without posting twice):

```bash
TRACT_TEST_POSTGRES_DSN="postgres://user:pass@127.0.0.1:5432/tract?sslmode=disable" \
  go test -run TestIntegration ./workflow/
```

On a machine with limited memory, build and test with reduced parallelism — the Go compiler otherwise exhausts the Windows commit limit:

```bash
GOGC=20 GOMAXPROCS=2 go test -p 1 ./...
```

Building the binary, note that the repository root is a **library** (`package tract`); the entrypoint lives in `./cmd`:

```bash
go build -buildvcs=false -o tract ./cmd
```

---

## Client libraries

TypeScript, Python, Go, Java, .NET and PHP, in [`sdk/`](sdk/README.md). They cover the whole API of an
account, send a transaction again without moving its money twice, and compare two files in
one call. Unlike the rest of this repository they are under the MIT license, so they can go
inside your product.

## Billing, plans and licenses

The commercial layer is opt-in. `billing.enabled` defaults to `false`, so a
self-hosted deployment that never sets it keeps its routes, quotas and startup
behaviour unchanged. When enabled, the API meters unique statement lines
accepted by ingestion (`POST /reconciliation/sources/:id/upload`, `/pull`,
`/push` — re-uploading a file deduplicates and is not metered twice) and
enforces the account's plan on those routes and on matching.

| Plan | Monthly | Yearly | Included lines / month | Overage |
|---|---|---|---|---|
| Free | R$ 0 | — | 300 (hard cap) | — |
| Starter | R$ 497 | R$ 4.970 | 5.000 | R$ 0,05 / line |
| Pro | R$ 1.497 | R$ 14.970 | 50.000 | R$ 0,03 / line |
| Enterprise | on request | on request | unlimited | — |

Every account gets one 14-day Pro trial with no card (`POST /billing/trial`).
Free and trial plans are hard caps: a blocked request answers `402` with
`BILL_QUOTA_EXCEEDED` and the entitlement in `error_detail.details`. Paid plans
do not stop at the limit. Each line over it is priced as it arrives, at the plan's
overage rate, and shown in `overage_lines` and `estimated_overage_cents`. What was used
in a trial, or under another plan, in the same month is not counted.

With Pix, the lines over the plan become a charge of their own when the month ends, with
ten days to pay, whether the plan is paid by the month or by the year. Less than R$ 10,00
waits to be added to the next month. While one of these charges is more than ten days
late the plan stops at its limit, and goes on again when it is paid or the customer says
they paid.

Endpoints:

- `GET /billing/plans` — public catalog (no key required).
- `GET /billing/subscription` — subscription, entitlement, usage, plans, providers.
- `POST /billing/trial` — start the one-time trial.
- `POST /billing/checkout` — `{plan_id, interval, payer}`; returns the provider's hosted checkout URL, or starts the charges by Pix.
- `GET /billing/invoices`, `POST /billing/invoices/:id/claim`, `POST /billing/cancel` — the account's Pix charges.
- `GET /billing/receipts`, `PUT /billing/receipts/:id` — the operator confirms payments.
- `GET /billing/usage` — current period and recent history.
- `POST /billing/license` — signed offline license token, for plans that include it (Pro and Enterprise) and trials.
- `POST /billing/webhooks/:provider` — provider webhook; `paddle` verifies the
  `Paddle-Signature` HMAC over `ts:body`, applies `subscription.*` events
  idempotently and ignores the rest.

The same panel appears in `/reconciliation/ui` ("Plano e uso"): plan status,
usage bar, trial button, checkout buttons and license download.

Configuration (`tract.json` → `billing` or `TRACT_BILLING_*` env vars):

- `enabled`, `default_owner` (account for master-key traffic, default `default`).
- `signup_enabled` — public signup; see [Accounts](#accounts).
- `paddle_api_key`, `paddle_webhook_secret`, `paddle_base_url`.
- `paddle_price_starter_monthly`, `paddle_price_starter_yearly`,
  `paddle_price_pro_monthly`, `paddle_price_pro_yearly` — Paddle price ids.
- `pix_key`, `pix_name`, `pix_city` — sell by Pix, straight to a key of yours.
- `license_private_key`, `license_public_key` — hex Ed25519 keys. The private
  key stays on the issuing deployment; self-hosted installs verify with the
  public key. Without one, the server makes its own and keeps it in the database,
  sealed with `TRACT_RECON_SECRET_KEY`. If that secret changes, no more licenses
  are issued until it is back, and the ones already issued stay good.

Paddle setup: create the BRL prices in Paddle, register a webhook destination
pointing at `https://<your-api>/billing/webhooks/paddle` subscribed to
`subscription.*`, then fill the four `paddle_price_*` ids plus the API key and
notification secret. `GET /billing/plans` and checkout refuse a plan with no
configured price rather than guessing.

Selling by Pix needs no payment company, contract or API key: set the three `pix_*` with
your own Pix key and the name and city of its holder. The console shows each customer a QR
code with the exact amount. With it set, plans are not sold through Paddle.

- **You confirm each payment** under **Plano e uso**, signed in to the operator's account:
  no bank tells the server that the money came. The customer can say they paid, which puts
  the charge first in your list and gives nothing by itself.
- **Your bank statement does the looking.** Send it in the same screen, as OFX, CSV or
  Excel, and Tract suggests what to confirm: by the identifier in the Pix code, by the
  amount and the payer's name, or by the amount alone, which comes unchecked. The file is
  not stored. A line pays one charge only, even when the statement is read again.
- The next charge appears 10 days before it is due, and goes by email 7 days before when
  the deployment sends email. The workers check it every morning.
- The first charge is due when the trial, or the period paid under another plan, ends. One
  confirmed late counts from the day it was confirmed.
- A renewal has 3 days of grace. After 10 days late, or 3 for a first charge, the
  charges stop. One the customer says they paid waits for you.
- Lines above the plan are shown as an estimate and are not charged.

### Accounts

`signup_enabled` opens two ways in. The console's "Criar conta"
(`POST /console/auth/signup`) creates an account, its owner with a password and the
trial, and signs the owner in without issuing an API key; it stays closed until the
operator has created the first user, so that a visitor cannot take that place.
`POST /signup` creates an account and its API key, for integrations.
Each account has its own reconciliation data: sources, statements, imported
ledger entries, runs, findings, adjustments and closes. An identifier of another
account answers `404`, exactly like one that does not exist.

The account comes from the API key. Keys whose owner starts with `acct_` belong
to that account, including the ones it creates for itself. The master key and
every other key work on the operator's own account, `default`, which is the only
one a self-hosted deployment has.

An account also has a ledger of its own: `/ledgers`, `/balances`, `/identities` and
`/transactions`, up to 100, 10,000 and 10,000 of the first three (`LGR_ACCOUNT_LIMIT`).
How many transactions, people and connected providers it may have depends on its plan
(`BILL_PLAN_LIMIT`, and `limits` at `/billing/plans`). A plan that ends takes nothing away.
It is the account's alone. The operator's keys neither read it nor move money in it, and
what happens in it goes to neither the search index, the webhooks nor the hooks of the
operator. In PostgreSQL, a transaction between two accounts is refused whatever the code
above asks for.

A statement can be compared with that ledger instead of an imported file of sales: give the
source `config.balance_id`, the balance that is this account at the bank (`@banco`). What
entered the balance is positive and what left it is negative, only what is `APPLIED` counts,
and the date is `effective_date`. It works for the operator too, whatever
`TRACT_RECONCILIATION_CANDIDATE_SOURCE` says.

Two accounts may both have an order `1001` and a balance `@caixa`. They are stored as
`acct_a:1001` and `@acct_a:caixa`, and the API puts the name on and takes it off, so an
account never sees it. Whoever reads the database does. Balances named with `@` live in
the account's own general ledger, created on first use; `general_ledger_id` stands for it.

An account does not reach:

- **Batches** (`/transactions/bulk` and `/transactions/inflight/bulk`), `atomic`, fund
  lineage, balance monitors and identity tokenization, for now. Nor does it get webhooks
  of its own yet: it asks for the state of a transaction.
- **The operator's ledger.** Reconciliation matches only against the entries the
  account imported (`/reconciliation/ledger/import` and `/entries`), whatever
  `TRACT_RECONCILIATION_CANDIDATE_SOURCE` says, and `config.ledger_id` is refused.
- **The ledger reconciler**: `/reconciliation/upload`, `/matching-rules`,
  `/start`, `/start-instant` and `/reconciliation/:id` answer `403`.
- **Workflows, hooks and the rest of the API.** Its key has no scope for them.
- **Provider webhooks.** Their secret is one per deployment, so a delivery for an
  account's source answers `404`. The scheduled pull covers those sources.
- **The operator's notifications.** Scheduled runs of an account notify nobody.

The server does not start with `signup_enabled` on and `server.secure` off:
without authentication every account would share the operator's data.

#### Email

The console confirms addresses and recovers passwords by email once these are set. All
three are needed; with only some of them the server does not start.

| Setting | Environment | Example |
|---|---|---|
| `email.smtp_address` | `TRACT_EMAIL_SMTP_ADDRESS` | `smtp.example.com:587` |
| `email.from` | `TRACT_EMAIL_FROM` | `Tract <no-reply@example.com>` |
| `email.console_url` | `TRACT_EMAIL_CONSOLE_URL` | `https://app.example.com/app/` |

`TRACT_EMAIL_SMTP_USERNAME` and `TRACT_EMAIL_SMTP_PASSWORD` sign in to the server. Port
465 is TLS from the start; any other must offer STARTTLS, except on this machine.

- The link to choose a new password works once and lasts one hour. Asking for it answers
  the same whether or not the email has an account.
- A customer who has not confirmed their email uses the account, but cannot create users or
  API keys. The operator's own people are not asked.
- A reset ends the person's sessions. It also revokes their API keys if the email had never
  been confirmed, because somebody else may have opened the account with it.
- Links are stored as a hash. How many each address and mailbox may ask for is counted per
  process.

#### Activity

**Atividade** in the console, for owners, shows who did what in the account and when, and
exports it as CSV. It is also at `GET /console/activity`.

- It covers sign-ins, users, the company sign-in, API keys, the plan and its payments,
  sources, runs, findings, adjustments, closes, workflows and hooks. Names are kept as
  they were on that day.
- The ledger's own transactions, and what integrations send all day, are not in it: they
  have records of their own. `api/audit.go` lists every route and why, and a test refuses
  a new one that is in neither list.
- Refused attempts, such as a wrong password, are not recorded.
- PostgreSQL refuses to change or remove an event. Whoever owns the database can still
  undo that.
- The event is written right after the action. If that fails, the action stands and the
  server logs an error.

#### Company sign-in

An owner lets the people of the account come in through the company's own provider, under
**Login da empresa** in the console. It speaks OpenID Connect: Google Workspace, Microsoft
Entra, Okta, Auth0, Keycloak and the like. There is no SAML.

| Setting | Environment | Example |
|---|---|---|
| `console.url` | `TRACT_CONSOLE_URL` | `https://app.example.com/app/` |
| `console.assistant_hosts` | `TRACT_CONSOLE_ASSISTANT_HOSTS` | `claude.ai,chatgpt.com` |
| `console.sso_allow_private` | `TRACT_CONSOLE_SSO_ALLOW_PRIVATE` | `false` |
| `console.preview` | `TRACT_CONSOLE_PREVIEW` | `false`; `true` warns people that the deployment is only for trying Tract |

`console.url` is the console's public address. Without it `email.console_url` is used, and
without both the company sign-in stays off. `sso_allow_private` accepts a provider on a
private network. Turn it on only when every account of the deployment is trusted, because
an account chooses the address this server calls.

- **The domain is proved with a DNS record**, and belongs to one account. Until then nobody
  comes in through the provider.
- **A person is the provider's identifier, not the email.** The email finds the user the
  first time only. If it is given to somebody else, that person is refused until an owner
  unlinks the user.
- **Google accounts must belong to the company's Workspace.** A personal account opened with
  a company address is refused. A Microsoft provider needs the directory ID.
- Who is not registered yet enters as viewer or finance, or not at all. Never as owner.
- An owner can turn passwords off for everybody except owners, after one sign-in worked.
  Owners keep theirs, so that a provider that is down locks nobody out for good.
- These sessions last 12 hours at most. Somebody removed from the provider keeps the open
  one until then; deactivating the user in Tract ends it at once. API keys do not end with
  the session.
- The second factor of Tract is not asked: it is the provider's to ask.

#### Offline licenses

Offline licenses for self-hosted contracts (no database, no config file):

```bash
tract license keygen                       # prints public_key= and private_key=
tract license issue --private-key "$PRIV" --owner acme --plan enterprise --days 365
tract license verify --token "$TOKEN" --public-key "$PUB"
```

---

## Known limitations

Stated plainly, because they matter when evaluating this for production:

- **The ledger is single-tenant for now.** Every ledger, balance, identity and transaction has an owner, and PostgreSQL refuses a transaction between two owners, however it is written. But the API does not take an account to the ledger yet: ledger, transaction, workflow and hook routes work for the operator only. Only reconciliation, billing and API keys are split [by account](#accounts), in the application's queries: PostgreSQL row-level security is not used. The plan quota is not applied to an account's scheduled pulls yet.
- **The console covers reconciliation only.** Ledgers, transactions, identities and hooks have no screen. The other web surfaces are the Asynq queue dashboard and the workflow studio at `/studio`. The company sign-in speaks OpenID Connect only, for one email domain per account, and an account cannot require the second factor of its people. On Windows the Asynq dashboard's HTML routes return `400 unexpected path prefix` because `asynqmon` uses `filepath.Abs` on a URL path; the JSON API under `/monitoring/api/*` works.
- **Parallel fan-out is not implemented.** `parallel` nodes are rejected by the validator rather than executed sequentially with different semantics.
- **Conditions are comparisons, not a language.** `key == value` and `key != value` only — no arithmetic, no nesting. Deliberate: a predicate in a financial flow should be reviewable at a glance.
- **License enforcement is opt-in.** Plan quotas are enforced only when `billing.enabled` is set; self-hosted binaries do not refuse to start without a license token. Ed25519 licenses can be issued (`tract license issue`) and verified offline (`tract license verify`); wiring a token into startup gating is left to the operator. Plans are sold by Pix with the operator confirming each payment, or by card through Paddle; there is no boleto and no automatic Pix confirmation.
- **Reconciliation and search are optional paths** and are not exercised by the default quick start.
- **`server.ssl` is off by default.** Do not expose the API port directly to the internet without a reverse proxy.

---

## License

Business Source License 1.1 — see [LICENSE.md](LICENSE.md) and [NOTICE](NOTICE).

You can read, copy, modify and redistribute the code, and use it for
development, testing and evaluation. **Production use requires a commercial
license** from the copyright holder; write to j4633705@gmail.com. On 2030-12-07
this version converts to Apache License 2.0 and the restriction disappears.

This is not an Open Source license, and the project does not claim to be one.
