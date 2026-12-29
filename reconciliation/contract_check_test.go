package reconciliation

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func nov(day int) time.Time { return time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC) }

// contractRun reconciles in-memory records under the given contract.
func contractRun(t *testing.T, contract string, statement, ledger []*Record) *ContractReport {
	t.Helper()
	report, err := ReconcileLocal(LocalInput{
		Statement: statement,
		Ledger:    ledger,
		Options:   LocalOptions{Contract: mustContract(t, contract), AllowGroups: true, Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Contract == nil {
		t.Fatal("no contract section")
	}
	return report.Contract
}

// pixSale is a R$ 99,00 Pix sale; its contract fee is 0.98.
func pixSale(ref string) *Record {
	return localRecord("S-"+ref, ref, "Pix recebido - Pedido", "99.00", nov(1))
}

func pixFee(ref, amount string) *Record {
	return localRecord("F-"+ref+amount, ref, "Taxa Pix", amount, nov(1))
}

func ledgerSale(ref string, at time.Time) *Record {
	return localRecord("L-"+ref, ref, "Venda Pix pedido", "99.00", at)
}

func hasUnchecked(r *ContractReport, recordID, check, reason string) bool {
	for _, u := range r.Unchecked {
		if u.RecordID == recordID && u.Check == check && u.Reason == reason {
			return true
		}
	}
	return false
}

func TestContractOvercharge(t *testing.T) {
	r := contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", "-1.50")}, nil)
	if len(r.Over) != 1 || len(r.Under) != 0 || r.SalesChecked != 1 || r.Overcharged != "0.52" {
		t.Fatalf("report = %+v", r)
	}
	want := FeeFinding{RecordID: "stmt_000001", Reference: "P1", Method: "Pix",
		Gross: "99.00", Charged: "1.50", Expected: "0.98", Difference: "0.52",
		FeeLines: []FeeLine{{Description: "Taxa Pix", Amount: "-1.50"}}}
	if !reflect.DeepEqual(r.Over[0], want) {
		t.Errorf("over = %+v, want %+v", r.Over[0], want)
	}
}

func TestContractSumsSeveralFeeLines(t *testing.T) {
	r := contractRun(t, testContract, []*Record{
		pixFee("P1", "-0.90"), pixSale("P1"), localRecord("F2", "P1", "TARIFA adicional", "-0.60", nov(1)),
	}, nil)
	if len(r.Over) != 1 || r.Over[0].Charged != "1.50" {
		t.Fatalf("over = %+v", r.Over)
	}
}

func TestContractRoundingTolerance(t *testing.T) {
	for _, fee := range []string{"-0.97", "-0.98", "-0.99"} {
		r := contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", fee)}, nil)
		if len(r.Over) != 0 || len(r.Under) != 0 || r.SalesChecked != 1 {
			t.Errorf("fee %s: %+v", fee, r)
		}
	}
	r := contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", "-1.00")}, nil)
	if len(r.Over) != 1 || r.Overcharged != "0.02" {
		t.Errorf("two cents above must be reported: %+v", r)
	}
}

func TestContractUndercharge(t *testing.T) {
	r := contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", "-0.50")}, nil)
	if len(r.Under) != 1 || r.Under[0].Difference != "-0.48" || r.Overcharged != "0.00" {
		t.Errorf("report = %+v", r)
	}
	r = contractRun(t, testContract, []*Record{
		pixSale("P1"), pixFee("P1", "-0.50"), pixSale("P2"), pixFee("P2", "-1.50"),
	}, nil)
	if len(r.Under) != 1 || len(r.Over) != 1 || r.Overcharged != "0.52" {
		t.Errorf("undercharge must not offset the total: %+v", r)
	}
}

func TestContractUnchecked(t *testing.T) {
	usd := func(rec *Record) *Record { rec.Currency = "USD"; return rec }
	batch := func() *Record { return localRecord("S", "P1", "Recebimento em lote", "99.00", nov(1)) }
	october := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name              string
		statement, ledger []*Record
		check, reason     string
	}{
		{"no reference", []*Record{pixSale(" "), pixFee("", "-9.00")}, nil, "taxa", "sem referência"},
		{"two sales", []*Record{pixSale("P1"), pixSale("P1"), pixFee("P1", "-9.00")}, nil,
			"taxa", "mais de uma venda na mesma referência"},
		{"two sales, term", []*Record{pixSale("P1"), pixSale("P1")}, []*Record{ledgerSale("P1", october)},
			"prazo", "mais de uma venda na mesma referência"},
		{"fee reversal", []*Record{pixSale("P1"), pixFee("P1", "-9.00"), pixFee("P1", "0.99")}, nil,
			"taxa", "estorno de taxa"},
		{"unknown method", []*Record{batch(), pixFee("P1", "-9.00")}, nil,
			"taxa", "meio de pagamento não reconhecido"},
		{"unknown method, term", []*Record{batch()}, []*Record{ledgerSale("P1", october)},
			"prazo", "meio de pagamento não reconhecido"},
		{"no fee line", []*Record{pixSale("P1")}, nil, "taxa", "sem linha de taxa"},
		{"sale in USD", []*Record{usd(pixSale("P1")), usd(pixFee("P1", "-9.00"))}, nil, "taxa", "outra moeda"},
		{"sale in USD, term", []*Record{usd(pixSale("P1"))}, []*Record{usd(ledgerSale("P1", october))},
			"prazo", "outra moeda"},
		{"fee in USD", []*Record{pixSale("P1"), usd(pixFee("P1", "-9.00"))}, nil, "taxa", "outra moeda"},
		{"no pair", []*Record{pixSale("P1"), pixFee("P1", "-0.98")}, nil, "prazo", "par não confirmado"},
		{"ambiguous pair", []*Record{pixSale("P1")}, []*Record{ledgerSale("P1", october), ledgerSale("P1", october)},
			"prazo", "par não confirmado"},
	} {
		r := contractRun(t, testContract, tc.statement, tc.ledger)
		if !hasUnchecked(r, "stmt_000001", tc.check, tc.reason) {
			t.Errorf("%s: unchecked = %+v", tc.name, r.Unchecked)
		}
		if len(r.Over) != 0 || len(r.Late) != 0 {
			t.Errorf("%s: accused: over %+v late %+v", tc.name, r.Over, r.Late)
		}
	}
}

// The matcher rarely confirms such a pair by itself, so the rule is pinned on
// the check directly.
func TestContractLedgerWithoutSinglePositive(t *testing.T) {
	sale := pixSale("P1")
	sale.ID = "s"
	old := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	ledger := map[string]*Record{"a": ledgerSale("P1", old), "b": ledgerSale("P1", old), "n": pixFee("P1", "-1.00")}
	run := func(ids ...string) *ContractReport {
		return checkContract(mustContract(t, testContract), []*Record{sale}, ledger,
			[]*Pair{{ExternalID: "s", InternalIDs: ids, Status: PairMatched}}, 100, "BRL", sourceQuality{})
	}
	for _, ids := range [][]string{{"a", "b"}, {"n"}} {
		r := run(ids...)
		if len(r.Late) != 0 || !hasUnchecked(r, "s", "prazo", "livro sem um único lançamento positivo") {
			t.Errorf("%v: late %+v unchecked %+v", ids, r.Late, r.Unchecked)
		}
	}
	if r := run("a", "n"); len(r.Late) != 1 {
		t.Errorf("sale plus fee entry has a single positive: %+v", r)
	}
}

func TestContractNoFeeLineWhenNoneIsDue(t *testing.T) {
	const free = `{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"0"}]}`
	r := contractRun(t, free, []*Record{pixSale("P1")}, nil)
	if r.SalesChecked != 1 || len(r.Unchecked) != 0 {
		t.Errorf("report = %+v", r)
	}
}

func TestContractFeeReversal(t *testing.T) {
	reversal := localRecord("R", "P1", "Estorno taxa Pix", "0.99", nov(1))
	r := contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", "-1.50"), reversal}, nil)
	if len(r.Over) != 0 || r.SalesChecked != 0 || !hasUnchecked(r, "stmt_000001", "taxa", "estorno de taxa") {
		t.Fatalf("report = %+v", r)
	}
	if r.Methods[0].Sales != 1 {
		t.Errorf("the reversal counted as a sale: %+v", r.Methods)
	}

	// Without a sale to attach to, the reversal itself is listed.
	reversal.Reference = "OUTRA"
	r = contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", "-0.98"), reversal}, nil)
	if !hasUnchecked(r, "stmt_000003", "taxa", "estorno de taxa") {
		t.Errorf("loose reversal vanished: %+v", r.Unchecked)
	}
}

func TestContractRefundIgnored(t *testing.T) {
	r := contractRun(t, testContract, []*Record{
		pixSale("P1"), pixFee("P1", "-0.98"), localRecord("R", "P1", "Estorno Pix", "-99.00", nov(1)),
	}, nil)
	if len(r.Over) != 0 || r.SalesChecked != 1 {
		t.Fatalf("report = %+v", r)
	}
	// A fee charged for the refund is not the sale's fee.
	r = contractRun(t, testContract, []*Record{
		pixSale("P1"), pixFee("P1", "-0.98"), localRecord("R", "P1", "Tarifa de estorno", "-5.00", nov(1)),
	}, nil)
	if len(r.Over) != 0 || !hasUnchecked(r, "stmt_000001", "taxa", "estorno de taxa") {
		t.Fatalf("report = %+v", r)
	}
}

func TestContractLate(t *testing.T) {
	sale := pixSale("P1")
	sale.OccurredAt = nov(4)
	r := contractRun(t, testContract, []*Record{sale}, []*Record{ledgerSale("P1", nov(1))})
	if len(r.Late) != 1 || r.LateTotal != "99.00" {
		t.Fatalf("report = %+v", r)
	}
	want := LateFinding{RecordID: "stmt_000001", Reference: "P1", Method: "Pix", Gross: "99.00",
		SoldOn: "2026-11-01", DueOn: "2026-11-03", PaidOn: "2026-11-04", DaysLate: 1, Days: 3, TermDays: 1}
	if r.Late[0] != want {
		t.Errorf("late = %+v, want %+v", r.Late[0], want)
	}
}

func TestContractOnTime(t *testing.T) {
	for name, sold := range map[string]time.Time{
		"on the last day":  nov(1),
		"on the same date": nov(2),
		"before the sale":  nov(5),
	} {
		sale := pixSale("P1")
		// 47 hours after the sale is still the next calendar day.
		sale.OccurredAt = nov(2).Add(23 * time.Hour)
		r := contractRun(t, testContract, []*Record{sale}, []*Record{ledgerSale("P1", sold)})
		if len(r.Late) != 0 || r.LateTotal != "0.00" {
			t.Errorf("%s: late = %+v", name, r.Late)
		}
		for _, u := range r.Unchecked {
			if u.Check == "prazo" {
				t.Errorf("%s: not checked: %+v", name, u)
			}
		}
	}
}

func TestContractDueDateRolls(t *testing.T) {
	const terms = `{"termos_taxa":["taxa"],"feriados":["2026-11-20"],"meios":[
	  {"nome":"C1","reconhecer":["corridos"],"percentual":"0","prazo_dias":1},
	  {"nome":"C0","reconhecer":["mesmo dia"],"percentual":"0","prazo_dias":0},
	  {"nome":"U1","reconhecer":["uteis"],"percentual":"0","prazo_dias":1,"dias":"uteis"},
	  {"nome":"U0","reconhecer":["util zero"],"percentual":"0","prazo_dias":0,"dias":"uteis"}]}`
	for _, tc := range []struct {
		method     string
		sold, paid int
		due        string // empty: on time
		daysLate   int
		days       int
	}{
		{"corridos", 6, 9, "", 0, 0},             // Friday, due Saturday, paid Monday
		{"corridos", 6, 10, "2026-11-09", 1, 4},  // one day after the rolled date
		{"corridos", 7, 9, "", 0, 0},             // due Sunday
		{"corridos", 19, 23, "", 0, 0},           // due on a Friday holiday, then a weekend
		{"corridos", 19, 24, "2026-11-23", 1, 5}, //
		{"corridos", 10, 12, "2026-11-11", 1, 2}, // nothing to roll
		{"mesmo dia", 7, 9, "", 0, 0},            //
		{"uteis", 6, 9, "", 0, 0},                //
		{"uteis", 6, 10, "2026-11-09", 1, 2},     //
		{"uteis", 19, 23, "", 0, 0},              //
		{"uteis", 5, 7, "2026-11-06", 1, 1},      // paid on the Saturday after the due Friday
		{"util zero", 7, 9, "", 0, 0},            // sold on Saturday
		{"util zero", 7, 10, "2026-11-09", 1, 2}, //
	} {
		sale := localRecord("S", "P1", "Venda "+tc.method, "99.00", nov(tc.paid))
		r := contractRun(t, terms, []*Record{sale}, []*Record{localRecord("L", "P1", "Venda "+tc.method, "99.00", nov(tc.sold))})
		for _, u := range r.Unchecked {
			t.Errorf("%+v: unchecked %+v", tc, u)
		}
		if tc.due == "" {
			if len(r.Late) != 0 {
				t.Errorf("%+v: accused %+v", tc, r.Late)
			}
			continue
		}
		if len(r.Late) != 1 {
			t.Errorf("%+v: not late", tc)
			continue
		}
		l := r.Late[0]
		if l.DueOn != tc.due || l.DaysLate != tc.daysLate || l.Days != tc.days || l.BusinessDays != strings.HasPrefix(tc.method, "ut") {
			t.Errorf("%+v: late = %+v", tc, l)
		}
	}
}

func TestContractCalendarDay(t *testing.T) {
	brt := time.FixedZone("BRT", -3*60*60)
	for _, tc := range []struct {
		name       string
		sold, paid time.Time
		paidOn     string // empty: on time
	}{
		{"paid at night in Brazil", nov(9), time.Date(2026, 11, 10, 20, 0, 0, 0, brt), ""},
		{"paid the next night", nov(9), time.Date(2026, 11, 11, 22, 0, 0, 0, brt), "2026-11-11"},
		{"sold at night in Brazil", time.Date(2026, 11, 9, 22, 0, 0, 0, brt), nov(12), "2026-11-12"},
		{"dates only", nov(9), nov(10), ""},
	} {
		sale := pixSale("P1")
		sale.OccurredAt = tc.paid
		r := contractRun(t, testContract, []*Record{sale}, []*Record{ledgerSale("P1", tc.sold)})
		if tc.paidOn == "" {
			if len(r.Late) != 0 {
				t.Errorf("%s: accused %+v", tc.name, r.Late)
			}
		} else if len(r.Late) != 1 || r.Late[0].PaidOn != tc.paidOn || r.Late[0].SoldOn != "2026-11-09" {
			t.Errorf("%s: late = %+v", tc.name, r.Late)
		}
	}
	night := time.Date(2026, 11, 10, 22, 0, 0, 0, brt)
	if _, got := calendarDays(night, "USD", true); calendarDate(got) != "2026-11-11" {
		t.Errorf("only BRL implies Brazilian time: %s", got)
	}
}

func TestContractAnticipation(t *testing.T) {
	for _, description := range []string{"Taxa de antecipação", "ANTECIPACAO de recebíveis"} {
		r := contractRun(t, testContract, []*Record{
			pixSale("P1"), pixFee("P1", "-0.98"), localRecord("A", "P1", description, "-3.00", nov(1)),
		}, nil)
		if len(r.Over) != 0 || r.SalesChecked != 0 || !hasUnchecked(r, "stmt_000001", "taxa", "taxa de antecipação") {
			t.Errorf("%s: %+v", description, r)
		}
	}
}

func TestContractWithoutTerm(t *testing.T) {
	const noTerm = `{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"0.99"}]}`
	r := contractRun(t, noTerm, []*Record{
		pixSale("P1"), pixFee("P1", "-0.98"), localRecord("X", "P2", "Outro", "1.00", nov(1)),
	}, nil)
	if len(r.Unchecked) != 1 || r.Unchecked[0].Check != "taxa" {
		t.Errorf("no term was agreed, so none is unchecked: %+v", r.Unchecked)
	}
}

func TestPaymentDelayBusinessDays(t *testing.T) {
	holiday := map[string]bool{"2026-11-09": true}
	for _, tc := range []struct {
		sold, paid int
		business   bool
		holidays   map[string]bool
		want       int
	}{
		{6, 10, true, nil, 2},
		{6, 10, true, holiday, 1},
		{6, 10, false, holiday, 4},
		{6, 8, true, nil, 0},
		{7, 9, true, nil, 1},
		{10, 6, true, nil, 0},
		{10, 6, false, nil, 0},
	} {
		if got := paymentDelayDays(nov(tc.sold), nov(tc.paid), tc.business, tc.holidays); got != tc.want {
			t.Errorf("%+v = %d", tc, got)
		}
	}
}

func TestContractMethodWithoutSales(t *testing.T) {
	r := contractRun(t, testContract, []*Record{pixSale("P1"), pixFee("P1", "-0.98")}, nil)
	want := []MethodSummary{{Name: "Pix", Sales: 1}, {Name: "Cartão de crédito", Sales: 0}}
	if len(r.Methods) != 2 || r.Methods[0] != want[0] || r.Methods[1] != want[1] {
		t.Errorf("methods = %+v", r.Methods)
	}
}

func TestNoContractNoSection(t *testing.T) {
	in := LocalInput{Statement: []*Record{pixSale("P1")}, Options: LocalOptions{Now: localNow()}}
	marshal := func() (*LocalReport, string) {
		report, err := ReconcileLocal(in)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		return report, string(data)
	}
	if report, data := marshal(); report.Contract != nil || strings.Contains(data, "contract") {
		t.Errorf("contract section without a contract: %s", data)
	}

	in.Options.Contract = mustContract(t, testContract)
	_, data := marshal()
	for _, want := range []string{`"contract":{"sales_checked":0`, `"over":[]`, `"under":[]`, `"late":[]`,
		`"unchecked":[{"record_id":`, `"methods":[{"name":"Pix","sales":1}`} {
		if !strings.Contains(data, want) {
			t.Errorf("JSON lacks %s: %s", want, data)
		}
	}
}

func TestContractSameMethodName(t *testing.T) {
	const twice = `{"termos_taxa":["taxa"],"meios":[
	  {"nome":"Cartão","reconhecer":["pix recebido"],"percentual":"0.99"},
	  {"nome":"Cartão","reconhecer":["parcelado"],"percentual":"3.99"}]}`
	r := contractRun(t, twice, []*Record{pixSale("P1"), pixFee("P1", "-0.98")}, nil)
	if r.Methods[0].Sales != 1 || r.Methods[1].Sales != 0 {
		t.Errorf("methods = %+v", r.Methods)
	}
}

const pilotContract = `{
  "termos_taxa": ["taxa", "tarifa"],
  "meios": [
    {"nome": "Pix", "reconhecer": ["pix recebido"], "percentual": "0.99", "minimo": "0.49", "prazo_dias": 1},
    {"nome": "Crédito", "reconhecer": ["cartão de crédito"], "percentual": "3.99", "fixo": "0.39", "prazo_dias": 30},
    {"nome": "Débito", "reconhecer": ["cartão de débito"], "percentual": "3.99", "fixo": "0.39", "prazo_dias": 2}
  ]
}`

func TestContractPilotReference(t *testing.T) {
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("..", "demo", "pilot-reference", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	statement, ledger := read("extrato.csv"), read("livro.csv")
	run := func(statement []byte) *ContractReport {
		report, err := ReconcileLocalFiles(
			LocalFile{Name: "extrato.csv", Data: statement}, LocalFile{Name: "livro.csv", Data: ledger},
			LocalOptions{
				Tolerance: big.NewInt(50), ToleranceBps: 400, AllowGroups: true,
				Contract: mustContract(t, pilotContract), Now: localNow(),
			}, "auto")
		if err != nil {
			t.Fatal(err)
		}
		return report.Contract
	}

	r := run(statement)
	reasons := map[string]int{}
	for _, u := range r.Unchecked {
		reasons[u.Check+": "+u.Reason]++
	}
	t.Logf("checked %d, under %d, methods %+v, unchecked %v", r.SalesChecked, len(r.Under), r.Methods, reasons)
	if len(r.Over) != 0 || len(r.Late) != 0 || r.SalesChecked == 0 {
		t.Fatalf("over %d %+v, late %d %+v", len(r.Over), r.Over[:min(3, len(r.Over))], len(r.Late), r.Late[:min(3, len(r.Late))])
	}

	const line = "Taxa Pix;PED-00040;-24,75"
	if n := strings.Count(string(statement), line); n != 1 {
		t.Fatalf("%q appears %d times", line, n)
	}
	r = run([]byte(strings.Replace(string(statement), line, "Taxa Pix;PED-00040;-25,75", 1)))
	if len(r.Over) != 1 || r.Over[0].Reference != "PED-00040" || r.Overcharged != "1.00" {
		t.Fatalf("over = %+v, total %s", r.Over, r.Overcharged)
	}
}

// The tolerance is one centavo whatever the precision, and never less than one
// minor unit, which is all a coarser precision can express.
func TestContractToleranceFollowsPrecision(t *testing.T) {
	for _, tc := range []struct {
		precision int
		want      int64
	}{{1, 1}, {10, 1}, {100, 1}, {1000, 10}, {10000, 100}} {
		if got := feeTolerance(tc.precision).Int64(); got != tc.want {
			t.Errorf("feeTolerance(%d) = %d, want %d", tc.precision, got, tc.want)
		}
	}
	for fee, over := range map[string]int{"-0.990": 0, "-0.991": 1} {
		r := checkContract(mustContractAt(t, testContract, 1000), records1000(t, fee), nil, nil, 1000, "BRL", sourceQuality{})
		if len(r.Over) != over {
			t.Errorf("fee %s at precision 1000: over = %+v, want %d", fee, r.Over, over)
		}
	}
}

func mustContractAt(t *testing.T, data string, precision int) *Contract {
	t.Helper()
	c, err := ParseContract([]byte(data), precision)
	if err != nil {
		t.Fatalf("ParseContract: %v", err)
	}
	return c
}

// records1000 is a R$ 99,00 Pix sale (fee 0.980) and its fee line, in thousandths.
func records1000(t *testing.T, fee string) []*Record {
	t.Helper()
	sale, line := pixSale("P1"), pixFee("P1", "-0.98")
	var err error
	if sale.Amount, err = ParseAmount("99.000", 1000, FormatPlain); err != nil {
		t.Fatal(err)
	}
	if line.Amount, err = ParseAmount(fee, 1000, FormatPlain); err != nil {
		t.Fatal(err)
	}
	sale.Currency, line.Currency = "BRL", "BRL"
	return []*Record{sale, line}
}
