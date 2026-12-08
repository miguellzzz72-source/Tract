/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// recordingNotifier captures the notices it was given.
type recordingNotifier struct {
	notices []*Notice
	err     error
}

func (r *recordingNotifier) Notify(_ context.Context, n *Notice) error {
	r.notices = append(r.notices, n)
	return r.err
}

// noticeRun is a completed run with a tally.
func noticeRun() *Run {
	return &Run{
		ID:        "run_notice",
		SourceID:  "src_test",
		Status:    RunCompleted,
		Matched:   8,
		Review:    1,
		Ambiguous: 0,
		Unmatched: 2,
	}
}

// noticeFinding builds a finding with a severity and an amount.
func noticeFinding(id, severity, status, amount string) *Exception {
	e := finding(ExcOrphanInLedger, amount)
	e.ID = id
	e.Severity = severity
	e.Status = status
	e.Explanation = "transação " + id + " sem linha no extrato"
	e.Suggestion = "confirmar se pertence à conta"
	return e
}

// TestBuildNoticeCountsWhatTheRunCounts pins the notice to the run: a notice that
// disagreed with the run would be worse than no notice, because the reader has no
// way to tell which one is right.
func TestBuildNoticeCountsWhatTheRunCounts(t *testing.T) {
	src := closeSource()
	run := noticeRun()
	exceptions := []*Exception{
		noticeFinding("exc_h1", SeverityHigh, ExcOpen, "-400.00"),
		noticeFinding("exc_m1", SeverityMedium, ExcOpen, "-2.00"),
		noticeFinding("exc_l1", SeverityLow, ExcResolved, "0.00"),
		noticeFinding("exc_h2", SeverityHigh, ExcResolved, "-10.00"),
	}

	n := BuildNotice(src, run, exceptions, 11, day0)
	if n == nil {
		t.Fatalf("notice is nil")
	}

	if n.Matched != 8 || n.Review != 1 || n.Unmatched != 2 || n.Records != 11 {
		t.Fatalf("tally = %+v, want the run's own numbers", n)
	}
	if n.FindingsTotal != 4 || n.FindingsOpen != 2 {
		t.Fatalf("total/open = %d/%d, want 4/2", n.FindingsTotal, n.FindingsOpen)
	}
	if n.FindingsHigh != 2 || n.FindingsMed != 1 || n.FindingsLow != 1 {
		t.Fatalf("severity = %d/%d/%d, want 2/1/1",
			n.FindingsHigh, n.FindingsMed, n.FindingsLow)
	}
	// Only open findings are work; the resolved ones are history.
	if len(n.NeedsInvestigation) != 2 {
		t.Fatalf("listed = %d, want the two open ones", len(n.NeedsInvestigation))
	}
	if n.NeedsInvestigation[0].ExceptionID != "exc_h1" {
		t.Fatalf("first = %s, want the high-severity one", n.NeedsInvestigation[0].ExceptionID)
	}
	if n.NeedsInvestigation[0].Amount != "-400.00" {
		t.Fatalf("amount = %q, want it formatted at the source precision",
			n.NeedsInvestigation[0].Amount)
	}
}

