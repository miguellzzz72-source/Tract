package reconciliation

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"
)

func makeTestXLSX(t *testing.T, sheetInner string, sharedEntries []string, styles string, date1904 bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	pr := ""
	if date1904 {
		pr = `<workbookPr date1904="1"/>`
	}
	add("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+pr+`<sheets><sheet name="Extrato" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	if sharedEntries != nil {
		var sb strings.Builder
		sb.WriteString(`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
		for _, entry := range sharedEntries {
			sb.WriteString(`<si>`)
			sb.WriteString(entry)
			sb.WriteString(`</si>`)
		}
		sb.WriteString(`</sst>`)
		add("xl/sharedStrings.xml", sb.String())
	}
	if styles != "" {
		add("xl/styles.xml", styles)
	}
	add("xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+sheetInner+`</sheetData></worksheet>`)
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func xlsxSerialFor(day time.Time, date1904 bool) int {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return int(day.Sub(base).Hours() / 24)
}

func xlsxEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// TestReconcileLocalXLSXReadsSharedStringsAndDates drives the offline reconcile
// with an .xlsx statement: preamble row, shared-string headers and description,
// inline reference, numeric amount and a built-in date style.
func TestReconcileLocalXLSXReadsSharedStringsAndDates(t *testing.T) {
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	serial := xlsxSerialFor(day, false)
	headers := []string{"Data", "Descrição", "Nº doc", "Valor (R$)"}
	shared := make([]string, 0, len(headers)+1)
	for _, h := range headers {
		shared = append(shared, `<t>`+xlsxEscape(h)+`</t>`)
	}
	shared = append(shared, `<t>Pix recebido - Pedido #1042</t>`)
	sheet := fmt.Sprintf(`
<row r="1"><c r="A1" t="inlineStr"><is><t>Extrato conta 123</t></is></c></row>
<row r="2"><c r="A2" t="s"><v>0</v></c><c r="B2" t="s"><v>1</v></c><c r="C2" t="s"><v>2</v></c><c r="D2" t="s"><v>3</v></c></row>
<row r="3"><c r="A3" s="1"><v>%d</v></c><c r="B3" t="s"><v>4</v></c><c r="C3" t="inlineStr"><is><t>PED-1042</t></is></c><c r="D3"><v>149.9</v></c></row>`, serial)
	styles := `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`
	statement := makeTestXLSX(t, sheet, shared, styles, false)
	ledger := []byte("Data;Descrição;Referência;Valor\n15/12/2026;Venda pedido 1042;PED-1042;149,90\n")

	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.xlsx", Data: statement},
		LocalFile{Name: "livro.csv", Data: ledger},
		LocalOptions{Currency: "BRL", Precision: 100, Tolerance: big.NewInt(50), ToleranceBps: 400, Now: day},
		"auto",
	)
	if err != nil {
		t.Fatalf("ReconcileLocalFiles: %v", err)
	}
	if report.Stats.RejectedStatement != 0 || report.Stats.StatementLines != 1 {
		t.Fatalf("statement stats = %+v, want one row and no rejection", report.Stats)
	}
	if report.Stats.Matched != 1 || len(report.Pairs) != 1 {
		t.Fatalf("pairs = %+v, want one matched pair", report.Pairs)
	}
	p := report.Pairs[0]
	if p.Statement.Amount != "149.90" || p.Statement.Reference != "PED-1042" ||
		p.Statement.Description != "Pix recebido - Pedido #1042" || !p.Statement.OccurredAt.Equal(day) {
		t.Fatalf("statement line = %+v, want the xlsx cell values", p.Statement)
	}
}

// TestReconcileLocalXLSXCustomDate1904AndBRText covers the other half of real
// workbook exports: a 1904 date system, a custom date format, rich-text shared
// strings and a pt-BR text amount detected from the cells themselves.
func TestReconcileLocalXLSXCustomDate1904AndBRText(t *testing.T) {
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	serial := xlsxSerialFor(day, true)
	shared := []string{
		`<t>Data</t>`,
		`<t>Valor</t>`,
		`<t>Referência</t>`,
		`<r><t>Pix </t></r><r><t>recebido</t></r><rPh sb="0" eb="3"><t>ignored</t></rPh>`,
		`<t>1.234,56</t>`,
	}
	sheet := fmt.Sprintf(`
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>Descrição</t></is></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>1</v></c></row>
<row r="2"><c r="A2" s="1"><v>%d</v></c><c r="B2" t="s"><v>3</v></c><c r="C2" t="inlineStr"><is><t>PED-9</t></is></c><c r="D2" t="s"><v>4</v></c></row>`, serial)
	styles := `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<numFmts count="1"><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/></numFmts>
<cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="164"/></cellXfs></styleSheet>`
	statement := makeTestXLSX(t, sheet, shared, styles, true)
	ledger := []byte("Data;Descrição;Referência;Valor\n15/12/2026;Venda pedido 9;PED-9;1234,56\n")

	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.xlsx", Data: statement},
		LocalFile{Name: "livro.csv", Data: ledger},
		LocalOptions{Currency: "BRL", Precision: 100, Now: day},
		"auto",
	)
	if err != nil {
		t.Fatalf("ReconcileLocalFiles: %v", err)
	}
	if report.Stats.Matched != 1 || len(report.Pairs) != 1 {
		t.Fatalf("stats = %+v pairs = %+v, want one match", report.Stats, report.Pairs)
	}
	p := report.Pairs[0]
	if p.Statement.Amount != "1234.56" || p.Statement.Description != "Pix recebido" || !p.Statement.OccurredAt.Equal(day) {
		t.Fatalf("statement line = %+v, want BR amount, rich text and 1904 date", p.Statement)
	}
}

