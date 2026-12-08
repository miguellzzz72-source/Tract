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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// pullStub is a provider endpoint that answers per credential.
//
// It answers by token rather than by URL because every connector request goes to
// the same documented host: the only thing that distinguishes two sources here is
// the credential they send, which is also what distinguishes them in production.
type pullStub struct {
	server *httptest.Server
	bodies map[string]string
	status map[string]int
	calls  map[string]int
}

func newPullStub(t *testing.T) *pullStub {
	t.Helper()
	stub := &pullStub{
		bodies: map[string]string{},
		status: map[string]int{},
		calls:  map[string]int{},
	}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		stub.calls[token]++
		if code, ok := stub.status[token]; ok && code != http.StatusOK {
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, `{"error":"Token de autenticação inválido ou ausente."}`)
			return
		}
		body, ok := stub.bodies[token]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":"token desconhecido"}`)
			return
		}
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

// answer registers a statement for a token.
func (p *pullStub) answer(token, body string) {
	p.bodies[token] = body
}

// reject makes a token answer with a status.
func (p *pullStub) reject(token string, code int) {
	p.status[token] = code
}

// statementBody is one page of a provider statement.
func statementBody(externalID string, cents int) string {
	return fmt.Sprintf(`{"data":[{"id":"%s","currency":"BRL",
		"createdAt":"2026-09-29T14:32:10Z","checkoutId":"bill_ref","movements":[
		{"amount":%d,"balanceEffect":"credit"}]}],"success":true,
		"pagination":{"hasMore":false,"next":null}}`, externalID, cents)
}

// pullSource registers a connector source authenticated with a token, pointed at
// the stub through the provider's transport.
//
// It is a connector and not a generic http source on purpose: the generic path
// refuses 127.0.0.1, correctly, so a test that used it would be asserting the SSRF
// guard instead of the scheduler.
func pullSource(t *testing.T, store *MemoryStore, id, name, token string, active bool) *Source {
	t.Helper()
	src := &Source{
		ID:        id,
		Name:      name,
		Kind:      KindAbacatePay,
		Currency:  "BRL",
		Precision: 100,
		Active:    active,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Bearer " + token},
			WindowDays: 1,
		},
	}
	if err := store.SaveSource(context.Background(), src); err != nil {
		t.Fatalf("save source: %v", err)
	}
	return src
}

// pullService builds a service whose connector talks to the stub.
func pullService(store *MemoryStore, stub *pullStub) *Service {
	return &Service{
		Store: store,
		Now:   func() time.Time { return day0 },
		HTTP: &HTTPProvider{
			Client: &http.Client{Transport: rewriteHost{stub.server.URL}},
		},
	}
}

// TestPullAllPullsEveryActiveSource is the base case: a scheduled run reaches all
// of them.
func TestPullAllPullsEveryActiveSource(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_a", 10000))
	stub.answer("tok_b", statementBody("tran_b", 2500))

	pullSource(t, store, "src_a", "A", "tok_a", true)
	pullSource(t, store, "src_b", "B", "tok_b", true)

	svc := pullService(store, stub)
	report, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}

	if report.Attempted != 2 || report.Pulled != 2 {
		t.Fatalf("attempted/pulled = %d/%d, want 2/2", report.Attempted, report.Pulled)
	}
	if report.Records != 2 {
		t.Fatalf("records = %d, want 2", report.Records)
	}
	if len(report.Failed) != 0 {
		t.Fatalf("failures: %v", report.Failed)
	}
	if stub.calls["tok_a"] != 1 || stub.calls["tok_b"] != 1 {
		t.Fatalf("calls = %d/%d, want one each", stub.calls["tok_a"], stub.calls["tok_b"])
	}
}

