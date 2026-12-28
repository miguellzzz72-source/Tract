#!/usr/bin/env python3
"""Semi-real Brazilian pilot: realistic layouts, real-world noise, no client data.

Builds one deterministic set of order/payment fixtures and emits three statement
shapes that Brazilian banks and PSPs actually export:

  bank-csv/  extrato.csv  Windows-1252, preamble, repeated header, R$ amounts
  psp-ofx/   extrato.ofx  OFX 1.x SGML with FITID/REFNUM/MEMO
  erp-xlsx/  extrato.xlsx Date cells, numeric amounts, shared strings
  legacy-xls/ extrato.xls Excel 97-2004 (BIFF) with date/money styles

The legacy-xls variant is generated when the optional Python package xlwt is
available; the committed dataset already contains it.

Each directory also has its ledger (CSV or XLS/XLSX) and a ground_truth.json
that scripts/pilot_reference.py evaluate can score. The data stays synthetic,
but the formats, fee rules, settlement lags, refunds, chargebacks,
missing/orphan rows and ambiguous E2E-only Pix mirror a real close. No external
download and no PII.

Usage:
  python scripts/pilot_semireal.py generate --out demo/pilot-semireal
  python scripts/pilot_reference.py evaluate \
      --truth demo/pilot-semireal/bank-csv/ground_truth.json --report report.json
"""

from __future__ import annotations

import argparse
import csv
import json
import random
import zipfile
from datetime import date, timedelta
from pathlib import Path
from xml.sax.saxutils import escape as xml_escape

from pilot_reference import brl, card_fee, e2e_id, pick_price, pix_fee

try:
    import xlwt  # optional, only used for the legacy-xls variant
except ImportError:  # pragma: no cover - optional dependency
    xlwt = None

DEFAULT_SEED = 202612
DEFAULT_ORDERS = 1200

PERIOD_START = date(2026, 11, 1)
CARD_SALE_START = date(2026, 10, 2)

COHORTS = [
    ("pix_d0", 24),
    ("pix_d1", 10),
    ("pix_no_ref_desc", 10),
    ("pix_e2e_only", 5),
    ("refunded_pix", 5),
    ("partial_refund", 4),
    ("card_d30", 14),
    ("card_d2", 8),
    ("chargeback", 4),
    ("ledger_net_only", 5),
    ("grouped_batch", 4),
    ("missing_in_ledger", 3),
    ("orphan_in_ledger", 4),
]

COHORT_TEXT = {
    "pix_d0": "Pix no mesmo dia; E2E no extrato, pedido só na descrição (irmã da taxa)",
    "pix_d1": "Pix liquidado D+1; mesma referência e descrição do pedido",
    "pix_no_ref_desc": "Pix sem referência do pedido no extrato; pedido apenas na descrição",
    "pix_e2e_only": "Pix sem nenhuma pista do pedido (só E2E e 'Pix recebido')",
    "refunded_pix": "Pix com estorno integral posterior (taxa não devolvida)",
    "partial_refund": "Pix com estorno parcial posterior (taxa não devolvida)",
    "card_d30": "Cartão de crédito liquidado 30 dias depois da venda",
    "card_d2": "Cartão de débito liquidado D+2",
    "chargeback": "Cartão de crédito com chargeback após a liquidação",
    "ledger_net_only": "Extrato tem bruto+taxa; livro lançou apenas o líquido",
    "grouped_batch": "Um crédito em lote no extrato contra 2–3 itens no livro, mesma ref",
    "missing_in_ledger": "Venda no extrato sem lançamento no livro",
    "orphan_in_ledger": "Lançamento no livro sem venda no extrato",
}

KIND_RANK = {"sale": 0, "net": 0, "batch": 0, "member": 0, "fee": 1, "refund": 2, "chargeback": 2}
BANK_HEADER = ["Data", "Histórico", "Nº documento", "Valor (R$)"]
ERP_HEADER = ["Data", "Descrição", "Referência", "Valor"]


def row(when: date, desc: str, ref: str, cents: int, order: str, cohort: str, kind: str) -> dict:
    return {"date": when, "desc": desc, "ref": ref, "cents": cents,
            "order": order, "cohort": cohort, "kind": kind}


