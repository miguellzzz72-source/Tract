# Stripe payment connectivity

This guide describes the Stripe adapter (`internal/providers/stripe`) registered
by Tract's multi-provider registry. Stripe moves the money; Tract records the
request, provider identifiers, normalized state, and workflow journal. The
adapter speaks Stripe's HTTP API directly — no SDK — so the wire shape and the
response fields the tests pin are the contract.

## Deployment configuration

| Setting | Purpose |
|---|---|
| `TRACT_PAYMENTS_STRIPE_API_KEY` | Stripe secret key (`payments.stripe_api_key`). The adapter is registered only when this is set. |
| `TRACT_PAYMENTS_STRIPE_WEBHOOK_SECRET` | Endpoint signing secret (`whsec_…`). Empty means the webhook receiver fails closed. |
| `TRACT_PAYMENTS_STRIPE_BASE_URL` | Operator-owned base URL (sandbox/stub). Default `https://api.stripe.com`. |
| `TRACT_PAYMENTS_STRIPE_API_VERSION` | Pinned `Stripe-Version`. Default `2026-11-18.endive`. |
| `TRACT_PAYMENTS_STRIPE_SUCCESS_URL` | Where hosted Checkout returns the customer. Required by `payment.initiate`. |
| `TRACT_PAYMENTS_STRIPE_CANCEL_URL` | Cancel URL for hosted Checkout. Required by `payment.initiate`. |

```json
{
  "payments": {
    "stripe_api_key": "sk_live_...",
    "stripe_webhook_secret": "whsec_...",
    "stripe_success_url": "https://app.example.com/payments/return",
    "stripe_cancel_url": "https://app.example.com/payments/cancel"
  }
}
```

A workflow node selects the adapter with `"provider": "stripe"`; omitting it uses
`payments.default_provider`. Money is validated per ISO-4217 exponent (JPY has
no decimals, KWD has three) and must convert exactly to Stripe's integer minor
units — fractional conversions are refused before any HTTP request.

## Operation mapping

| Activity | Stripe call | Notes |
|---|---|---|
| `payment.initiate` | `POST /v1/checkout/sessions` | `payment_method_types`: `PIX`→`pix`, `CARD`→`card`; returns the hosted `url` as `redirect_url` and `expires_at` (clamped to 30 min–24 h). Pix is asynchronous: the result is `pending`. |
| `payment.authorize` | `POST /v1/payment_intents` with `capture_method=manual`, `confirm=true` | Requires `method.instrument_reference = pm_…`; there is no redirect in `AuthResult`. Pix is refused — no authorization step. An intent that comes back `requires_action` (SCA/3DS) is refused with a typed terminal error: the contract cannot send the customer to the bank page, and pretending `pending` would hand the workflow a capture that can never succeed. |
| `payment.capture` | `GET` the intent, then `POST /v1/payment_intents/{pi}/capture` | Accepts `cs_…` (expanded session → intent) or `pi_…`; `amount_to_capture` is explicit. A capture retried after a lost response sees `succeeded` with enough `amount_received` and returns success instead of failing money that already moved. |
| `payment.refund` | `GET` the intent, then `POST /v1/refunds` (or `…/cancel`) | Partial refunds allowed; an authorization that was never captured is **cancelled**, not refunded; a refund that ends `failed`/`canceled` is a terminal error. |
| `payment.payout` | — | Unsupported: Stripe pays out to a bank/connected account, not to an arbitrary destination. |
| `payment.transfer` | `POST /v1/transfers` (Connect) | Requires `destination.value = acct_…`; Connect must be enabled on the account. |

### Idempotency

`InitiatePayment`, `Authorize`, and `Transfer` send the workflow's idempotency
key as `Idempotency-Key`. `Capture` and `Refund` have no key in the provider
contract, so the adapter derives one deterministically:

- `capture:<id>:<minor>`
- `refund:<id>:<minor>`

A retry of the same operation reuses the key instead of repeating the side
effect. Caveat: two genuinely distinct identical partial refunds within Stripe's
24-hour idempotency window collapse into the first — acceptable over the risk of
double-refunding on retry, and documented here so it is not rediscovered.

## Receiving deliveries

