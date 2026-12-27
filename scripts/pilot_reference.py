#!/usr/bin/env python3
"""Reference pilot: a realistic Brazilian PSP statement and ledger, plus evaluator.

Generates a deterministic 30-day month for a marketplace selling through a
Brazilian PSP (Pix + card), with the noise a real close has: settlement lag,
fees booked as separate movements, refunds, sales booked net instead of gross,
missing entries, and references that do not line up.

Usage:
  python scripts/pilot_reference.py generate --out demo/pilot-reference
  python scripts/pilot_reference.py evaluate \
      --truth demo/pilot-reference/ground_truth.json --report report.json

The two CSV files use the shapes a Brazilian export actually has: semicolon
delimiters, pt-BR amounts (1.234,56) and dates (02/11/2026), UTF-8 with BOM.
Report ids are assigned in file order (stmt_000001, led_000001), so the ground
truth stores the 1-based row of every statement and ledger line.
"""

from __future__ import annotations

import argparse
import csv
import json
import random
import sys
from collections import defaultdict
from datetime import date, timedelta
from pathlib import Path

DEFAULT_SEED = 202611
DEFAULT_ORDERS = 3000

PERIOD_START = date(2026, 11, 1)
PERIOD_END = date(2026, 11, 30)

# name, share of orders (percent)
COHORTS = [
    ("pix_d0", 36),
    ("pix_d1", 10),
    ("pix_no_ref_desc", 8),
    ("pix_e2e_only", 6),
    ("ledger_net_only", 5),
    ("refunded_pix", 4),
    ("card_d30", 14),
    ("card_d2", 5),
    ("grouped_batch", 4),
    ("missing_in_ledger", 3),
    ("orphan_in_ledger", 5),
]

COHORT_TEXT = {
    "pix_d0": "Pix, liquidação no mesmo dia, gross+fee nas duas pontas, ref compartilhada",
    "pix_d1": "Pix, liquidação D+1",
    "pix_no_ref_desc": "Pix sem ref do pedido no extrato; pedido só na descrição",
    "pix_e2e_only": "Pix sem nenhuma referência ao pedido no extrato (E2E + 'Pix recebido')",
    "ledger_net_only": "extrato tem gross+fee; livro lançou só o líquido",
    "refunded_pix": "Pix com estorno posterior (taxa não devolvida)",
    "card_d30": "cartão de crédito, líquida 30 dias depois da venda",
    "card_d2": "cartão de débito, liquidação D+2",
    "grouped_batch": "um crédito único no extrato (total do pedido) contra 2–3 itens lançados separadamente no livro, com a ref do pedido nas duas pontas",
    "missing_in_ledger": "venda no extrato, sem lançamento no livro",
    "orphan_in_ledger": "lançamento no livro, sem venda no extrato",
}

# Typical e-commerce price points (centavos, weight). Repeating them is what
# makes same-amount rivals common, as in a real month.
PRICE_POINTS = [
    (990, 8), (1490, 9), (1990, 10), (2490, 8), (2990, 9), (3490, 7),
    (3990, 8), (4990, 9), (5990, 7), (6990, 5), (7990, 6), (8990, 5),
    (9990, 7), (11990, 5), (12990, 5), (14990, 5), (17990, 3), (19990, 4),
    (24990, 4), (29990, 3), (39990, 2), (49990, 2), (79990, 1), (129990, 1),
    (249990, 1),
]

KIND_RANK = {"sale": 0, "net": 0, "batch": 0, "member": 0, "fee": 1, "refund": 2}


def pick_price(rng: random.Random) -> int:
    if rng.random() < 0.04:
        # A few orders with unround cents, as any real catalog has.
        return rng.randint(1000, 180000)
    total = sum(w for _, w in PRICE_POINTS)
    roll = rng.randrange(total)
    for cents, weight in PRICE_POINTS:
        roll -= weight
        if roll < 0:
            return cents
    return PRICE_POINTS[-1][0]


