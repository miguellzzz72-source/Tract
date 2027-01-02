---
title: The sale was paid. Our reconciliation said it wasn’t.
lead: A bug of ours, how it got past the tests, and what it teaches about saying that something is missing.
date: 2027-01-02
---

Tract compares what a company sold with what the bank or the payment provider says came in. When a sale has no match on the statement, it says so: recorded, but never came in.

On the first day of 2027 we found out that this could be a lie. Nobody outside was using it yet. If they had been, it would have happened every day.

## Three sales, one unpaid

Take three sales on the same day. Two were paid and one was not. The right answer is one case to look into. Tract opened four.

Reconciling a file was correct, and that is what the tests did: a whole statement against a whole list. But a connected provider does not deliver the whole day. It delivers one piece at dawn, another the next dawn, or one payment at a time, on each webhook.

| What arrived | What Tract saw | What it said |
|---|---|---|
| First piece, with sale 1 | sales 1, 2 and 3 | 2 and 3 are missing |
| Second piece, with sale 2 | sales 1, 2 and 3 | 1 and 3 are missing |

Sale 1 was paid. The second piece just did not know. Sale 3 showed up twice, once in each piece.

## Absence only proves something if you looked everywhere

Finding a match is a claim that one piece can prove alone: both sides are right there. Saying that something is **not** there is different. It only holds if you saw the whole period, or if you know what the others saw.

Each piece spoke as if it were the entire statement. The mistake was not in the matching, which did not change. It was in the certainty.

## The obvious fix breaks something else

The first idea is simple: take out the sales that another piece already explained. It works until somebody sends the same statement again in another format, a CSV instead of an OFX. Now every sale is already explained, and each line of the new file has no match.

So a sale goes back into the pool when the current piece carries a line like the one that explained it, with the same amount and the same day:

```go The rule, shortened
// One sale answers for one payment. It only goes back into the pool when this piece
// brings the very line that explained it: the same statement, sent again.
if taken.Sure && !here[line{taken.Amount, taken.Day}] {
    out[taken.ID] = true
}
```

Three more decisions were left, and each became a test:

- **A doubtful match does not count as an explanation.** Until a person confirms it, the sale stays available.
- **A payment that arrives later closes the old case.** It is signed by Tract, with the reason in writing, so nobody takes it for a person’s decision.
- **What a person decided stays.** If somebody said it was not a problem, the next piece does not reopen it.

## What the tests could not see

The tests were good and they all passed. They just shared an assumption with the code: that a statement arrives whole. We found the bug while building a daily summary for the phone: it was the first time we simulated a connected provider day after day, instead of one uploaded file.

It left us with a question we now ask before any alert: **did whoever says it is missing see everything?** It works for stock counts, for backups and for message queues.

The code is in [`reconciliation/pieces.go`](https://github.com/miguellzzz72-source/Tract/blob/main/reconciliation/pieces.go), with the tests beside it.