def cohort_counts(n: int) -> dict[str, int]:
    total = sum(w for _, w in COHORTS)
    raw = [(name, n * w / total) for name, w in COHORTS]
    out = {name: int(v) for name, v in raw}
    fractions = sorted(raw, key=lambda kv: kv[1] - int(kv[1]), reverse=True)
    for name, _ in fractions[: n - sum(out.values())]:
        out[name] += 1
    return out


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
            sale_date = PERIOD_START + timedelta(days=rng.randrange(30))
            batch_ref = f"PED-{idx:05d}"
            total = 0
            for member in range(rng.choice((2, 2, 3))):
                price = pick_price(rng)
                total += price
                ledger.append(row(sale_date, f"Venda pedido {idx:05d}/{member + 1}", batch_ref,
                                  price, batch_ref, cohort, "member"))
            statement.append(row(sale_date, f"Recebimento em lote - Pedido #{idx:05d}", batch_ref,
                                 total, batch_ref, cohort, "batch"))
            continue

        ref = f"PED-{idx:05d}"
        gross = pick_price(rng)
        is_card = cohort in ("card_d30", "card_d2", "chargeback")
        fee = card_fee(gross) if is_card else pix_fee(gross)

        if cohort == "orphan_in_ledger":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(30))
            ledger.append(row(sale_date, f"Venda pedido {idx:05d}", ref, gross, ref, cohort, "sale"))
            ledger.append(row(sale_date, f"Taxa pedido {idx:05d}", ref, -fee, ref, cohort, "fee"))
            continue

        if cohort == "missing_in_ledger":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(30))
            statement.append(row(sale_date, f"Pix recebido - Pedido #{idx:05d}", ref, gross, ref, cohort, "sale"))
            statement.append(row(sale_date, "Taxa Pix", ref, -fee, ref, cohort, "fee"))
            continue

        if cohort == "card_d30":
            sale_date = CARD_SALE_START + timedelta(days=rng.randrange(30))
            settle_date = sale_date + timedelta(days=30)
        elif cohort == "chargeback":
            sale_date = CARD_SALE_START + timedelta(days=rng.randrange(20))
            settle_date = sale_date + timedelta(days=30)
        elif cohort == "card_d2":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(29))
            settle_date = sale_date + timedelta(days=2)
        elif cohort == "pix_d1":
            sale_date = PERIOD_START + timedelta(days=rng.randrange(29))
            settle_date = sale_date + timedelta(days=1)
        elif cohort in ("refunded_pix", "partial_refund"):
            sale_date = PERIOD_START + timedelta(days=rng.randrange(21))
            settle_date = sale_date
        else:
            sale_date = PERIOD_START + timedelta(days=rng.randrange(30))
            settle_date = sale_date

        stmt_ref = ref
        if cohort in ("pix_d0", "pix_d1", "pix_no_ref_desc", "pix_e2e_only", "refunded_pix", "partial_refund"):
            stmt_ref = e2e_id(sale_date, idx)

        if is_card:
            label = "Cartão de crédito" if cohort != "card_d2" else "Cartão de débito"
            stmt_sale = f"{label} - Pedido #{idx:05d}"
            stmt_fee = f"Taxa {label.lower()}"
            ledger_sale = f"Venda cartão pedido {idx:05d}"
            ledger_fee = f"Taxa cartão pedido {idx:05d}"
        else:
            stmt_sale = "Pix recebido" if cohort == "pix_e2e_only" else f"Pix recebido - Pedido #{idx:05d}"
            stmt_fee = "Taxa Pix"
            ledger_sale = f"Venda pedido {idx:05d}"
            ledger_fee = f"Taxa pedido {idx:05d}"

        statement.append(row(settle_date, stmt_sale, stmt_ref, gross, ref, cohort, "sale"))
        statement.append(row(settle_date, stmt_fee, stmt_ref, -fee, ref, cohort, "fee"))

        if cohort == "ledger_net_only":
            ledger.append(row(sale_date, f"Venda líquida pedido {idx:05d}", ref, gross - fee, ref, cohort, "net"))
            continue

        ledger.append(row(sale_date, ledger_sale, ref, gross, ref, cohort, "sale"))
        ledger.append(row(sale_date, ledger_fee, ref, -fee, ref, cohort, "fee"))

        if cohort == "refunded_pix":
            refund_date = sale_date + timedelta(days=rng.randint(1, 7))
            statement.append(row(refund_date, f"Estorno Pix - Pedido #{idx:05d}", ref, -gross, ref, cohort, "refund"))
            ledger.append(row(refund_date, f"Estorno pedido {idx:05d}", ref, -gross, ref, cohort, "refund"))
        elif cohort == "partial_refund":
            refund_date = sale_date + timedelta(days=rng.randint(1, 7))
            partial = max(100, int(gross * rng.choice((0.30, 0.40, 0.50))))
            statement.append(row(refund_date, f"Estorno parcial Pix - Pedido #{idx:05d}", ref, -partial, ref, cohort, "refund"))
            ledger.append(row(refund_date, f"Estorno parcial pedido {idx:05d}", ref, -partial, ref, cohort, "refund"))
        elif cohort == "chargeback":
            chargeback_date = settle_date + timedelta(days=rng.randint(1, 5))
            statement.append(row(chargeback_date, f"Chargeback cartão - Pedido #{idx:05d}", ref, -gross, ref, cohort, "chargeback"))
            ledger.append(row(chargeback_date, f"Chargeback pedido {idx:05d}", ref, -gross, ref, cohort, "chargeback"))

    sort_key = lambda r: (r["date"], r["order"], KIND_RANK[r["kind"]], r["desc"])
    statement.sort(key=sort_key)
    ledger.sort(key=sort_key)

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


