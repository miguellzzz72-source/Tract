package reconciliation

import (
	"math/big"
	"testing"
	"time"
)

func TestCheckRunFeesFindsTheOvercharge(t *testing.T) {
	ctx := t.Context()
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: time.Now}
	src := &Source{Name: "psp", Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}
	// PostgreSQL returns a bare date as the evening before, in Brasília's zone.
	day := nov(3).In(time.FixedZone("BRT", -3*60*60))
	line := func(id, description string, cents int64) *Record {
		return &Record{ID: id, SourceID: src.ID, ExternalID: id, Reference: "S1", Amount: big.NewInt(cents),
			Precision: 100, Currency: "BRL", Description: description, OccurredAt: day}
	}
	if _, _, err := store.AppendRecords(ctx, []*Record{line("r1", "Venda Pix", 10000), line("r2", "Taxa Pix", -250)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AppendCandidates(ctx, []*StoredCandidate{{ID: "c1", ExternalID: "c1", Reference: "S1",
		Amount: big.NewInt(10000), Precision: 100, Currency: "BRL", OccurredAt: day, Description: "Venda"}}); err != nil {
		t.Fatal(err)
	}
	book := ERPCandidates{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, book)
	if err != nil {
		t.Fatal(err)
	}

	if report, err := svc.CheckRunFees(ctx, src, run, book); err != nil || report != nil {
		t.Fatalf("without a contract: %v, %v", report, err)
	}
	src, err = svc.SetFeeContract(ctx, src.ID, []byte(`{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"1.00","prazo_dias":0}]}`))
	if err != nil {
		t.Fatal(err)
	}
	report, err := svc.CheckRunFees(ctx, src, run, book)
	if err != nil {
		t.Fatal(err)
	}
	if report.SalesChecked != 1 || report.Overcharged != "1.50" {
		t.Fatalf("checked %d, overcharged %s, unchecked %v", report.SalesChecked, report.Overcharged, report.Unchecked)
	}

	// A person confirming the pair must not take it out of the term check.
	pairs, err := store.Pairs(ctx, run.ID, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pairs {
		if p.RecordID == "r1" {
			if _, err := store.ReviewPair(ctx, p.ID, PairConfirmed, Actor{Name: "maria"}, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if report, err = svc.CheckRunFees(ctx, src, run, book); err != nil || report.TermsChecked != 1 {
		t.Fatalf("after confirming: %v, %+v", err, report)
	}
	// Sold and paid on the 3rd with no term: on time only if the day was kept.
	if len(report.Late) != 0 {
		t.Fatalf("late = %+v", report.Late)
	}
	if _, soldOn := calendarDays(day.UTC(), "BRL", carriesTimes([]*Record{{OccurredAt: day.UTC()}})); calendarDate(soldOn) != "2026-11-03" {
		t.Fatalf("day moved to %s", calendarDate(soldOn))
	}
}
