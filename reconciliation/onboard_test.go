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
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestConnectAbacatePayBuildsAWorkingSource is the happy path: one token in, a
// source with the provider's own shape and a first result out.
func TestConnectAbacatePayBuildsAWorkingSource(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_bom", statementBody("tran_a", 10000))
	svc := pullService(store, stub)

	src, notice, err := svc.ConnectAbacatePay(context.Background(), "tok_bom", "", nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	// The defaults are the provider's properties, not the client's choices.
	if src.Kind != KindAbacatePay {
		t.Fatalf("kind = %q", src.Kind)
	}
	if src.Currency != "BRL" || src.Precision != abacatePayPrecision {
		t.Fatalf("currency/precision = %s/%d, want BRL/100", src.Currency, src.Precision)
	}
	if src.Name != "AbacatePay" {
		t.Fatalf("name = %q, want the provider's own name by default", src.Name)
	}
	if !src.Active {
		t.Fatalf("a freshly connected source must be active")
	}
	if src.Config.Headers["Authorization"] != "Bearer tok_bom" {
		t.Fatalf("credential = %q", src.Config.Headers["Authorization"])
	}
	if src.Config.URL != "" || src.Config.RecordsPath != "" || len(src.Config.FieldMap) != 0 {
		t.Fatalf("onboarding must not set the fields the connector owns: %+v", src.Config)
	}

	// The source is stored and addressable.
	stored, err := store.Source(context.Background(), src.ID)
	if err != nil {
		t.Fatalf("stored source: %v", err)
	}
	if stored.ID != src.ID {
		t.Fatalf("stored %q, returned %q", stored.ID, src.ID)
	}

	// And the first pull already happened.
	if notice == nil {
		t.Fatalf("no notice")
	}
	if notice.Records != 1 {
		t.Fatalf("records = %d, want the one line", notice.Records)
	}
}

// TestConnectAbacatePayStoresNothingWhenTheTokenIsRejected is the property the
// whole order exists for. Saving first and pulling later would leave behind a
// source that fails every morning at 06:00, and the client would find out by
// noticing that nothing ever arrived.
func TestConnectAbacatePayStoresNothingWhenTheTokenIsRejected(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.reject("tok_ruim", http.StatusUnauthorized)
	svc := pullService(store, stub)

	_, _, err := svc.ConnectAbacatePay(context.Background(), "tok_ruim", "", nil)
	if err == nil {
		t.Fatalf("a rejected token must fail the onboarding")
	}
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("err = %v, want ErrProviderRejected", err)
	}
	// The message must talk about the credential, not about an approver: sharing a
	// sentinel with the adjustment authorisation sent the client looking in the
	// wrong system.
	if strings.Contains(err.Error(), "approver") {
		t.Fatalf("err = %v, that message is about approving an adjustment", err)
	}

	sources, lerr := store.Sources(context.Background(), false, 0, 0)
	if lerr != nil {
		t.Fatalf("list: %v", lerr)
	}
	if len(sources) != 0 {
		t.Fatalf("sources = %d, a failed connection must leave nothing behind", len(sources))
	}
}

// TestConnectAbacatePayRejectsAnEmptyToken keeps the validation honest before any
// network call.
func TestConnectAbacatePayRejectsAnEmptyToken(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	svc := pullService(store, stub)

	for _, token := range []string{"", "   ", "\t\n"} {
		if _, _, err := svc.ConnectAbacatePay(context.Background(), token, "", nil); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("token %q: err = %v, want ErrInvalidSource", token, err)
		}
	}
	if len(stub.calls) != 0 {
		t.Fatalf("an empty token reached the network: %v", stub.calls)
	}
}

