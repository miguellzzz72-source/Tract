---
title: Twenty purchases, money for seven
lead: A wallet holds $72.50 and gets twenty purchases of $10 at the same instant. How many go through depends on one line of SQL.
date: 2027-01-02
---

Seven should. We measured five ways of doing it on PostgreSQL 17, with twenty connections at once. Two of them sell money that does not exist.

| How it deducts | Purchases accepted | Final balance |
|---|---|---|
| Read the balance, write the result | 20 | $62.50 |
| Read the balance, subtract in the `UPDATE` | 19 or 20 | −⁠$127.50 |
| `REPEATABLE READ` | 1 | $62.50 |
| Lock the row before reading | 7 | $2.50 |
| One `UPDATE` with the condition inside | 7 | $2.50 |

## The way everybody writes it first

```sql Read, decide, write
BEGIN;
SELECT balance FROM wallets WHERE id = 1;      -- the application gets 7250
-- the application checks: 7250 >= 1000, go ahead
UPDATE wallets SET balance = 6250 WHERE id = 1;
INSERT INTO purchases (wallet_id, amount) VALUES (1, 1000);
COMMIT;
```

Every connection read 72.50, decided it was fine and wrote 62.50. All twenty purchases went in and the balance dropped once. $200 was spent from a wallet that held $72.50, and it still shows money.

This is the worst of the five, because nothing complains. The balance is positive, no transaction failed, and a `CHECK (balance >= 0)` would have let it through.

## Subtracting in the database is not enough

```sql Better, and still wrong
UPDATE wallets SET balance = balance - 1000 WHERE id = 1;
```

Now each purchase really deducts, and the balance goes to −127.50. The arithmetic is right, but the decision to allow it is still made with an old number. Here the `CHECK` would help.

## A higher isolation level moves the problem

Under `REPEATABLE READ`, PostgreSQL notices that the row changed after it was read and aborts the transaction. One purchase went through and nineteen came back with an error. Not a cent was invented, but six customers who had the money were told no.

That is an honest choice if your application retries the whole transaction on error `40001`. Without the retry, it trades wrong money for lost sales.

## The two that work

Locking the row before reading makes the other purchases wait their turn:

```sql Lock
SELECT balance FROM wallets WHERE id = 1 FOR UPDATE;
```

Or the decision goes inside the statement that moves the money:

```sql Decide and write together
WITH paid AS (
  UPDATE wallets SET balance = balance - 1000
  WHERE id = 1 AND balance >= 1000
  RETURNING id
)
INSERT INTO purchases (wallet_id, amount)
SELECT id, 1000 FROM paid;
```

When the row is taken, PostgreSQL waits and then checks the condition again with the new value. Either way, seven went through in every run.

The second is shorter and fits a single wallet. A transfer touches two rows, and that brings another trap: if one locks A and then B while another locks B and then A, both are stuck. Always lock in the same order.

## The request that arrives twice

None of this protects you from a customer who presses the button again, or a provider that sends the same webhook twice. Those are two valid requests, one after the other. What stops them is a reference that is good only once:

```sql One reference, one purchase
ALTER TABLE purchases ADD COLUMN reference text UNIQUE;
```

## How Tract does it

In Tract's ledger, the balances of a transaction are always locked in the same order. Each balance has a version number, and a write only counts if it is still the one that was read. The reference is unique. There are three barriers because each one stops a different mistake.

You can watch it happen. This starts Tract on your machine and fires the twenty purchases:

```bash Terminal
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract/examples
docker compose run --rm wallet
```

```text What it prints
4. Twenty purchases of R$ 10.00 at the same instant, and money for seven
  ok   seven are paid
  ok   thirteen are refused for lack of money
  ok   Ana has R$ 2.50, and never less than zero
```

The measurements come from `pgbench`, with twenty connections and one purchase each, repeated two or three times per approach. The first approach accepted twenty every time.
