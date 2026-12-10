# Plano — Connector de reconciliação Stripe (`kind=stripe`)

> Objetivo: fechar o ciclo diário de conciliação com a Stripe. O connector puxa
> **balance transactions** e as normaliza em `Record`s, reaproveitando todo o
> matching/close existente. É o molde do connector AbacatePay
> (`reconciliation/abacatepay.go`), com as armadilhas próprias da Stripe.

## Escopo

- **Dentro:** novo `KindStripe`, endpoint de pull, parser, paginação, validação
  de source, onboarding por token (`/reconciliation/connect/stripe`), migration
  do CHECK constraint, OpenAPI, docs.
- **Fora:** webhook de reconciliação Stripe (os eventos de pagamento já chegam em
  `/payments/webhooks/stripe`); multi-conta Connect.

## Fonte do dado (Stripe)

`GET /v1/balance_transactions` com `created[gte]`/`created[lt]` (unix seconds),
**`currency=<moeda da source em lowercase>`** (uma conta Stripe pode ter várias
moedas; sem o filtro a source misturaria moedas e a conversão de precisão
quebraria), `limit=100`, `starting_after=<cursor>`; resposta `{data[], has_more}`.
Campos por transação: `id`, `amount` (**já assinado**, unidade mínima da moeda),
`fee` (positivo), `net`, `currency` (lowercase), `created` (unix), `type`,
`source` (id do objeto: `pi_…`/`ch_…`/`tr_…`), `description`.

## Normalização (o ponto que decide se o dinheiro bate)

- **`amount` já é assinado** — diferente do AbacatePay (unsigned + `balanceEffect`).
  O connector **nunca** infere sinal: usa o valor como veio.
- **Bruto + taxa separados, como o ledger faz.** Cada balance transaction vira:
  - `ExternalID = <txn>#gross` → `amount` (sinal preservado);
  - e, quando `fee != 0`, `ExternalID = <txn>#fee` → **`-fee`**.
  Colapsar em `net` faria toda transação com taxa virar `amount_mismatch` contra
  um ledger correto. `fee == 0` → só o registro bruto.
- `Reference` = `source` (id do objeto) com fallback para o id da transação.
- `OccurredAt` = `created` (unix) em UTC; `Description` = `type` · `description`.
- **Precisão da moeda:** Stripe conta na menor unidade da moeda (JPY = 0 casas,
  BRL/USD = 2, KWD = 3). Converter para a precisão da source com
  `NormalizeMinor` e o expoente da moeda; divisão inexata/overflow → erro de
  linha (mesmas sentinelas do parser atual), nunca arredondar.
- `Currency` = `strings.ToUpper(currency)`.

## Paginação e erros

- Loop com `starting_after`, limite de páginas (`maxPages=200`) — parar em
  `has_more=false`, página vazia ou cursor repetido; estourar → `ErrTooManyRecords`.
- 401/403 → `ErrProviderRejected`; demais não-2xx → `ErrProviderUnreachable`;
  redirect → erro (mesmo tratamento do AbacatePay). O base URL é **do operador**
  (`reconciliation.stripe_base_url`, env `TRACT_RECONCILIATION_STRIPE_BASE_URL`),
  nunca da source (SSRF), default `https://api.stripe.com`.

## Superfícies a alterar

| Arquivo | Mudança |
|---|---|
| `reconciliation/model.go` | `KindStripe = "stripe"`; `Validate` aceita o kind, exige header `Authorization`, proíbe `url`/`records_path`/`field_map` (espelho do AbacatePay); mensagem de erro atualizada |
| `reconciliation/pull.go` | `isPullable` inclui `KindStripe` |
| `reconciliation/ingest.go` | `HTTPProvider.StripeBaseURL` + dispatch `KindStripe → fetchStripe` |
| `reconciliation/stripe.go` (novo) | `StripeBalanceURLAt`, `ParseStripeBalanceTransactions`, `fetchStripe` |
| `reconciliation/onboard.go` | `ConnectStripe(ctx, token, name, currency, cands)` espelhando `ConnectAbacatePay` (strip "Bearer ", probe antes de salvar, default name "Stripe", currency default "BRL") |
| `api/reconciliation_connect.go` | rota `POST /reconciliation/connect/stripe`; `ConnectProviderRequest` ganha `currency` opcional |
| `openapi/tract.yaml` | rota nova documentada (o teste de contrato exige) |
| `config/config.go` | `Reconciliation.StripeBaseURL` + env |
| `cmd/server.go`, `cmd/workers.go` | wiring do base URL no `HTTPProvider` (onde o AbacatePay é montado) |
| `sql/1795700000.sql` | recria `reconciliation_sources_kind_check` com `'stripe'`; Down volta ao conjunto com abacatepay |