// TestPullAllKeepsGoingWhenOneSourceFails is the property that decides whether an
// expired token stops a client's entire reconciliation. It must not: the other
// sources still get pulled and the failure is named.
func TestPullAllKeepsGoingWhenOneSourceFails(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_ok", statementBody("tran_ok", 5000))
	stub.reject("tok_broken", http.StatusUnauthorized)

	pullSource(t, store, "src_broken", "Quebrada", "tok_broken", true)
	pullSource(t, store, "src_ok", "Saudável", "tok_ok", true)

	svc := pullService(store, stub)
	report, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		// The run itself succeeded; one source did not. That distinction is the
		// point of returning a report instead of an error.
		t.Fatalf("a single failing source must not fail the run: %v", err)
	}

	if report.Attempted != 2 {
		t.Fatalf("attempted = %d, want 2", report.Attempted)
	}
	if report.Pulled != 1 {
		t.Fatalf("pulled = %d, want 1", report.Pulled)
	}
	if len(report.Failed) != 1 {
		t.Fatalf("failures = %v, want exactly one", report.Failed)
	}
	if report.Failed[0].SourceID != "src_broken" {
		t.Fatalf("failure names %q, want src_broken", report.Failed[0].SourceID)
	}
	if !strings.Contains(report.Failed[0].Error, "credential") &&
		!strings.Contains(report.Failed[0].Error, "Token") {
		t.Fatalf("failure reason = %q, want the provider's reason", report.Failed[0].Error)
	}
	// The healthy one was still pulled.
	if stub.calls["tok_ok"] != 1 {
		t.Fatalf("the healthy source was not pulled: %d calls", stub.calls["tok_ok"])
	}
	if report.Records != 1 {
		t.Fatalf("records = %d, want the healthy source's one record", report.Records)
	}
}

