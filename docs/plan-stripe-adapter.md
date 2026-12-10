# Plano — Adapter Stripe (`internal/providers/stripe`)

> Objetivo: segundo provider atrás do registry, provando o multi-provider de
> ponta a ponta e destravando cartão/autorização/captura, que o AbacatePay não
> cobre. O contrato `providers.Provider` não muda; o adapter implementa os 8
> métodos com HTTP cru (sem SDK), no molde do AbacatePay.

## Escopo e não-escopo

- **Dentro:** adapter de pagamentos (create/checkout, authorize/capture,
  refund, transfer via Connect, webhook signature+parse, Classify), config,
  registro no builder, testes.
- **Fora:** connector de reconciliação Stripe (`reconciliation/stripe.go`),
  projeção de eventos, payout de Connect account (ver mapeamento abaixo), SDK.

## Configuração (`config.PaymentsConfig`)

```go
StripeAPIKey        string `json:"stripe_api_key"        envconfig:"TRACT_PAYMENTS_STRIPE_API_KEY"`
StripeWebhookSecret string `json:"stripe_webhook_secret" envconfig:"TRACT_PAYMENTS_STRIPE_WEBHOOK_SECRET"`
StripeBaseURL       string `json:"stripe_base_url"       envconfig:"TRACT_PAYMENTS_STRIPE_BASE_URL"` // sandbox/stub
StripeSuccessURL    string `json:"stripe_success_url"    envconfig:"TRACT_PAYMENTS_STRIPE_SUCCESS_URL"`
StripeCancelURL     string `json:"stripe_cancel_url"     envconfig:"TRACT_PAYMENTS_STRIPE_CANCEL_URL"`
```

- `stripe` é registrado no builder **somente quando `StripeAPIKey` não está vazio**
  (diferente do AbacatePay, que é sempre registrado por compatibilidade).
- `SuccessURL`/`CancelURL` são exigidas por `InitiatePayment`/`Authorize`; vazias
  → `InvalidRequestError` (terminal), sem HTTP.
- Webhook secret vazio → `ParseWebhook` fail-closed (`ErrWebhookNotConfigured`).

## Cliente HTTP (molde `abacatepay/client.go`)

- `netguard.NewClient` (timeout 30s, sem redirects, sem proxy de env), base URL
  `https://api.stripe.com` (ou stub), HTTPS obrigatório.
- Auth: `Authorization: Bearer <secret key>`.
- `Idempotency-Key: <req.IdempotencyKey>` em todo POST (Stripe honra por 24h).
- Form encoding (`application/x-www-form-urlencoded`) — a API da Stripe usa form,
  não JSON. Erros vêm em JSON (`{"error":{type,code,message,decline_code}}`).
- Redaction de API key/webhook secret em mensagens de erro (padrão AbacatePay).
- Limite de resposta 2 MiB; redirect recusado = terminal.

### Dinheiro

Stripe usa inteiro na menor unidade da moeda. Reaproveitar a regra do AbacatePay:
`stripeAmount = MinorUnits * 100 / Precision` **somente quando exato**, em
`big.Int`, cabendo em int64; moeda em lowercase (3 letras). `Money.ValidatePositive`
já é chamado pelas atividades; o adapter valida de novo antes do HTTP.

## Mapeamento dos 8 métodos

| Método | Stripe | Detalhes |
|---|---|---|
| `InitiatePayment` | `POST /v1/checkout/sessions` (`mode=payment`) | `payment_method_types[]`: `PIX` → `pix`, `CARD` → `card`; `line_items[0][price_data]` com `unit_amount`, `currency`, `product_data[name]`; `success_url`/`cancel_url` da config; devolve `RedirectURL` = `session.url`, `ExpiresAt` = `expires_at`, `PaymentID` = `cs_…`, estado `pending` |
| `Authorize` | Checkout Session com `payment_intent_data[capture_method]=manual` | Hoje o contrato não tem "aguardar checkout"; devolve `RedirectURL` + `AuthorizationID` = `cs_…`, estado `pending`. O cliente completa no hosted page; `capture` só funciona quando o PI estiver `requires_capture` |
| `Capture` | `POST /v1/payment_intents/{pi}/capture` | Se o ID recebido for `cs_…`, primeiro `GET /v1/checkout/sessions/{id}?expand[]=payment_intent` para achar o PI; se o PI ainda não está `requires_capture` → `InvalidRequestError` (terminal, sem HTTP de captura); `amount_to_capture` quando menor que o autorizado |
| `Refund` | `POST /v1/refunds` | Parcial ou total (`amount`); `payment_intent` a partir do ID (lookup de sessão se `cs_…`); exige `status` do refund `succeeded`/`pending`; ID do refund na resposta |
| `Payout` | **Não suportado** | `UnsupportedOperationError`: payout da Stripe é conta bancária/Connect account, não saque por API equivalente ao Pix do AbacatePay. Documentar |
| `Transfer` | `POST /v1/transfers` (Connect) | Exige `destination` = `acct_…`; estado `settled` (transfer síncrono); erro de Connect não habilitado → terminal |
| `ParseWebhook` | `Stripe-Signature` | `t=<unix>,v1=<hex>…`; HMAC-SHA256 sobre `t + "." + body` com o webhook secret; comparar cada `v1` em tempo constante; tolerância de 5 min (default oficial) |
| `Classify` | status/código | 400/401/402/404 → terminal; 429/5xx → retryable; rede/timeout → retryable; decode/estado desconhecido → unknown |

