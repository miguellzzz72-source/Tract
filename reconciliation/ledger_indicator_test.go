package reconciliation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func importIndicatorBook(t *testing.T, body, format string, fieldMap map[string]string) (map[string]string, *ImportResult, error) {
	t.Helper()
	ctx := context.Background()
	store := NewMemoryStore()
	result, err := (&Service{Store: store}).ImportLedgerEntries(ctx, strings.NewReader(body), format,
		ImportOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR, FieldMap: fieldMap})
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	stored, serr := store.CandidatesInWindow(ctx, "BRL", 100, day.AddDate(-1, 0, 0), day.AddDate(1, 0, 0))
	if serr != nil {
		t.Fatal(serr)
	}
	amounts := map[string]string{}
	for _, c := range stored {
		amounts[c.Description] = FormatAmount(c.Amount, 100)
	}
	return amounts, result, err
}

// A debit to the bank account is money in when the file comes from the books, so a
// D or C next to an unsigned amount cannot be read as a sign.
func TestLedgerImportRefusesADebitCreditIndicator(t *testing.T) {
	cell := func(ref, text string) string {
		return `<c r="` + ref + `" t="inlineStr"><is><t>` + text + `</t></is></c>`
	}
	xlsx := makeTestXLSX(t, `<row r="1">`+cell("A1", "Data")+cell("B1", "Valor")+cell("C1", "D/C")+`</row>`+
		`<row r="2">`+cell("A2", "02/01/2026")+`<c r="B2"><v>10.5</v></c>`+cell("C2", "D")+`</row>`, nil, "", false)
	for name, tc := range map[string]struct {
		body, format string
		fieldMap     map[string]string
	}{
		"d/c":             {"Data;Histórico;Valor;D/C\n02/01/2026;a;10,00;D\n", "csv", nil},
		"natureza":        {"Data;Histórico;Valor;Natureza\n02/01/2026;a;10,00;Débito\n", "csv", nil},
		"tipo":            {"Data;Histórico;Valor;Tipo\n02/01/2026;a;10,00;CRÉDITO\n", "csv", nil},
		"english":         {"Date;Description;Amount;Type\n2026-01-02;a;10,00;Debit\n", "csv", nil},
		"dr/cr":           {"Date;Description;Amount;Direction\n2026-01-02;a;10,00;Dr\n", "csv", nil},
		"abbreviated":     {"Data;Histórico;Valor;Natureza\n02/01/2026;a;10,00;Déb.\n", "csv", nil},
		"code and word":   {"Data;Histórico;Valor;Natureza\n02/01/2026;a;10,00;D - Débito\n", "csv", nil},
		"unaliased name":  {"Data;Histórico;Valor;Débito/Crédito\n02/01/2026;a;10,00;D\n", "csv", nil},
		"behind a tipo":   {"Data;Histórico;Valor;Tipo;D/C\n02/01/2026;a;10,00;Pix;D\n", "csv", nil},
		"after good rows": {"Data;Histórico;Valor;Tipo\n02/01/2026;a;10,00;Pix\n02/01/2026;b;10,00;C\n", "csv", nil},
		"bad row first":   {"Data;Histórico;Valor;D/C\nontem;a;150.00;D\n02/01/2026;b;10,00;C\n", "csv", nil},
		"amount mapped":   {"Data;Histórico;Movimento;D/C\n02/01/2026;a;10,00;D\n", "csv", map[string]string{FieldAmount: "Movimento"}},
		"mapping typo":    {"Data;Histórico;Valor;D/C\n02/01/2026;a;10,00;D\n", "csv", map[string]string{FieldDirection: "DC1"}},
		"json":            {`[{"date":"2026-01-02","amount":"10,00","description":"a","direction":"debit"}]`, "json", nil},
		"xlsx":            {string(xlsx), "xlsx", nil},
	} {
		t.Run(name, func(t *testing.T) {
			stored, result, err := importIndicatorBook(t, tc.body, tc.format, tc.fieldMap)
			if !errors.Is(err, ErrLedgerIndicator) || result != nil || len(stored) != 0 {
				t.Fatalf("stored = %v, result = %+v, err = %v, want ErrLedgerIndicator", stored, result, err)
			}
		})
	}
}

