# MCP server — read-only access to the ledger

`cmd/tract-mcp` exposes a Tract ledger to a model over the Model Context Protocol. It is the cheapest half of the AI-native layer: an agent that can *read and explain* the ledger, without the ability to move a cent.

## Why read-only

A ledger is money. An agent that can write is a liability, and the upside is small: whoever needs to move money uses the API, with a key they chose and a review they control.

Every tool here is a `GET`. If a write surface is ever added, it belongs in a separate server with an explicit approval step — not behind a flag on this one.

## Why over the HTTP API and not the database

- The API enforces the invariants; the database would let an agent bypass them
- The audit trail is the same one operators see
- The agent never receives a database credential, only a scoped API key
- No new security surface: the same routes, the same authentication

## Tools

| Tool | Route | Answers |
|---|---|---|
| `list_ledgers` | `GET /ledgers` | "which ledgers exist" — start here when the ledger is unknown |
| `list_identities` | `GET /identities` | "who owns this balance" |
| `list_balances` | `GET /balances` | "which balances exist" |
| `get_balance` | `GET /balances/:id` | "what is this balance now" |
| `balance_at` | `GET /balances/:id/at` | "what was it on the 1st" |
| `balance_lineage` | `GET /balances/:id/lineage` | "where did this money come from" |
| `list_transactions` | `GET /transactions` | "what moved recently" |
| `get_transaction` | `GET /transactions/:id` | "what are the postings" |
| `find_transaction_by_reference` | `GET /transactions/reference/:ref` | "did this charge already post" |
| `get_workflow_run` | `GET /workflow-runs/:id/steps` | "what happened in this run" |
| `list_reconciliation_exceptions` | `GET /reconciliation/runs/:id/exceptions` | "what did not match, and why" |
| `explain_reconciliation_pair` | `GET /reconciliation/pairs/:id` | "why did this pair match" |

Twelve tools, all `GET`. `balance_lineage` and `explain_reconciliation_pair` are the two that matter. They return the *reason* — the postings behind a balance, the rule behind a match — so the model can explain instead of infer. Most ledger integrations can only hand an agent a number.

## What the server tells the client about itself

Every tool carries `readOnlyHint: true`, `idempotentHint: true` and `openWorldHint: false`. The spec tells clients to treat annotations as untrusted unless the server is trusted, but a client that does trust them can skip the confirmation prompt — and there is nothing here to confirm. A tool that forgot the hint would either make a client prompt for a confirmation nobody needs, or teach it that writes are possible.

`TestServerExposesOnlyReadOnlyTools` asserts this over the wire: it connects a real client through an in-memory transport and fails if any tool is missing a title, a description or the read-only hint.

## Bounds

Three limits keep a model from hurting itself:

| Limit | Value | Why |
|---|---|---|
| Result size | 120 KB, cut at a line boundary with a visible note | a list with `limit=1000` can exceed a context window, and a silent truncation looks like a complete answer |
| Page size | `limit` clamped to 100 | the API would happily answer 100000 |
| Call rate | 10/s, burst 20 | the spec asks servers to rate limit invocations; this is the cheapest honest version |

A truncated result says so in the text. A silent cut is worse than an error, because the model fills the gap with invention.

## Running

```bash
go build -o tract-mcp ./cmd/tract-mcp/

TRACT_API_URL=http://127.0.0.1:5004 \
TRACT_API_KEY=<your key> \
./tract-mcp
```

The transport is stdio. Diagnostics go to stderr, because stdout carries the protocol.

| Variable | Default | Notes |
|---|---|---|
| `TRACT_API_URL` | `http://127.0.0.1:5004` | `http` is refused for non-loopback hosts: the key would travel in cleartext |
| `TRACT_API_KEY` | — | sent as `X-Tract-Key`; the API refuses calls when `server.secure` is true and this is empty |

## Claude Desktop

```json
{
  "mcpServers": {
    "tract": {
      "command": "C:\\caminho\\para\\tract-mcp.exe",
      "env": {
        "TRACT_API_URL": "http://127.0.0.1:5004",
        "TRACT_API_KEY": "sua-chave"
      }
    }
  }
}
```

## What the model sees on failure

A non-2xx response comes back as `isError: true` with the API's own message:

```
Tract API returned 401: {"error": "unauthorized"}
```

That matters more than it looks: an empty success would invite the model to invent a plausible balance. A named failure cannot be filled in.

## Verifying without a running API

The protocol is newline-delimited JSON-RPC, so a probe is three lines:

```bash
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"p","version":"1"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' \
  | { cat; sleep 3; } | TRACT_API_KEY=x ./tract-mcp
```

The `sleep` is not decorative: the server exits on stdin EOF, so piping a file straight in closes the pipe before the responses flush.

## Not implemented, deliberately

- Any write, capture, refund or workflow start
- Direct database access
- HTTP transport. The server answers MCP itself for the people of an account, who sign in and agree: see [assistants](assistants.md)
