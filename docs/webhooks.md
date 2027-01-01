# Webhooks: telling your system what happened

An account says where it wants to hear and about what, under **Avisos ao sistema** in the console or at `/webhooks` in the API. When something happens, Tract sends a signed `POST` there.

This is for the systems of an account. The operator of a server also has `/hooks` and the `notification` settings, which see the whole ledger.

## The events

| Event | When | `data` has |
|---|---|---|
| `reconciliation.completed` | A reconciliation ended | the source, the period, how many lines matched, `open_cases`, `open_money`, and `offsetting`: the balances agree and the money does not |
| `reconciliation.closed` | Somebody signed a period | the totals of both sides, the difference and who signed |
| `source.failed` | A statement could not be fetched | the source and the reason |
| `transaction.applied` | A transaction entered the ledger | the transaction |
| `transaction.inflight` | Money was held | the transaction |
| `transaction.void` | What was held was released | the transaction |
| `transaction.rejected` | A transaction was refused | the transaction and the reason |
| `transaction_batch.completed` | A batch in the background ended | `batch_id` and how many |
| `transaction_batch.failed` | A batch in the background failed | `batch_id` and the reason, which says what was undone |

`webhook.test` comes only when somebody asks for a test. New events may appear, and these do not change. Ignore the ones you do not know.

```json
{
  "id": "evt_5CEOIYQW37OQYFR5RHK4GGWQAA",
  "type": "reconciliation.completed",
  "timestamp": "2027-01-04T12:00:00.000Z",
  "data": {
    "run_id": "run_29d7d11b", "source_id": "src_a67cfc06", "source_name": "Banco",
    "period_start": "2026-12-01", "period_end": "2026-12-31",
    "lines": 412, "matched": 409, "review": 1, "unmatched": 2,
    "open_cases": 2, "offsetting": false,
    "open_money": [{ "label": "Entrou sem explicação", "amount": "77.00", "currency": "BRL", "cases": 2 }]
  }
}
```

## Checking that it was Tract

Each address has a secret, shown when it is created. Our [libraries](../sdk/README.md) check it with `verifyEvent`. The format is [Standard Webhooks](https://www.standardwebhooks.com), so its own libraries work too:

```js
import { Webhook } from 'standardwebhooks'

app.post('/tract', express.raw({ type: 'application/json' }), (req, res) => {
  const event = new Webhook(process.env.TRACT_WEBHOOK_SECRET).verify(req.body, req.headers) // throws if it was not Tract
  res.sendStatus(204)
  queue.add(event)
})
```

By hand: the HMAC-SHA256 of `{webhook-id}.{webhook-timestamp}.{body}`, with the secret after `whsec_` decoded from base64, encoded in base64 and compared with what comes after `v1,` in `webhook-signature`. Use the body as it arrived, before any JSON parser, and refuse a `webhook-timestamp` more than five minutes away.

## What to count on

- **Answer `2xx` within 10 seconds**, and do the work after. Anything else is a failure, a redirect included.
- **An event may come twice.** `webhook-id` is the same every time, so keep the ones you have seen.
- **They may come out of order.** `timestamp` says when each happened, and the API says how things are now.
- **What fails is tried again** after 10 seconds, 5 minutes, 30 minutes, 2, 5, 8 and 12 hours. After five days without one success the address is turned off, and the console says so.
- **Everything sent is kept for 30 days**, with the answer it got, and can be sent again from the console or with `POST /webhooks/{id}/deliveries/{delivery}/resend`.
- An account has up to 5 addresses. They must be public and `https`.

An event is stored right after the thing it tells about, not in the same step. If the server stops exactly between the two, the event is lost and the thing is not: for money, ask the API too.

## Sending many transactions at once

`POST /transactions/bulk` takes up to 1,000 from an account.

| Option | What it does |
|---|---|
| `atomic` | all of them, or none: if one fails, the ones before it are undone |
| `run_async` | answers at once with a `batch_id`, and `transaction_batch.completed` or `.failed` says how it ended. One at a time for each account |
| `inflight` | only holds the money. `POST /transactions/inflight/bulk/commit` and `/void` settle up to 100 at a time |
| `dry_run` | says what would happen, and does nothing |

Each transaction needs a `reference` that the account never used. That is what makes it safe to send a batch again when the answer got lost.
