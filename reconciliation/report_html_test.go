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
