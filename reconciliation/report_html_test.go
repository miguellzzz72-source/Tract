package reconciliation

import (
	"strings"
	"testing"
	"time"
)

func TestFormatLocalMoney(t *testing.T) {
	cases := []struct {
		amount   string
		currency string
		want     string
	}{
		{"1234.56", "BRL", "R$ 1.234,56"},
		{"-150.00", "BRL", "-R$ 150,00"},
		{"0.05", "BRL", "R$ 0,05"},
		{"1000", "USD", "USD 1.000"},
	}
	for _, tc := range cases {
		if got := FormatLocalMoney(tc.amount, tc.currency); got != tc.want {
			t.Fatalf("FormatLocalMoney(%q, %q) = %q, want %q", tc.amount, tc.currency, got, tc.want)
		}
	}
}

func TestRenderLocalReportHTMLEscapesAndLocalizes(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		StatementName: "extrato<1>.csv",
		LedgerName:    "ledger.csv",
		Statement: []*Record{
			localRecord("TX-1", "DOC-1", `<script>alert("x")</script>`, "1234.56", day),
		},
		Ledger: []*Record{
			localRecord("LED-1", "DOC-1", "Recebimento", "1234.56", day),
		},
		Options: LocalOptions{Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	html, err := RenderLocalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	body := string(html)
	for _, want := range []string{
		"Relatório de conciliação",
		"Relatório gerado localmente",
		"R$ 1.234,56",
		"extrato&lt;1&gt;.csv",
		"Conciliado",
		"score",
		"05/01/2026",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("report is missing %q", want)
		}
	}
	if strings.Contains(body, `<script>alert`) {
		t.Fatal("description was not HTML-escaped")
	}
	if strings.Contains(body, "<script") {
		t.Fatal("report must be script-free")
	}
}

// TestRenderLocalReportHTMLSplitsAttentionAndCompactMatched pins the report
// layout on a month-sized close: pairs that need review keep the full evidence
// prose, while auto-confirmed pairs are compact and escape user text.
func TestRenderLocalReportHTMLSplitsAttentionAndCompactMatched(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report := &LocalReport{
		Statement: LocalSide{File: "extrato.csv", Records: 2, Total: "150.00"},
		Ledger:    LocalSide{File: "livro.csv", Records: 2, Total: "150.00"},
		Pairs: []LocalPair{
			{
				Statement: LocalLine{ID: "stmt_000001", Reference: "PED-1", Description: `<b>compra</b>`, OccurredAt: day, Amount: "100.00", Currency: "BRL"},
				Ledger:    []LocalEntry{{ID: "led_000001", Reference: "PED-1", Description: "Venda", OccurredAt: day, Amount: "100.00", Currency: "BRL"}},
				Score:     100, Status: PairMatched, StatusLabel: "Conciliado", AmountDiff: "0.00", TimeDiff: "0s",
				Signals: []LocalSignal{
					{Name: SignalAmount, Label: "Valor", Points: 60, Detail: "detalhe-auto-unico"},
					{Name: SignalReference, Label: "Referência", Points: 20, Detail: "detalhe-auto-ref"},
				},
			},
			{
				Statement: LocalLine{ID: "stmt_000002", Reference: "PED-2", Description: "Compra", OccurredAt: day, Amount: "50.00", Currency: "BRL"},
				Ledger:    []LocalEntry{{ID: "led_000002", Reference: "PED-2", Description: "Venda", OccurredAt: day, Amount: "50.00", Currency: "BRL"}},
				Score:     75, Status: PairReview, StatusLabel: "Revisar", AmountDiff: "0.00", TimeDiff: "24h0m0s",
				Signals: []LocalSignal{
					{Name: SignalAmount, Label: "Valor", Points: 60, Detail: "detalhe-revisao-unico"},
				},
			},
		},
	}
	body, err := RenderLocalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	for _, want := range []string{
		"Precisam de atenção (1)",
		"Conciliados automaticamente (1)",
		"detalhe-revisao-unico",
		`class="ev">Valor 60 · Referência 20</div>`,
		"&lt;b&gt;compra&lt;/b&gt;",
		"Conciliado",
		"score 100",
		"1 dia",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("report is missing %q", want)
		}
	}
	if strings.Contains(html, "detalhe-auto-unico") || strings.Contains(html, "detalhe-auto-ref") {
		t.Fatal("compact auto-matched row leaked full evidence prose")
	}
	if strings.Contains(html, "<b>compra</b>") {
		t.Fatal("description was not HTML-escaped")
	}
}

