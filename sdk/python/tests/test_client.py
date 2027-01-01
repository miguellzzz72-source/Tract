from __future__ import annotations

import hashlib
import hmac
import json
import threading
import time
import unittest
from decimal import Decimal
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import Any

from tract import Tract, TractError, money, plain, verify_event, verify_webhook


class Fake:
    """Answers each request with the next of the answers, and keeps what was asked."""

    def __init__(self, test: unittest.TestCase, *answers: Any) -> None:
        self.asked: list[tuple[str, str, dict[str, str], bytes]] = []
        left, fake = list(answers), self

        class Handler(BaseHTTPRequestHandler):
            def answer(self) -> None:
                body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                fake.asked.append((self.command, self.path, dict(self.headers), body))
                given = left.pop(0) if len(left) > 1 else left[0]
                if given == "drop":
                    self.connection.close()
                    return
                status, out, *headers = given
                text = out if isinstance(out, str) else json.dumps(out)
                self.send_response(status)
                for name, value in headers:
                    self.send_header(name, value)
                self.end_headers()
                self.wfile.write(text.encode())

            do_GET = do_POST = do_PUT = do_DELETE = answer

            def log_message(self, *_: Any) -> None: ...

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, args=(0.01,), daemon=True).start()
        test.addCleanup(server.server_close)
        test.addCleanup(server.shutdown)
        self.tract = Tract("segredo", f"http://127.0.0.1:{server.server_port}/", timeout=5)


def refused(status: int, code: str) -> tuple[int, Any]:
    return status, {"error": "no", "error_detail": {"code": code, "message": "no"}}


SALE: Any = {**money("150.00", "BRL"), "source": "@a", "destination": "@b", "reference": "r1", "description": "x"}