func TestLedgerImportKeepsDirectionsThatSayWhereTheMoneyWent(t *testing.T) {
	for name, tc := range map[string]struct {
		body, format string
		fieldMap     map[string]string
	}{
		"entrada and saida": {"Data;Histórico;Valor;Tipo\n02/01/2026;a;10,00;Entrada\n02/01/2026;b;2,00;Saída\n", "csv", nil},
		"plus and minus":    {"Data;Histórico;Valor;Natureza\n02/01/2026;a;10,00;+\n02/01/2026;b;2,00;-\n", "csv", nil},
		"unrelated tipo":    {"Data;Histórico;Valor;Tipo\n02/01/2026;a;10,00;Pix\n02/01/2026;b;-2,00;Venda\n", "csv", nil},
		"card tipo":         {"Data;Histórico;Valor;Tipo\n02/01/2026;a;10,00;Cartão de crédito\n02/01/2026;b;-2,00;Débito automático\n", "csv", nil},
		"entrada beside dc": {"Data;Histórico;Valor;Tipo;D/C\n02/01/2026;a;10,00;Entrada;D\n02/01/2026;b;2,00;Saída;C\n", "csv", nil},
		"empty indicator":   {"Data;Histórico;Valor;D/C\n02/01/2026;a;10,00;\n02/01/2026;b;-2,00;\n", "csv", nil},
		"only in balance":   {"Data;Histórico;Valor;D/C\n01/01/2026;Saldo anterior;5,00;D\n02/01/2026;a;10,00;\n02/01/2026;b;-2,00;\n", "csv", nil},
		"other column":      {"Data;Histórico;Valor;Documento\n02/01/2026;a;10,00;D\n02/01/2026;b;-2,00;C\n", "csv", nil},
		"mapped direction":  {"Data;Histórico;Valor;D/C\n02/01/2026;a;10,00;C\n02/01/2026;b;2,00;D\n", "csv", map[string]string{FieldDirection: "D/C"}},
		"mapped json": {`[{"date":"2026-01-02","amount":"10,00","description":"a","dc":"C"},` +
			`{"date":"2026-01-02","amount":"2,00","description":"b","dc":"D"}]`, "json", map[string]string{FieldDirection: "dc"}},
	} {
		t.Run(name, func(t *testing.T) {
			stored, result, err := importIndicatorBook(t, tc.body, tc.format, tc.fieldMap)
			if err != nil || len(result.Rejected) != 0 {
				t.Fatalf("result = %+v, err = %v", result, err)
			}
			if len(stored) != 2 || stored["a"] != "10.00" || stored["b"] != "-2.00" {
				t.Fatalf("stored = %v, want a in and b out", stored)
			}
		})
	}
}

func TestReconcileLocalRefusesADebitCreditIndicatorOnlyInTheLedger(t *testing.T) {
	opts := LocalOptions{Currency: "BRL", Precision: 100, Now: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)}
	indicator := []byte("Data;Histórico;Documento;Valor;D/C\n02/01/2026;Pix;D-1;10,00;C\n02/01/2026;Tarifa;D-2;2,00;D\n")
	signed := []byte("Data;Histórico;Documento;Valor\n02/01/2026;Pix;D-1;10,00\n02/01/2026;Tarifa;D-2;-2,00\n")

	report, err := ReconcileLocalFiles(LocalFile{Name: "extrato.csv", Data: indicator}, LocalFile{Name: "livro.csv", Data: signed}, opts, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.Matched != 2 {
		t.Fatalf("stats = %+v, want the statement read as before", report.Stats)
	}

	report, err = ReconcileLocalFiles(LocalFile{Name: "extrato.csv", Data: signed}, LocalFile{Name: "razao.csv", Data: indicator}, opts, "auto")
	if err == nil || report != nil {
		t.Fatalf("report = %v, err = %v, want the refusal", report, err)
	}
	for _, want := range []string{"livro razao.csv", "D/C", "coluna de valor com sinal", "Entrada ou Saída", "--ledger-map direction="} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "reconciliation:") {
		t.Errorf("error %q is not in Portuguese only", err)
	}
}