### Estado (webhooks)

| Evento | Estado |
|---|---|
| `payment_intent.succeeded` | `settled` |
| `payment_intent.amount_capturable_updated` | `requires_capture` |
| `payment_intent.processing` | `pending` |
| `payment_intent.payment_failed` | `failed` |
| `payment_intent.canceled` | `cancelled` |
| `checkout.session.completed` | `settled` se `payment_status=paid`, senão `pending` |
| `checkout.session.expired` | `expired` |
| `charge.refunded` / `refund.updated(succeeded)` | `refunded` |
| `refund.failed` | `failed` |
| `payout.paid` / `payout.failed` | `settled` / `failed` |
| `transfer.created`(apenas Connect) | `settled` |
| qualquer outro | `Recognized:false`, sem estado |

Evento não reconhecido é **sucesso 202** no receiver (já implementado); status
desconhecido também é registrado sem inventar estado (regra herdada do AbacatePay).

## Limitações honestas (documentar)

- **Pix é assíncrono e via hosted Checkout**: não há BR Code no nosso lado;
  liquidação chega por webhook (`payment_intent.succeeded`), não no retorno do
  initiate. O workflow conclui `pending`.
- **Authorize/Capture exige o cliente completar o checkout** entre os dois passos;
  sem consumidor de webhook, o workflow precisa reexecutar capture depois.
- **Refund por sessão** faz lookup extra; IDs de refund não são o payment ID.
- **Idempotency-Key** vale 24h na Stripe; replay além disso pode duplicar — o
  executor é at-least-once e a referência única do ledger cobre o replay local.
- **Connect** precisa estar habilitado; caso contrário `Transfer` falha terminal.

## Arquivos

```
internal/providers/stripe/
  client.go        # Config, New, do(), APIError, rejeição de redirect, redaction
  operations.go    # InitiatePayment, Authorize, Capture, Refund, Payout, Transfer
  state.go         # mapState por tipo de evento/status; UnknownStateError
  webhook.go       # ParseWebhook + verificação Stripe-Signature
  client_test.go   # transporte stub, dinheiro, classificação
  operations_test.go
  state_test.go
  webhook_test.go
cmd/workflow.go    # registra stripe quando StripeAPIKey != ""
cmd/*_test.go      # default stripe sem adapter → fail-closed já coberto; adicionar caso registrado
docs/connectivity-stripe.md
```

## Fases

### Fase 1 — Cliente, config e builder ✅ (implementada em 10/12/2026)
- [x] `client.go`: netguard + HTTPS, form encoding, `Stripe-Version` pinada
      (`2026-11-18.endive`), `Idempotency-Key`, APIError estruturado, redaction,
      Classify (403/400/401/402/404 terminal; 408/409/424/429/5xx retryable;
      `api_error` retryable; `insufficient_funds` retryable).
- [x] Dinheiro por expoente ISO-4217 (zero/3/decimal default 2), divisão exata,
      int64, moeda ASCII lowercase — com testes de borda.
- [x] Campos Stripe em `PaymentsConfig`; builder registra `stripe` só com key
      (testes: com key → `[abacatepay, stripe]`; sem key → omitido).
- [x] Stubs explícitos em `operations.go` (terminal/fail-closed) até a Fase 2.

### Fase 2 — Operações ✅ (implementada em 10/12/2026)
- [x] `InitiatePayment` via hosted Checkout (PIX/CARD) com `quantity=1`,
      `expires_at` clampado [30 min, 24 h], `client_reference_id`/`metadata` e
      `success_url`/`cancel_url` da config (sem elas → terminal, sem HTTP).
- [x] **Mudança vs plano original:** `Authorize` **não** usa hosted Checkout —
      `AuthResult` não carrega URL, então o caller não conseguiria completar o
      checkout. Em vez disso, exige `method.instrument_reference = pm_…` e cria
      PaymentIntent `capture_method=manual` + `confirm=true` (auth server-side).
      PIX é recusado (`UnsupportedOperationError`); sem `pm_…` → terminal.
