package reconciliation

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	legacyxls "github.com/extrame/xls"
)

var creditDebitOpts = ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR}

func wantAmounts(t *testing.T, records []*Record, want ...string) {
	t.Helper()
	got := make([]string, 0, len(records))
	for _, rec := range records {
		got = append(got, FormatAmount(rec.Amount, rec.Precision))
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("amounts = %v, want %v", got, want)
	}
}

func TestParseCSVReadsCreditAndDebitColumns(t *testing.T) {
	for _, header := range []string{
		"Data;Histórico;Crédito (R$);Débito (R$);Saldo (R$)",
		"DATA;HISTÓRICO;CRÉDITO;DÉBITO;SALDO",
		"Data;Histórico;Credito;Debito;Saldo",
		"Data;Histórico;Crédito R$;Débito R$;Saldo",
		"Data;Histórico;Créditos;Débitos;Saldo",
		"Data;Histórico;Valor Crédito;Valor Débito;Saldo",
		"Data;Histórico;Entrada;Saída;Saldo",
		"Data;Histórico;Entradas (+);Saídas (-);Saldo",
		"Date;Description;Credit;Debit;Balance",
	} {
		t.Run(header, func(t *testing.T) {
			body := "Extrato de Conta Corrente\nConta;12345-6\n\n" + header + "\n" +
				"01/12/2026;SALDO ANTERIOR;;;1.000,00\n" +
				"02/12/2026;Pix recebido;1.234,56;;2.234,56\n" +
				"03/12/2026;Tarifa;;1,99;2.232,57\n" +
				"04/12/2026;Boleto;;-50,00;2.182,57\n" +
				"05/12/2026;TED;;-R$ 1.000,00;1.182,57\n" +
				"06/12/2026;Tarifa;;(2,00);1.180,57\n" +
				"07/12/2026;SALDO FINAL;1.234,56;1.053,99;1.180,57\n"
			records, errs := ParseCSV(strings.NewReader(body), creditDebitOpts)
			if len(errs) != 0 {
				t.Fatalf("errors = %v, want none", errs)
			}
			wantAmounts(t, records, "1234.56", "-1.99", "-50.00", "-1000.00", "-2.00")
		})
	}
}

func TestParseCSVReadsDebitBeforeCredit(t *testing.T) {
	records, errs := ParseCSV(strings.NewReader("Débito,Crédito,Data\n,\"10,00\",02/01/2026\n\"3,00\",,02/01/2026\n"), creditDebitOpts)
	if len(errs) != 0 {
		t.Fatalf("errors = %v, want none", errs)
	}
	wantAmounts(t, records, "10.00", "-3.00")
}

func TestParseCSVRejectsRowsWhoseDirectionIsNotClear(t *testing.T) {
	body := "Data;Descrição;Crédito;Débito\n" +
		"02/01/2026;boa;10,00;\n" +
		"02/01/2026;os dois;10,00;5,00\n" +
		"02/01/2026;nenhum;;  \n" +
		"02/01/2026;crédito negativo;-10,00;\n" +
		"02/01/2026;crédito entre parênteses;(10,00);\n" +
		"02/01/2026;lixo;abc;\n" +
		"02/01/2026;dois sinais;;--5,00\n" +
		"02/01/2026;curta\n" +
		"x;sem data;10,00;\n"
	records, errs := ParseCSV(strings.NewReader(body), creditDebitOpts)
	wantAmounts(t, records, "10.00")
	want := []struct {
		is   error
		text string
	}{
		{ErrAmountSign, `row 3: reconciliation: amount carries more than one sign: credit "10,00" and debit "5,00" are both filled`},
		{ErrEmptyValue, `row 4: reconciliation: empty amount: credit or debit is required`},
		{ErrAmountSign, `row 5: reconciliation: amount carries more than one sign: credit "-10,00" is negative`},
		{ErrAmountSign, `row 6: reconciliation: amount carries more than one sign: credit "(10,00)" is negative`},
		{ErrNotANumber, `row 7: `},
		{ErrAmountSign, `row 8: `},
		{ErrEmptyValue, `row 9: reconciliation: empty amount: credit or debit is required`},
		{ErrEmptyValue, `row 10: `},
	}
	if len(errs) != len(want) {
		t.Fatalf("errors = %v, want %d", errs, len(want))
	}
	for i, w := range want {
		if !errors.Is(errs[i], w.is) || !strings.HasPrefix(errs[i].Error(), w.text) {
			t.Errorf("error %d = %v, want %s", i, errs[i], w.text)
		}
	}
}

