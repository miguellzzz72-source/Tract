# AbacatePay payment connectivity

This guide describes the AbacatePay v2 provider adapter and the durable payment activities registered by Tract. AbacatePay moves funds; Tract records the request, provider identifiers, normalized state, and workflow journal. This integration does not add a webhook HTTP route or persistent webhook deduplication.

## Deployment configuration

| Setting | Purpose |
|---|---|
| `TRACT_PAYMENTS_ABACATEPAY_API_KEY` | AbacatePay bearer API key (`payments.abacatepay_api_key` in `tract.json`). |
| `TRACT_RECONCILIATION_ABACATEPAY_BASE_URL` | Operator-owned API base URL, shared with the reconciliation connector. When a payment API key is configured, the payment adapter uses this URL; otherwise it uses `https://api.abacatepay.com` so an HTTP reconciliation stub cannot block ledger-only startup. |
| `TRACT_RECONCILIATION_WEBHOOK_SECRET` | Shared webhook authentication secret (`reconciliation.webhook_secret`). It is separate from the signature key described below. |

The API key is optional for process startup. If absent, payment operations fail terminally before making an HTTP request. Do not put credentials in workflow definitions, activity configuration, or run context.

Example `tract.json` fragment:

```json
{
  "payments": {
    "default_provider": "abacatepay",
    "abacatepay_api_key": "<server-side-api-key>"
  },
  "reconciliation": {
    "abacatepay_base_url": "https://api.abacatepay.com",
    "webhook_secret": "<shared-webhook-secret>"
  }
}
```

The adapter accepts only an absolute HTTPS base URL without userinfo or a fragment. Its guarded HTTP client uses a 30-second timeout by default, rejects redirects, and does not inherit environment proxy settings. A proxy is not configurable through workflow input.

## Selecting a provider

A deployment may register more than one payment provider. `payments.default_provider`
(`TRACT_PAYMENTS_DEFAULT_PROVIDER`) names the provider used when a workflow node
does not choose one; it defaults to `abacatepay`, preserving the behavior of
deployments that predate multi-provider support.

A payment node selects its provider in the node config. The run context is the
fallback, and config wins over context, matching how `amount_minor` and
`currency` resolve:

```json
{
  "id": "charge",
  "type": "action",
  "activity": "payment.initiate",
  "config": {
    "provider": "abacatepay",
    "amount_minor": "1234",
    "currency": "BRL",
    "precision": 100,
    "method": "PIX"
  }
}
```

Omitting `provider` uses the deployment default. Names are case-insensitive;
surrounding whitespace is rejected as invalid input. An unknown name fails the
step permanently before any provider call or retry, and the error lists the
registered providers. Every payment activity includes `provider` in its output,
so an external ID (`pay_…`, `auth_…`) can be traced back to the rail that
produced it.

The run context is normally assembled by the orchestrating service. Do not let
untrusted end users choose a provider through run input: context fallback trusts
the run, not the person behind it.

Compensation defined on the same node (`compensate: payment.refund`) inherits
that node's config, including `provider`. A refund or capture in a **separate**
node must repeat `provider`; otherwise it resolves the default.

## Durable workflow activities

The shared CLI/API registry exposes:

| Activity | Provider operation | Notes |
|---|---|---|
| `payment.initiate` | `InitiatePayment` | AbacatePay supports Pix initiation only. |
| `payment.authorize` | `Authorize` | Registered, but AbacatePay has no separate authorization hold; returns terminal unsupported-operation error without HTTP. |
| `payment.capture` | `Capture` | Registered, but no independent capture endpoint exists; returns terminal unsupported-operation error without HTTP. |
| `payment.refund` | `Refund` | Full refund only; targets the original payment ID. |
| `payment.payout` | `Payout` | Withdrawal to the account holder's own Pix key. |
| `payment.transfer` | `Transfer` | Pix send to a third-party beneficiary. |

