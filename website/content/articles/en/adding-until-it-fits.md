---
title: Adding until it fits
lead: With twenty orders on the list, the same deposit adds up in four different ways. Three of them are luck.
date: 2027-01-02
---

A deposit of $731.58 arrives and no order has that amount. The first idea is to look for orders that add up to $731.58. It works, and that is the problem: you can nearly always find some.

We drew lists of orders, paid a third of them with a single deposit, and counted how many ways there were to reach that exact amount, to the cent.

| Orders on the list | Possible combinations | Ways to reach the exact amount |
|---|---|---|
| 8 | 256 | 1 |
| 12 | 4,096 | 1 |
| 16 | 65,536 | 1 |
| 20 | 1,048,576 | 4 |
| 24 | 16,777,216 | 55 |

The last column is the median of 60 draws (30 in the last row). With 24 orders, no draw had a single answer. A shop with 24 orders a week is not a large one.

So a program that adds until it fits, and presents what it found as fact, will be wrong. It is wrong in the worst way, because the sum it shows you is correct.

## What we do instead

**Search less.** Whoever pays out pays whole days, not a selection of orders. We only try runs of complete days, with at most one order left out. Millions of combinations become a few dozen.

**Count the attempts.** An amount like $731.58 is one of 73,158 possible ones. If we try 40 sums, the chance that one of them fits by luck is about 40 in 73,158. Under one in 500, we call the cause proved. Up to one in ten, likely. Beyond that we say nothing.

**Distrust round numbers.** $200.00 is a common price and $187.43 is not. A round amount proves much less, and the arithmetic above accounts for it.

**Two answers are no answer.** If two different periods give the same amount, we do not pick one.

## How often it is right

We invented 400 months of a shop, each with mistakes we put there ourselves: a payout covering two days, a fee, a refund, money that came in and went back, an amount typed wrong. We also added differences with no explanation at all. Then we compared what Tract said with what had been done.

| What it said | Times | Wrong |
|---|---|---|
| Proved cause | 3,413 | 1 |
| Likely cause | 1,624 | 11 |
| Nothing, when there was nothing to find | 2,284 | |
| Some cause, when there was none | 5 | 5 |

The first version was right about 96% of what it called proved. One in 25 was made up, and the wrong explanations read as well as the right ones. It paired a payment and an order with similar amounts and called the difference a fee. Now a fee is only a fee when both sides carry the same reference.

The price of that care is silence. Tract explains 65% of the lines that belong to a payout, 76% of the amounts typed wrong and 68% of the money that came in and went back. The rest stays on the list, without a cause, for a person to look at.

These months are invented, and that matters: a real statement has mistakes we did not think of drawing. The test runs again on every change to the code, and a change does not go in if what is called proved falls under 99.5%.

## Why not ask a language model

A language model will write an explanation for any pair of numbers. It can help you read, but it cannot tell you how many combinations it tried, and the answer may change when you ask again. Here the cause comes from the rows, the same every time, and anybody can check it with a calculator. If you would rather talk to an assistant, it receives the cause already worked out, with the rows that prove it.

The measurement is in `reconciliation/cause_measure_test.go`. To run it:

```bash Terminal
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract
go test ./reconciliation -run TestCausesAreRight -v
```
