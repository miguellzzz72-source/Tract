/*
Copyright 2024 Tract Finance Authors.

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
	"strings"
	"testing"
	"time"
)

// ledgerCSV is an ERP export in the canonical shape.
const ledgerCSV = `external_id,amount,date,reference,description
led-1,100.00,2026-01-05,DOC-1,Venda PIX
led-2,-42.42,2026-01-06,DOC-3,Taxa avulsa
`

// importOptions is the ordinary import: BRL, cents.
func importOptions() ImportOptions {
	return ImportOptions{Currency: "BRL", Precision: 100, Label: "erp-omie"}
}

// TestImportLedgerEntriesStoresTheEntries is the base case.
func TestImportLedgerEntriesStoresTheEntries(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	res, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(ledgerCSV), "csv", importOptions())
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Imported != 2 || res.Skipped != 0 {
		t.Fatalf("imported/skipped = %d/%d, want 2/0", res.Imported, res.Skipped)
	}
	if res.Currency != "BRL" || res.Precision != 100 {
		t.Fatalf("result = %+v, want the units echoed back", res)
	}
	if len(res.Rejected) != 0 {
		t.Fatalf("rejected: %v", res.Rejected)
	}
}

// TestImportLedgerEntriesIsIdempotent is the property that makes a monthly import
// safe: an export usually covers the month and a bit of the one before, and
// re-importing it must not double the ledger.
func TestImportLedgerEntriesIsIdempotent(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	if _, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(ledgerCSV), "csv", importOptions()); err != nil {
		t.Fatalf("first: %v", err)
	}

	second, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(ledgerCSV), "csv", importOptions())
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second.Imported != 0 {
		t.Fatalf("imported = %d on a re-import; the ledger doubled", second.Imported)
	}
	if second.Skipped != 2 {
		t.Fatalf("skipped = %d, want 2", second.Skipped)
	}
}

// TestImportLedgerEntriesDerivesAnIDWhenTheFileHasNone covers the ERP that exports
// without a transaction id: a derived, deterministic id keeps the import
// idempotent, which a random one would not.
func TestImportLedgerEntriesDerivesAnIDWhenTheFileHasNone(t *testing.T) {
	const noIDs = `amount,date,reference,description
100.00,2026-01-05,DOC-1,Venda PIX
-42.42,2026-01-06,DOC-3,Taxa avulsa
`
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	first, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(noIDs), "csv", importOptions())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Imported != 2 {
		t.Fatalf("imported = %d, want 2", first.Imported)
	}

	second, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(noIDs), "csv", importOptions())
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second.Imported != 0 {
		t.Fatalf("imported = %d on a re-import without ids; the ledger doubled", second.Imported)
	}
}

// TestImportLedgerEntriesRequiresTheUnits refuses to guess: a ledger imported at
// the wrong precision is off by a hundred on every row, and it looks like a
// systematic divergence rather than a unit mistake.
func TestImportLedgerEntriesRequiresTheUnits(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	for name, opts := range map[string]ImportOptions{
		"sem moeda":     {Precision: 100},
		"sem precisão":  {Currency: "BRL"},
		"precisão zero": {Currency: "BRL", Precision: 0},
	} {
		if _, err := svc.ImportLedgerEntries(context.Background(),
			strings.NewReader(ledgerCSV), "csv", opts); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("%s: err = %v, want ErrInvalidSource", name, err)
		}
	}
}

// TestImportLedgerEntriesMapsTheFilesOwnColumns covers the ERP whose export does
// not use any of the known aliases.
func TestImportLedgerEntriesMapsTheFilesOwnColumns(t *testing.T) {
	const ownColumns = `NSU;Valor (R$);Data da venda;Histórico
8881;1.234,56;05/01/2026;Recebimento
`
	opts := importOptions()
	opts.AmountFormat = "br"
	opts.FieldMap = map[string]string{
		"external_id": "NSU",
		"amount":      "Valor (R$)",
		"date":        "Data da venda",
		"description": "Histórico",
	}

	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	res, err := svc.ImportLedgerEntries(context.Background(), strings.NewReader(ownColumns), "csv", opts)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Imported != 1 {
		t.Fatalf("imported = %d, want 1 — rejected: %v", res.Imported, res.Rejected)
	}

	got, err := store.CandidatesInWindow(context.Background(), "BRL", 100,
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("candidates = %d", len(got))
	}
	if FormatAmount(got[0].Amount, 100) != "1234.56" {
		t.Fatalf("amount = %s, want 1234.56 (br format)", FormatAmount(got[0].Amount, 100))
	}
}

// TestERPCandidatesFiltersByCurrencyAndPrecision keeps a ledger in one unit from
// being compared against a statement in another.
func TestERPCandidatesFiltersByCurrencyAndPrecision(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	if _, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(ledgerCSV), "csv", importOptions()); err != nil {
		t.Fatalf("import: %v", err)
	}

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	erp := ERPCandidates{Store: store}

	got, err := erp.Candidates(context.Background(), "BRL", 100, from, to)
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("candidates = %d, want 2", len(got))
	}

	// A different unit must return nothing rather than everything.
	if other, _ := erp.Candidates(context.Background(), "BRL", 1000, from, to); len(other) != 0 {
		t.Fatalf("a different precision returned %d candidates", len(other))
	}
	if other, _ := erp.Candidates(context.Background(), "USD", 100, from, to); len(other) != 0 {
		t.Fatalf("a different currency returned %d candidates", len(other))
	}
}

// TestMatchAgainstImportedLedger is the whole point: a statement on one side and an
// imported ERP export on the other, producing a pair.
//
// It is the test that proves the two halves connect. Everything else tests one half.
func TestMatchAgainstImportedLedger(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	src := &Source{
		ID: "src_bank", Name: "Extrato", Kind: KindFile,
		Currency: "BRL", Precision: 100, Active: true,
	}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save source: %v", err)
	}

	const statement = `external_id,amount,date,reference,description
ext-1,100.00,2026-01-05,DOC-1,Venda PIX
`
	ing, err := svc.IngestFile(ctx, src, strings.NewReader(statement), "csv")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	// The ledger lives in the ERP, and only one of its two entries corresponds.
	const erp = `external_id,amount,date,reference,description
led-1,100.00,2026-01-05,DOC-1,Venda PIX
led-9,-77.77,2026-01-05,DOC-9,Despesa
`
	if _, err := svc.ImportLedgerEntries(ctx, strings.NewReader(erp), "csv", importOptions()); err != nil {
		t.Fatalf("import: %v", err)
	}

	run, err := svc.MatchRun(ctx, src, ing.ID, RunConfig{}, ERPCandidates{Store: store})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if run.Matched != 1 {
		t.Fatalf("matched = %d, want the pair — run: %+v", run.Matched, run)
	}

	// And the ERP entry with no statement line must be reported, not ignored: the
	// ledger says money moved and the bank never showed it.
	//
	// Same day on purpose: an orphan is a ledger entry inside the statement's own
	// period. One outside it is simply another month, and reporting those would
	// flag every entry the account ever had.
	exceptions, err := store.Exceptions(ctx, run.ID, "", "", 0, 0)
	if err != nil {
		t.Fatalf("exceptions: %v", err)
	}
	var orphans int
	for _, e := range exceptions {
		if e.Kind == ExcOrphanInLedger {
			orphans++
		}
	}
	if orphans != 1 {
		t.Fatalf("orphans = %d, want the led-9 entry reported", orphans)
	}
}

// TestPushLedgerEntriesStoresWhatTheErpSent is the real-time path: one entry, as it
// is booked.
func TestPushLedgerEntriesStoresWhatTheErpSent(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	res, err := svc.PushLedgerEntries(context.Background(), []LedgerEntryInput{{
		ExternalID:  "nf-8812",
		Amount:      "-42.42",
		OccurredAt:  time.Date(2026, 1, 6, 10, 0, 0, 0, time.UTC),
		Reference:   "DOC-3",
		Description: "Taxa avulsa",
	}}, importOptions())
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if res.Imported != 1 || len(res.Rejected) != 0 {
		t.Fatalf("result = %+v", res)
	}

	got, err := store.CandidatesInWindow(context.Background(), "BRL", 100,
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("candidates = %d", len(got))
	}
	// The sign is the direction for a ledger entry, and it must survive the parse.
	if FormatAmount(got[0].Amount, 100) != "-42.42" {
		t.Fatalf("amount = %s, want -42.42", FormatAmount(got[0].Amount, 100))
	}
}

// TestPushLedgerEntriesIsIdempotent is what lets an ERP retry a push without
// doubling the ledger — a network timeout is not a reason to book an entry twice.
func TestPushLedgerEntriesIsIdempotent(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	entry := LedgerEntryInput{
		ExternalID: "nf-1", Amount: "100.00",
		OccurredAt: time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
	}

	first, err := svc.PushLedgerEntries(context.Background(), []LedgerEntryInput{entry}, importOptions())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Imported != 1 {
		t.Fatalf("imported = %d", first.Imported)
	}

	second, err := svc.PushLedgerEntries(context.Background(), []LedgerEntryInput{entry}, importOptions())
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second.Imported != 0 || second.Skipped != 1 {
		t.Fatalf("second = %+v, want nothing new and one already known", second)
	}
}

// TestPushLedgerEntriesRequiresAnIdentity refuses an entry it could not deduplicate.
//
// Deriving an id from the fields would merge two identical charges booked the same
// day, and the client would see one entry where it sent two — a silent loss, which
// is the worst failure mode for a ledger.
func TestPushLedgerEntriesRequiresAnIdentity(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	res, err := svc.PushLedgerEntries(context.Background(), []LedgerEntryInput{{
		Amount:     "100.00",
		OccurredAt: time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
	}}, importOptions())
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if res.Imported != 0 {
		t.Fatalf("imported = %d, want the entry refused", res.Imported)
	}
	if len(res.Rejected) != 1 || !strings.Contains(res.Rejected[0], "external_id") {
		t.Fatalf("rejected = %v", res.Rejected)
	}
}

// TestPushLedgerEntriesRejectsACurrencyMix keeps one push from importing rows the
// matcher will never look at, because it queries a single currency per run.
func TestPushLedgerEntriesRejectsACurrencyMix(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	res, err := svc.PushLedgerEntries(context.Background(), []LedgerEntryInput{{
		ExternalID: "nf-usd", Amount: "100.00", Currency: "USD",
		OccurredAt: time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
	}}, importOptions())
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if res.Imported != 0 || len(res.Rejected) != 1 {
		t.Fatalf("result = %+v, want the USD entry refused", res)
	}
}
