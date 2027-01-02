package reconciliation

import (
	"context"
	"testing"
	"time"
)

// isolationCase calls one method as account B using account A's identifiers.
type isolationCase func(t *testing.T, s Store, a, b isolationIDs)

func wantNone[T any](t *testing.T, what string, list []T, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if len(list) != 0 {
		t.Errorf("%s: returned %d item(s) of another account", what, len(list))
	}
}

// wantWithout checks an unfiltered listing: it has rows, none of them A's.
func wantWithout[T any](t *testing.T, what string, list []T, err error, id func(T) string, foreign string) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if len(list) == 0 {
		t.Errorf("%s: B does not see its own rows", what)
	}
	for _, item := range list {
		if id(item) == foreign {
			t.Errorf("%s: lists %s, which belongs to A", what, foreign)
		}
	}
}

func isolationCases() map[string]isolationCase {
	ctx := context.Background()
	actor := Actor{Name: "mallory"}
	stolenSource := func(id string) *Source {
		return &Source{ID: id, Name: "x", Kind: KindFile, Currency: "BRL", Precision: 100}
	}
	return map[string]isolationCase{
		"SaveSource": func(t *testing.T, s Store, a, _ isolationIDs) {
			wantErr(t, "overwrite", s.SaveSource(ctx, stolenSource(a.source)), ErrNoSource)
		},
		"UpdateSource": func(t *testing.T, s Store, a, _ isolationIDs) {
			wantErr(t, "update", s.UpdateSource(ctx, stolenSource(a.source)), ErrNoSource)
		},
		"Source": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Source(ctx, a.source)
			wantErr(t, "read", err, ErrNoSource)
		},
		"Sources": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Sources(ctx, false, 0, 0)
			wantWithout(t, "list", list, err, func(x *Source) string { return x.ID }, a.source)
		},
		"CreateIngest": func(t *testing.T, s Store, a, _ isolationIDs) {
			wantErr(t, "create", s.CreateIngest(ctx, &Ingest{ID: newID("ing_"), SourceID: a.source, Status: IngestRunning}), ErrNoSource)
		},
		"UpdateIngest": func(t *testing.T, s Store, a, _ isolationIDs) {
			wantErr(t, "update", s.UpdateIngest(ctx, &Ingest{ID: a.ingest, SourceID: a.source, Status: IngestFailed}), ErrNoIngest)
		},
		"Ingest": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Ingest(ctx, a.ingest)
			wantErr(t, "read", err, ErrNoIngest)
		},
		"Ingests": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Ingests(ctx, a.source, "", 0, 0)
			wantNone(t, "by source", list, err)
			list, err = s.Ingests(ctx, "", "", 0, 0)
			wantWithout(t, "all", list, err, func(x *Ingest) string { return x.ID }, a.ingest)
		},
		"AppendRecords": func(t *testing.T, s Store, a, b isolationIDs) {
			for _, c := range []struct {
				what, source, ingest string
				want                 error
			}{
				{"source and ingest of A", a.source, a.ingest, ErrNoSource},
				{"source of A", a.source, b.ingest, ErrNoSource},
				{"ingest of A", b.source, a.ingest, ErrNoIngest},
			} {
				stored, _, err := s.AppendRecords(ctx, []*Record{isolationRecord(c.source, c.ingest)})
				wantErr(t, c.what, err, c.want)
				if stored != 0 {
					t.Errorf("%s: stored %d", c.what, stored)
				}
			}
		},
		"Records": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Records(ctx, a.ingest, 0, 0)
			wantNone(t, "list", list, err)
		},
		"RecordsBySource": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.RecordsBySource(ctx, a.source, 0, 0)
			wantNone(t, "list", list, err)
		},
		"CountRecords": func(t *testing.T, s Store, a, _ isolationIDs) {
			if n, err := s.CountRecords(ctx, a.ingest); err != nil || n != 0 {
				t.Errorf("count = %d, %v", n, err)
			}
		},
		"AppendCandidates": func(t *testing.T, s Store, _, b isolationIDs) {
			// Both accounts stored PED-1 while seeding. Within one it is a repeat.
			stored, skipped, err := s.AppendCandidates(ctx, []*StoredCandidate{isolationCandidate(b.owner)})
			if err != nil || stored != 0 || skipped != 1 {
				t.Errorf("repeat = %d stored, %d skipped, %v", stored, skipped, err)
			}
		},
		"CandidatesInWindow": func(t *testing.T, s Store, _, _ isolationIDs) {
			list, err := s.CandidatesInWindow(ctx, "BRL", 100, day0.Add(-time.Hour), day0.Add(time.Hour))
			if err != nil || len(list) != 1 {
				t.Errorf("window = %d entries, %v; want only B's", len(list), err)
			}
		},
		"LedgerEntries": func(t *testing.T, s Store, _, b isolationIDs) {
			// Both accounts hold a row with this very id.
			want := isolationCandidate(b.owner)
			list, err := s.LedgerEntries(ctx, []string{want.ID, "cand_missing"})
			if err != nil || len(list) != 1 {
				t.Errorf("entries = %d, %v; want only B's", len(list), err)
			}
			for _, e := range list {
				if e.ID != want.ID || e.ExternalID != sharedExternalID || e.Reference != want.Reference ||
					e.Description != want.Description || !e.OccurredAt.Equal(day0) {
					t.Errorf("entry = %+v", e)
				}
			}
			list, err = s.LedgerEntries(ctx, nil)
			wantNone(t, "no ids", list, err)
		},
		"RecordWebhookEvent": func(t *testing.T, s Store, a, b isolationIDs) {
			_, err := s.RecordWebhookEvent(ctx, "log_other", a.source, "checkout.completed", day0)
			wantErr(t, "source of A", err, ErrNoSource)
			isNew, err := s.RecordWebhookEvent(ctx, sharedEventID, b.source, "checkout.completed", day0)
			if err != nil || isNew {
				t.Errorf("repeat = new %v, %v; want a duplicate", isNew, err)
			}
		},
		"PruneWebhookEvents": func(t *testing.T, s Store, _, _ isolationIDs) {
			// The effect on A is checked by testStoreIsolation, after every case.
			if n, err := s.PruneWebhookEvents(ctx, day0.Add(-time.Hour)); err != nil || n != 0 {
				t.Errorf("prune = %d, %v; nothing is that old", n, err)
			}
		},
		"CreateRun": func(t *testing.T, s Store, a, b isolationIDs) {
			wantErr(t, "source of A", s.CreateRun(ctx, &Run{ID: newID("run_"), SourceID: a.source, Status: RunRunning}), ErrNoSource)
			wantErr(t, "ingest of A", s.CreateRun(ctx, &Run{ID: newID("run_"), SourceID: b.source, IngestID: a.ingest, Status: RunRunning}), ErrNoIngest)
		},
		"UpdateRun": func(t *testing.T, s Store, a, _ isolationIDs) {
			wantErr(t, "update", s.UpdateRun(ctx, &Run{ID: a.run, SourceID: a.source, Status: RunFailed}), ErrNoRun)
		},
		"Run": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Run(ctx, a.run)
			wantErr(t, "read", err, ErrNoRun)
		},
		"Runs": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Runs(ctx, a.source, "", 0, 0)
			wantNone(t, "by source", list, err)
			list, err = s.Runs(ctx, "", "", 0, 0)
			wantWithout(t, "all", list, err, func(x *Run) string { return x.ID }, a.run)
		},
		"SavePairs": func(t *testing.T, s Store, a, b isolationIDs) {
			wantErr(t, "run of A", s.SavePairs(ctx, a.run, []*StoredPair{isolationPair(a.run, a.source, a.record)}), ErrNoRun)
			wantErr(t, "source of A", s.SavePairs(ctx, b.run, []*StoredPair{isolationPair(b.run, a.source, b.record)}), ErrNoSource)
			wantErr(t, "record of A", s.SavePairs(ctx, b.run, []*StoredPair{isolationPair(b.run, b.source, a.record)}), ErrNoRecord)
		},
		"Pairs": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Pairs(ctx, a.run, "", 0, 0)
			wantNone(t, "list", list, err)
		},
		"Pair": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Pair(ctx, a.pair)
			wantErr(t, "read", err, ErrNoPair)
		},
		"ReviewPair": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.ReviewPair(ctx, a.pair, PairConfirmed, actor, day0)
			wantErr(t, "review", err, ErrNoPair)
		},
		"SaveExceptions": func(t *testing.T, s Store, a, b isolationIDs) {
			wantErr(t, "run of A", s.SaveExceptions(ctx, a.run, []*Exception{isolationException(a.run, a.source, a.record)}), ErrNoRun)
			wantErr(t, "source of A", s.SaveExceptions(ctx, b.run, []*Exception{isolationException(b.run, a.source, "")}), ErrNoSource)
			wantErr(t, "record of A", s.SaveExceptions(ctx, b.run, []*Exception{isolationException(b.run, b.source, a.record)}), ErrNoRecord)
		},
		"Exceptions": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Exceptions(ctx, a.run, "", "", 0, 0)
			wantNone(t, "list", list, err)
		},
		"Exception": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Exception(ctx, a.exception)
			wantErr(t, "read", err, ErrNoException)
		},
		"ResolveException": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.ResolveException(ctx, a.exception, ExcResolved, "x", actor, day0)
			wantErr(t, "resolve", err, ErrNoException)
		},
		"ResolveExceptions": func(t *testing.T, s Store, a, b isolationIDs) {
			for what, run := range map[string]string{"run of A": a.run, "finding of A": b.run} {
				n, err := s.ResolveExceptions(ctx, run, []string{a.exception, a.exception2}, ExcResolved, "x", actor, day0)
				if err != nil || n != 0 {
					t.Errorf("%s: changed %d, %v", what, n, err)
				}
			}
		},
		// TestPostgresStatementInPieces has one with something to find.
		"OtherPieces": func(t *testing.T, s Store, a, _ isolationIDs) {
			got, err := s.OtherPieces(ctx, a.source, "ing_none", day0.AddDate(-1, 0, 0), day0.AddDate(1, 0, 0))
			if err != nil || len(got.Taken)+len(got.Reported) != 0 {
				t.Errorf("reads the statements of A: %+v, %v", got, err)
			}
		},
		"SettleMissing": func(t *testing.T, s Store, a, _ isolationIDs) {
			if n, err := s.SettleMissing(ctx, a.source, "", []string{"tx_1"}, "x", "x", day0); err != nil || n != 0 {
				t.Errorf("closed %d finding(s) of A, %v", n, err)
			}
		},
		// TestPostgresStatementInPieces checks that it adds up, and for whom.
		"Today": func(t *testing.T, s Store, _, _ isolationIDs) {
			got, err := s.Today(ctx, day0.AddDate(-1, 0, 0))
			if err != nil || got.Open.Cases > 1 {
				t.Errorf("counts the cases of A: %+v, %v", got, err)
			}
		},
		"CountExceptions": func(t *testing.T, s Store, a, _ isolationIDs) {
			counts, err := s.CountExceptions(ctx, a.run)
			if err != nil {
				t.Error(err)
			}
			for severity, n := range counts {
				if n != 0 {
					t.Errorf("counts %d %s finding(s) of A", n, severity)
				}
			}
		},
		"Payments": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Payments(ctx, PaymentFilter{SourceID: a.source})
			wantNone(t, "by source", list, err)
			list, err = s.Payments(ctx, PaymentFilter{})
			wantWithout(t, "all", list, err, func(p *Payment) string { return p.SourceID }, a.source)
		},
		"SummarizePayments": func(t *testing.T, s Store, a, _ isolationIDs) {
			totals, err := s.SummarizePayments(ctx, PaymentFilter{SourceID: a.source})
			wantNone(t, "by source", totals, err)
			totals, err = s.SummarizePayments(ctx, PaymentFilter{})
			if err != nil || len(totals) != 1 || totals[0].Count != 1 {
				t.Errorf("adds up the payments of A: %+v, %v", totals, err)
			}
		},
		"ReplaceOpenPayments": func(t *testing.T, s Store, a, _ isolationIDs) {
			wantErr(t, "source of A", s.ReplaceOpenPayments(ctx, a.source, nil, day0), ErrNoSource)
			wantErr(t, "source of A", s.ReplaceOpenPayments(ctx, a.source, []*OpenPayment{isolationOpen()}, day0), ErrNoSource)
		},
		"SaveCases": func(t *testing.T, s Store, a, b isolationIDs) {
			wantErr(t, "run of A", s.SaveCases(ctx, a.run, []*Case{isolationCaseRow(a.run, a.exception)}), ErrNoRun)
			wantErr(t, "finding of A", s.SaveCases(ctx, b.run, []*Case{isolationCaseRow(b.run, a.exception)}), ErrNoException)
		},
		"Cases": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Cases(ctx, a.run, "", 0, 0)
			wantNone(t, "list", list, err)
		},
		"SummarizeCases": func(t *testing.T, s Store, a, _ isolationIDs) {
			got, err := s.SummarizeCases(ctx, a.run)
			if err != nil || got.Open+got.Decided+len(got.Totals) != 0 {
				t.Errorf("summarizes the cases of A: %+v, %v", got, err)
			}
		},
		"SaveAdjustmentRule": func(t *testing.T, s Store, a, b isolationIDs) {
			r := adjRule(ExcMissingInLedger)
			r.ID, r.SourceID = newID("arule_"), a.source
			wantErr(t, "source of A", s.SaveAdjustmentRule(ctx, r), ErrNoSource)
			r.ID, r.SourceID = a.rule, b.source
			wantErr(t, "overwrite", s.SaveAdjustmentRule(ctx, r), ErrNoRule)
		},
		"AdjustmentRule": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.AdjustmentRule(ctx, a.rule)
			wantErr(t, "read", err, ErrNoRule)
		},
		"AdjustmentRules": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.AdjustmentRules(ctx, a.source, "", false, 0, 0)
			wantNone(t, "by source", list, err)
			list, err = s.AdjustmentRules(ctx, "", "", false, 0, 0)
			wantWithout(t, "all", list, err, func(x *AdjustmentRule) string { return x.ID }, a.rule)
		},
		"DeactivateAdjustmentRule": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.DeactivateAdjustmentRule(ctx, a.rule, day0)
			wantErr(t, "deactivate", err, ErrNoRule)
		},
		"SaveAdjustment": func(t *testing.T, s Store, a, b isolationIDs) {
			wantErr(t, "finding of A", s.SaveAdjustment(ctx, isolationDraft(t, a.exception2, b.run, b.source, b.rule)), ErrNoException)
			wantErr(t, "run of A", s.SaveAdjustment(ctx, isolationDraft(t, b.exception2, a.run, b.source, b.rule)), ErrNoRun)
			wantErr(t, "source of A", s.SaveAdjustment(ctx, isolationDraft(t, b.exception2, b.run, a.source, b.rule)), ErrNoSource)
			wantErr(t, "rule of A", s.SaveAdjustment(ctx, isolationDraft(t, b.exception2, b.run, b.source, a.rule)), ErrNoRule)
		},
		"Adjustment": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Adjustment(ctx, a.draft)
			wantErr(t, "read", err, ErrNoAdjustment)
		},
		"AdjustmentsByRun": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.AdjustmentsByRun(ctx, a.run, "", 0, 0)
			wantNone(t, "list", list, err)
		},
		"AdjustmentsByException": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.AdjustmentsByException(ctx, a.exception)
			wantNone(t, "list", list, err)
		},
		"ApproveAdjustment": func(t *testing.T, s Store, a, _ isolationIDs) {
			// "ana" is on the rule's approver list, so only the owner stops this.
			_, err := s.ApproveAdjustment(ctx, a.draft, "ana", day0)
			wantErr(t, "approve", err, ErrNoAdjustment)
		},
		"RejectAdjustment": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.RejectAdjustment(ctx, a.draft, "ana", "x", day0)
			wantErr(t, "reject", err, ErrNoAdjustment)
		},
		"CreateClose": func(t *testing.T, s Store, a, b isolationIDs) {
			wantErr(t, "run of A", s.CreateClose(ctx, isolationClose(t, a.run, b.source)), ErrNoRun)
			run := &Run{ID: newID("run_"), SourceID: b.source, Status: RunCompleted, CreatedAt: day0}
			if err := s.CreateRun(ctx, run); err != nil {
				t.Fatal(err)
			}
			wantErr(t, "source of A", s.CreateClose(ctx, isolationClose(t, run.ID, a.source)), ErrNoSource)
		},
		"Close": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.Close(ctx, a.close)
			wantErr(t, "read", err, ErrNoClose)
		},
		"CloseForRun": func(t *testing.T, s Store, a, _ isolationIDs) {
			_, err := s.CloseForRun(ctx, a.run)
			wantErr(t, "read", err, ErrNoClose)
		},
		"Closes": func(t *testing.T, s Store, a, _ isolationIDs) {
			list, err := s.Closes(ctx, a.source, 0, 0)
			wantNone(t, "by source", list, err)
			list, err = s.Closes(ctx, "", 0, 0)
			wantWithout(t, "all", list, err, func(x *Close) string { return x.ID }, a.close)
		},
		"PilotCloses": func(t *testing.T, s Store, a, _ isolationIDs) {
			from, to := midnight.AddDate(0, 0, -1), midnight.AddDate(0, 0, 1)
			list, err := s.PilotCloses(ctx, a.source, from, to)
			wantNone(t, "by source", list, err)
			list, err = s.PilotCloses(ctx, "", from, to)
			wantWithout(t, "all", list, err, func(x *PilotClose) string { return x.ID }, a.close)
		},
	}
}