// TestReconcileLocalXLSXNumericAmountWithBRDeclared checks that numeric cells
// are rendered with a comma decimal mark when the caller declares br, instead
// of being read as thousands by the CSV layer.
func TestReconcileLocalXLSXNumericAmountWithBRDeclared(t *testing.T) {
	sheet := `
<row r="1"><c r="A1" t="inlineStr"><is><t>Data</t></is></c><c r="B1" t="inlineStr"><is><t>Valor</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>15/12/2026</t></is></c><c r="B2"><v>1234.56</v></c></row>`
	statement := makeTestXLSX(t, sheet, nil, "", false)
	ledger := []byte("Data;Valor\n15/12/2026;1234,56\n")
	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.xlsx", Data: statement},
		LocalFile{Name: "livro.csv", Data: ledger},
		LocalOptions{Currency: "BRL", Precision: 100, Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
		"br",
	)
	if err != nil {
		t.Fatalf("ReconcileLocalFiles: %v", err)
	}
	if report.Stats.RejectedStatement != 0 || report.Stats.RejectedLedger != 0 || len(report.Pairs) != 1 {
		t.Fatalf("stats = %+v pairs = %+v, want one parsed line", report.Stats, report.Pairs)
	}
	if got := report.Pairs[0].Statement.Amount; got != "1234.56" {
		t.Fatalf("numeric cell amount = %q, want 1234.56 read with a comma decimal mark", got)
	}
}

func TestReconcileLocalRejectsLegacyXLSAndBrokenXLSX(t *testing.T) {
	opts := LocalOptions{Currency: "BRL", Precision: 100, Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	ole := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 16)...)
	_, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.xls", Data: ole},
		LocalFile{Name: "livro.csv", Data: []byte("Data;Valor\n15/12/2026;1,00\n")},
		opts, "auto",
	)
	if err == nil || !strings.Contains(err.Error(), "Excel 97-2003") {
		t.Fatalf("xls error = %v, want a clear legacy Excel message", err)
	}
	_, err = ReconcileLocalFiles(
		LocalFile{Name: "extrato.xlsx", Data: []byte("not a zip")},
		LocalFile{Name: "livro.csv", Data: []byte("Data;Valor\n15/12/2026;1,00\n")},
		opts, "auto",
	)
	if err == nil || !strings.Contains(err.Error(), ".xlsx") {
		t.Fatalf("bad xlsx error = %v, want a mention of .xlsx", err)
	}
}

// TestParseXLSXUsesServerAmountContract checks the exported parser used by
// uploads and ledger imports: it follows opts.AmountFormat instead of guessing.
func TestParseXLSXUsesServerAmountContract(t *testing.T) {
	sheet := `
<row r="1"><c r="A1" t="inlineStr"><is><t>Data</t></is></c><c r="B1" t="inlineStr"><is><t>Valor</t></is></c><c r="C1" t="inlineStr"><is><t>Referência</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>15/12/2026</t></is></c><c r="B2"><v>1234.56</v></c><c r="C2" t="inlineStr"><is><t>PED-9</t></is></c></row>`
	data := makeTestXLSX(t, sheet, nil, "", false)
	for _, format := range []string{"", FormatPlain, FormatBR, FormatUS} {
		records, errs := ParseXLSX(bytes.NewReader(data), ParseOptions{
			SourceID: "s", Currency: "BRL", Precision: 100, AmountFormat: format,
		})
		if len(errs) != 0 || len(records) != 1 {
			t.Fatalf("format %q: records=%d errs=%v", format, len(records), errs)
		}
		if got := FormatAmount(records[0].Amount, 100); got != "1234.56" {
			t.Fatalf("format %q: amount = %s, want 1234.56", format, got)
		}
	}
}

func TestXLSXDateFormatCode(t *testing.T) {
	for _, code := range []string{"dd/mm/yyyy", "yyyy-mm-dd hh:mm:ss", "mmm-yy", "[h]:mm:ss", `"Data" dd/mm/yyyy`} {
		if !isDateFormatCode(code) {
			t.Fatalf("format %q not recognised as date", code)
		}
	}
	for _, code := range []string{"General", "#,##0.00", `"R$" #,##0.00`, "0.00%", "[Red]#,##0"} {
		if isDateFormatCode(code) {
			t.Fatalf("format %q misread as date", code)
		}
	}
}