Stripe posts to `POST /payments/webhooks/stripe` (public route; exempt from the
API-key middleware). The adapter verifies `Stripe-Signature`:

- `t` (unix seconds) and every `v1` entry are used; other entries (`v0`, `secret`,
  `destination`, `payload`) are debug metadata and ignored.
- Expected signature: hex HMAC-SHA256 of `t + "." + rawBody` with the endpoint's
  signing secret, compared constant-time against each `v1`.
- Deliveries older or newer than **5 minutes** are refused (replay protection).

Errors map to the receiver's typed statuses: missing secret → `503`, missing or
wrong signature → `401`, malformed envelope → `400`, unknown provider → `404`.

| Event | State |
|---|---|
| `payment_intent.succeeded` | `settled` |
| `payment_intent.amount_capturable_updated` | `requires_capture` |
| `payment_intent.processing`, `.requires_action` | `pending` |
| `payment_intent.payment_failed` | `failed` |
| `payment_intent.canceled` | `cancelled` |
| `checkout.session.completed` (`payment_status=paid` / otherwise) | `settled` / `pending` |
| `checkout.session.async_payment_succeeded` / `async_payment_failed` | `settled` / `failed` |
| `checkout.session.expired` | `expired` |
| `charge.refunded`, `refund.updated` (`succeeded`) | `refunded` |
| `payout.paid` / `payout.failed` | `settled` / `failed` |
| `transfer.created`/`updated` / `transfer.reversed` | `settled` / `cancelled` |
| anything else, or an unmappable status | recorded with `Recognized: false` |

Deliveries are deduplicated by `(provider, event_id)` in
`tract.payment_webhook_events`. A scheduled projection worker (every minute)
applies the latest state per resource to `tract.payment_states` and marks the
event processed; a delivery that keeps failing is quarantined after ten
attempts. The receiver and the projection never change ledger or workflow state.

## Reconciliation connector

A reconciliation source of kind `stripe` pulls `GET /v1/balance_transactions`
for its window, filtered by currency (one source per currency; a multi-currency
account needs several). The connector emits the **gross** amount and, when the
fee is not zero, a second negated **fee** record, because the ledger books those
as separate entries. Amounts are already signed and in the currency's smallest
unit; the source precision follows the currency exponent (JPY → 1, BRL/USD →
100, KWD → 1000). The record `reference` is corroborative — for payments Stripe
reports the charge (`ch_…`), not the PaymentIntent — so matching still decides
by amount, date and currency.

Onboarding: `POST /reconciliation/connect/stripe` with `{"token": "sk_…",
"name": "Stripe", "currency": "BRL"}`. The provider is probed before anything
is saved, and the base URL is operator-owned
(`reconciliation.stripe_base_url`, `https` required).

**Scope:** balance transactions include every movement of the Stripe balance —
payments, refunds, transfers, payouts, adjustments, `stripe_fee`, top-ups. A
ledger that only books payments will therefore see expected findings for the
other categories; the connector does not filter by type.

## Limitations

- **Pix via hosted Checkout does not expose the BR Code** to this side; the
  customer completes payment on Stripe's page and settlement arrives by webhook.
- **Authorize requires server-side confirmation** (`pm_…`); hosted-checkout
  authorization cannot be represented because `AuthResult` carries no URL.
  Cards that trigger **SCA/3DS** come back `requires_action` and are refused
  terminally rather than left pending.
- **Money-moving calls require an idempotency key.** Initiate, Authorize, and
  Transfer refuse an empty key instead of sending a request a retry could
  duplicate; Capture and Refund derive one from the resolved intent and amount.
- Authorization holds expire (~7 days); capture must happen before that.
- Transfers need a configured Connect platform; otherwise the call fails
  terminally.
- Idempotency keys live 24 hours at Stripe; the ledger's unique reference still
  guards local replays.

## Official references

- [Checkout Sessions](https://docs.stripe.com/api/checkout/sessions)
- [PaymentIntents capture](https://docs.stripe.com/api/payment_intents/capture)
- [Refunds](https://docs.stripe.com/api/refunds)
- [Transfers](https://docs.stripe.com/api/transfers)
- [Webhook signatures](https://docs.stripe.com/webhooks#verify-manually)
- [API versioning](https://docs.stripe.com/api/versioning)