## Testes

- URL builder: `created[gte]/[lt]`, `currency` (lowercase da source),
      `limit=100`, cursor, base URL override.
- Parser: sinal preservado; fee gera segundo registro negativo; fee 0 gera um só;
  `created` inválido → erro de linha; moeda zero-decimal (JPY) e 3 casas (KWD);
  conversão inexata/overflow → erro; referência do `source`.
- Fetch: duas páginas (cursor), `has_more=false`, cursor repetido (para), 401 →
  `ErrProviderRejected`, 5xx → `ErrProviderUnreachable`, redirect recusado.
- `Source.Validate`: stripe sem header → erro; com `url`/`field_map` → erro.
- Onboarding: probe antes de salvar (token ruim não cria source), prefixo Bearer
  removido, currency default.
- API: rota connect stripe (stub de transporte), OpenAPI contract.

## Fases

### Fase 1 — Kind, validação e migration ✅ (10/12/2026)
- [x] `KindStripe`, `Validate` (exige Authorization, proíbe url/field_map),
      mensagem, `isPullable`, migration `1795700000` (5 kinds; Down volta a 4).

### Fase 2 — Connector ✅ (10/12/2026)
- [x] `reconciliation/stripe.go`: URL (`created[gte]/[lt]`, `currency`,
      `limit=100`, `starting_after`), parser `UseNumber` com `#gross`/`#fee`
      (fee negativo vira crédito), expoente por moeda, `MaxMinorAmount`,
      fetch com paginação/limite/401/5xx/HTTPS obrigatório.
- [x] `HTTPProvider.StripeBaseURL` + config + wiring em `cmd/workers.go` (2
      pontos) e `api/reconciliation_v2.go` (M1).
- [x] Testes: URL, parser (sinais, fee, JPY/KWD, inexato, overflow, cursor),
      paginação TLS, 401, HTTP recusado, validação de source.

### Fase 3 — Onboarding e API ✅ (10/12/2026)
- [x] `ConnectStripe` (probe-antes-de-salvar, precisão = expoente da moeda,
      token normalizado) via helper compartilhado `connectProvider`;
      `ConnectProviderRequest.Currency` opcional.
- [x] Rota `POST /reconciliation/connect/stripe` + OpenAPI; testes de probe
      (sucesso e 401 sem persistir).

### Fase 4 — Docs + review ✅ (10/12/2026)
- [x] `docs/connectivity-stripe.md` (seções "Reconciliation connector" e escopo
      multi-movimento).
- [x] Review final (Opus): **APROVADO**, zero correções obrigatórias.
      Extras aplicados: teste de fallback da `Reference`/descrição.

## Verificação

```bash
go build -p 1 ./...
go test ./reconciliation/ ./api/ -run 'Stripe|ReconciliationConnect|OpenAPI' -count=1 -p 1
gofmt -l nos arquivos alterados
```
(Disco C: cheio; cache em `F:`.)

## Revisão incorporada (Opus, 10/12/2026)

- **M1 — wiring do reconService.** `api/reconciliation_v2.go` também precisa de
  `provider.StripeBaseURL = conf.Reconciliation.StripeBaseURL`; sem isso o
  probe/pull disparado pela API ignora o sandbox. `cmd/workers.go` tem **dois**
  pontos de montagem do `HTTPProvider` (linhas ~653 e ~695) — atualizar ambos.
- **M2 — precisão da source no ConnectStripe.** `Precision = 10^expoente(moeda)`
  (JPY=1, BRL/USD=100, KWD=1000), não hardcode 100.
- **M3 — parser.** `json.Decoder.UseNumber()` obrigatório; `amount`/`fee`/`created`
  via `json.Number`; `fee` pode ser **negativo** (estorno) e é aceito; após
  `NormalizeMinor`, rejeitar `Abs > MaxMinorAmount` (BIGINT).
- **M4 — `Reference`.** Para `type=payment`, `source` é o **charge (`ch_…`)**, não
  o PaymentIntent; documentar que a referência é corrobativa (o matcher decide por
  amount+data+moeda) e usar fallback para o id da transação quando `source` for
  nulo.
- **M5 — HTTPS.** Validar o scheme do `StripeBaseURL` antes de mandar
  `Bearer sk_…`; `http://` (typo) vazaria a secret key em claro.
- **M6 — CHECK.** Up com os 5 kinds `('file','http','push','abacatepay','stripe')`;
  Down volta a 4 (com abacatepay).
- Opcionais documentados: **todo** movimento do saldo é conciliado (payout,
  transfer, stripe_fee…), não só pagamentos; uma source por moeda (conta
  multi-moeda); `ConnectProviderRequest.Currency` ignorado pelo ConnectAbacatePay.