Amount fields are exact integers, never JSON floating-point values. Activity configuration takes precedence over run context. `amount_minor` must be a base-10 string; `currency` must be a three-letter uppercase code; `precision` must be a positive power of ten. The adapter supports BRL and converts `MinorUnits * 100 / Precision` to centavos only when the quotient is exact. Requests must be positive, centavo-representable, and at most `9007199254740991` centavos (the safe-integer ceiling for the provider's JSON number).

With `precision: 100`, `amount_minor: "1234"` means R$12.34. A Pix initiation node can be written as:

```json
{
  "id": "charge",
  "type": "action",
  "activity": "payment.initiate",
  "config": {
    "amount_minor": "1234",
    "currency": "BRL",
    "precision": 100,
    "method": "PIX",
    "description": "Order 42",
    "expires_in_seconds": 600
  }
}
```

`expires_in_seconds` is optional and is converted to a duration. `method` may be a string or an object with `type` and optional `instrument_reference`. Payout and transfer also require `destination: {"network":"PIX","type":"CPF","value":"..."}` (or another supported Pix key type). Refund uses `payment_id`; capture uses `authorization_id`. IDs, destinations, and amounts may come from the node config or run context, with config winning when both specify a value.

For initiation, payout, and transfer, the executor supplies a stable idempotency key and Tract passes it unchanged as `externalId`; it never appends an attempt number. AbacatePay's refund endpoints document no idempotency key or refund-history lookup, so refund attempts use the same original payment ID instead. After an ambiguous refund POST, the adapter re-reads the original resource. If it reports `REFUNDED` with the exact full amount, the adapter recovers the completed result without another POST. That lookup does not expose the historical refund ID, so the recovered result has no `RefundID` and the activity omits `refund_id`. If the lookup still reports `PAID` or cannot be completed, the original retryable/unknown error is preserved and the workflow policy applies. AbacatePay does not document read-after-write consistency or duplicate-refund behavior; status recovery is not a provider idempotency guarantee. The executor is at-least-once, and this guide does not claim persistent deduplication.

Successful activity outputs include the provider external ID when available, normalized `status`, `amount_minor` as a string, `currency`, and `precision`. A recovered refund includes the original `payment_id` but may omit `refund_id` because AbacatePay does not expose refund history through its lookup. Initiation also returns available `pix_copy_paste`, `qr_code_base64`, `redirect_url`, and `expires_at` fields.

## Provider operations

Every provider API request uses `Authorization: Bearer <API key>`. `amount` in provider JSON is an integer number of BRL centavos. `externalId` is included only on operations whose request schema supports it; refunds send the original payment `id`.

### Pix initiation

```http
POST /v2/transparents/create
Content-Type: application/json
```

```json
{
  "method": "PIX",
  "data": {
    "amount": 1234,
    "externalId": "wfr_...:charge",
    "description": "Order 42",
    "expiresIn": 600
  }
}
```

The adapter requires a successful `{data, success, error}` envelope, a payment ID and a recognized resource status. It accepts the documented positive `success: true` form and the documented object form with a nonempty message; false, null, missing, malformed, or contradictory success/error fields are not treated as success. `data.amount` must exactly equal the requested centavos; `platformFee` is separate. `brCode`, `brCodeBase64`, and `expiresAt` become the activity's Pix instructions and expiry.

### Authorization and capture

AbacatePay's transparent Pix flow creates a payment, not a card authorization. Tract does not disguise charge creation as `Authorize`, and it does not emulate `Capture`. The two activities are registered for provider portability, but AbacatePay returns a typed unsupported-operation error without sending a request.

### Refund

Refunds are full-only. Before issuing one, the adapter reads the original resource and verifies that it is paid and that the requested amount exactly equals its full amount. Partial, unpaid, or unsupported payment IDs are rejected before the refund request. Transparent IDs use:

```http
POST /v2/transparents/refund
{"id":"pix_char_..."}
```

Checkout IDs use:

```http
POST /v2/checkouts/refund
{"id":"bill_..."}
```

A normal successful refund response must explicitly report boolean `success: true` and `error: null`, provide a refund ID, the matching `originalId`, the exact full amount, and `status: "COMPLETE"`. If the POST outcome is ambiguous or its response is incomplete or inconsistent, the adapter re-reads the original resource. Only `REFUNDED` plus an exact full-amount match is recovered as success; otherwise the original retryable/unknown error is preserved. This state check may recover despite a conflicting refund response amount, because the lookup confirms the original resource's status and full original amount. A recovered result cannot include `refund_id` because the documented lookup exposes no refund history.

### Payout to the account owner

`payment.payout` maps to `POST /v2/payouts/create`. It is an owner withdrawal, not a transfer to a customer. Supply the account holder's own Pix key; the provider remains authoritative about key ownership. The minimum is 350 centavos (R$3.50).

```json
{
  "amount": 350,
  "externalId": "wfr_...:payout",
  "description": "Owner withdrawal",
  "pix": {"key":"12345678901","type":"CPF"}
}
```

### Transfer to a third party

`payment.transfer` maps to `POST /v2/pix/send`. It sends value to a beneficiary's Pix key; do not use it for an owner withdrawal. The minimum is 100 centavos (R$1.00).

```json
{
  "amount": 100,
  "externalId": "wfr_...:transfer",
  "description": "Seller payment",
  "pix": {"key":"recipient@example.test","type":"EMAIL"}
}
```

Both operations require the response amount to match the requested centavos exactly. The adapter validates Pix key syntax before HTTP (CPF/CNPJ digits, lowercase email up to 77 characters, Brazilian `+55` phone, UUID-form random key, or a BR Code with the documented prefix); existence and ownership remain provider decisions.

## State normalization

The event name does not override the status on its resource. Unknown or semantically mismatched status/resource combinations return an unknown-state error; they are not guessed as `failed` or `settled`.

| AbacatePay resource status | Resource constraint | Tract state |
|---|---|---|
| `PENDING` | Payment, payout, or transfer | `pending` |
| `PAID` | Transparent/card/checkout/payment | `settled` |
| `APPROVED` | Card only | `settled` |
| `COMPLETE` | Payout or transfer | `settled` |
| `FAILED` | Payout or transfer operation result | `failed` |
| `FAILED` | Transparent/card/checkout without documented semantics | Unknown; no state returned |
| `UNDER_DISPUTE` | Payment resource | `disputed` |
| `REFUNDED` | Payment resource | `refunded` |
| `EXPIRED` | Payment resource | `expired` |
| `CANCELLED` | Payment resource | `cancelled` |
| `REDEEMED` | Checkout with a 100%-coupon, no-charge result | `no_payment_due` |

A transparent create cannot represent a zero-value coupon charge; AbacatePay refuses it. `REDEEMED` is therefore accepted only for checkout resources.

## Errors and workflow retries

`Provider.Classify` is the only authority for retry semantics. The contract has exactly three classes: `retryable`, `terminal`, and `unknown`. The workflow executor retries both `retryable` and `unknown` according to its configured policy; `unknown` does not mean success.

| Failure | Class | Workflow behavior |
|---|---|---|
| HTTP 401 or 422 | `terminal` | Stop retrying; check credentials or request. |
| HTTP 408, 429, or 5xx | `retryable` | Retry using the same `externalId` when supported; refund retries keep the original payment `id`. |
| Network error or timeout | `retryable` | Retry with the same operation identity; refunds use the same original payment `id`. |
| Known structured validation/permission/not-found/limit code | `terminal` | Stop retrying. |
| Invalid workflow input, invalid money, unsupported operation | `terminal` | Stop without a provider request where validation is local. |
| Unknown HTTP error, malformed/incomplete response without a confirming refund lookup, unconfirmed amount mismatch, or unknown upstream state | `unknown` | Follow the executor's retry policy; do not infer a payment state. |

Other 4xx responses are not terminal based only on their status code. Unknown provider details remain unknown, and an ambiguous side-effect response must not be assumed to have failed.

## Receiving deliveries

`POST /payments/webhooks/:provider` is the HTTP receiver. It is public by
necessity — the provider calls it from outside — and authenticates the delivery
inside the adapter: the provider's own secret proves origin and the signature
over the raw body proves integrity. A deployment with no secret refuses every
delivery (fail closed). The route is exempt from the API key middleware; nothing
else is.

| Outcome | Status | Provider behavior |
|---|---|---|
| New delivery recorded | `202 {"status":"accepted"}` | Done |
| Retry of a recorded delivery | `202 {"status":"duplicate"}` | Done |
| Unknown provider in the path | `404` | Terminal |
| Missing/wrong secret or bad signature | `401` | Terminal |
| Malformed body or missing event ID | `400` | Terminal |
| Body above 1 MiB | `413` | Terminal |
| Receiver/store not configured, or no secret | `503` | Retries later |
| Unexpected failure | `500` | Retries |

Deliveries are stored in `tract.payment_webhook_events`, keyed by
`(provider, event_id)`, so the provider's automatic retries deduplicate. The
receiver answers before projecting anything: the event row is the durable
handoff to a future projection consumer (ledger/workflow state is not changed
here). Retention is 30 days; `Prune` exists on the store and the cleanup cron
wiring is a follow-up. A manual resend carries a new delivery ID, so consumers
must be idempotent per `(resource, state)`, not per event.

AbacatePay's receiver uses `reconciliation.webhook_secret` today; per-provider
payment secrets arrive with the next adapter.

## Webhook parsing

The provider adapter exposes `ParseWebhook(WebhookRequest)` for the untouched body, headers, and query values. It verifies `X-Webhook-Signature` as Base64 HMAC-SHA256 over the exact raw body bytes using AbacatePay's published signing key. Separately, the configured `TRACT_RECONCILIATION_WEBHOOK_SECRET` must be supplied as `X-Webhook-Secret` or `?webhookSecret=`. If both transports are present, both values must match; comparisons are constant-time. The public signing key proves integrity, not account identity; the shared secret authenticates the delivery.

Recognized event families are:

- `transparent.completed`, `transparent.refunded`, `transparent.disputed`, `transparent.lost`
- `payout.completed`, `payout.failed`
- `transfer.completed`, `transfer.failed`

The parser preserves the original event ID, event type, resource ID, and raw resource JSON. It normalizes state from the resource status. An unknown event returns its ID/type/raw data with `Recognized: false` and no invented state. The `POST /payments/webhooks/:provider` receiver above records every parsed delivery durably and deduplicates provider retries by `(provider, event_id)`.

## Official references

- [Transparent create](https://docs.abacatepay.com/pages/transparents/create)
- [Transparent list](https://docs.abacatepay.com/pages/transparents/list)
- [Transparent refund](https://docs.abacatepay.com/pages/transparents/refund)
- [Checkout read](https://docs.abacatepay.com/pages/payment/one) and [checkout refund](https://docs.abacatepay.com/pages/payment/refund)
- [Payout create](https://docs.abacatepay.com/pages/payouts/create)
- [Pix send](https://docs.abacatepay.com/pages/pix/create)
- [Webhook security](https://docs.abacatepay.com/pages/notificacoes/seguranca)
- [Transparent webhook events](https://docs.abacatepay.com/pages/webhooks/events/transparent)
- [Banco Central Pix FAQ](https://www.bcb.gov.br/meubc/faqs/s/pix)
