"""A marketplace: one payment split between seller, platform and provider, and a payout."""

from tract import RUN, balance, check, money, move

BUYERS, SELLER, FEES, PROVIDER, BANK = (f"@{n}-{RUN}" for n in ("buyers", "seller-bia", "platform-fees", "provider-fees", "bank"))

print("\n1. Bia sells a bag for R$ 250.00")
sale = move(250_00, BUYERS, [
    {"identifier": FEES, "distribution": "12%"},
    {"identifier": PROVIDER, "distribution": "1.99"},
    {"identifier": SELLER, "distribution": "left"},
], "order-1", "Order 1", allow_overdraft=True)
check(f"the platform keeps {money(balance(FEES))}", balance(FEES), 30_00)
check(f"the provider keeps {money(balance(PROVIDER))}", balance(PROVIDER), 1_99)
check(f"Bia has {money(balance(SELLER))}", balance(SELLER), 218_01)
check("not a cent is left over", balance(FEES) + balance(PROVIDER) + balance(SELLER), 250_00)

print("\n2. An amount that does not divide evenly")
move(100_00, BUYERS, [
    {"identifier": FEES, "distribution": "33.33%"},
    {"identifier": PROVIDER, "distribution": "33.33%"},
    {"identifier": SELLER, "distribution": "left"},
], "order-2", "Order 2", allow_overdraft=True)
check("the parts still add up to the whole", balance(FEES) + balance(PROVIDER) + balance(SELLER), 350_00)

print("\n3. Bia is paid what she has")
due = balance(SELLER)
move(due, SELLER, BANK, "payout-1", "Payout to Bia")
check("nothing is left to pay", balance(SELLER), 0)
check(f"{money(due)} went to the bank", balance(BANK), due)

print("\n4. Where every cent is")
total = sum(balance(name) for name in (BUYERS, SELLER, FEES, PROVIDER, BANK))
check("everything that went in and out adds up to zero", total, 0)
print()