// A direction column next to the pair may agree with it, never overrule it.
func TestCreditDebitColumnsAgainstADirectionColumn(t *testing.T) {
	body := "Data;Tipo;Crédito;Débito\n" +
		"02/01/2026;C;10,00;\n" +
		"02/01/2026;D;;5,00\n" +
		"02/01/2026;PIX;;6,00\n" +
		"02/01/2026;D;10,00;\n" +
		"02/01/2026;C;;5,00\n"
	records, errs := ParseCSV(strings.NewReader(body), creditDebitOpts)
	wantAmounts(t, records, "10.00", "-5.00", "-6.00")
	if len(errs) != 2 || !errors.Is(errs[0], ErrAmountSign) || !errors.Is(errs[1], ErrAmountSign) ||
		!strings.Contains(errs[0].Error(), `direction "D" contradicts the credit or debit column`) {
		t.Fatalf("errors = %v, want two contradicted directions", errs)
	}
}

func TestASingleAmountColumnWinsOverCreditAndDebit(t *testing.T) {
	cases := map[string]struct {
		body     string
		fieldMap map[string]string
	}{
		"same header": {"Data;Crédito;Débito;Valor\n02/01/2026;1,00;;7,00\n", nil},
		// A summary block ahead of the table must not become the table.
		"summary above the table": {"Data;Créditos;Débitos\n02/01/2026;1,00;\n\nData;Histórico;Documento;Valor\n02/01/2026;Pix;1;7,00\n", nil},
		"field map":               {"Data;Crédito;Débito;Movimento\n02/01/2026;1,00;;7,00\n", map[string]string{FieldAmount: "Movimento"}},
		"field map to credit":     {"Data;Crédito;Débito\n02/01/2026;7,00;3,00\n", map[string]string{FieldAmount: "Crédito"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			opts := creditDebitOpts
			opts.FieldMap = tc.fieldMap
			records, errs := ParseCSV(strings.NewReader(tc.body), opts)
			if len(errs) != 0 {
				t.Fatalf("errors = %v, want none", errs)
			}
			wantAmounts(t, records, "7.00")
		})
	}
}

// Which column holds the money is never guessed.
func TestUnclearCreditDebitHeadersAreRefused(t *testing.T) {
	cases := map[string]struct {
		header   string
		fieldMap map[string]string
	}{
		"credit only":             {"Data;Crédito;Saldo", nil},
		"debit only":              {"Data;Débito;Saldo", nil},
		"two credits":             {"Data;Crédito (R$);Crédito (US$);Débito", nil},
		"two pairs":               {"Data;Crédito;Débito;Entrada;Saída", nil},
		"mixed pair":              {"Data;Entrada;Débito", nil},
		"mapped amount not there": {"Data;Crédito;Débito", map[string]string{FieldAmount: "Montante"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			opts := creditDebitOpts
			opts.FieldMap = tc.fieldMap
			records, errs := ParseCSV(strings.NewReader(tc.header+"\n02/01/2026;1,00;;;\n"), opts)
			if len(records) != 0 || len(errs) != 1 || errs[0].Error() != `required column "amount" not found` {
				t.Fatalf("records = %d, errors = %v, want the missing amount column", len(records), errs)
			}
		})
	}
	_, errs := ParseCSV(strings.NewReader("Histórico;Crédito;Débito\nPix;1,00;\n"), creditDebitOpts)
	if len(errs) != 1 || errs[0].Error() != `required column "date" not found` {
		t.Fatalf("errors = %v, want the missing date column", errs)
	}
}

