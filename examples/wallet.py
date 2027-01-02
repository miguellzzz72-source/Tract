"""A digital wallet: put money in, hold part of it, and never spend the same money twice."""

from concurrent.futures import ThreadPoolExecutor

from tract import RUN, Refused, balance, call, check, money, move

WORLD, ANA, SHOP = f"@world-{RUN}", f"@wallet-ana-{RUN}", f"@shop-{RUN}"

print("\n1. Ana puts R$ 100.00 in")
# The world outside has no balance to run out of. It is the only one allowed below zero.
move(100_00, WORLD, ANA, "topup", "Top-up by Pix", allow_overdraft=True)
check(f"Ana has {money(balance(ANA))}", balance(ANA), 100_00)

print("\n2. The same top-up arrives again, as webhooks do")
try:
    move(100_00, WORLD, ANA, "topup", "Top-up by Pix", allow_overdraft=True)
    answer = "accepted"
except Refused as refused:
    answer = refused.code
check("the second one is refused", answer, "TXN_DUPLICATE_REFERENCE")
check(f"Ana still has {money(balance(ANA))}", balance(ANA), 100_00)

print("\n3. She orders lunch for R$ 30.00 and pays R$ 27.50")
hold = move(30_00, ANA, SHOP, "lunch", "Lunch", inflight=True)
call("PUT", f"/transactions/inflight/{hold['transaction_id']}", {"status": "commit", "precise_amount": 27_50, "skip_queue": True})
call("PUT", f"/transactions/inflight/{hold['transaction_id']}", {"status": "void", "skip_queue": True})
check(f"Ana has {money(balance(ANA))}", balance(ANA), 72_50)

print("\n4. Twenty purchases of R$ 10.00 at the same instant, and money for seven")


def buy(n):
    try:
        move(10_00, ANA, SHOP, f"race-{n}", f"Purchase {n}")
        return "paid"
    except Refused as refused:
        return refused.code


with ThreadPoolExecutor(20) as at_once:
    answers = list(at_once.map(buy, range(20)))
check("seven are paid", answers.count("paid"), 7)
check("thirteen are refused for lack of money", answers.count("TXN_INSUFFICIENT_FUNDS"), 13)
check(f"Ana has {money(balance(ANA))}, and never less than zero", balance(ANA), 2_50)
check(f"the shop has {money(balance(SHOP))}", balance(SHOP), 97_50)
print()