// TestRenderLocalReportHTMLShowsAmbiguousAlternatives proves the report lists
// every tied ledger entry on an ambiguous row, so a reviewer does not have to
// guess which other candidate scored the same.
func TestRenderLocalReportHTMLShowsAmbiguousAlternatives(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		Statement: []*Record{
			localRecord("TX-1", "E12345678901234567890", "Pix recebido", "77.70", day),
		},
		Ledger: []*Record{
			localRecord("LED-1", "PED-00001", "Venda pedido 1", "77.70", day),
			localRecord("LED-2", "PED-00002", "Venda <pedido> 2", "77.70", day),
		},
		Options: LocalOptions{Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Pairs) != 1 || report.Pairs[0].Status != PairAmbiguous {
		t.Fatalf("pairs = %+v, want one ambiguous pair", report.Pairs)
	}
	alts := report.Pairs[0].Alternatives
	if len(alts) != 1 || alts[0].Score != 75 || alts[0].Ledger.Reference != "PED-00002" {
		t.Fatalf("alternatives = %+v, want PED-00002 at score 75", alts)
	}
	body, err := RenderLocalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	for _, want := range []string{
		"Também pontuou:",
		"PED-00002",
		"Venda &lt;pedido&gt; 2",
		"score 75",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("report is missing %q", want)
		}
	}
	if strings.Contains(html, "Venda <pedido>") {
		t.Fatal("alternative description was not HTML-escaped")
	}
}

func TestRenderLocalReportHTMLShowsFindingsInPortuguese(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		Statement: []*Record{localRecord("TX-1", "DOC-1", "Sem par", "50.00", day)},
		Options:   LocalOptions{Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := RenderLocalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	for _, want := range []string{
		"Sem lançamento no livro",
		"Divergências",
		"gravidade",
		"Linhas rejeitadas", // must NOT appear when there are no rejections
	} {
		if want == "Linhas rejeitadas" {
			if strings.Contains(html, want) {
				t.Fatalf("unexpected section %q without rejections", want)
			}
			continue
		}
		if !strings.Contains(strings.ToLower(html), strings.ToLower(want)) {
			t.Fatalf("report is missing %q", want)
		}
	}
}

func TestReportWithoutContract(t *testing.T) {
	body, err := RenderLocalReportHTML(&LocalReport{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "Taxas e prazos") {
		t.Fatal("contract section rendered without a contract")
	}
}

func TestReportWithContract(t *testing.T) {
	report := &LocalReport{
		Config: LocalConfigReport{Currency: "BRL"},
		Contract: &ContractReport{
			SalesChecked: 7,
			TermsChecked: 5,
			Overcharged:  "1234.56",
			LateTotal:    "99.00",
			Methods:      []MethodSummary{{Name: "Pix", Sales: 7}, {Name: "Boleto <b>", Sales: 0}},
			Over: []FeeFinding{{RecordID: "stmt_1", Reference: "PED-OVER", Method: "Pix",
				Gross: "99.00", Charged: "1.50", Expected: "0.98", Difference: "0.52",
				FeeLines: []FeeLine{{Description: "Taxa <Pix>", Amount: "-1.10"}, {Description: "Tarifa extra", Amount: "-0.40"}}}},
			Under: []FeeFinding{{RecordID: "stmt_2", Reference: "PED-UNDER", Method: "Pix",
				Gross: "99.00", Charged: "0.48", Expected: "0.98", Difference: "-0.50"}},
			// Due on a Saturday that rolled to Monday: 6 days minus a term of 1 is
			// not the delay.
			Late: []LateFinding{{RecordID: "stmt_<3>", Method: "Pix", Gross: "99.00",
				SoldOn: "2026-11-06", DueOn: "2026-11-09", PaidOn: "2026-11-12", DaysLate: 3, Days: 6, TermDays: 1}},
			Unchecked: []UncheckedLine{
				{Check: "taxa", Reason: "sem referência"},
				{Check: "taxa", Reason: "sem linha de taxa"},
				{RecordID: "stmt_9", Reference: "PED-<9>", Description: "Pix & cia", Check: "prazo", Reason: "par não confirmado"},
				{Check: "taxa", Reason: "sem referência"},
			},
		},
	}
	body, err := RenderLocalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	for _, want := range []string{
		"Taxas e prazos",
		"Vendas com taxa conferida: <strong>7</strong>",
		"Cobrado a mais: <strong>R$ 1.234,56</strong>",
		"Repassado com atraso: <strong>pelo menos R$ 99,00</strong>",
		"Boleto &lt;b&gt;",
		"PED-OVER", "R$ 0,52",
		"PED-UNDER", "-R$ 0,50",
		"stmt_&lt;3&gt;", "06/11/2026", "09/11/2026", "12/11/2026", "3 dia(s)",
		"<details>", "Não conferidas (4)",
		`<td>taxa</td><td>sem referência</td><td class="amt">2</td>`,
		`<td>taxa</td><td>sem linha de taxa</td><td class="amt">1</td>`,
		`<td>prazo</td><td>par não confirmado</td><td class="amt">1</td>`,
		"data do lançamento no livro, que deve ser a data da venda",
		"feriados",
		"Taxa &lt;Pix&gt;", "-R$ 1,10", "Tarifa extra", "-R$ 0,40",
		"Prazos conferidos: <strong>5</strong>",
		"Não conferidas: <strong>4</strong> (taxa 3 · prazo 1)",
		"se ela identifica um cliente, e não um pedido, confirme o par",
		`<td data-label="Referência">PED-&lt;9&gt;</td><td data-label="Descrição">Pix &amp; cia</td><td data-label="Conferência">prazo</td><td data-label="Motivo">par não confirmado</td>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	if strings.Index(html, "Taxas e prazos") < strings.Index(html, "<h2>Divergências</h2>") {
		t.Error("contract section must come after the findings")
	}
}