class ClientTest(unittest.TestCase):
    def test_a_transaction_whose_answer_was_lost_is_not_made_twice(self) -> None:
        fake = Fake(self, "drop", refused(409, "TXN_DUPLICATE_REFERENCE"), (200, {"transaction_id": "txn_1"}))
        self.assertEqual(fake.tract.transactions.create(SALE)["transaction_id"], "txn_1")
        self.assertEqual([a[:2] for a in fake.asked], [("POST", "/transactions"), ("POST", "/transactions"), ("GET", "/transactions/reference/r1")])
        self.assertEqual(fake.asked[0][2]["X-Tract-Key"], "segredo")

    def test_a_reference_used_before_is_an_error(self) -> None:
        fake = Fake(self, refused(409, "TXN_DUPLICATE_REFERENCE"))
        with self.assertRaises(TractError) as raised:
            fake.tract.transactions.create(SALE)
        self.assertEqual((raised.exception.code, raised.exception.status, len(fake.asked)), ("TXN_DUPLICATE_REFERENCE", 409, 1))

    def test_only_what_is_safe_is_tried_again(self) -> None:
        broken = Fake(self, "drop")
        with self.assertRaises(TractError) as raised:
            broken.tract.transactions.refund("txn_1", {})
        self.assertEqual((raised.exception.code, len(broken.asked)), ("NETWORK", 1))
        busy = Fake(self, (503, "down"), (201, {"transaction_id": "txn_2"}))
        self.assertEqual(busy.tract.transactions.refund("txn_1", {})["transaction_id"], "txn_2")
        reading = Fake(self, (502, "<html>"), (200, {"ledger_id": "ldg_1"}))
        self.assertEqual(reading.tract.ledgers.get("ldg_1")["ledger_id"], "ldg_1")

    def test_lists_go_on_until_a_page_comes_short(self) -> None:
        fake = Fake(self, (200, [{"transaction_id": "1"}, {"transaction_id": "2"}]), (200, [{"transaction_id": "3"}]))
        self.assertEqual([t["transaction_id"] for t in fake.tract.transactions.list_all(limit=2, status_eq="APPLIED")], ["1", "2", "3"])
        self.assertEqual(fake.asked[1][1], "/transactions?limit=2&offset=2&status_eq=APPLIED")

    def test_money_keeps_every_digit(self) -> None:
        self.assertEqual(money("1234.5", "BRL")["precise_amount"], 123450)
        self.assertEqual(money(Decimal("90071992547409931.23"), "BRL")["precise_amount"], 9007199254740993123)
        self.assertEqual(money("10.0", "JPY")["precise_amount"], 10)
        for bad in ("1,50", "-1", "", "abc", "NaN", "1.234"):
            with self.subTest(bad), self.assertRaises(ValueError):
                money(bad, "BRL")
        with self.assertRaises(TypeError):
            money(0.1, "BRL")  # type: ignore[arg-type]
        self.assertEqual((plain(-5, 100), plain(9007199254740993123, 100), plain(7, 1)), ("-0.05", "90071992547409931.23", "7"))

    def test_files_go_as_a_form(self) -> None:
        fake = Fake(self, (201, {"imported": 1}))
        fake.tract.book.upload(('ven"das\r\n.csv', b"data;valor"), currency="BRL", precision=100)
        body = fake.asked[0][3]
        for part in (b'name="currency"\r\n\r\nBRL', b'filename="ven_das__.csv"', b"data;valor"):
            self.assertIn(part, body)
        self.assertNotIn(b"label", body)

    def test_an_id_cannot_reach_another_address(self) -> None:
        fake = Fake(self, (200, {}))
        fake.tract.ledgers.get("../api-keys?x=1")
        self.assertEqual(fake.asked[0][1], "/ledgers/..%2Fapi-keys%3Fx%3D1")
        for bad in ("", ".."):
            with self.assertRaises(TypeError):
                fake.tract.ledgers.get(bad)

    def test_the_key_only_travels_safely_and_only_to_tract(self) -> None:
        with self.assertRaisesRegex(TypeError, "not HTTPS"):
            Tract("k", "http://example.com")
        fake = Fake(self, (302, "", ("Location", "https://example.com/")))
        with self.assertRaises(TractError) as raised:
            fake.tract.ledgers.list()
        self.assertEqual((raised.exception.status, len(fake.asked)), (302, 1))
        self.assertNotIn("segredo", repr(fake.tract.ledgers._api))

    def test_a_notice_is_believed_only_when_it_is_signed_and_recent(self) -> None:
        def sign(payload: str, at: str) -> str:
            return hmac.new(b"chave", f"{at}.{payload}".encode(), hashlib.sha256).hexdigest()

        now, old = str(int(time.time())), str(int(time.time()) - 600)
        self.assertTrue(verify_webhook('{"a":1}', sign('{"a":1}', now), now, "chave"))
        self.assertTrue(verify_webhook(b'{"a":1}', sign('{"a":1}', now), now, "chave"))
        self.assertFalse(verify_webhook('{"a":2}', sign('{"a":1}', now), now, "chave"))
        self.assertFalse(verify_webhook('{"a":1}', sign('{"a":1}', now), now, "outra"))
        self.assertFalse(verify_webhook('{"a":1}', sign('{"a":1}', old), old, "chave"))
        self.assertFalse(verify_webhook('{"a":1}', None, now, "chave"))
        self.assertFalse(verify_webhook('{"a":1}', "é", now, "chave"))
        with self.assertRaises(TypeError):
            verify_webhook("", "", now, "")

    def test_an_event_is_believed_only_when_it_is_signed_and_recent(self) -> None:
        # The example of standardwebhooks.com, which is old on purpose.
        body, event, at = '{"test": 2432232314}', "msg_p5jXN8AQM9LWM0D4loKWxJek", "1614265330"
        good, secret = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=", "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
        self.assertTrue(verify_event(body, event, at, good, secret, 1e12))
        self.assertTrue(verify_event(body.encode(), event, at, "v1,AAAA " + good, secret, 1e12))
        self.assertFalse(verify_event(body, event, at, good, secret))
        self.assertFalse(verify_event("{}", event, at, good, secret, 1e12))
        self.assertFalse(verify_event(body, "msg_x", at, good, secret, 1e12))
        self.assertFalse(verify_event(body, None, at, good, secret, 1e12))
        self.assertFalse(verify_event(body, event, at, None, secret, 1e12))
        self.assertFalse(verify_event(body, event, at, good, "whsec_AAAA", 1e12))
        with self.assertRaises(TypeError):
            verify_event(body, event, at, good, "chave")


if __name__ == "__main__":
    unittest.main()