- [x] `Capture`/`Refund` resolvem `cs_…` → `pi_…` com `expand[]=payment_intent`;
      capture exige `requires_capture`; refund de PI não capturado **cancela**
      (não estorna); refund `failed`/`canceled` → terminal. Idempotência
      derivada `capture:<id>:<minor>` / `refund:<id>:<minor>`.
- [x] `Transfer` exige `destination = acct_…`; `Payout` unsupported.
- [x] Testes por operação (form/headers/response, `cs_` × `pi_`, cancel path,
      refund terminal, transfer, payout).

### Fase 3 — Webhook + estado ✅ (implementada em 10/12/2026)
- [x] `ParseWebhook`: `Stripe-Signature` (`t` + todos os `v1`, ignora debug),
      HMAC-SHA256 sobre `t.body`, tolerância ±5 min, hex inválido ignorado,
      constant-time; erros tipados (`NotConfigured`/`Unauthorized`/`Invalid`).
- [x] `state.go` + `eventState` com a tabela completa (inclui
      `checkout.session.async_payment_*` de Pix); desconhecido → `Recognized:false`.
- [x] `Event.ID` = envelope; `ResourceIDs` = `data.object.id` (+ `payment_intent`).
- [x] Integração real: teste de API assina um `payment_intent.succeeded` com o
      adapter Stripe registrado → 202 accepted e retry → 202 duplicate.

### Fase 4 — Docs + review ✅ (10/12/2026)
- [x] `docs/connectivity-stripe.md` (config, mapas, idempotência, limitações).
- [x] Review final (Opus): **APROVADO COM MUDANÇAS**; M1 (capture idempotente
      após sucesso), M2 (Idempotency-Key obrigatória em Initiate/Authorize/
      Transfer), M3 (Authorize `requires_action`/SCA → terminal explícito)
      aplicadas e testadas. Extras: chave de refund usa o PI resolvido, currency
      com trim, `lock_timeout`/`rate_limit` retryable.

## Verificação

```bash
go build -p 1 ./...
go test ./internal/providers/stripe/ ./internal/providers/... ./cmd/ -count=1
GOCACHE=F:/gocache go test -race ./internal/providers/stripe/ -count=1
```
(Disco C: cheio neste ambiente; cache em `F:`.)

## Revisão incorporada (Opus, 10/12/2026)

- **P1 — idempotência onde o contrato não passa key.** `Capture(ctx, id, amount)` e
  `Refund(ctx, id, amount)` não recebem `IdempotencyKey`; usar chave determinística
  `capture:<id>:<amount>` / `refund:<id>:<amount>`. Dois refunds parciais **idênticos**
  em <24h colapsam no primeiro — documentado; prefere-se isso a double-refund em retry.
- **P2** `line_items[0][quantity]=1` (obrigatório; a falta dava 400).
- **P3** Header `Stripe-Version` pinado (constante + `StripeAPIVersion` na config).
- **P4 — Classify completo.** 403/400/401/402/404 → terminal; **408/409/424**/429/5xx
  → retryable; por `error.type`: `api_error` → retryable,
  `idempotency_error`/`card_error`/`invalid_request_error` → terminal;
  `insufficient_funds` → **retryable** (saldo pode entrar).
- **P5 — dinheiro por expoente ISO-4217.** Zero-decimal (JPY, KRW, …), 3-decimal
  (BHD, JOD, KWD, OMR, TND), default 2: `minor = MinorUnits * 10^exp / Precision`,
  divisão exata e int64; moeda 3 letras ASCII lowercase. Fora da tabela → default 2.
- **P6 — webhook.** Adicionar `checkout.session.async_payment_succeeded` → settled
  e `checkout.session.async_payment_failed` → failed (eventos primários de Pix).
  `Event.ID` = envelope `id`; `ResourceIDs` = `data.object.id` (+ `payment_intent`
  quando for checkout session). Parser ignora entradas desconhecidas (`v0`, `secret`,
  `destination`, `payload`), exige `t` e ≥1 `v1`, ±5 min (passado e futuro), hex
  válido, comparação constant-time.
- **P7** `Authorize` com `Method.Type=PIX` → `UnsupportedOperationError` (terminal):
  Pix liquida na hora e não tem auth/capture.
- **P8** `Transfer` exige `Destination.Value` = `acct_…`; refund trata
  `requires_action`/`canceled`; refund de PI apenas autorizado → **cancel**, não refund.
- **Extras:** `metadata[tract_reference]`/`client_reference_id` = idempotency key;
  `expires_at` clampado a [30 min, 24 h]; `PaymentID` dual (`cs_…`) documentado.
