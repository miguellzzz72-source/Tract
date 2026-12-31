"""Runs against a real server when TRACT_URL and TRACT_API_KEY are set. The key is of an account."""

from __future__ import annotations

import os
import time
import unittest
from typing import Any

from tract import Tract, TractError, money

RUN = f"py-{int(time.time() * 1000)}"
HEAD = "date;amount;reference;description\n"
SALES = f"{HEAD}2026-10-01;100.00;{RUN}-1;Venda 1\n2026-10-02;50.00;{RUN}-2;Venda 2\n".encode()
STATEMENT = f"{HEAD}2026-10-01;100.00;{RUN}-1;Pix 1\n2026-10-02;50.00;{RUN}-2;Pix 2\n2026-10-03;-3.50;{RUN}-t;Tarifa\n".encode()


@unittest.skipUnless(os.environ.get("TRACT_URL"), "TRACT_URL is not set")
class LiveTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tract = Tract()

    def move(self, reference: str, value: str, **more: Any) -> Any:
        return self.tract.transactions.create(
            {**money(value, "BRL"), "source": f"@{RUN}-clientes", "destination": f"@{RUN}-caixa", "reference": f"{RUN}-{reference}",
             "description": "Venda", "skip_queue": True, "allow_overdraft": True, **more}  # type: ignore[typeddict-item]
        )  # fmt: skip

    def held(self) -> int:
        return self.tract.balances.by_name(f"@{RUN}-caixa", "BRL")["balance"]

    def test_money_moves(self) -> None:
        made = self.move("a", "150.00")
        self.assertEqual((made["status"], made["precise_amount"]), ("APPLIED", 15000))
        with self.assertRaises(TractError) as raised:
            self.move("a", "150.00")
        self.assertEqual(raised.exception.code, "TXN_DUPLICATE_REFERENCE")
        self.assertEqual(self.tract.transactions.by_reference(f"{RUN}-a")["transaction_id"], made["transaction_id"])
        self.assertEqual(self.held(), 15000)
        self.tract.transactions.refund(made["transaction_id"], {"skip_queue": True})
        self.assertEqual(self.held(), 0)
        kept = self.move("b", "20.00", inflight=True)
        self.assertEqual(kept["status"], "INFLIGHT")
        self.tract.transactions.settle(kept["transaction_id"], {"status": "commit", "skip_queue": True})
        self.assertEqual(self.held(), 2000)
        for n in (1, 2, 3):
            self.move(f"c{n}", "1.00")
        found = sorted(t["reference"] for t in self.tract.transactions.list_all(limit=2, reference_like=f"{RUN}-c%"))
        self.assertEqual(found, [f"{RUN}-c{n}" for n in (1, 2, 3)])

    def test_two_files_are_compared(self) -> None:
        for _ in range(2):  # The same files change nothing.
            result = self.tract.check(("extrato.csv", STATEMENT), ("vendas.csv", SALES), RUN, amount_format="plain")
            self.assertFalse(result.balanced)
            self.assertEqual([(f["kind"], f["amount"]) for f in result.findings], [("missing_in_ledger", "-3.50")])


if __name__ == "__main__":
    unittest.main()