// TestBuildNoticeOrdersBySeverityThenAmount checks the reading order: an operator
// needs the 40.000,00 orphan before a 0,01 rounding difference, whatever order the
// store returned them in.
func TestBuildNoticeOrdersBySeverityThenAmount(t *testing.T) {
	exceptions := []*Exception{
		noticeFinding("exc_small", SeverityHigh, ExcOpen, "-1.00"),
		noticeFinding("exc_big", SeverityHigh, ExcOpen, "-40000.00"),
		noticeFinding("exc_low", SeverityLow, ExcOpen, "-99999.00"),
		noticeFinding("exc_med", SeverityMedium, ExcOpen, "-500.00"),
	}

	n := BuildNotice(closeSource(), noticeRun(), exceptions, 4, day0)

	got := make([]string, 0, len(n.NeedsInvestigation))
	for _, f := range n.NeedsInvestigation {
		got = append(got, f.ExceptionID)
	}
	want := []string{"exc_big", "exc_small", "exc_med", "exc_low"}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

// TestBuildNoticeCapsTheListAndCountsTheRest keeps a 400-finding month out of an
// inbox while still telling the truth about how many there are.
func TestBuildNoticeCapsTheListAndCountsTheRest(t *testing.T) {
	exceptions := make([]*Exception, 0, maxNoticeFindings+5)
	for i := 0; i < maxNoticeFindings+5; i++ {
		exceptions = append(exceptions, noticeFinding(fmt.Sprintf("exc_%02d", i),
			SeverityHigh, ExcOpen, "-1.00"))
	}

	n := BuildNotice(closeSource(), noticeRun(), exceptions, 1, day0)

	if len(n.NeedsInvestigation) != maxNoticeFindings {
		t.Fatalf("listed = %d, want %d", len(n.NeedsInvestigation), maxNoticeFindings)
	}
	if n.Truncated != 5 {
		t.Fatalf("truncated = %d, want 5", n.Truncated)
	}
	if n.FindingsOpen != maxNoticeFindings+5 {
		t.Fatalf("open = %d, want the full count", n.FindingsOpen)
	}
	if !strings.Contains(n.Text(), "e mais 5") {
		t.Fatalf("text does not say what was left out:\n%s", n.Text())
	}
}

// TestNoticeNeedsAttentionIsQuietWhenEverythingMatched is the rule that keeps the
// channel useful: if quiet days also arrive, noisy days stop being read.
func TestNoticeNeedsAttentionIsQuietWhenEverythingMatched(t *testing.T) {
	clean := &Notice{Records: 10, Matched: 10}
	if clean.NeedsAttention() {
		t.Fatalf("a fully matched run must not ask for attention")
	}
	if !strings.Contains(clean.Subject(), "tudo casado") {
		t.Fatalf("subject = %q", clean.Subject())
	}

	for name, n := range map[string]*Notice{
		"achado grave":  {FindingsHigh: 1},
		"achado aberto": {FindingsOpen: 1, FindingsLow: 1},
		"sem par":       {Unmatched: 1},
		"em revisão":    {Review: 1},
		"ambígua":       {Ambiguous: 1},
	} {
		if !n.NeedsAttention() {
			t.Fatalf("%s must ask for attention", name)
		}
	}
}

// TestNoticeSubjectLeadsWithTheWorstThing checks the one line that decides whether
// the message is opened.
func TestNoticeSubjectLeadsWithTheWorstThing(t *testing.T) {
	n := &Notice{SourceName: "AbacatePay", FindingsHigh: 2, FindingsOpen: 5}
	if !strings.Contains(n.Subject(), "grave") {
		t.Fatalf("subject = %q, want it to lead with the high findings", n.Subject())
	}

	medium := &Notice{SourceName: "AbacatePay", FindingsOpen: 3, FindingsMed: 3}
	if strings.Contains(medium.Subject(), "grave") {
		t.Fatalf("subject = %q, it claims a severity that is not there", medium.Subject())
	}
}

// TestNoticeTextNamesTheFindings checks that the text a person reads carries the
// explanation and the suggestion, not just counts.
func TestNoticeTextNamesTheFindings(t *testing.T) {
	n := BuildNotice(closeSource(), noticeRun(),
		[]*Exception{noticeFinding("exc_h1", SeverityHigh, ExcOpen, "-400.00")}, 11, day0)

	text := n.Text()
	for _, want := range []string{"exc_h1", "sem linha no extrato", "confirmar se pertence"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text is missing %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, n.RunID) {
		t.Fatalf("text does not name the run, so the reader cannot go and look")
	}
}

// TestPullAllNotifiesWhenSomethingIsWrong covers the wiring: a run with findings
// produces exactly one notice.
func TestPullAllNotifiesWhenSomethingIsWrong(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	// One statement line, and a ledger that does not have it: an unmatched line is
	// a finding, so the notice must go out.
	stub.answer("tok_a", statementBody("tran_orphan", 40000))
	pullSource(t, store, "src_a", "AbacatePay", "tok_a", true)

	notifier := &recordingNotifier{}
	svc := pullService(store, stub)
	svc.Notifier = notifier

	report, err := svc.PullAll(context.Background(), fixedCandidates{})
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Matched != 1 {
		t.Fatalf("matched = %d", report.Matched)
	}
	if len(notifier.notices) != 1 {
		t.Fatalf("notices = %d, want exactly one", len(notifier.notices))
	}
	if report.Notified != 1 {
		t.Fatalf("notified = %d, want 1", report.Notified)
	}

	n := notifier.notices[0]
	if n.SourceID != "src_a" || n.SourceName != "AbacatePay" {
		t.Fatalf("notice names %s/%s", n.SourceID, n.SourceName)
	}
	if n.Unmatched != 1 {
		t.Fatalf("unmatched = %d, want 1", n.Unmatched)
	}
	if !n.NeedsAttention() {
		t.Fatalf("a run with an unmatched line must ask for attention")
	}
}

// TestPullAllStaysQuietWhenEverythingMatched is the counterpart: a clean day does
// not fill the channel.
func TestPullAllStaysQuietWhenEverythingMatched(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_ok", 10000))
	pullSource(t, store, "src_a", "AbacatePay", "tok_a", true)

	// A full match needs the reference as well as the amount and the date: without
	// it the pair is a review, and a review is a question for a human — which is
	// exactly what the notice is supposed to report.
	pool := fixedCandidates{list: []*Candidate{{
		ID:         "txn_1",
		Amount:     mustMoney("100.00"),
		Currency:   "BRL",
		OccurredAt: time.Date(2026, 9, 29, 14, 32, 10, 0, time.UTC),
		Reference:  "bill_ref",
	}}}

	notifier := &recordingNotifier{}
	svc := pullService(store, stub)
	svc.Notifier = notifier

	report, err := svc.PullAll(context.Background(), pool)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(notifier.notices) != 0 {
		t.Fatalf("notices = %d, a fully matched run must be silent", len(notifier.notices))
	}
	if report.Notified != 0 {
		t.Fatalf("notified = %d, want 0", report.Notified)
	}
}

// TestPullAllSurvivesANotificationFailure is the property that matters on a bad
// day: the reconciliation happened, the numbers are stored, and a bounced webhook
// is not a failed close.
func TestPullAllSurvivesANotificationFailure(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_orphan", 40000))
	pullSource(t, store, "src_a", "AbacatePay", "tok_a", true)

	notifier := &recordingNotifier{err: errors.New("canal fora do ar")}
	svc := pullService(store, stub)
	svc.Notifier = notifier

	report, err := svc.PullAll(context.Background(), fixedCandidates{})
	if err != nil {
		t.Fatalf("a failed notification must not fail the run: %v", err)
	}
	if report.Matched != 1 {
		t.Fatalf("matched = %d, the reconciliation still happened", report.Matched)
	}
	if report.Notified != 0 {
		t.Fatalf("notified = %d, want 0", report.Notified)
	}
	if len(report.Failed) != 1 || !strings.Contains(report.Failed[0].Error, "notification failed") {
		t.Fatalf("failures = %v, want the notification failure named", report.Failed)
	}

	// The records are still there.
	records, err := store.RecordsBySource(context.Background(), "src_a", 0, 0)
	if err != nil {
		t.Fatalf("records: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want the pulled line to survive", len(records))
	}
}

// TestPullAllWithoutNotifierStillWorks keeps the module usable on a deployment that
// does not notify: the API is still there.
func TestPullAllWithoutNotifierStillWorks(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_a", 10000))
	pullSource(t, store, "src_a", "A", "tok_a", true)

	svc := pullService(store, stub) // no Notifier
	report, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Pulled != 1 || report.Notified != 0 {
		t.Fatalf("report = %+v", report)
	}
}
