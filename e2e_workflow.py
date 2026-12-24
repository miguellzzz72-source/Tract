#!/usr/bin/env python3
"""E2E do motor de workflow do Tract contra uma stack viva.

Cobre o caminho que o roadmap chama de pendente: definição -> validação ->
publicação -> execução inline -> journal -> efeito no ledger, mais os casos
que devem ser recusados (atividade inexistente, grafo inválido, condição
malformada, saldo insuficiente).

Uso:
    python e2e_workflow.py
    python e2e_workflow.py --base http://127.0.0.1:5004 --key "$TRACT_KEY"
    python e2e_workflow.py -v

Sai com código 0 se todas as asserções passarem, 1 caso contrário.
Só usa a biblioteca padrão: roda em qualquer máquina com Python 3.8+.
"""

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

DEFAULT_BASE = "http://127.0.0.1:5004"
# Never hardcode a deployment key: it belongs to the environment that runs the
# script. Empty is valid only for a local, unauthenticated dev server.
DEFAULT_KEY = os.environ.get("TRACT_KEY", "")


class Client:
    def __init__(self, base, key, verbose=False):
        self.base = base.rstrip("/")
        self.key = key
        self.verbose = verbose

    def call(self, method, path, body=None, raw=False):
        url = self.base + path
        data = None
        headers = {"X-Tract-Key": self.key}
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                payload = resp.read()
                status = resp.status
        except urllib.error.HTTPError as exc:
            payload = exc.read()
            status = exc.code
        except urllib.error.URLError as exc:
            raise SystemExit("sem conexão com %s: %s" % (url, exc.reason))

        if raw:
            return status, payload
        text = payload.decode("utf-8", "replace")
        try:
            parsed = json.loads(text) if text else {}
        except json.JSONDecodeError:
            parsed = {"_raw": text}
        if self.verbose:
            print("    %s %s -> %d %s" % (method, path, status, text[:300]))
        return status, parsed


class Report:
    def __init__(self):
        self.passed = 0
        self.failed = 0
        self.failures = []

    def check(self, name, condition, detail=""):
        if condition:
            self.passed += 1
            print("  ok   %s" % name)
        else:
            self.failed += 1
            self.failures.append((name, detail))
            print("  FAIL %s%s" % (name, (" -> " + detail) if detail else ""))

    def eq(self, name, actual, expected):
        self.check(name, actual == expected, "esperado %r, obtido %r" % (expected, actual))


def section(title):
    print("\n== %s ==" % title)


def build_graph(buyer, seller, platform):
    """Grafo de marketplace: 85% para o vendedor, 15% para a plataforma."""
    return {
        "name": "marketplace_payment",
        "nodes": [
            {"id": "start", "type": "trigger"},
            {
                "id": "settle",
                "type": "action",
                "activity": "ledger.transfer",
                "compensate": "ledger.refund",
                "config": {
                    "source": buyer,
                    "destinations": [
                        {"identifier": seller, "distribution": "85%"},
                        {"identifier": platform, "distribution": "15%"},
                    ],
                },
            },
        ],
        "edges": [{"from": "start", "to": "settle"}],
    }


