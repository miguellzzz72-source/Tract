#!/usr/bin/env python3
"""Conformance smoke test for the payment adapters.

The adapters were written from each provider's official SDK source, not from a
live API. This script closes that gap: it makes the smallest real call each
provider allows and prints exactly what came back, so a wrong field name shows
up as the provider's own error message instead of a silent failure in production.

It uses only the standard library. No keys are stored here; they come from the
environment.

    # Asaas (sandbox first!)
    export TRACT_PAYMENTS_ASAAS_API_KEY=...
    export TRACT_PAYMENTS_ASAAS_CUSTOMER_ID=...
    python scripts/payments_smoke.py asaas

    # Pagar.me
    export TRACT_PAYMENTS_PAGARME_SECRET_KEY=...
    export TRACT_PAYMENTS_PAGARME_CUSTOMER_ID=...
    python scripts/payments_smoke.py pagarme

Running against production moves real money. The script refuses to touch a
production base URL unless you pass --i-know-this-charges-money.
"""
import argparse
import base64
import json
import os
import sys
import urllib.error
import urllib.request
import uuid
from datetime import date, timedelta
from urllib.parse import urlsplit

ASAAS_PROD = "https://api.asaas.com/v3"
# Official docs: the sandbox API host is api-sandbox, not sandbox/api.
ASAAS_SANDBOX = "https://api-sandbox.asaas.com/v3"
PAGARME_PROD = "https://api.pagar.me/core/v5"

AMOUNT_CENTS = 100  # R$ 1,00 — the smallest charge worth testing


def call(method, url, headers, body=None, timeout=30):
    """Returns (status, parsed_body_or_text). Never raises on 4xx/5xx."""
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        headers = dict(headers)
        headers["Content-Type"] = "application/json"

    request = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read().decode("utf-8", "replace")
            return response.status, parse(raw)
    except urllib.error.HTTPError as err:
        raw = err.read().decode("utf-8", "replace")
        return err.code, parse(raw)
    except urllib.error.URLError as err:
        return 0, f"network error: {err.reason}"


def parse(raw):
    try:
        return json.loads(raw)
    except json.JSONDecodeError:
        return raw


def show(label, status, body):
    ok = 200 <= status < 300
    mark = "OK  " if ok else "FALHOU"
    print(f"  [{mark}] {label}  (HTTP {status})")
    if not ok:
        text = json.dumps(body, ensure_ascii=False) if not isinstance(body, str) else body
        print(f"          {text[:400]}")
    return ok, body


def _origin(url):
    """(scheme, host[:port]) normalised, so case, default port, query and path
    cannot disguise a production endpoint."""
    parts = urlsplit(url.strip())
    scheme = parts.scheme.lower()
    host = (parts.hostname or "").lower()
    port = parts.port
    default = 443 if scheme == "https" else 80 if scheme == "http" else None
    authority = host if port in (None, default) else f"{host}:{port}"
    return scheme, authority


PRODUCTION_ORIGINS = {_origin(ASAAS_PROD), _origin(PAGARME_PROD)}


def guard(base_url, force):
    try:
        origin = _origin(base_url)
    except ValueError:
        sys.exit(f"\n  {base_url} não é uma URL válida.\n")
    if origin in PRODUCTION_ORIGINS and not force:
        sys.exit(
            f"\n  {base_url} é produção. Rodar isto cria uma cobrança real.\n"
            "  Use o sandbox, ou repita com --i-know-this-charges-money.\n"
        )


# --------------------------------------------------------------------- Asaas
def asaas(force):
    key = os.environ.get("TRACT_PAYMENTS_ASAAS_API_KEY", "").strip()
    customer = os.environ.get("TRACT_PAYMENTS_ASAAS_CUSTOMER_ID", "").strip()
    base = os.environ.get("TRACT_PAYMENTS_ASAAS_BASE_URL", ASAAS_SANDBOX).rstrip("/")
    if not key:
        sys.exit("falta TRACT_PAYMENTS_ASAAS_API_KEY")
    if not customer:
        sys.exit("falta TRACT_PAYMENTS_ASAAS_CUSTOMER_ID")
    guard(base, force)

    headers = {"access_token": key, "Accept": "application/json"}
    print(f"\nAsaas — {base}\n")

    due = (date.today() + timedelta(days=3)).isoformat()
    run_id = "tract-smoke-" + uuid.uuid4().hex[:12]
    status, created = call("POST", f"{base}/payments", headers, {
        "customer": customer,
        "billingType": "PIX",
        "dueDate": due,
        "value": AMOUNT_CENTS / 100,
        "externalReference": run_id,
        "description": "Tract smoke test",
    })
    ok, created = show("POST /payments (customer, billingType, dueDate, value)", status, created)
    if not ok or not isinstance(created, dict) or not created.get("id"):
        print("\n  Parou aqui: sem id de cobrança não há como testar o resto.")
        return 1

    payment_id = created["id"]
    print(f"          id={payment_id}  status={created.get('status')}  value={created.get('value')}")

    all_ok = True
    status, fetched = call("GET", f"{base}/payments/{payment_id}", headers)
    ok, fetched = show(f"GET /payments/{payment_id}", status, fetched)
    all_ok = all_ok and ok

    status, qr = call("GET", f"{base}/payments/{payment_id}/pixQrCode", headers)
    ok, qr = show("GET /payments/{id}/pixQrCode", status, qr)
    all_ok = all_ok and ok
    if ok and isinstance(qr, dict):
        print(f"          payload presente: {bool(qr.get('payload'))}")

    status, refunded = call("POST", f"{base}/payments/{payment_id}/refund", headers, {})
    ok, refunded = show("POST /payments/{id}/refund", status, refunded)
    all_ok = all_ok and ok

    print("\n  Nota: o Asaas não tem header de idempotência. Se o create acima tivesse")
    print("  sido repetido, haveria duas cobranças — é o risco documentado no adaptador.")
    return 0 if all_ok else 1