// TestConnectAbacatePayTrimsThePastedToken covers the mistake that costs the most
// support time: a key copied with a scheme prefix or a trailing newline produces a
// 401 that reads like a wrong key.
func TestConnectAbacatePayTrimsThePastedToken(t *testing.T) {
	for _, pasted := range []string{
		"  tok_bom  ",
		"Bearer tok_bom",
		"bearer tok_bom\n",
		" Bearer  tok_bom ",
	} {
		store := NewMemoryStore()
		stub := newPullStub(t)
		stub.answer("tok_bom", statementBody("tran_a", 100))
		svc := pullService(store, stub)

		src, _, err := svc.ConnectAbacatePay(context.Background(), pasted, "", nil)
		if err != nil {
			t.Fatalf("pasted %q: %v", pasted, err)
		}
		if got := src.Config.Headers["Authorization"]; got != "Bearer tok_bom" {
			t.Fatalf("pasted %q stored %q, want exactly one Bearer prefix", pasted, got)
		}
	}
}

// TestConnectAbacatePayMatchesWhenALedgerIsAvailable checks the second half of the
// answer: the client sees pairs, not just imported rows.
func TestConnectAbacatePayMatchesWhenALedgerIsAvailable(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_bom", statementBody("tran_a", 10000))
	svc := pullService(store, stub)

	pool := fixedCandidates{list: []*Candidate{{
		ID:         "txn_1",
		Amount:     mustMoney("100.00"),
		Currency:   "BRL",
		OccurredAt: time.Date(2026, 9, 29, 14, 32, 10, 0, time.UTC),
		Reference:  "bill_ref",
	}}}

	_, notice, err := svc.ConnectAbacatePay(context.Background(), "tok_bom", "", pool)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if notice.Matched != 1 {
		t.Fatalf("matched = %d, want the pair", notice.Matched)
	}
	if notice.RunID == "" {
		t.Fatalf("notice has no run id, so the client cannot go and look")
	}
}

// TestConnectAbacatePayWithoutLedgerStillConnects keeps a deployment without a
// ledger usable: the records arrive, matching is simply not attempted.
func TestConnectAbacatePayWithoutLedgerStillConnects(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_bom", statementBody("tran_a", 100))
	svc := pullService(store, stub)

	src, notice, err := svc.ConnectAbacatePay(context.Background(), "tok_bom", "", nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if src == nil || notice == nil {
		t.Fatalf("src/notice = %v/%v", src, notice)
	}
	if notice.Records != 1 || notice.Matched != 0 {
		t.Fatalf("notice = %+v, want the record imported and no match", notice)
	}
	if notice.NeedsAttention() {
		t.Fatalf("nothing was matched against anything, so nothing needs attention")
	}
}

// TestConnectAbacatePayKeepsACustomName checks the only optional field.
func TestConnectAbacatePayKeepsACustomName(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.answer("tok_bom", statementBody("tran_a", 100))
	svc := pullService(store, stub)

	src, _, err := svc.ConnectAbacatePay(context.Background(), "tok_bom", "  Loja Centro  ", nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if src.Name != "Loja Centro" {
		t.Fatalf("name = %q, want it trimmed", src.Name)
	}
}

// TestConnectAbacatePayReportsAnUnreachableProviderSeparately makes sure a network
// failure is not dressed up as a bad token: one sends the client to their dashboard,
// the other to their network.
func TestConnectAbacatePayReportsAnUnreachableProviderSeparately(t *testing.T) {
	store := NewMemoryStore()
	stub := newPullStub(t)
	stub.reject("tok_bom", http.StatusInternalServerError)
	svc := pullService(store, stub)

	_, _, err := svc.ConnectAbacatePay(context.Background(), "tok_bom", "", nil)
	if err == nil {
		t.Fatalf("a 500 must fail the onboarding")
	}
	if errors.Is(err, ErrProviderRejected) {
		t.Fatalf("err = %v, a 500 is not a rejected credential", err)
	}
	if !errors.Is(err, ErrProviderUnreachable) {
		t.Fatalf("err = %v, want ErrProviderUnreachable", err)
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v, want the status so the client can report it", err)
	}
}