func TestDetectAmountFormatReadsCreditAndDebit(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"debits decide":  {"Data;Crédito;Débito\n02/01/2026;100;\n03/01/2026;;1.234,56\n04/01/2026;;-R$ 1,99\n", FormatBR},
		"credits decide": {"Date;Credit;Debit\n2026-01-02;1,234.56;\n2026-01-03;1,000.00;\n2026-01-04;;100\n", FormatUS},
		"plain":          {"Date;Credit;Debit\n2026-01-02;10.50;\n2026-01-03;;3.10\n", FormatPlain},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := DetectAmountFormat("csv", []byte(tc.body), ParseOptions{Precision: 100})
			if err != nil || got != tc.want {
				t.Fatalf("DetectAmountFormat = (%q, %v), want %q", got, err, tc.want)
			}
		})
	}
}

func creditDebitXLSX(t *testing.T) []byte {
	t.Helper()
	text := func(ref, value string) string {
		return `<c r="` + ref + `" t="inlineStr"><is><t>` + value + `</t></is></c>`
	}
	return makeTestXLSX(t,
		`<row r="1">`+text("A1", "Data")+text("B1", "Descrição")+text("C1", "Crédito (R$)")+text("D1", "Débito (R$)")+`</row>`+
			`<row r="2">`+text("A2", "15/12/2026")+text("B2", "Pix")+`<c r="C2"><v>1234.5</v></c></row>`+
			`<row r="3">`+text("A3", "15/12/2026")+text("B3", "Tarifa")+`<c r="D3"><v>10.5</v></c></row>`+
			`<row r="4">`+text("A4", "15/12/2026")+text("B4", "TED")+`<c r="D4"><v>-3.25</v></c></row>`+
			`<row r="5">`+text("A5", "15/12/2026")+text("B5", "Boleto")+text("D5", "1.000,00")+`</row>`,
		nil, "", false)
}

