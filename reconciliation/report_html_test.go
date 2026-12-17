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