def brl_value(cents: int) -> str:
    if cents < 0:
        return "R$ -" + brl(-cents)
    return "R$ " + brl(cents)


def fmt_date(when: date) -> str:
    return when.strftime("%d/%m/%Y")


def write_ground_truth(path: Path, truth: dict) -> None:
    path.write_text(json.dumps(truth, ensure_ascii=False, separators=(",", ":")) + "\n", encoding="utf-8")


def ledger_csv(path: Path, ledger: list[dict], encoding: str = "utf-8-sig") -> None:
    with path.open("w", encoding=encoding, newline="") as fh:
        writer = csv.writer(fh, delimiter=";", lineterminator="\n")
        writer.writerow(ERP_HEADER)
        for r in ledger:
            writer.writerow([fmt_date(r["date"]), r["desc"], r["ref"], brl(r["cents"])])


def statement_bank_csv(path: Path, statement: list[dict]) -> None:
    with path.open("w", encoding="cp1252", newline="") as fh:
        fh.write("Extrato de Conta Corrente\r\n")
        fh.write("Conta: 12345-6  Período: 01/11/2026 a 30/11/2026\r\n")
        fh.write("\r\n")
        writer = csv.writer(fh, delimiter=";", lineterminator="\r\n")
        writer.writerow(BANK_HEADER)
        # Banks often print opening/closing balances as dated, valued rows.
        writer.writerow(["31/10/2026", "SALDO ANTERIOR", "", brl_value(1234567)])
        for n, r in enumerate(statement, 1):
            # A repeated header every page is common in internet-bank exports.
            if n > 1 and n % 40 == 1:
                writer.writerow(BANK_HEADER)
            writer.writerow([fmt_date(r["date"]), r["desc"], r["ref"], brl_value(r["cents"])])
        writer.writerow(["30/11/2026", "SALDO FINAL", "", brl_value(9876543)])
        # A bad row after the table must become a rejected row, not lose the file.
        writer.writerow(["31/02/2026", "Lançamento inválido", "INV-1", "R$ 10,00"])


def statement_ofx(path: Path, statement: list[dict]) -> None:
    start = min(r["date"] for r in statement)
    end = max(r["date"] for r in statement)
    with path.open("w", encoding="cp1252", newline="\n") as fh:
        fh.write("OFXHEADER:100\nDATA:OFXSGML\nVERSION:102\nSECURITY:NONE\n"
                 "ENCODING:USASCII\nCHARSET:1252\nCOMPRESSION:NONE\nOLDFILEUID:NONE\nNEWFILEUID:NONE\n\n")
        fh.write("<OFX><SIGNONMSGSRSV1><SONRS><STATUS><CODE>0<SEVERITY>INFO</STATUS>"
                 "<DTSERVER>20261130235959<LANGUAGE>POR</SONRS></SIGNONMSGSRSV1>\n")
        fh.write("<BANKMSGSRSV1><STMTTRNRS><TRNUID>1<STATUS><CODE>0<SEVERITY>INFO</STATUS><STMTRS>"
                 "<CURDEF>BRL<BANKACCTFROM><BANKID>0001<ACCTID>12345-6<ACCTTYPE>CHECKING</BANKACCTFROM>\n")
        fh.write(f"<BANKTRANLIST><DTSTART>{start:%Y%m%d}000000<DTEND>{end:%Y%m%d}235959\n")
        for n, r in enumerate(statement, 1):
            trntype = "CREDIT" if r["cents"] >= 0 else "DEBIT"
            amount = f"{r['cents'] / 100:.2f}"
            memo = xml_escape(r["desc"])
            ref = xml_escape(r["ref"])
            fh.write(f"<STMTTRN><TRNTYPE>{trntype}<DTPOSTED>{r['date']:%Y%m%d}000000"
                     f"<TRNAMT>{amount}<FITID>stmt-{n:06d}<REFNUM>{ref}<MEMO>{memo}</STMTTRN>\n")
        # An unparseable date becomes a row error without dropping the other rows.
        fh.write("<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260231000000<TRNAMT>-10.00"
                 "<FITID>bad-row<REFNUM>INV-1<MEMO>Lançamento inválido</STMTTRN>\n")
        fh.write("</BANKTRANLIST><LEDGERBAL><BALAMT>0.00<DTASOF>20261130235959</LEDGERBAL>"
                 "</STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>\n")


