#!/usr/bin/env python3
# Copyright 2024 Tract Finance Authors.
# Copyright 2024-2026 Tract Finance Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
"""A stub of AbacatePay's balance statement, shaped from their documentation.

Why this exists: the connector cannot be exercised against the real API without an
account and a key, and a reconciliation module whose provider path has never run is
a module with an untested half. This replays the documented response — including
the three properties that make a field map impossible — so the pull can be driven
end to end in CI:

  * amounts are integer cents, so 10000 must become 100.00 and not 10.000,00
  * the direction lives in balanceEffect, so the fee must come out negative
  * one transaction carries several movements, so two records come out of one

It also paginates, because a connector that reads one page silently drops the rest
of a busy day.

What this does NOT prove: that the documentation matches what the API returns today.
Only a real key does that. What it proves is that this code does the right thing
with the contract it was written against, which is the half that is in our control.

Usage: abacatepay-stub.py [--port 8099]
"""

import argparse
import json
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs, urlparse

# Page 1: a payment with its fee — two movements, opposite directions.
# Page 2: a plain credit.
PAGE_1 = {
    "data": [
        {
            "id": "tran_stub_1",
            "movements": [
                {
                    "amount": 10000,
                    "kind": "DEPOSIT",
                    "method": "PIX",
                    "description": "Pagamento PIX",
                    "category": "transaction",
                    "balanceEffect": "credit",
                },
                {
                    "amount": 199,
                    "kind": "FEE",
                    "method": "PIX",
                    "description": "Taxa da plataforma",
                    "category": "fee",
                    "balanceEffect": "debit",
                },
            ],
            "currency": "BRL",
            "createdAt": "2026-01-05T12:00:00.000Z",
            "checkoutId": "bill_stub_1",
            "paymentIntentId": "char_stub_1",
            "referenceId": None,
            "customer": {"publicId": "cust_stub_1", "name": "Maria Silva"},
        }
    ],
    "success": True,
    "error": None,
    "pagination": {"hasMore": True, "next": "cursor_page_2", "before": None},
}

PAGE_2 = {
    "data": [
        {
            "id": "tran_stub_2",
            "movements": [
                {
                    "amount": 25000,
                    "kind": "DEPOSIT",
                    "method": "PIX",
                    "description": "Transferência recebida",
                    "category": "transaction",
                    "balanceEffect": "credit",
                }
            ],
            "currency": "BRL",
            "createdAt": "2026-01-05T13:30:00.000Z",
            "checkoutId": "bill_stub_2",
            "paymentIntentId": "char_stub_2",
            "referenceId": "DOC-STUB-2",
            "customer": {"publicId": "cust_stub_2", "name": "João Souza"},
        }
    ],
    "success": True,
    "error": None,
    "pagination": {"hasMore": False, "next": None, "before": "cursor_page_1"},
}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):  # noqa: A003 - quieter CI output
        pass

    def _send(self, status, payload):
        body = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):  # noqa: N802 - BaseHTTPRequestHandler API
        parsed = urlparse(self.path)

        if parsed.path != "/v2/bank-statement/list":
            self._send(404, {"success": False, "error": "not found"})
            return

        # The real API answers 401 when the token is missing or wrong, and the
        # connector turns that into a credential error rather than a generic
        # failure. The stub has to behave the same way or that path goes untested.
        auth = self.headers.get("Authorization", "")
        if not auth.startswith("Bearer ") or len(auth) <= len("Bearer "):
            self._send(401, {"success": False, "error": "Token de autenticação inválido ou ausente."})
            return

        params = parse_qs(parsed.query)
        after = params.get("after", [""])[0]
        self._send(200, PAGE_2 if after == "cursor_page_2" else PAGE_1)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=8099)
    args = parser.parse_args()

    server = HTTPServer(("127.0.0.1", args.port), Handler)
    print(f"abacatepay stub listening on http://127.0.0.1:{args.port}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