def pix_fee(gross: int) -> int:
    # 0.99%, minimum R$ 0.49.
    return max(49, (gross * 99 + 5000) // 10000)


def card_fee(gross: int) -> int:
    # 3.99% + R$ 0.39.
    return (gross * 399 + 5000) // 10000 + 39


def brl(cents: int) -> str:
    sign = "-" if cents < 0 else ""
    cents = abs(cents)
    reais, cent = divmod(cents, 100)
    return f"{sign}{reais:,}".replace(",", ".") + f",{cent:02d}"


def cohort_counts(n: int) -> dict[str, int]:
    total = sum(w for _, w in COHORTS)
    raw = [(name, n * w / total) for name, w in COHORTS]
    out = {name: int(v) for name, v in raw}
    rest = sorted(raw, key=lambda kv: kv[1] - int(kv[1]), reverse=True)
    for name, _ in rest[: n - sum(out.values())]:
        out[name] += 1
    return out


def row(when: date, desc: str, ref: str, cents: int, order: str, cohort: str, kind: str) -> dict:
    return {
        "date": when, "desc": desc, "ref": ref, "cents": cents,
        "order": order, "cohort": cohort, "kind": kind,
    }


def e2e_id(day: date, idx: int) -> str:
    # 32-char Pix end-to-end id: E + ISPB(8) + yyyymmdd + hhmm + 11 digits.
    return f"E12345678{day:%Y%m%d}1200{idx:011d}"


def build(seed: int, n_orders: int) -> tuple[list[dict], list[dict], dict]:
    rng = random.Random(seed)
    counts = cohort_counts(n_orders)
    assignment: list[str] = []
    for name, _ in COHORTS:
        assignment.extend([name] * counts[name])
    rng.shuffle(assignment)

    statement: list[dict] = []
    ledger: list[dict] = []

    for idx, cohort in enumerate(assignment, start=1):
        if cohort == "grouped_batch":
            # One statement credit pays for the whole order; the ledger booked
            # 2-3 items separately, all under the same order reference.
            sale_date = PERIOD_START + timedelta(days=rng.randrange(30))
            batch_ref = f"PED-{idx:05d}"
            total = 0
            for member in range(rng.choice((2, 2, 3))):
                price = pick_price(rng)
                total += price
                ledger.append(row(
                    sale_date, f"Venda pedido {idx:05d}/{member + 1}", batch_ref,
                    price, batch_ref, cohort, "member",
                ))
            statement.append(row(
                sale_date, f"Recebimento em lote - Pedido #{idx:05d}", batch_ref,
                total, batch_ref, cohort, "batch",
            ))
            continue

        ref = f"PED-{idx:05d}"
        order = ref
        gross = pick_price(rng)
        is_card = cohort.startswith("card_")
        fee = card_fee(gross) if is_card else pix_fee(gross)

        if cohort == "card_d30":
            sale_date = date(2026, 10, 2) + timedelta(days=rng.randrange(30))
            settle_date = sale_date + timedelta(days=30)
        elif cohort == "card_d2":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(28))
            settle_date = sale_date + timedelta(days=2)
        elif cohort == "pix_d1":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(29))
            settle_date = sale_date + timedelta(days=1)
        elif cohort == "refunded_pix":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(20))
            settle_date = sale_date
        else:
            sale_date = PERIOD_START + timedelta(days=rng.randrange(30))
            settle_date = sale_date

        stmt_ref = ref
        if cohort in ("pix_no_ref_desc", "pix_e2e_only"):
            stmt_ref = e2e_id(sale_date, idx)

        if is_card:
            label = "Cartão de crédito" if cohort == "card_d30" else "Cartão de débito"
            stmt_sale_desc = f"{label} - Pedido #{idx:05d}"
            ledger_sale_desc = f"Venda cartão pedido {idx:05d}"
            stmt_fee_desc = f"Taxa {label.lower()}"
            ledger_fee_desc = f"Taxa cartão pedido {idx:05d}"
        else:
            stmt_sale_desc = "Pix recebido" if cohort == "pix_e2e_only" else f"Pix recebido - Pedido #{idx:05d}"
            ledger_sale_desc = f"Venda pedido {idx:05d}"
            stmt_fee_desc = "Taxa Pix"
            ledger_fee_desc = f"Taxa pedido {idx:05d}"

        add_stmt = cohort != "orphan_in_ledger"
        add_ledger = cohort != "missing_in_ledger"
        refund_date = None
        if cohort == "refunded_pix":
            refund_date = sale_date + timedelta(days=rng.randint(1, 7))

        if add_stmt:
            statement.append(row(settle_date, stmt_sale_desc, stmt_ref, gross, order, cohort, "sale"))
            statement.append(row(settle_date, stmt_fee_desc, stmt_ref, -fee, order, cohort, "fee"))
            if refund_date is not None:
                statement.append(row(refund_date, f"Estorno Pix - Pedido #{idx:05d}", ref, -gross, order, cohort, "refund"))

        if add_ledger:
            if cohort == "ledger_net_only":
                ledger.append(row(sale_date, f"Venda líquida pedido {idx:05d}", ref, gross - fee, order, cohort, "net"))
            else:
                ledger.append(row(sale_date, ledger_sale_desc, ref, gross, order, cohort, "sale"))
                ledger.append(row(sale_date, ledger_fee_desc, ref, -fee, order, cohort, "fee"))
                if refund_date is not None:
                    ledger.append(row(refund_date, f"Estorno pedido {idx:05d}", ref, -gross, order, cohort, "refund"))

    statement.sort(key=lambda r: (r["date"], r["order"], KIND_RANK[r["kind"]]))
    ledger.sort(key=lambda r: (r["date"], r["order"], KIND_RANK[r["kind"]]))

    truth = {
        "seed": seed,
        "orders": n_orders,
        "cohorts": counts,
        "cohort_text": COHORT_TEXT,
        "columns": ["row", "order", "cohort", "kind"],
        "statement": [[i, r["order"], r["cohort"], r["kind"]] for i, r in enumerate(statement, 1)],
        "ledger": [[i, r["order"], r["cohort"], r["kind"]] for i, r in enumerate(ledger, 1)],
    }
    return statement, ledger, truth


