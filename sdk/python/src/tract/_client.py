from __future__ import annotations

from dataclasses import dataclass
from typing import Literal, cast

from . import _generated as api
from ._core import Caller, TractError, Upload


class SafeTransactions(api.Transactions):
    """Transactions that can be sent again without moving the money twice."""

    def create(self, body: api.RecordTransaction) -> api.Transaction:
        """Records a transaction.

        The reference is yours and is taken once, so when the network fails on the way this sends
        it again, and answers with the first one if that had arrived.
        """
        unsure = False

        def once() -> api.Transaction:
            nonlocal unsure
            try:
                return cast(api.Transaction, self._api.once("POST", "/transactions", body=body))
            except TractError as error:
                if unsure and error.code == "TXN_DUPLICATE_REFERENCE" and not body.get("dry_run"):
                    return self.by_reference(body["reference"])
                if error.status in (0, 500, 502, 504):
                    unsure = True
                raise

        return self._api.repeat(once, True)


@dataclass(frozen=True)
class Checked:
    run: api.Run
    findings: list[api.Finding]
    """What does not match, the worst first."""

    @property
    def balanced(self) -> bool:
        return not self.findings


class Tract(api.Groups):
    """The client.

    >>> tract = Tract(api_key="...")
    >>> tract.transactions.create({**money("150.00", "BRL"), "source": "@clientes", "destination": "@caixa",
    ...                            "reference": "pedido-1", "description": "Venda"})
    """

    transactions: SafeTransactions

    def __init__(
        self, api_key: str | None = None, base_url: str | None = None, *, max_retries: int = 2, timeout: float = 60.0, allow_insecure: bool = False
    ) -> None:
        caller = Caller(api_key, base_url, max_retries=max_retries, timeout=timeout, allow_insecure=allow_insecure)
        super().__init__(caller)
        self.transactions = SafeTransactions(caller)

    def check(
        self,
        statement: Upload,
        sales: Upload,
        account: str,
        *,
        currency: str = "BRL",
        precision: int = 100,
        amount_format: Literal["plain", "br", "us"] | None = None,
    ) -> Checked:
        """Compares a bank statement with your sales, and says what does not match.

        ``account`` is where the statement is from. It is created when there is none with this
        name. The same files twice change nothing.
        """
        source = next((s for s in self.sources.list_all(active="true") if s.get("name") == account and s.get("kind") == "file"), None)
        if source is None:
            config: api.SourceConfig = {"amount_format": amount_format} if amount_format else {}
            source = self.sources.create({"name": account, "kind": "file", "currency": currency, "precision": precision, "active": True, "config": config})
        ingest = self.sources.upload(source["source_id"], statement)
        self.book.upload(sales, currency=currency, precision=precision, amount_format=amount_format)
        run = self.sources.match(source["source_id"], {"ingest_id": ingest["ingest_id"]} if ingest.get("record_count") else {})
        weight = {"high": 0, "medium": 1, "low": 2}
        findings = sorted(self.runs.findings_all(run["run_id"], status="open"), key=lambda f: weight.get(f.get("severity", "low"), 2))
        return Checked(run, findings)
