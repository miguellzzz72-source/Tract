package reconciliation

import (
	"strings"
	"testing"
)

// mercadoPagoSample is the answer printed in Mercado Pago's own documentation of the
// release report API, with the ids it leaves blank.
const mercadoPagoSample = `DATE,SOURCE_ID,EXTERNAL_REFERENCE,RECORD_TYPE,DESCRIPTION,NET_CREDIT_AMOUNT,NET_DEBIT_AMOUNT,GROSS_AMOUNT,MP_FEE_AMOUNT,FINANCING_FEE_AMOUNT,SHIPPING_FEE_AMOUNT,TAXES_AMOUNT,COUPON_AMOUNT,INSTALLMENTS,PAYMENT_METHOD
2018-04-17T15:07:53.000-04:00,,,initial_available_balance,,813439.19,0.00,813439.19,0.00,0.00,0.00,0.00,0.00,1,
2018-04-17T15:07:53.000-04:00,,,release,withdrawal,0.00,813363.45,-813360.45,-3.00,0.00,0.00,0.00,0.00,1,
2018-04-17T15:11:12.000-04:00,,,release,payment,225.96,0.00,269.00,-43.04,0.00,0.00,0.00,0.00,1,account_money
2018-04-17T15:18:16.000-04:00,,,release,payment,124.32,0.00,148.00,-23.68,0.00,0.00,0.00,0.00,1,visa
2018-04-17T15:38:40.000-04:00,,,release,payment,820.14,0.00,1099.00,-278.86,0.00,0.00,0.00,0.00,6,visa
2018-04-17T15:38:40.000-04:00,,,release,payment,850.00,0.00,850.00,0.00,0.00,0.00,0.00,0.00,1,account_money
`

func providerReport(t *testing.T, statement, ledger string) *LocalReport {
	t.Helper()
	report, err := ReconcileLocalFiles(LocalFile{Name: "extrato.csv", Data: []byte(statement)}, LocalFile{Name: "ia.csv", Data: []byte(ledger)},
		LocalOptions{Now: localNow()}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestMercadoPagoReleaseReport(t *testing.T) {
	report := providerReport(t, mercadoPagoSample, "data,valor,referencia\n2018-04-17,269.00,PED-1\n")
	if report.Statement.Records != 5 || report.Statement.Rejected != 0 {
		t.Fatalf("read %d rows and rejected %d, want the 5 movements only", report.Statement.Records, report.Statement.Rejected)
	}
	if report.Statement.Total != "-810994.45" {
		t.Errorf("gross total = %s", report.Statement.Total)
	}
	// 3.00 + 43.04 + 23.68 + 278.86, the sum of MP_FEE_AMOUNT.
	if !strings.Contains(report.Statement.Note, "R$ 348,58") {
		t.Errorf("note = %q", report.Statement.Note)
	}
}

func TestMercadoPagoRowsCarryTheOrderAndThePaymentID(t *testing.T) {
	statement := `DATE;SOURCE_ID;EXTERNAL_REFERENCE;RECORD_TYPE;DESCRIPTION;NET_CREDIT_AMOUNT;NET_DEBIT_AMOUNT;GROSS_AMOUNT
2026-01-05T10:00:00.000-04:00;9001;PED-1;release;refund;0.00;50.00;-50.00
2026-01-05T10:00:00.000-04:00;9002;;novo_tipo;algo;0.00;7.00;-7.00
2026-01-05T23:00:00.000-04:00;;;available_balance;pos_payout_1;100.00;0.00;100.00
2026-01-05T23:59:00.000-04:00;;;total;;0.00;57.00;
`
	records, errs := ParseCSV(strings.NewReader(statement), ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatPlain})
	if len(errs) != 0 || len(records) != 2 {
		t.Fatalf("records = %d, errors = %v; an unknown type must stay and balances must go", len(records), errs)
	}
	if records[0].Reference != "PED-1" || records[0].Description != "refund 9001" {
		t.Errorf("row reads %q / %q", records[0].Reference, records[0].Description)
	}
}

// The columns of the report are chosen by the account, so the gross one may be missing.
func TestMercadoPagoWithoutGrossColumn(t *testing.T) {
	report := providerReport(t, "DATE,RECORD_TYPE,DESCRIPTION,NET_CREDIT_AMOUNT,NET_DEBIT_AMOUNT\n"+
		"2026-01-05T10:00:00.000-04:00,initial_available_balance,,900.00,0.00\n2026-01-05T10:00:00.000-04:00,release,refund,0.00,50.00\n",
		"data,valor\n2026-01-05,-50.00\n")
	if report.Statement.Total != "-50.00" || report.Statement.Note != "" {
		t.Fatalf("total %s, note %q", report.Statement.Total, report.Statement.Note)
	}
}

func TestPagarMeStatementExport(t *testing.T) {
	report := providerReport(t, `Data da operação;Tipo da operação;ID da operação;Descrição da operação;Parcela;Método de pagamento;Entrada bruta;Saída bruta;Taxa de operação;Taxa de antecipação;Taxa total da operação;Entrada líquida;Saída líquida
05/01/2026;Estorno;7001;Estorno PED-1;1;Pix;0,00;50,00;0,00;0,00;0,00;0,00;50,00
05/01/2026;Transação;7002;Pedido PED-3;1;Pix;1.100,00;0,00;1,19;0,00;1,19;1.098,81;0,00
`, "data,valor,referencia\n2026-01-05,-50.00,PED-1\n2026-01-05,1100.00,PED-3\n")
	if report.Statement.Total != "1050.00" || !strings.Contains(report.Statement.Note, "R$ 1,19") {
		t.Fatalf("total %s, note %q", report.Statement.Total, report.Statement.Note)
	}
	if len(report.Pairs) != 2 || len(report.Cases) != 0 {
		t.Fatalf("pairs = %d, cases = %+v", len(report.Pairs), report.Cases)
	}
}

// An ordinary statement must read exactly as before.
func TestOrdinaryStatementIsNotAProviderExport(t *testing.T) {
	report := providerReport(t, "data,valor,descricao,source_id\n2026-01-05,10.00,Pix total,55\n", "data,valor\n2026-01-05,10.00\n")
	if report.Statement.Note != "" || report.Pairs[0].Statement.Description != "Pix total" {
		t.Fatalf("note %q, description %q", report.Statement.Note, report.Pairs[0].Statement.Description)
	}
}

func TestMissingColumnIsExplainedInPortuguese(t *testing.T) {
	good := LocalFile{Name: "ia.csv", Data: []byte("data,valor\n2026-01-05,1.00\n")}
	for text, file := range map[string]LocalFile{
		"não achei a coluna de valor": {Name: "errado.csv", Data: []byte("nome,cidade\nAna,Recife\n")},
		"não achei a coluna de data":  {Name: "errado.csv", Data: []byte("nome,valor\nAna,1.00\n")},
	} {
		_, err := ReconcileLocalFiles(file, good, LocalOptions{Now: localNow()}, "auto")
		if err == nil || !strings.Contains(err.Error(), "extrato errado.csv: "+text) {
			t.Errorf("error = %v, want %q", err, text)
		}
	}
}