def write_csv(path: Path, header: list[str], rows: list[dict]) -> None:
    with path.open("w", encoding="utf-8-sig", newline="") as fh:
        writer = csv.writer(fh, delimiter=";", lineterminator="\n")
        writer.writerow(header)
        for r in rows:
            writer.writerow([r["date"].strftime("%d/%m/%Y"), r["desc"], r["ref"], brl(r["cents"])])


def generate(out: Path, seed: int, n_orders: int) -> None:
    statement, ledger, truth = build(seed, n_orders)
    out.mkdir(parents=True, exist_ok=True)
    write_csv(out / "extrato.csv", ["Data", "Descrição", "Nº doc", "Valor (R$)"], statement)
    write_csv(out / "livro.csv", ["Data", "Descrição", "Referência", "Valor"], ledger)
    (out / "ground_truth.json").write_text(
        json.dumps(truth, ensure_ascii=False, separators=(",", ":")) + "\n", encoding="utf-8"
    )
    print(f"wrote {out}/extrato.csv ({len(statement)} rows), livro.csv ({len(ledger)} rows), ground_truth.json")
    print(f"cohorts: {truth['cohorts']}")


def expected_ledger_kind(cohort: str, stmt_kind: str) -> str | None:
    if cohort == "missing_in_ledger":
        return None
    if cohort == "ledger_net_only":
        return "net" if stmt_kind == "sale" else None
    if cohort == "grouped_batch":
        return "member" if stmt_kind == "batch" else None
    return stmt_kind