def excel_serial(when: date) -> int:
    return (when - date(1899, 12, 30)).days


def plain_amount(cents: int) -> str:
    sign = "-" if cents < 0 else ""
    cents = abs(cents)
    return f"{sign}{cents // 100}.{cents % 100:02d}"


def col_letter(idx: int) -> str:
    out = ""
    idx += 1
    while idx:
        idx, rem = divmod(idx - 1, 26)
        out = chr(65 + rem) + out
    return out


def write_xlsx(path: Path, sheet_name: str, rows: list[list[tuple[str, object]]]) -> None:
    strings: list[str] = []
    index: dict[str, int] = {}

    def sid(text: str) -> int:
        if text not in index:
            index[text] = len(strings)
            strings.append(text)
        return index[text]

    sheet_rows: list[str] = []
    for r_idx, row_cells in enumerate(rows, start=1):
        cells: list[str] = []
        for c_idx, (kind, val) in enumerate(row_cells):
            if val is None or val == "":
                continue
            ref = f"{col_letter(c_idx)}{r_idx}"
            if kind == "s":
                cells.append(f'<c r="{ref}" t="s"><v>{sid(str(val))}</v></c>')
            elif kind == "i":
                cells.append(f'<c r="{ref}" t="inlineStr"><is><t>{xml_escape(str(val))}</t></is></c>')
            elif kind == "d":
                cells.append(f'<c r="{ref}" s="1"><v>{excel_serial(val)}</v></c>')
            else:
                cells.append(f'<c r="{ref}"><v>{val}</v></c>')
        sheet_rows.append(f'<row r="{r_idx}">{"".join(cells)}</row>')

    sst = "".join(f'<si><t xml:space="preserve">{xml_escape(s)}</t></si>' for s in strings)
    sheet = (f'<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
             f'<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
             f'<sheetData>{"".join(sheet_rows)}</sheetData></worksheet>')
    workbook = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
        'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
        f'<sheets><sheet name="{xml_escape(sheet_name)}" sheetId="1" r:id="rId1"/></sheets></workbook>'
    )
    rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
            '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" '
            'Target="worksheets/sheet1.xml"/></Relationships>')
    shared = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
              f'<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
              f'count="{len(strings)}" uniqueCount="{len(strings)}">{sst}</sst>')
    styles = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
              '<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
              '<cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="14" applyNumberFormat="1"/></cellXfs></styleSheet>')
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as zf:
        def add(name: str, data: str) -> None:
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            zf.writestr(info, data)
        add("xl/workbook.xml", workbook)
        add("xl/_rels/workbook.xml.rels", rels)
        add("xl/sharedStrings.xml", shared)
        add("xl/styles.xml", styles)
        add("xl/worksheets/sheet1.xml", sheet)


def statement_xlsx(path: Path, statement: list[dict]) -> None:
    rows: list[list[tuple[str, object]]] = [[("i", "Extrato de Conta Corrente - Conta 12345-6")]]
    rows.append([("s", h) for h in BANK_HEADER])
    rows.append([("d", date(2026, 10, 31)), ("s", "SALDO ANTERIOR"), ("s", ""), ("n", "12345.67")])
    for r in statement:
        rows.append([("d", r["date"]), ("s", r["desc"]), ("s", r["ref"]), ("n", plain_amount(r["cents"]))])
    rows.append([("d", date(2026, 11, 30)), ("s", "SALDO FINAL"), ("s", ""), ("n", "98765.43")])
    rows.append([("i", "31/02/2026"), ("s", "Lançamento inválido"), ("s", "INV-1"), ("n", "10.00")])
    write_xlsx(path, "Extrato", rows)