# ------------------------------------------------------------------ Pagar.me
def pagarme(force):
    key = os.environ.get("TRACT_PAYMENTS_PAGARME_SECRET_KEY", "").strip()
    customer = os.environ.get("TRACT_PAYMENTS_PAGARME_CUSTOMER_ID", "").strip()
    base = os.environ.get("TRACT_PAYMENTS_PAGARME_BASE_URL", PAGARME_PROD).rstrip("/")
    if not key:
        sys.exit("falta TRACT_PAYMENTS_PAGARME_SECRET_KEY")
    if not customer:
        sys.exit("falta TRACT_PAYMENTS_PAGARME_CUSTOMER_ID")
    guard(base, force)

    basic = base64.b64encode(f"{key}:".encode()).decode()
    headers = {"Authorization": f"Basic {basic}", "Accept": "application/json"}
    print(f"\nPagar.me — {base}\n")

    # A fresh code per run: a fixed one makes Pagar.me return the previous
    # (already cancelled) order instead of exercising a new charge.
    run_id = "tract-smoke-" + uuid.uuid4().hex[:12]
    order = {
        "code": run_id,
        "closed": True,
        "customer_id": customer,
        "items": [{
            "amount": AMOUNT_CENTS,
            "description": "Tract smoke test",
            "quantity": 1,
            "code": run_id,
        }],
        "payments": [{"payment_method": "pix", "pix": {"expires_in": 3600}, "amount": AMOUNT_CENTS}],
    }
    status, created = call("POST", f"{base}/orders", {**headers, "Idempotency-Key": run_id}, order)
    ok, created = show("POST /orders (customer_id, items, payments, closed)", status, created)
    if not ok or not isinstance(created, dict):
        print("\n  Parou aqui. Se a mensagem citar customer, configure também")
        print("  TRACT_PAYMENTS_PAGARME_CUSTOMER_NAME/DOCUMENT/EMAIL para enviar")
        print("  o objeto customer inline — o schema do SDK o marca como obrigatório.")
        return 1

    charges = created.get("charges") or []
    if not charges:
        print("          resposta sem charges[]: o pedido foi criado mas sem cobrança")
        return 1
    charge_id = charges[0].get("id")
    print(f"          order={created.get('id')}  charge={charge_id}  status={charges[0].get('status')}")

    all_ok = True
    status, fetched = call("GET", f"{base}/orders/{created.get('id')}", headers)
    ok, fetched = show(f"GET /orders/{created.get('id')}", status, fetched)
    all_ok = all_ok and ok

    if charge_id:
        status, canceled = call("DELETE", f"{base}/charges/{charge_id}", headers, {})
        ok, canceled = show(f"DELETE /charges/{charge_id} (estorno)", status, canceled)
        all_ok = all_ok and ok

    return 0 if all_ok else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("provider", choices=["asaas", "pagarme"])
    parser.add_argument("--i-know-this-charges-money", action="store_true",
                        help="permite rodar contra a base de produção")
    args = parser.parse_args()

    print("=" * 68)
    print(" Teste de conformidade — cria uma cobrança de R$ 1,00 e estorna")
    print("=" * 68)

    code = asaas(args.i_know_this_charges_money) if args.provider == "asaas" \
        else pagarme(args.i_know_this_charges_money)

    print()
    if code == 0:
        print("Concluído. Se todos os passos deram OK, os campos do adaptador batem com a API.")
    else:
        print("Falhou. A mensagem acima é a resposta do provedor e diz qual campo ajustar.")
    return code


if __name__ == "__main__":
    sys.exit(main())
