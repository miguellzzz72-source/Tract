"""Reconciling Pix: the bank and the sales add up to the same total, and three things are wrong."""

from decimal import Decimal

from tract import RUN, call, check

STATEMENT = f"""date,description,amount,reference
2026-12-02,Pix order 2041,184.90,PED-2041-{RUN}
2026-12-02,Pix order 2042,96.00,PED-2042-{RUN}
2026-12-03,Pix received,210.00,
2026-12-03,Bank fee,-29.90,FEE-0312-{RUN}
2026-12-04,Pix order 2044,312.50,PED-2044-{RUN}
"""

SALES = f"""date,description,amount,reference
2026-12-02,Order 2041,184.90,PED-2041-{RUN}
2026-12-02,Order 2042,96.00,PED-2042-{RUN}
2026-12-03,Order 2043,180.10,PED-2043-{RUN}
2026-12-04,Order 2044,312.50,PED-2044-{RUN}
"""


def total(text):
    return sum(Decimal(line.split(",")[2]) for line in text.strip().splitlines()[1:])


print("\n1. Both sides add up to the same total")
check(f"both are R$ {total(SALES)}", total(STATEMENT), total(SALES))

print("\n2. Line by line, they do not agree")
call("POST", "/reconciliation/ledger/import", file=("sales.csv", SALES), currency="BRL", precision=100, amount_format="plain")
source = call("POST", "/reconciliation/sources", {
    "name": f"Bank {RUN}", "kind": "file", "currency": "BRL", "precision": 100, "config": {"amount_format": "plain"},
})["source_id"]
call("POST", f"/reconciliation/sources/{source}/upload", file=("statement.csv", STATEMENT))
run = call("POST", f"/reconciliation/sources/{source}/match", {})
found = call("GET", f"/reconciliation/runs/{run['run_id']}/exceptions?status=open")
mine = [f for f in found if RUN in str(f) or f["kind"] == "missing_in_ledger"]
for finding in mine:
    print(f"       {finding['amount']:>8}  {finding['kind']}, {finding['severity']} severity")
check("a sale that never arrived", [f["amount"] for f in mine if f["kind"] == "orphan_in_ledger"], ["180.10"])
check("a fee and a payment nobody recorded", sorted(f["amount"] for f in mine if f["kind"] == "missing_in_ledger"), ["-29.90", "210.00"])
print()