def ledger_xlsx(path: Path, ledger: list[dict]) -> None:
    rows: list[list[tuple[str, object]]] = [[("s", h) for h in ERP_HEADER]]
    for r in ledger:
        rows.append([("d", r["date"]), ("s", r["desc"]), ("s", r["ref"]), ("n", plain_amount(r["cents"]))])
    write_xlsx(path, "Livro", rows)


def write_legacy_xls(path: Path, sheet_name: str, rows: list[list[tuple[str, object]]]) -> None:
    if xlwt is None:
        return
    wb = xlwt.Workbook(encoding="utf-8")
    ws = wb.add_sheet(sheet_name)
    date_style = xlwt.XFStyle()
    date_style.num_format_str = "DD/MM/YYYY"
    money_style = xlwt.XFStyle()
    money_style.num_format_str = "#,##0.00"
    for r_idx, row_cells in enumerate(rows):
        for c_idx, (kind, val) in enumerate(row_cells):
            if val is None or val == "":
                continue
            if kind == "d":
                ws.write(r_idx, c_idx, val, date_style)
            elif kind == "n":
                ws.write(r_idx, c_idx, float(val), money_style)
            else:
                ws.write(r_idx, c_idx, str(val))
    wb.save(str(path))


def statement_xls(path: Path, statement: list[dict]) -> None:
    rows: list[list[tuple[str, object]]] = [[("i", "Extrato de Conta Corrente - Conta 12345-6")]]
    rows.append([("s", h) for h in BANK_HEADER])
    rows.append([("d", date(2026, 10, 31)), ("s", "SALDO ANTERIOR"), ("s", ""), ("n", "12345.67")])
    for r in statement:
        rows.append([("d", r["date"]), ("s", r["desc"]), ("s", r["ref"]), ("n", plain_amount(r["cents"]))])
    rows.append([("d", date(2026, 11, 30)), ("s", "SALDO FINAL"), ("s", ""), ("n", "98765.43")])
    rows.append([("i", "31/02/2026"), ("s", "Lançamento inválido"), ("s", "INV-1"), ("n", "10.00")])
    write_legacy_xls(path, "Extrato", rows)


def ledger_xls(path: Path, ledger: list[dict]) -> None:
    rows: list[list[tuple[str, object]]] = [[("s", h) for h in ERP_HEADER]]
    for r in ledger:
        rows.append([("d", r["date"]), ("s", r["desc"]), ("s", r["ref"]), ("n", plain_amount(r["cents"]))])
    write_legacy_xls(path, "Livro", rows)


def generate(out: Path, seed: int, n_orders: int) -> None:
    statement, ledger, truth = build(seed, n_orders)
    formats = ["bank-csv", "psp-ofx", "erp-xlsx"]
    if xlwt is not None:
        formats.append("legacy-xls")
    for name in formats:
        folder = out / name
        folder.mkdir(parents=True, exist_ok=True)
        write_ground_truth(folder / "ground_truth.json", truth)

    bank = out / "bank-csv"
    statement_bank_csv(bank / "extrato.csv", statement)
    ledger_csv(bank / "livro.csv", ledger)

    ofx = out / "psp-ofx"
    statement_ofx(ofx / "extrato.ofx", statement)
    ledger_csv(ofx / "livro.csv", ledger)

    xlsx = out / "erp-xlsx"
    statement_xlsx(xlsx / "extrato.xlsx", statement)
    ledger_xlsx(xlsx / "livro.xlsx", ledger)

    if xlwt is not None:
        xls = out / "legacy-xls"
        statement_xls(xls / "extrato.xls", statement)
        ledger_xls(xls / "livro.xls", ledger)
    else:
        print("xlwt not installed; skipped legacy-xls variant")

    print(f"wrote {out} ({len(statement)} statement rows, {len(ledger)} ledger rows)")
    print(f"formats: {', '.join(formats)}")
    print(f"cohorts: {truth['cohorts']}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    gen = sub.add_parser("generate", help="generate the semi-real pilot dataset")
    gen.add_argument("--out", type=Path, default=Path("demo/pilot-semireal"))
    gen.add_argument("--seed", type=int, default=DEFAULT_SEED)
    gen.add_argument("--orders", type=int, default=DEFAULT_ORDERS)
    args = parser.parse_args()
    generate(args.out, args.seed, args.orders)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
