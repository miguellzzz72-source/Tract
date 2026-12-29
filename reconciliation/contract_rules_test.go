package reconciliation

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// contractRunRejected is contractRun with rows the parsers could not read.
func contractRunRejected(t *testing.T, statement, ledger []*Record, statementErrs, ledgerErrs []error) *ContractReport {
	t.Helper()
	report, err := ReconcileLocal(LocalInput{
		Statement: statement, Ledger: ledger, StatementErrors: statementErrs, LedgerErrors: ledgerErrs,
		Options: LocalOptions{Contract: mustContract(t, testContract), AllowGroups: true, Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return report.Contract
}

func TestContractOtherEventFee(t *testing.T) {
	for description, reason := range map[string]string{
		"Taxa de chargeback":        "taxa de outro evento",
		"TARIFA CONTESTAÇÃO":        "taxa de outro evento",
		"Taxa contestações":         "taxa de outro evento",
		"Tarifa disputa":            "taxa de outro evento",
		"Taxa de devolucao Pix":     "taxa de outro evento",
		"Taxa de reembolso":         "taxa de outro evento",
		"Tarifa de saque":           "taxa de outro evento",
		"Taxa de Transferência":     "taxa de outro evento",
		"Taxa de antecipação":       "taxa de antecipação",
		"Tarifa estorno chargeback": "estorno de taxa",
	} {
		r := contractRun(t, testContract, []*Record{
			pixSale("P1"), pixFee("P1", "-0.98"), localRecord("X", "P1", description, "-15.00", nov(1)),
		}, nil)
		if len(r.Over) != 0 || r.SalesChecked != 0 || !hasUnchecked(r, "stmt_000001", "taxa", reason) {
			t.Errorf("%s: over %+v unchecked %+v", description, r.Over, r.Unchecked)
		}
	}
}

func TestContractFindingsCarryFeeLines(t *testing.T) {
	r := contractRun(t, testContract, []*Record{
		pixFee("P1", "-0.90"), pixSale("P1"), localRecord("F2", "P1", "TARIFA adicional", "-0.60", nov(1)),
		localRecord("R", "P1", "Estorno Pix", "-99.00", nov(1)),
		pixSale("P2"), pixFee("P2", "-0.10"),
	}, nil)
	if len(r.Over) != 1 || len(r.Under) != 1 {
		t.Fatalf("report = %+v", r)
	}
	over := []FeeLine{{"Taxa Pix", "-0.90"}, {"TARIFA adicional", "-0.60"}}
	under := []FeeLine{{"Taxa Pix", "-0.10"}}
	if !reflect.DeepEqual(r.Over[0].FeeLines, over) || !reflect.DeepEqual(r.Under[0].FeeLines, under) {
		t.Errorf("fee lines: over %+v under %+v", r.Over[0].FeeLines, r.Under[0].FeeLines)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"fee_lines":[{"description":"Taxa Pix","amount":"-0.90"}`; !strings.Contains(string(data), want) {
		t.Errorf("JSON lacks %s: %s", want, data)
	}
}

func TestContractRejectedRows(t *testing.T) {
	bad := []error{errors.New("linha ilegível")}
	statement := func() []*Record {
		sale := pixSale("P1")
		sale.OccurredAt = nov(6)
		return []*Record{sale, pixFee("P1", "-1.50")}
	}
	ledger := func() []*Record { return []*Record{ledgerSale("P1", nov(1))} }

	r := contractRunRejected(t, statement(), ledger(), bad, nil)
	if len(r.Over) != 0 || r.SalesChecked != 0 || r.Overcharged != "0.00" ||
		!hasUnchecked(r, "stmt_000001", "taxa", "extrato com linhas rejeitadas") {
		t.Errorf("fee, statement rejected: %+v", r)
	}
	if len(r.Late) != 0 || r.TermsChecked != 0 || r.LateTotal != "0.00" ||
		!hasUnchecked(r, "stmt_000001", "prazo", "extrato com linhas rejeitadas") {
		t.Errorf("term, statement rejected: %+v", r)
	}

	r = contractRunRejected(t, statement(), ledger(), nil, bad)
	if len(r.Over) != 1 {
		t.Errorf("a rejected ledger row says nothing about the fee: %+v", r)
	}
	if len(r.Late) != 0 || !hasUnchecked(r, "stmt_000001", "prazo", "livro com linhas rejeitadas") {
		t.Errorf("term, ledger rejected: %+v", r)
	}

	// What agrees with the contract stays checked.
	r = contractRunRejected(t, []*Record{pixSale("P1"), pixFee("P1", "-0.98")}, ledger(), bad, bad)
	if r.SalesChecked != 1 || r.TermsChecked != 1 || len(r.Unchecked) != 0 {
		t.Errorf("clean sale: %+v", r)
	}
}

func TestContractInstallments(t *testing.T) {
	for _, tc := range []struct{ statement, ledger string }{
		{"Pix recebido - PARCELA 2/3", "Venda Pix pedido"},
		{"Pix recebido parc. 2/3", "Venda Pix pedido"},
		{"Pix recebido PARC 2/3", "Venda Pix pedido"},
		{"Pix recebido - Pedido", "Venda Pix pedido parcelada em 3x"},
		{"Pix recebido - Pedido", "Venda Pix pedido Parc. 1/3"},
	} {
		sale, entry := pixSale("P1"), ledgerSale("P1", nov(1))
		sale.Description, sale.OccurredAt, entry.Description = tc.statement, nov(12), tc.ledger
		r := contractRun(t, testContract, []*Record{sale, pixFee("P1", "-1.50")}, []*Record{entry})
		if len(r.Late) != 0 || !hasUnchecked(r, "stmt_000001", "prazo", "venda parcelada") {
			t.Errorf("%+v: late %+v unchecked %+v", tc, r.Late, r.Unchecked)
		}
		if len(r.Over) != 1 {
			t.Errorf("%+v: the fee check must not change: %+v", tc, r)
		}
	}
}

func TestContractFeeWithoutSale(t *testing.T) {
	r := contractRun(t, testContract, []*Record{
		pixSale("P1"), pixFee("P1", "-0.98"),
		pixFee("", "-7.00"), pixFee("P9", "-8.00"),
		localRecord("W", "P8", "Saque", "-50.00", nov(1)),
	}, nil)
	for _, id := range []string{"stmt_000003", "stmt_000004"} {
		if !hasUnchecked(r, id, "taxa", "taxa sem venda") {
			t.Errorf("%s vanished: %+v", id, r.Unchecked)
		}
	}
	for _, id := range []string{"stmt_000002", "stmt_000005"} {
		if hasUnchecked(r, id, "taxa", "taxa sem venda") {
			t.Errorf("%s is not a loose fee: %+v", id, r.Unchecked)
		}
	}
}

func TestContractTermsChecked(t *testing.T) {
	late := pixSale("P2")
	late.OccurredAt = nov(6)
	r := contractRun(t, testContract, []*Record{pixSale("P1"), late, pixSale("P3")},
		[]*Record{ledgerSale("P1", nov(1)), ledgerSale("P2", nov(1))})
	if r.TermsChecked != 2 || len(r.Late) != 1 || r.UncheckedTerms() != 1 || r.UncheckedFees() != 3 {
		t.Errorf("report = %+v", r)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"terms_checked":2`) {
		t.Errorf("JSON = %s", data)
	}
}

func TestContractAmbiguousTime(t *testing.T) {
	brt := time.FixedZone("BRT", -3*60*60)
	for _, tc := range []struct {
		name       string
		sold, paid time.Time
	}{
		{"sold before 03:00, no offset", time.Date(2026, 11, 10, 1, 30, 0, 0, time.UTC), nov(11)},
		{"paid at exactly 21:00 -03:00", nov(9), time.Date(2026, 11, 10, 21, 0, 0, 0, brt)},
		{"paid at night in Brazil", nov(9), time.Date(2026, 11, 10, 22, 0, 0, 0, brt)},
		{"files writing the time differently", time.Date(2026, 11, 10, 1, 0, 0, 0, time.UTC), time.Date(2026, 11, 12, 1, 0, 0, 0, time.UTC)},
		{"sold at night in Brazil", time.Date(2026, 11, 9, 22, 0, 0, 0, brt), nov(11)},
	} {
		sale := pixSale("P1")
		sale.OccurredAt = tc.paid
		r := contractRun(t, testContract, []*Record{sale}, []*Record{ledgerSale("P1", tc.sold)})
		if len(r.Late) != 0 || r.TermsChecked != 0 || !hasUnchecked(r, "stmt_000001", "prazo", "horário ambíguo") {
			t.Errorf("%s: late %+v unchecked %+v", tc.name, r.Late, r.Unchecked)
		}
	}
}

// 21:00 -03:00 is midnight UTC, the same instant a date-only file produces.
// The offset itself, or the other rows of the file, tell them apart.
func TestContractMidnightInTimedFile(t *testing.T) {
	run := func(paid, other string) *ContractReport {
		report, err := ReconcileLocalFiles(
			LocalFile{Name: "extrato.csv", Data: []byte("data;valor;descricao;documento\n" +
				paid + ";99,00;Pix recebido - Pedido;P1\n" + other + ";-50,00;Compra;P7\n")},
			LocalFile{Name: "livro.csv", Data: []byte("data;valor;descricao;documento\n2026-11-09;99,00;Venda Pix pedido;P1\n")},
			LocalOptions{Contract: mustContract(t, testContract), Now: localNow()}, "auto")
		if err != nil {
			t.Fatal(err)
		}
		return report.Contract
	}
	for _, tc := range [][2]string{
		{"2026-11-10T21:00:00-03:00", "2026-11-10T21:00:00-03:00"},
		{"2026-11-11T00:00:00Z", "2026-11-10T14:00:00Z"},
	} {
		if r := run(tc[0], tc[1]); len(r.Late) != 0 || !hasUnchecked(r, "stmt_000001", "prazo", "horário ambíguo") {
			t.Errorf("%v: late %+v unchecked %+v", tc, r.Late, r.Unchecked)
		}
	}
	if r := run("2026-11-11", "2026-11-10"); len(r.Late) != 1 {
		t.Errorf("a date-only file has no ambiguity: %+v", r)
	}
	if r := run("2026-11-12T00:00:00Z", "2026-11-10T14:00:00Z"); len(r.Late) != 1 {
		t.Errorf("late on both dates: %+v", r)
	}
}