def evaluate(truth_path: Path, report_path: Path) -> int:
    truth = json.loads(truth_path.read_text(encoding="utf-8"))
    report = json.loads(report_path.read_text(encoding="utf-8"))

    stmt = {r[0]: {"order": r[1], "cohort": r[2], "kind": r[3]} for r in truth["statement"]}
    led = {r[0]: {"order": r[1], "cohort": r[2], "kind": r[3]} for r in truth["ledger"]}
    led_by_order_kind = defaultdict(list)
    for row, m in led.items():
        led_by_order_kind[(m["order"], m["kind"])].append(row)

    pairs_by_stmt: dict[int, dict] = {}
    for p in report.get("pairs", []):
        row = int(p["statement"]["id"].split("_")[1])
        pairs_by_stmt[row] = p

    buckets = defaultdict(lambda: defaultdict(int))

    def bucket(cohort: str, kind: str) -> dict:
        return buckets[(cohort, kind)]

    for row, meta in stmt.items():
        cohort, kind = meta["cohort"], meta["kind"]
        b = bucket(cohort, kind)
        b["rows"] += 1
        expected_kind = expected_ledger_kind(cohort, kind)
        pair = pairs_by_stmt.get(row)
        if expected_kind is None:
            if pair is None:
                b["expected_none"] += 1
            else:
                b["false_pair"] += 1
                if pair["status"] == "matched":
                    b["false_auto"] += 1
            continue
        expected_rows = led_by_order_kind.get((meta["order"], expected_kind), [])
        if pair is None:
            b["unpaired"] += 1
            continue
        actual = sorted(int(l["id"].split("_")[1]) for l in pair["ledger"])
        ok = actual == sorted(expected_rows)
        if cohort == "grouped_batch" and not pair.get("grouped"):
            ok = False
        status = pair["status"]
        prefix = {"matched": "auto", "review": "review", "ambiguous": "ambig"}.get(status, status)
        if ok:
            b[prefix + "_ok"] += 1
        else:
            b[prefix + "_bad"] += 1
            if status == "ambiguous" and expected_rows:
                alt_rows = {
                    int(a["ledger"]["id"].split("_")[1])
                    for a in pair.get("alternatives", [])
                }
                if all(row in alt_rows for row in expected_rows):
                    b["ambig_alt"] += 1

    orphan_rows = {int(o["id"].split("_")[1]) for o in report.get("orphans", [])}
    expected_orphans = {row for row, m in led.items() if m["cohort"] == "orphan_in_ledger"}
    false_orphans = 0
    for row, m in led.items():
        if row in orphan_rows and row not in expected_orphans:
            if m["cohort"] != "orphan_in_ledger":
                false_orphans += 1

    findings_by_cohort = defaultdict(int)
    findings_by_kind = defaultdict(int)
    for f in report.get("findings", []):
        findings_by_kind[f["kind"]] += 1
        rec = f.get("record_id") or ""
        if rec.startswith("stmt_"):
            m = stmt.get(int(rec.split("_")[1]))
        elif f.get("internal_ids"):
            m = led.get(int(f["internal_ids"][0].split("_")[1]))
        else:
            m = None
        if m:
            findings_by_cohort[m["cohort"]] += 1

    # --- output ---------------------------------------------------------
    matchable = sum(
        1 for m in stmt.values() if expected_ledger_kind(m["cohort"], m["kind"]) is not None
    )
    total_rows = len(stmt)
    auto_ok = sum(b["auto_ok"] for b in buckets.values())
    auto_bad = sum(b["auto_bad"] for b in buckets.values())
    review_ok = sum(b["review_ok"] for b in buckets.values())
    review_bad = sum(b["review_bad"] for b in buckets.values())
    ambig_ok = sum(b["ambig_ok"] for b in buckets.values())
    ambig_bad = sum(b["ambig_bad"] for b in buckets.values())
    unpaired = sum(b["unpaired"] for b in buckets.values())
    false_pairs = sum(b["false_pair"] for b in buckets.values())
    false_auto = sum(b["false_auto"] for b in buckets.values())
    expected_none = sum(b["expected_none"] for b in buckets.values())
    wrong = auto_bad + review_bad + ambig_bad
    alt_explained = sum(b["ambig_alt"] for b in buckets.values())
    matched_total = sum(1 for p in report.get("pairs", []) if p["status"] == "matched")
    stats = report.get("stats", {})

    print("Reference pilot — evaluation")
    print(f"  statement lines: {total_rows}  (matchable {matchable}, expected-unpaired {expected_none})")
    print(f"  ledger entries:  {len(led)}  (expected orphans {len(expected_orphans)})")
    print(f"  tool stats:      {stats}")
    print()
    print(f"  auto  correct    : {auto_ok:5d} / {matchable} matchable ({auto_ok / matchable * 100:5.1f}%)   "
          f"[{auto_ok / total_rows * 100:5.1f}% of all rows]")
    print(f"  review correct   : {review_ok:5d}")
    print(f"  ambiguous correct: {ambig_ok:5d}")
    print(f"  wrong pairs      : {wrong:5d}   (auto {auto_bad}, review {review_bad}, ambiguous {ambig_bad}, truth listed in ambiguous alternatives {alt_explained})")
    print(f"  unmatched (match): {unpaired:5d}")
    print(f"  false pairs      : {false_pairs:5d}  of which auto {false_auto}   (rows expected without counterpart {expected_none})")
    print(f"  tool 'matched'   : {matched_total:5d}  ({(matched_total / total_rows * 100) if total_rows else 0:5.1f}% of statement lines)")
    print(f"  orphans reported : {len(orphan_rows):5d}  (missing {len(expected_orphans - orphan_rows)}, extra {false_orphans})")
    print()
    header = f"{'cohort':<18} {'kind':<7} {'rows':>5} {'autoOK':>6} {'autoBad':>7} {'revOK':>5} {'revBad':>6} {'ambOK':>5} {'ambBad':>6} {'unpair':>6} {'false':>5} {'find':>5}"
    print(header)
    print("-" * len(header))
    for (cohort, kind), b in sorted(buckets.items()):
        print(
            f"{cohort:<18} {kind:<7} {b['rows']:5d} {b['auto_ok']:6d} {b['auto_bad']:7d} "
            f"{b['review_ok']:5d} {b['review_bad']:6d} {b['ambig_ok']:5d} {b['ambig_bad']:6d} "
            f"{b['unpaired']:6d} {b['false_pair']:5d} {findings_by_cohort[cohort]:5d}"
        )
    print()
    print("findings by kind:", dict(sorted(findings_by_kind.items())))
    print("cohorts:", json.dumps(truth["cohort_text"], ensure_ascii=False, indent=2))
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)

    gen = sub.add_parser("generate", help="write extrato.csv, livro.csv and ground_truth.json")
    gen.add_argument("--out", type=Path, default=Path("demo/pilot-reference"))
    gen.add_argument("--seed", type=int, default=DEFAULT_SEED)
    gen.add_argument("--orders", type=int, default=DEFAULT_ORDERS)

    ev = sub.add_parser("evaluate", help="score a tract reconcile --json report against the ground truth")
    ev.add_argument("--truth", type=Path, default=Path("demo/pilot-reference/ground_truth.json"))
    ev.add_argument("--report", type=Path, required=True)

    args = parser.parse_args()
    if args.command == "generate":
        generate(args.out, args.seed, args.orders)
        return 0
    return evaluate(args.truth, args.report)


if __name__ == "__main__":
    sys.exit(main())