func creditDebitXLS(t *testing.T) []byte {
	t.Helper()
	wb := legacyxls.NewWorkBook()
	sheet, err := wb.AddSheet("Extrato")
	if err != nil {
		t.Fatal(err)
	}
	for row, cells := range [][]any{
		{"Data", "Descrição", "Crédito (R$)", "Débito (R$)"},
		{"15/12/2026", "Pix", 1234.5, nil},
		{"15/12/2026", "Tarifa", nil, 10.5},
		{"15/12/2026", "TED", nil, -3.25},
		{"15/12/2026", "Boleto", nil, "1.000,00"},
	} {
		for col, cell := range cells {
			switch v := cell.(type) {
			case string:
				err = sheet.SetString(row, col, v)
			case float64:
				err = sheet.SetNumber(row, col, v)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if _, err := wb.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSpreadsheetsReadCreditAndDebitColumns(t *testing.T) {
	want := []string{"1234.50", "-10.50", "-3.25", "-1000.00"}

	records, errs := ParseXLSX(bytes.NewReader(creditDebitXLSX(t)), creditDebitOpts)
	if len(errs) != 0 {
		t.Fatalf("xlsx errors = %v, want none", errs)
	}
	wantAmounts(t, records, want...)

	records, errs = ParseXLS(bytes.NewReader(creditDebitXLS(t)), creditDebitOpts)
	if len(errs) != 0 {
		t.Fatalf("xls errors = %v, want none", errs)
	}
	wantAmounts(t, records, want...)
}

const creditDebitCSV = "Data;Descrição;Documento;Crédito (R$);Débito (R$)\n" +
	"15/12/2026;SALDO ANTERIOR;;;\n" +
	"15/12/2026;Pix;D-1;1.234,50;\n" +
	"15/12/2026;Tarifa;D-2;;10,50\n"

func TestStatementUploadAndLedgerImportReadCreditAndDebit(t *testing.T) {
	ctx := context.Background()
	for format, body := range map[string]string{
		"csv": creditDebitCSV, "xlsx": string(creditDebitXLSX(t)), "xls": string(creditDebitXLS(t)),
	} {
		t.Run(format, func(t *testing.T) {
			store := NewMemoryStore()
			svc := &Service{Store: store}
			ing, err := svc.IngestFile(ctx, strictSource(t, store, KindFile, FormatBR), strings.NewReader(body), format)
			if err != nil || ing.Status != IngestCompleted || ing.Error != "" {
				t.Fatalf("ingest = %+v, err = %v", ing, err)
			}
			records, err := store.Records(ctx, ing.ID, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			amounts := map[string]bool{}
			for _, rec := range records {
				amounts[FormatAmount(rec.Amount, 100)] = true
			}
			if !amounts["1234.50"] || !amounts["-10.50"] {
				t.Fatalf("stored amounts = %v", amounts)
			}

			result, err := svc.ImportLedgerEntries(ctx, strings.NewReader(body), format,
				ImportOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
			if err != nil || len(result.Rejected) != 0 || result.Imported != len(records) {
				t.Fatalf("import = %+v, err = %v, want %d entries", result, err, len(records))
			}
		})
	}
}

// A value in the wrong convention condemns the file from either column, even in
// a row that has another problem.
func TestCreditDebitContradictingTheFormatRefusesTheFile(t *testing.T) {
	for name, bad := range map[string]string{
		"credit": "150.00;", "debit": ";150.00", "both filled": "1,00;150.00",
	} {
		t.Run(name, func(t *testing.T) {
			store := NewMemoryStore()
			svc := &Service{Store: store}
			ing, err := svc.IngestFile(context.Background(), strictSource(t, store, KindFile, FormatBR),
				strings.NewReader("Data;Crédito;Débito\n02/01/2026;1,00;\n02/01/2026;"+bad+"\n"), "csv")
			assertNothingStored(t, store, ing, err, "150.00", FormatBR)
		})
	}
}

func TestReconcileLocalPairsCreditDebitWithSignedAmounts(t *testing.T) {
	ledger := LocalFile{Name: "livro.csv", Data: []byte("Data;Descrição;Documento;Valor\n15/12/2026;Pix;D-1;1.234,50\n15/12/2026;Tarifa;D-2;-10,50\n")}
	opts := LocalOptions{Currency: "BRL", Precision: 100, Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	report, err := ReconcileLocalFiles(LocalFile{Name: "extrato.csv", Data: []byte(creditDebitCSV)}, ledger, opts, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.StatementLines != 2 || report.Stats.Matched != 2 || report.Stats.RejectedStatement != 0 {
		t.Fatalf("stats = %+v, want both lines paired", report.Stats)
	}
	for name, data := range map[string][]byte{"extrato.xlsx": creditDebitXLSX(t), "extrato.xls": creditDebitXLS(t)} {
		report, err := ReconcileLocalFiles(LocalFile{Name: name, Data: data}, ledger, opts, FormatBR)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if report.Stats.StatementLines != 4 || report.Stats.RejectedStatement != 0 {
			t.Fatalf("%s: stats = %+v", name, report.Stats)
		}
	}
}

// Only delimited files and spreadsheets have columns; a JSON record with a
// "credit" key keeps being asked for its amount.
func TestParseJSONStillNeedsAnAmount(t *testing.T) {
	_, errs := ParseJSON(strings.NewReader(`[{"credit":"1,00","date":"2026-01-02"}]`), creditDebitOpts)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "amount is required") {
		t.Fatalf("errors = %v, want the missing amount", errs)
	}
}
