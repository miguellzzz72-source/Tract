package reconciliation

import (
	"strings"
	"testing"
	"time"
)

// "Nº doc" is the header a Brazilian bank exports; normalizeHeader drops the
// "º" and produces "n_doc". Before the alias existed the reference signal never
// fired and a clean pair dropped from 98 to 78, turning "conciliado" into
// "revisar".
func TestBrazilianDocumentHeaderMapsToReference(t *testing.T) {
	for _, header := range []string{"Nº doc", "Nº documento", "Nro doc", "Número documento", "Documento", "Num doc"} {
		index := mapCSVHeader([]string{"Data", "Descrição", "Valor (R$)", header}, nil)
		if got, ok := index[FieldReference]; !ok || got != 3 {
			t.Errorf("header %q did not map to %s (index=%v, ok=%v)", header, FieldReference, got, ok)
		}
	}
}

// The local report is read by a Brazilian operator. The API keeps its English
// explanation — that is the documented contract — but the HTML report must not
// hand a Portuguese reader a sentence assembled in English.
func TestLocalReportExplainsFindingsInPortuguese(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		StatementName: "extrato.csv",
		LedgerName:    "ledger.csv",
		Statement:     []*Record{localRecord("TX-1", "DOC-7", "Credito recebido", "999.00", day)},
		Ledger:        []*Record{localRecord("LED-1", "DOC-9", "Outro lancamento", "75.00", day)},
	})
	if err != nil {
		t.Fatalf("ReconcileLocal: %v", err)
	}
	if len(report.Findings) == 0 {
		t.Fatal("expected findings for an unmatched line and an orphan")
	}

	english := []string{"statement line", "has no ledger", "has no statement", "post the missing", "confirm whether"}
	for _, f := range report.Findings {
		if f.Explanation == "" {
			t.Errorf("finding %s has an empty explanation", f.Kind)
		}
		for _, word := range english {
			if strings.Contains(f.Explanation, word) {
				t.Errorf("finding %s explanation is still English: %q", f.Kind, f.Explanation)
			}
			if strings.Contains(f.Suggestion, word) {
				t.Errorf("finding %s suggestion is still English: %q", f.Kind, f.Suggestion)
			}
		}
		if strings.Contains(f.Explanation, "2026-01-05") {
			t.Errorf("finding %s uses an ISO date in a pt-BR sentence: %q", f.Kind, f.Explanation)
		}
	}
}

func TestLocalSignalDetailIsPortuguese(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		StatementName: "extrato.csv",
		LedgerName:    "ledger.csv",
		Statement:     []*Record{localRecord("TX-1", "DOC-1", "Recebimento cliente", "1250.00", day)},
		Ledger:        []*Record{localRecord("LED-1", "DOC-1", "Recebimento cliente", "1250.00", day)},
	})
	if err != nil {
		t.Fatalf("ReconcileLocal: %v", err)
	}
	if len(report.Pairs) == 0 {
		t.Fatal("expected one pair")
	}
	for _, pair := range report.Pairs {
		for _, sig := range pair.Signals {
			for _, word := range []string{"matches exactly", "matches", "apart", "shares"} {
				if strings.Contains(sig.Detail, word) {
					t.Errorf("signal %s detail is still English: %q", sig.Name, sig.Detail)
				}
			}
		}
	}
}

func TestBRNumber(t *testing.T) {
	cases := map[string]string{
		"1250.00":  "1.250,00",
		"150.00":   "150,00",
		"-3.50":    "-3,50",
		"1000000":  "1.000.000",
		"0.01":     "0,01",
		"12345.67": "12.345,67",
	}
	for in, want := range cases {
		if got := brNumber(in); got != want {
			t.Errorf("brNumber(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLocalSignalDetailTranslatesGroupedMatches(t *testing.T) {
	cases := map[string]string{
		"2 transactions sum to 300.00, matching 300.00 within 0.00":                                 "2 lançamentos somam 300,00, conferindo com 300,00 dentro de 0,00",
		"2 transactions grouped; 5 point(s) deducted because a sum of 2 is easier to hit by chance": "2 lançamentos agrupados; 5 ponto(s) descontado(s) porque uma soma de 2 é mais fácil de acertar por acaso",
	}
	for in, want := range cases {
		if got := localSignalDetail(Portuguese, Signal{Detail: in}); got != want {
			t.Errorf("localSignalDetail(Portuguese, %q) = %q, want %q", in, got, want)
		}
	}
}
