package reconciliation

import (
	"encoding/json"
	"errors"
	"math/big"
	"testing"
	"time"
)

func localRecord(extID, ref, desc, amount string, at time.Time) *Record {
	minor, err := ParseAmount(amount, 100, FormatPlain)
	if err != nil {
		panic(err)
	}
	return &Record{
		ExternalID:  extID,
		Reference:   ref,
		Description: desc,
		Amount:      minor,
		Precision:   100,
		Currency:    "BRL",
		OccurredAt:  at,
	}
}

func localNow() time.Time {
	return time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
}

func TestReconcileLocalExactMatch(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		StatementName: "extrato.csv",
		LedgerName:    "ledger.csv",
		Statement: []*Record{
			localRecord("TX-1", "DOC-1", "Recebimento cliente", "100.00", day),
		},
		Ledger: []*Record{
			localRecord("LED-1", "DOC-1", "Recebimento cliente", "100.00", day),
		},
		Options: LocalOptions{Currency: "BRL", Precision: 100, Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.Matched != 1 || report.Stats.Unmatched != 0 || report.Stats.Findings != 0 {
		t.Fatalf("stats = %+v", report.Stats)
	}
	if len(report.Pairs) != 1 {
		t.Fatalf("pairs = %d", len(report.Pairs))
	}
	pair := report.Pairs[0]
	if pair.Statement.ExternalID != "TX-1" || len(pair.Ledger) != 1 || pair.Ledger[0].ExternalID != "LED-1" {
		t.Fatalf("pair = %+v", pair)
	}
	if pair.Score < DefaultAutoScore || pair.Status != PairMatched {
		t.Fatalf("score/status = %d/%s", pair.Score, pair.Status)
	}
	if report.Statement.Total != "100.00" || report.Ledger.Total != "100.00" {
		t.Fatalf("totals = %s / %s", report.Statement.Total, report.Ledger.Total)
	}
	if report.Period.From != "2026-01-05" || report.Period.To != "2026-01-05" {
		t.Fatalf("period = %+v", report.Period)
	}
}

func TestReconcileLocalReportsUnmatchedAndOrphan(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	report, err := ReconcileLocal(LocalInput{
		Statement: []*Record{
			localRecord("TX-1", "DOC-1", "Sem par", "50.00", day),
		},
		Ledger: []*Record{
			localRecord("LED-1", "DOC-9", "Sem extrato", "70.00", day),
		},
		Options: LocalOptions{Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.Unmatched != 1 || report.Stats.Orphans != 1 || report.Stats.Findings != 2 {
		t.Fatalf("stats = %+v", report.Stats)
	}

	kinds := map[string]bool{}
	for _, f := range report.Findings {
		kinds[f.Kind] = true
		if f.ID == "" || f.KindLabel == "" || f.SeverityLabel == "" {
			t.Fatalf("finding missing labels: %+v", f)
		}
	}
	if !kinds[ExcMissingInLedger] || !kinds[ExcOrphanInLedger] {
		t.Fatalf("finding kinds = %v", kinds)
	}
	if report.Findings[0].ID != "exc_0001" || report.Findings[1].ID != "exc_0002" {
		t.Fatalf("finding ids are not sequential: %s, %s", report.Findings[0].ID, report.Findings[1].ID)
	}
	if len(report.Orphans) != 1 || report.Orphans[0].ExternalID != "LED-1" {
		t.Fatalf("orphans = %+v", report.Orphans)
	}
}

func TestReconcileLocalIsDeterministic(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	input := LocalInput{
		Statement: []*Record{
			localRecord("TX-1", "DOC-1", "Recebimento", "100.00", day),
			localRecord("TX-2", "DOC-2", "Sem par", "25.00", day),
		},
		Ledger: []*Record{
			localRecord("LED-1", "DOC-1", "Recebimento", "100.00", day),
		},
		Options: LocalOptions{Now: localNow()},
	}
	first, err := ReconcileLocal(input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ReconcileLocal(input)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Fatalf("reports differ:\n%s\n%s", a, b)
	}
}

func TestReconcileLocalToleranceProducesAmountMismatch(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	tolerance, _ := ParseAmount("2.90", 100, FormatPlain)
	report, err := ReconcileLocal(LocalInput{
		Statement: []*Record{
			localRecord("TX-1", "DOC-1", "Venda", "100.00", day),
		},
		Ledger: []*Record{
			localRecord("LED-1", "DOC-1", "Venda", "97.10", day),
		},
		Options: LocalOptions{Tolerance: tolerance, Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Pairs) != 1 {
		t.Fatalf("pairs = %d", len(report.Pairs))
	}
	if report.Pairs[0].AmountDiff != "2.90" {
		t.Fatalf("amount diff = %s, want 2.90", report.Pairs[0].AmountDiff)
	}
	found := false
	for _, f := range report.Findings {
		if f.Kind == ExcAmountMismatch {
			found = true
			if f.Amount != "2.90" {
				t.Fatalf("finding amount = %s", f.Amount)
			}
		}
	}
	if !found {
		t.Fatalf("no amount_mismatch finding: %+v", report.Findings)
	}
}

func TestReconcileLocalNormalizesLedgerPrecision(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	cents, _ := ParseAmount("10.00", 100, FormatPlain)
	// The same value written at precision 1000 (mills).
	mills := new(big.Int).Mul(cents, big.NewInt(10))
	report, err := ReconcileLocal(LocalInput{
		Statement: []*Record{
			localRecord("TX-1", "DOC-1", "Venda", "10.00", day),
		},
		Ledger: []*Record{
			{
				ExternalID: "LED-1", Reference: "DOC-1", Description: "Venda",
				Amount: mills, Precision: 1000, Currency: "BRL", OccurredAt: day,
			},
		},
		Options: LocalOptions{Precision: 100, Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.Matched != 1 {
		t.Fatalf("stats = %+v, findings = %+v", report.Stats, report.Findings)
	}
}

func TestReconcileLocalRejectsEmptyStatement(t *testing.T) {
	_, err := ReconcileLocal(LocalInput{
		Ledger:  []*Record{localRecord("LED-1", "", "x", "1.00", localNow())},
		Options: LocalOptions{Now: localNow()},
	})
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("err = %v, want ErrInvalidSource", err)
	}
}