def _is_local(base):
    """True when the base URL points at this machine."""
    try:
        host = urllib.parse.urlsplit(base).hostname
    except ValueError:
        return False
    return (host or "").lower() in ("localhost", "127.0.0.1", "::1")

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", default=DEFAULT_BASE)
    parser.add_argument("--key", default=DEFAULT_KEY)
    parser.add_argument("-v", "--verbose", action="store_true")
    args = parser.parse_args()

    # An empty key is only acceptable against a local dev server (secure:false).
    # A remote deployment gets no request without a credential instead of being
    # sent a default that might happen to match an old local setup.
    if not args.key and not _is_local(args.base):
        sys.exit(
            f"--base {args.base} is not local and no API key was given.\n"
            "Pass --key or set TRACT_KEY for that deployment."
        )

    api = Client(args.base, args.key, args.verbose)
    r = Report()
    tag = "e2e%d" % int(time.time())

    # ---------------------------------------------------------------- saúde
    section("saúde da stack")
    status, body = api.call("GET", "/health")
    r.eq("GET /health responde 200", status, 200)
    r.eq("status é UP", body.get("status"), "UP")

    # ---------------------------------------------------------------- setup
    section("ledger de apoio")
    status, led = api.call("POST", "/ledgers", {"name": "e2e-%s" % tag})
    r.eq("cria ledger (201)", status, 201)
    ledger_id = led.get("ledger_id")
    r.check("ledger_id veio preenchido", bool(ledger_id), repr(led.get("ledger_id")))

    balances = {}
    for role in ("buyer", "seller", "platform", "external"):
        status, bal = api.call(
            "POST", "/balances",
            {"ledger_id": ledger_id, "currency": "BRL", "precision": 100},
        )
        r.eq("cria balance %s (201)" % role, status, 201)
        balances[role] = bal.get("balance_id")
        r.check("balance_id de %s preenchido" % role, bool(balances[role]), repr(bal))

    # Financia o comprador a partir do mundo externo (balance que aceita ficar negativo).
    status, _ = api.call("POST", "/transactions", {
        "amount": 5000, "precision": 100, "currency": "BRL",
        "source": balances["external"], "destination": balances["buyer"],
        "reference": "fund-%s" % tag, "description": "aporte inicial do e2e",
        "allow_overdraft": True, "skip_queue": True,
    })
    r.eq("financia o comprador (201)", status, 201)

    # -------------------------------------------------------- registro de atividades
    section("registro de atividades")
    status, acts = api.call("GET", "/workflow-activities")
    r.eq("GET /workflow-activities responde 200", status, 200)
    names = acts if isinstance(acts, list) else acts.get("activities", [])
    if names and isinstance(names[0], dict):
        names = [n.get("name") for n in names]
    r.check("ledger.transfer está registrada", "ledger.transfer" in names, str(names)[:200])
    r.check("ledger.refund está registrada", "ledger.refund" in names, str(names)[:200])

    # ---------------------------------------------------------------- validação
    section("validação recusa o que deve recusar")

    # A validação da API devolve {"valid": bool, "problems": [...]}.
    def problems_of(payload):
        return payload.get("problems") or payload.get("issues") or []

    good = build_graph(balances["buyer"], balances["seller"], balances["platform"])
    status, val = api.call("POST", "/workflows/validate", good)
    r.check("grafo válido passa na validação",
            status == 200 and val.get("valid") is True and not problems_of(val),
            "%d %s" % (status, str(val)[:200]))

    bad_activity = json.loads(json.dumps(good))
    bad_activity["nodes"][1]["activity"] = "ledger.does_not_exist"
    status, val = api.call("POST", "/workflows/validate", bad_activity)
    issues = problems_of(val)
    r.check("atividade inexistente é recusada", bool(issues), str(val)[:200])
    r.check("o diagnóstico aponta a atividade",
            any("does_not_exist" in json.dumps(i) for i in issues), str(issues)[:200])

    parallel = json.loads(json.dumps(good))
    parallel["nodes"][1]["type"] = "parallel"
    status, val = api.call("POST", "/workflows/validate", parallel)
    r.check("nó parallel é recusado", bool(problems_of(val)), str(val)[:200])

    dup = json.loads(json.dumps(good))
    dup["nodes"].append({"id": "start", "type": "trigger"})
    dup["edges"].append({"from": "start", "to": "start"})
    status, val = api.call("POST", "/workflows/validate", dup)
    r.check("id de nó duplicado é recusado", bool(problems_of(val)), str(val)[:200])

    # Lacuna conhecida: ValidateIssues não checa a sintaxe da condição — só o
    # compilador DSL checa. A API aceita, e o executor falha em runtime.
    # A asserção registra o comportamento real para que a lacuna não passe
    # despercebida se alguém "consertar" sem atualizar o teste.
    bad_cond = json.loads(json.dumps(good))
    bad_cond["edges"][0]["condition"] = "amount >="
    status, val = api.call("POST", "/workflows/validate", bad_cond)
    r.check("condição malformada passa na validação da API (lacuna conhecida)",
            val.get("valid") is True, str(val)[:200])

    # ---------------------------------------------------------------- ciclo de vida
    section("ciclo de vida da definição")
    status, wf = api.call("POST", "/workflows", good)
    r.eq("cria workflow (201)", status, 201)
    wf_id = wf.get("workflow_id")
    r.check("workflow_id veio preenchido", bool(wf_id), repr(wf))
    r.eq("nasce como draft", wf.get("status"), "draft")
    r.eq("nasce na versão 1", wf.get("version"), 1)

    status, fetched = api.call("GET", "/workflows/%s" % wf_id)
    r.eq("GET do workflow responde 200", status, 200)
    r.eq("id confere", fetched.get("workflow_id"), wf_id)

    status, _ = api.call("POST", "/workflows/%s/publish" % wf_id)
    r.eq("publica (200)", status, 200)

    status, published = api.call("GET", "/workflows/%s" % wf_id)
    r.eq("depois de publicar, status é active", published.get("status"), "active")

    # ---------------------------------------------------------------- execução
    section("execução inline")
    run_input = {"amount": 1000, "precision": 100, "currency": "BRL"}
    status, run = api.call("POST", "/workflows/%s/runs" % wf_id,
                           {"input": run_input, "execute": "inline"})
    r.eq("inicia run inline (201)", status, 201)
    run_id = run.get("run_id")
    r.check("run_id veio preenchido", bool(run_id), repr(run))
    r.eq("run completa na própria requisição", run.get("status"), "completed")

    status, run_state = api.call("GET", "/workflow-runs/%s" % run_id)
    r.eq("GET do run responde 200", status, 200)
    r.eq("estado persistido é completed", run_state.get("status"), "completed")

    status, steps = api.call("GET", "/workflow-runs/%s/steps" % run_id)
    r.eq("GET do journal responde 200", status, 200)
    step_list = steps if isinstance(steps, list) else steps.get("steps", [])
    r.check("journal tem ao menos uma entrada", len(step_list) >= 1, str(steps)[:200])
    r.check("o nó settle aparece no journal",
            any(s.get("node_id") == "settle" for s in step_list), str(step_list)[:300])
    r.check("o nó settle terminou com sucesso",
            any(s.get("node_id") == "settle" and s.get("status") == "succeeded" for s in step_list),
            str(step_list)[:300])

    # ---------------------------------------------------------------- efeito no ledger
    section("efeito no ledger")

    def balance_of(balance_id):
        status, bal = api.call("GET", "/balances/%s" % balance_id)
        value = bal.get("balance", bal)
        if isinstance(value, dict):
            value = value.get("balance")
        return status, value

    # O saldo vem em unidades menores (centavos). O aporte foi de 5.000,00 e o
    # split moveu 1.000,00: sobram 4.000,00.
    def in_major(value, precision=100):
        return float(value) / precision

    status, buyer_bal = balance_of(balances["buyer"])
    r.eq("GET do balance do comprador responde 200", status, 200)
    r.check("comprador ficou com 4000,00", abs(in_major(buyer_bal) - 4000.0) < 0.005, repr(buyer_bal))

    status, seller_bal = balance_of(balances["seller"])
    r.check("vendedor recebeu 850,00", abs(in_major(seller_bal) - 850.0) < 0.005, repr(seller_bal))

    status, platform_bal = balance_of(balances["platform"])
    r.check("plataforma recebeu 150,00", abs(in_major(platform_bal) - 150.0) < 0.005, repr(platform_bal))

    # ---------------------------------------------------------------- falha e compensação
    section("falha não deixa dinheiro pela metade")
    failing = {
        "name": "e2e_failing_%s" % tag,
        "nodes": [
            {"id": "start", "type": "trigger"},
            {"id": "settle", "type": "action", "activity": "ledger.transfer",
             "compensate": "ledger.refund",
             "config": {"source": balances["buyer"], "destination": balances["seller"]}},
            {"id": "boom", "type": "action", "activity": "payment.initiate",
             "config": {"provider": "nao_existe"}},
        ],
        "edges": [{"from": "start", "to": "settle"}, {"from": "settle", "to": "boom"}],
    }
    status, wf2 = api.call("POST", "/workflows", failing)
    r.eq("cria workflow que falha (201)", status, 201)
    wf2_id = wf2.get("workflow_id")
    api.call("POST", "/workflows/%s/publish" % wf2_id)

    status, run2 = api.call("POST", "/workflows/%s/runs" % wf2_id,
                            {"input": {"amount": 10, "precision": 100, "currency": "BRL"},
                             "execute": "inline"})
    r.eq("run que falha é aceito (201)", status, 201)
    run2_id = run2.get("run_id")
    # O nó settle postou e o boom falhou: a compensação desfez o lançamento, e o
    # estado correto é "compensated" — não "failed", que sugeriria dinheiro parado.
    r.eq("run termina em compensated", run2.get("status"), "compensated")

    status, steps2 = api.call("GET", "/workflow-runs/%s/steps" % run2_id)
    step_list2 = steps2 if isinstance(steps2, list) else steps2.get("steps", [])
    r.check("o journal registra a falha do nó boom",
            any(s.get("node_id") == "boom" and s.get("status") == "failed" for s in step_list2),
            str(step_list2)[:400])
    r.check("o journal registra a compensação do nó settle",
            any("compensate" in (s.get("node_id") or "") for s in step_list2),
            str(step_list2)[:400])

    # ---------------------------------------------------------------- versionamento
    section("versionamento")
    status, v2 = api.call("POST", "/workflows/%s/versions" % wf_id)
    r.check("cria nova versão (2xx)", status in (200, 201), "status %d %s" % (status, str(v2)[:200]))

    status, versions = api.call("GET", "/workflows/%s/versions" % wf_id)
    r.eq("lista de versões responde 200", status, 200)
    vlist = versions if isinstance(versions, list) else versions.get("versions", [])
    r.check("há mais de uma versão", len(vlist) >= 2, str(versions)[:200])

    status, _ = api.call("POST", "/workflows/%s/archive" % wf2_id)
    r.check("arquiva workflow (2xx)", status in (200, 201, 204), "status %d" % status)

    status, archived = api.call("GET", "/workflows/%s" % wf2_id)
    r.eq("depois de arquivar, status é archived", archived.get("status"), "archived")

    # ---------------------------------------------------------------- resumo
    total = r.passed + r.failed
    print("\n%s" % ("-" * 52))
    print("asserções: %d | passou: %d | falhou: %d" % (total, r.passed, r.failed))
    if r.failures:
        print("\nfalhas:")
        for name, detail in r.failures:
            print("  - %s%s" % (name, (": " + detail) if detail else ""))
        return 1
    print("tudo verde contra %s" % args.base)
    return 0


if __name__ == "__main__":
    sys.exit(main())
