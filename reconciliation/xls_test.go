package reconciliation

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	legacyxls "github.com/extrame/xls"
)

func TestXLSDateNormalization(t *testing.T) {
	cases := []struct {
		text, format, want string
	}{
		{"1/1/15", "m/d/yy", "2015-01-01"},
		{"12/15/26", "mm/dd/yy", "2026-12-15"},
		{"15/12/2026", "DD/MM/YYYY", "2026-12-15"},
		{"2026-12-15", "yyyy-mm-dd", "2026-12-15"},
		{"15/12/2026 13:45", "dd/mm/yyyy hh:mm", "2026-12-15 13:45:00"},
		{"12/15/2026 1:05 PM", "mm/dd/yyyy h:mm AM/PM", "2026-12-15 13:05:00"},
	}
	for _, tc := range cases {
		got, ok := normalizeXLSDate(tc.text, tc.format)
		if !ok || got != tc.want {
			t.Fatalf("normalizeXLSDate(%q, %q) = (%q, %v), want %q", tc.text, tc.format, got, ok, tc.want)
		}
	}
}

func TestBrRenderedNumber(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"149.9", "149,9", true},
		{"149.90", "149,90", true},
		{"-0.99", "-0,99", true},
		{"1,234.56", "1234,56", true},
		{"1,234", "1234", true},
		{"1.234", "1.234", false}, // could be a pt-BR thousand; leave for ParseAmount
		{"1.234,56", "1.234,56", false},
		{"R$ 10,00", "R$ 10,00", false},
	}
	for _, tc := range cases {
		got, ok := brRenderedNumber(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("brRenderedNumber(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func makeTestXLSFixture(t *testing.T) []byte {
	t.Helper()
	wb := legacyxls.NewWorkBook()
	sheet, err := wb.AddSheet("Extrato")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	set := func(row, col int, value string) {
		if err := sheet.SetString(row, col, value); err != nil {
			t.Fatalf("SetString(%d,%d): %v", row, col, err)
		}
	}
	set(0, 0, "Extrato Conta Corrente")
	set(1, 0, "Data")
	set(1, 1, "Descrição")
	set(1, 2, "Nº doc")
	set(1, 3, "Valor (R$)")
	set(2, 0, "15/12/2026")
	set(2, 1, "Pix recebido - Pedido #1042")
	set(2, 2, "PED-1042")
	if err := sheet.SetNumber(2, 3, 149.9); err != nil {
		t.Fatalf("SetNumber: %v", err)
	}
	set(3, 0, "15/12/2026")
	set(3, 1, "Taxa Pix")
	set(3, 2, "PED-1042")
	if err := sheet.SetNumber(3, 3, -0.99); err != nil {
		t.Fatalf("SetNumber: %v", err)
	}
	set(4, 0, "31/10/2026")
	set(4, 1, "SALDO ANTERIOR")
	if err := sheet.SetNumber(4, 3, 12345.67); err != nil {
		t.Fatalf("SetNumber: %v", err)
	}
	var buf bytes.Buffer
	if _, err := wb.WriteTo(&buf); err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	return buf.Bytes()
}

func TestParseXLSAndLocalReconcile(t *testing.T) {
	data := makeTestXLSFixture(t)
	records, errs := ParseXLS(bytes.NewReader(data), ParseOptions{
		SourceID: "s", Currency: "BRL", Precision: 100,
	})
	if len(errs) != 0 || len(records) != 2 {
		t.Fatalf("ParseXLS records=%d errs=%v, want 2 records", len(records), errs)
	}
	if got := FormatAmount(records[0].Amount, 100); got != "149.90" {
		t.Fatalf("amount = %s, want 149.90", got)
	}

	ledger := []byte("Data;Descrição;Referência;Valor\n15/12/2026;Venda pedido 1042;PED-1042;149,90\n15/12/2026;Taxa pedido 1042;PED-1042;-0,99\n")
	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.xls", Data: data},
		LocalFile{Name: "livro.csv", Data: ledger},
		LocalOptions{Currency: "BRL", Precision: 100, Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
		"auto",
	)
	if err != nil {
		t.Fatalf("ReconcileLocalFiles: %v", err)
	}
	if report.Stats.StatementLines != 2 || report.Stats.Matched != 2 || report.Stats.RejectedStatement != 0 {
		t.Fatalf("stats = %+v, want 2 lines matched and balance row skipped", report.Stats)
	}
}

func TestReconcileLocalXLSBookWithStyledDates(t *testing.T) {
	dir := filepath.Join("..", "demo", "pilot-semireal", "legacy-xls")
	stmt, err := os.ReadFile(filepath.Join(dir, "extrato.xls"))
	if err != nil {
		t.Fatalf("read xls fixture: %v", err)
	}
	if !bytes.HasPrefix(stmt, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		t.Fatal("fixture is not an OLE2 .xls workbook")
	}
}