// TestPullAllSkipsNonPullableKinds checks that upload and push are left alone: they
// are initiated by the other side, and a scheduler that "pulled" them would either
// do nothing or invent a request.
func TestPullAllSkipsNonPullableKinds(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	if err := store.SaveSource(ctx, &Source{
		ID: "src_upload", Name: "Upload", Kind: KindFile,
		Currency: "BRL", Precision: 100, Active: true,
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.SaveSource(ctx, &Source{
		ID: "src_push", Name: "Push", Kind: KindPush,
		Currency: "BRL", Precision: 100, Active: true,
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	report, err := svc.PullAll(ctx, nil)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Attempted != 0 {
		t.Fatalf("attempted = %d, want 0", report.Attempted)
	}
	if !report.Empty() {
		t.Fatalf("a run with nothing to do must report empty")
	}
	if got := report.Summary(); !strings.Contains(got, "no pull sources") {
		t.Fatalf("summary = %q", got)
	}
}

// TestPullAllIgnoresInactiveSources checks that switching a source off stops the
// schedule, which is what an operator expects from "active: false".
func TestPullAllIgnoresInactiveSources(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_off", statementBody("tran_x", 100))
	pullSource(t, store, "src_off", "Desligada", "tok_off", false)

	svc := pullService(store, stub)
	report, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Attempted != 0 {
		t.Fatalf("attempted = %d, want 0", report.Attempted)
	}
	if stub.calls["tok_off"] != 0 {
		t.Fatalf("an inactive source was fetched %d times", stub.calls["tok_off"])
	}
}

// TestPullAllIsIdempotentAcrossRuns is the property that makes a daily schedule
// safe: running twice over the same window stores the records once.
func TestPullAllIsIdempotentAcrossRuns(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_same", 10000))
	pullSource(t, store, "src_a", "A", "tok_a", true)

	svc := pullService(store, stub)

	first, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		t.Fatalf("first pull: %v", err)
	}
	if first.Records != 1 || first.Skipped != 0 {
		t.Fatalf("first = %+v, want 1 stored and 0 skipped", first)
	}

	second, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		t.Fatalf("second pull: %v", err)
	}
	if second.Records != 0 {
		t.Fatalf("second stored %d records; the same statement doubled", second.Records)
	}
	if second.Skipped != 1 {
		t.Fatalf("second skipped = %d, want 1", second.Skipped)
	}
}

// TestPullAllMatchesAfterPulling covers the second half of the flow: the client
// gets a list of pairs, not just imported rows.
func TestPullAllMatchesAfterPulling(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_m", 10000))
	pullSource(t, store, "src_a", "A", "tok_a", true)

	// The ledger holds the matching transaction.
	pool := fixedCandidates{list: []*Candidate{{
		ID:         "txn_1",
		Amount:     mustMoney("100.00"),
		Currency:   "BRL",
		OccurredAt: time.Date(2026, 9, 29, 14, 32, 10, 0, time.UTC),
		Reference:  "DOC-1",
	}}}

	svc := pullService(store, stub)
	report, err := svc.PullAll(context.Background(), pool)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Matched != 1 {
		t.Fatalf("matched = %d, want one run: %+v", report.Matched, report)
	}

	runs, err := store.Runs(context.Background(), "src_a", "", 0, 0)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want one stored run", len(runs))
	}
	if runs[0].Status != RunCompleted {
		t.Fatalf("run status = %q, want completed", runs[0].Status)
	}
}

// TestPullAllWithoutLedgerStillPulls keeps a deployment without a ledger usable:
// the records arrive, matching is simply not attempted.
func TestPullAllWithoutLedgerStillPulls(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_n", 100))
	pullSource(t, store, "src_a", "A", "tok_a", true)

	svc := pullService(store, stub)
	report, err := svc.PullAll(context.Background(), nil)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Pulled != 1 || report.Matched != 0 {
		t.Fatalf("report = %+v, want pulled 1 and no match", report)
	}
}

// TestPullAllReportsMatchingFailureSeparately keeps the two failure modes apart:
// "imported 1 record, then matching failed" is a different fact from "the pull
// failed", and the records are still stored.
func TestPullAllReportsMatchingFailureSeparately(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_a", statementBody("tran_p", 100))
	pullSource(t, store, "src_a", "A", "tok_a", true)

	svc := pullService(store, stub)
	report, err := svc.PullAll(context.Background(), failingCandidates{})
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if report.Pulled != 1 {
		t.Fatalf("pulled = %d, the records were stored", report.Pulled)
	}
	if report.Matched != 0 {
		t.Fatalf("matched = %d, want 0", report.Matched)
	}
	if len(report.Failed) != 1 || !strings.Contains(report.Failed[0].Error, "matching failed") {
		t.Fatalf("failures = %v, want one matching failure", report.Failed)
	}
}

// TestPullReportSummaryIsOneLine keeps a provider's paragraph out of the log.
func TestPullReportSummaryIsOneLine(t *testing.T) {
	r := &PullReport{
		Attempted: 2, Pulled: 1, Records: 10, Skipped: 2, Matched: 1,
		Failed: []PullFailure{{
			SourceID: "src_x", Name: "Quebrada",
			Error: "fetch: linha 1\nlinha 2\nlinha 3",
		}},
	}
	got := r.Summary()
	if strings.Contains(got, "\n") {
		t.Fatalf("summary spans lines: %q", got)
	}
	if !strings.Contains(got, "Quebrada") || !strings.Contains(got, "linha 1") {
		t.Fatalf("summary = %q, want the failing source and its reason", got)
	}
	if strings.Contains(got, "linha 2") {
		t.Fatalf("summary kept the rest of a multi-line error: %q", got)
	}
}

// fixedCandidates is a ledger view holding a known pool.
type fixedCandidates struct{ list []*Candidate }

func (f fixedCandidates) Candidates(context.Context, string, int, time.Time, time.Time) ([]*Candidate, error) {
	return f.list, nil
}

// failingCandidates is a ledger view that refuses, for the matching-failure path.
type failingCandidates struct{}

func (failingCandidates) Candidates(context.Context, string, int, time.Time, time.Time) ([]*Candidate, error) {
	return nil, fmt.Errorf("ledger is down")
}
