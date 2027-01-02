"""The few lines every example shares. Only the standard library, so there is nothing to install.

In your own code use one of the libraries in ../sdk instead.
"""

import json
import os
import urllib.error
import urllib.request
import uuid

URL = os.environ.get("TRACT_URL", "http://localhost:5004")
KEY = os.environ.get("TRACT_KEY", "only-for-this-example")

# Each run uses names of its own, so an example can run twice.
RUN = uuid.uuid4().hex[:6]


class Refused(Exception):
    """Tract said no, and why."""

    def __init__(self, status, body):
        self.code = (body.get("error_detail") or {}).get("code", str(status))
        super().__init__(f"{self.code}: {body.get('error')}")


def call(method, path, body=None, file=None, **fields):
    headers = {"X-Tract-Key": KEY}
    data = None
    if file:
        name, text = file
        edge = uuid.uuid4().hex
        parts = [f'--{edge}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n' for k, v in fields.items()]
        parts.append(f'--{edge}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\n\r\n{text}\r\n--{edge}--\r\n')
        data = "".join(parts).encode()
        headers["Content-Type"] = f"multipart/form-data; boundary={edge}"
    elif body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(URL + path, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=60) as answer:
            return json.load(answer)
    except urllib.error.HTTPError as error:
        text = error.read()
        try:
            detail = json.loads(text)
        except ValueError:
            detail = {"error": text.decode(errors="replace")}
        raise Refused(error.code, detail) from None


def move(cents, source, to, reference, what, currency="BRL", **more):
    """Moves money between two balances, and answers only once it is in the ledger."""
    target = {"destinations": to} if isinstance(to, list) else {"destination": to}
    return call("POST", "/transactions", {
        "precise_amount": cents, "precision": 100, "currency": currency, "source": source, **target,
        "reference": f"{reference}-{RUN}", "description": what, "skip_queue": True, **more,
    })


def balance(name, currency="BRL"):
    """What a balance holds, in cents."""
    found = call("GET", f"/balances/indicator/{name}/currency/{currency}")
    return int(found["balance"])


def money(cents, symbol="R$"):
    return f"{'-' if cents < 0 else ''}{symbol} {abs(cents) // 100:,}.{abs(cents) % 100:02d}"


def check(what, got, expected):
    """An example that stops being true fails, here and in the tests of the repository."""
    if got != expected:
        raise SystemExit(f"WRONG  {what}: {got}, and it should be {expected}")
    print(f"  ok   {what}")
