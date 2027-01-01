# Assistants: Claude and ChatGPT reading an account

Somebody with an account can let Claude, ChatGPT or another assistant read it, and ask "o que não bateu este mês?" there. The server answers MCP itself at `/mcp`. Nothing is installed, and no password or API key leaves Tract.

This is for the people of an account. To give a model the ledger of a server you run, there is also [`tract-mcp`](mcp.md), which you install and give an API key.

## What an assistant may do

- **Only read.** Every tool is a `GET` of the API, and the server refuses anything else from an assistant.
- **Only what the person may read.** The tools ask the API as the person who connected the assistant, by the role they have at that moment. The ledger tools work for owners only.
- **Never** keys, billing, users, webhooks or the identities behind balances, whoever connected it. Names do appear where somebody signed a close or decided a finding.

What it reads goes to the company that runs the assistant. The page where the person agrees says so.

## Turning it on

It is on when the server knows its public address, which ends in `/app/`:

| Setting | Variable | Default |
|---|---|---|
| `console.url` | `TRACT_CONSOLE_URL` | `email.console_url` |
| `console.assistant_hosts` | `TRACT_CONSOLE_ASSISTANT_HOSTS` | `claude.ai,chatgpt.com` |

`assistant_hosts` are the sites whose assistants are accepted, separated by commas. Each one says its own name on the page where people decide, so list only the ones you trust to be who they say.

People connect at **Assistentes** in the console, which has the address to paste. Any Claude plan takes it. ChatGPT takes an address of your own only on Business, Enterprise and Edu.

## The tools

| Tool | Answers |
|---|---|
| `resumo_da_conciliacao` | How each source stands, over every statement sent, and the last close |
| `listar_divergencias` | What did not match, one by one, for a period or a source |
| `listar_conciliacoes` | The reconciliations done |
| `pares_para_revisar` | Pairs left for a person to confirm |
| `listar_fechamentos` | Periods somebody signed |
| `buscar_pagamentos` | Payments, with fees, refunds and totals |
| `conferir_taxas` | Fees charged against the contract |
| `saldos_do_livro`, `lancamentos_do_livro` | The account's own ledger, for owners |

Names and descriptions are in Portuguese, which is what the people who see them in the assistant read. A cut list says that it was cut, and a period nobody reconciled is never reported as fine.

## How one gets in

OAuth 2.1, as the MCP specification asks:

1. `/mcp` answers `401` and points to `/.well-known/oauth-protected-resource/mcp`, which names the server that gives access: this one.
2. `/.well-known/oauth-authorization-server` says how to ask.
3. The assistant opens `/oauth/authorize`, which goes to the console. The person signs in if they have to, sees who is asking, and decides.
4. The assistant trades the code at `/oauth/token`, with the PKCE verifier only it has.

The assistant names itself with an address where it publishes its name and where it may be answered (a Client ID Metadata Document). There is no registration, and so nothing for a stranger to fill.

| | Lasts |
|---|---|
| Code | 5 minutes, once |
| Access token | 8 hours |
| Connection | 90 days without use. 30 days in all when the person came in through the company's sign-in |

Tokens are kept as hashes and looked up on every request, so a connection ends at once when somebody disconnects it, when the person is deactivated, or when somebody else resets their password. A renewal token changes every time it is used. One that is used again after five minutes ends the connection, because two programs have it.

One connection may make 120 calls at once and 1,200 an hour.

## Trying it

```bash
claude mcp add --transport http tract https://tract.example.com/mcp
```

Then `/mcp` inside Claude Code opens the page that asks.
