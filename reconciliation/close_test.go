package reconciliation

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"
)

// closeSource is a usable source for close tests.
func closeSource() *Source {
	return &Source{
		ID:        "src_test",
		Name:      "Banco",
		Kind:      KindFile,
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
	}
}

// closeRun is a completed run of that source.
func closeRun() *Run {
	return &Run{
		ID:       "run_test",
		SourceID: "src_test",
		Status:   RunCompleted,
	}
}

// closeRecord is one statement line.
func closeRecord(id, external string, amount string) *Record {
	return &Record{
		ID:         id,
		IngestID:   "ing_1",
		SourceID:   "src_test",
		ExternalID: external,
		Amount:     mustMoney(amount),
		Precision:  100,
		Currency:   "BRL",
		OccurredAt: midnight,
	}
}

// closePair is a matched pair with a stated difference.
func closePair(id, recordID, external, status string, diff *big.Int) *StoredPair {
	return &StoredPair{
		ID:         id,
		RunID:      "run_test",
		SourceID:   "src_test",
		RecordID:   recordID,
		ExternalID: external,
		Status:     status,
		AmountDiff: diff,
	}
}

// TestComputeCloseRefusesWithoutSignature covers the rule that makes a close a
// record rather than a recomputation: somebody has to sign it.
func TestComputeCloseRefusesWithoutSignature(t *testing.T) {
	_, err := ComputeClose(CloseInput{
		Run: closeRun(),
		Now: day0,
	})
	if !errors.Is(err, ErrMissingActor) {
		t.Fatalf("err = %v, want ErrMissingActor", err)
	}

	// Whitespace is not a name.
	_, err = ComputeClose(CloseInput{Run: closeRun(), ClosedBy: "   ", Now: day0})
	if !errors.Is(err, ErrMissingActor) {
		t.Fatalf("blank signer: err = %v, want ErrMissingActor", err)
	}
}

// TestComputeCloseClosesAnEmptyStatement covers an account with no movement.
// The period cannot come from records that do not exist, so it comes from the
// run's own day — and the close is still allowed, because refusing would make a
// quiet month unclosable.
func TestComputeCloseClosesAnEmptyStatement(t *testing.T) {
	run := closeRun()
	run.CreatedAt = day0

	c, err := ComputeClose(CloseInput{
		Run:      run,
		Source:   closeSource(),
		ClosedBy: "ana",
		Now:      day0,
	})
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if !c.PeriodStart.Equal(midnight) {
		t.Fatalf("period start = %s, want %s", c.PeriodStart, midnight)
	}
	if want := midnight.Add(24*time.Hour - time.Nanosecond); !c.PeriodEnd.Equal(want) {
		t.Fatalf("period end = %s, want %s", c.PeriodEnd, want)
	}
	if c.StatementTotal.Sign() != 0 || c.Residual.Sign() != 0 {
		t.Fatalf("an empty statement must close to zero, got %s",
			FormatAmount(c.StatementTotal, 100))
	}
}

// TestComputeCloseRefusesUnfinishedRun checks that a close cannot be taken of a
// run that is still working: its pairs are half-written and its counts would be
// a snapshot of a moment that never existed.
func TestComputeCloseRefusesUnfinishedRun(t *testing.T) {
	run := closeRun()
	run.Status = RunRunning

	_, err := ComputeClose(CloseInput{Run: run, ClosedBy: "ana", Now: day0})
	if !errors.Is(err, ErrCloseBlocked) {
		t.Fatalf("err = %v, want ErrCloseBlocked", err)
	}
	if !strings.Contains(err.Error(), RunRunning) {
		t.Fatalf("message %q does not name the run's state", err)
	}
}

// TestComputeCloseRefusesOpenHighSeverity is the central refusal: a 999.00 line
// nobody looked at must not be signed off, and the error has to name it so the
// closer knows what to do next.
func TestComputeCloseRefusesOpenHighSeverity(t *testing.T) {
	exc := finding(ExcOrphanInLedger, "-999.00")
	exc.ID = "exc_high"
	exc.Severity = SeverityHigh

	_, err := ComputeClose(CloseInput{
		Run:        closeRun(),
		Exceptions: []*Exception{exc},
		ClosedBy:   "ana",
		Now:        day0,
	})
	if !errors.Is(err, ErrCloseBlocked) {
		t.Fatalf("err = %v, want ErrCloseBlocked", err)
	}
	if !strings.Contains(err.Error(), "exc_high") {
		t.Fatalf("message %q does not name the open finding", err)
	}
	if !strings.Contains(err.Error(), ExcOrphanInLedger) {
		t.Fatalf("message %q does not name the kind", err)
	}
}

// TestComputeCloseAllowsOpenLowSeverity is the other half of the same rule. A
// close is not blocked by every loose end, only by the ones nobody could defend
// signing over. The low one stays on the record by identifier.
func TestComputeCloseAllowsOpenLowSeverity(t *testing.T) {
	low := finding(ExcDateMismatch, "0.00")
	low.ID = "exc_low"
	low.Severity = SeverityLow
	medium := finding(ExcAmountMismatch, "10.00")
	medium.ID = "exc_medium"
	medium.Severity = SeverityMedium
	// A high finding that has been resolved is not open, so it does not block.
	high := finding(ExcOrphanInLedger, "-999.00")
	high.ID = "exc_high"
	high.Severity = SeverityHigh
	high.Status = ExcResolved

	c, err := ComputeClose(CloseInput{
		Run:        closeRun(),
		Exceptions: []*Exception{low, medium, high},
		ClosedBy:   "ana",
		Now:        day0,
	})
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if c.ExceptionsTotal != 3 || c.ExceptionsOpen != 2 {
		t.Fatalf("total/open = %d/%d, want 3/2", c.ExceptionsTotal, c.ExceptionsOpen)
	}
	if c.ExceptionsHigh != 1 || c.ExceptionsMedium != 1 || c.ExceptionsLow != 1 {
		t.Fatalf("severity counts = %d/%d/%d, want 1/1/1",
			c.ExceptionsHigh, c.ExceptionsMedium, c.ExceptionsLow)
	}
	want := []string{"exc_low", "exc_medium"}
	if len(c.OpenExceptionIDs) != 2 || c.OpenExceptionIDs[0] != want[0] || c.OpenExceptionIDs[1] != want[1] {
		t.Fatalf("open ids = %v, want %v", c.OpenExceptionIDs, want)
	}
}

// TestComputeCloseRefusesUnjudgedPair covers the second blocker: a pair the
// matcher proposed and nobody accepted or refused is an open question, and a
// close that answers it by assumption is not a reconciliation.
func TestComputeCloseRefusesUnjudgedPair(t *testing.T) {
	for _, status := range []string{PairReview, PairAmbiguous} {
		t.Run(status, func(t *testing.T) {
			p := closePair("pair_1", "rec_1", "DOC-1", status, nil)
			_, err := ComputeClose(CloseInput{
				Run:      closeRun(),
				Records:  []*Record{closeRecord("rec_1", "DOC-1", "100.00")},
				Pairs:    []*StoredPair{p},
				ClosedBy: "ana",
				Now:      day0,
			})
			if !errors.Is(err, ErrCloseBlocked) {
				t.Fatalf("err = %v, want ErrCloseBlocked", err)
			}
			if !strings.Contains(err.Error(), "pair_1") {
				t.Fatalf("message %q does not name the unjudged pair", err)
			}
		})
	}
}

// TestComputeCloseRecordsTheArithmetic checks the numbers themselves. Statement
// 1000.00 against a ledger of 950.00 is a 50.00 difference; an approved
// adjustment of 50.00 against the ledger closes it, so the residual is zero.
func TestComputeCloseRecordsTheArithmetic(t *testing.T) {
	rec := closeRecord("rec_1", "DOC-1", "1000.00")
	// The pair records external − internal, so a difference of 50.00 means the
	// ledger holds 950.00.
	p := closePair("pair_1", "rec_1", "DOC-1", PairConfirmed, mustMoney("50.00"))

	draft := &AdjustmentDraft{
		ID:        "adj_1",
		RunID:     "run_test",
		Status:    AdjApproved,
		Precision: 100,
		// The ledger side is 950.00 short, so it receives +50.00.
		Lines: []AdjustmentLine{{Account: "1.1.1 Banco", Amount: mustMoney("50.00")}},
	}

	c, err := ComputeClose(CloseInput{
		Run:         closeRun(),
		Source:      closeSource(),
		Records:     []*Record{rec},
		Pairs:       []*StoredPair{p},
		Adjustments: []*AdjustmentDraft{draft},
		ClosedBy:    "ana",
		Now:         day0,
	})
	if err != nil {
		t.Fatalf("close: %v", err)
	}

	for _, tc := range []struct {
		name string
		got  *big.Int
		want string
	}{
		{"statement", c.StatementTotal, "1000.00"},
		{"ledger", c.LedgerTotal, "950.00"},
		{"difference", c.Difference, "50.00"},
		{"adjustment", c.AdjustmentTotal, "50.00"},
		{"residual", c.Residual, "0.00"},
	} {
		if got := FormatAmount(tc.got, 100); got != tc.want {
			t.Fatalf("%s = %s, want %s", tc.name, got, tc.want)
		}
	}
	if c.AdjustmentsApproved != 1 {
		t.Fatalf("approved = %d, want 1", c.AdjustmentsApproved)
	}
	if len(c.ApprovedAdjustmentIDs) != 1 || c.ApprovedAdjustmentIDs[0] != "adj_1" {
		t.Fatalf("approved ids = %v, want [adj_1]", c.ApprovedAdjustmentIDs)
	}
	if c.Matched != 1 {
		t.Fatalf("matched = %d, want 1", c.Matched)
	}
}

// TestComputeCloseNeedsNoteForResidual covers the sentence requirement: closing
// over money nobody explained is allowed, but not silently.
func TestComputeCloseNeedsNoteForResidual(t *testing.T) {
	rec := closeRecord("rec_1", "DOC-1", "1000.00")
	p := closePair("pair_1", "rec_1", "DOC-1", PairMatched, mustMoney("41.20"))

	in := CloseInput{
		Run:      closeRun(),
		Source:   closeSource(),
		Records:  []*Record{rec},
		Pairs:    []*StoredPair{p},
		ClosedBy: "ana",
		Now:      day0,
	}

	_, err := ComputeClose(in)
	if !errors.Is(err, ErrCloseNeedsNote) {
		t.Fatalf("err = %v, want ErrCloseNeedsNote", err)
	}
	// The message has to state the amount and all three inputs, or the person
	// writing the note has to go and recompute them.
	for _, want := range []string{"41.20", "1000.00", "958.80", "0.00"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("message %q does not mention %s", err, want)
		}
	}

	in.Note = "  tarifa de R$ 41,20 lancada em janeiro  "
	c, err := ComputeClose(in)
	if err != nil {
		t.Fatalf("close with note: %v", err)
	}
	if c.Note != "tarifa de R$ 41,20 lancada em janeiro" {
		t.Fatalf("note = %q, want it trimmed", c.Note)
	}
	if c.Residual.Sign() == 0 {
		t.Fatalf("residual = %s, want non-zero", FormatAmount(c.Residual, 100))
	}
}

// TestComputeCloseCountsEveryStatus checks the tallies, including the awkward
// one: a rejected pair is neither matched nor unmatched, it is work still to do.
func TestComputeCloseCountsEveryStatus(t *testing.T) {
	records := []*Record{
		closeRecord("rec_1", "D1", "100.00"),
		closeRecord("rec_2", "D2", "200.00"),
		closeRecord("rec_3", "D3", "300.00"),
	}
	pairs := []*StoredPair{
		closePair("p1", "rec_1", "D1", PairConfirmed, nil),
		closePair("p2", "rec_2", "D2", PairMatched, nil),
		closePair("p3", "rec_3", "D3", PairRejected, nil),
	}
	c, err := ComputeClose(CloseInput{
		Run:      closeRun(),
		Source:   closeSource(),
		Records:  records,
		Pairs:    pairs,
		ClosedBy: "ana",
		// The rejected pair leaves its statement line unaccounted, so the
		// arithmetic genuinely does not balance and a sentence is required.
		Note: "DOC-3 foi recusado: pagamento duplicado no extrato",
		Now:  day0,
	})
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if c.Matched != 2 || c.Review != 1 || c.Ambiguous != 0 || c.Unmatched != 0 {
		t.Fatalf("counts = %+v, want matched 2 review 1", c)
	}
	// Only the auto-matched pair is automatic; the human-confirmed one is
	// matched but must not inflate the automatic match rate.
	if c.AutoMatched != 1 {
		t.Fatalf("auto matched = %d, want 1 (confirmed pair is not automatic)", c.AutoMatched)
	}
	// A rejected pair contributes nothing to the ledger total: the proposal was
	// refused, so the ledger side of it is not evidence of anything.
	if got := FormatAmount(c.LedgerTotal, 100); got != "300.00" {
		t.Fatalf("ledger total = %s, want 300.00 (rejected pair excluded)", got)
	}
}

// TestComputeCloseIsDeterministic guards the property that makes a close
// checkable: two people computing the same close see the same numbers.
func TestComputeCloseIsDeterministic(t *testing.T) {
	in := CloseInput{
		Run:     closeRun(),
		Source:  closeSource(),
		Records: []*Record{closeRecord("rec_1", "D1", "1234.56")},
		Pairs: []*StoredPair{
			closePair("p1", "rec_1", "D1", PairConfirmed, mustMoney("0.01")),
		},
		ClosedBy: "ana",
		Note:     "um centavo de arredondamento do provedor",
		Now:      day0,
	}

	first, err := ComputeClose(in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := ComputeClose(in)
	if err != nil {
		t.Fatalf("second: %v", err)
	}

	// The identifiers differ on purpose — each attempt is its own record — but
	// every number must be identical.
	if first.ID == second.ID {
		t.Fatalf("both closes share id %s; a retry must not reuse one", first.ID)
	}
	if first.Difference.Cmp(second.Difference) != 0 || first.Residual.Cmp(second.Residual) != 0 {
		t.Fatalf("arithmetic differs between runs")
	}
	if first.ClosedAt != second.ClosedAt {
		t.Fatalf("closed_at differs: %s vs %s", first.ClosedAt, second.ClosedAt)
	}
}

// TestLedgerDeltaReadsTheLedgerSide pins the rule that replaced positional
// trust: the delta is found by account, so the arithmetic of a close does not
// depend on the order two lines were serialised in.
func TestLedgerDeltaReadsTheLedgerSide(t *testing.T) {
	d := &AdjustmentDraft{
		Precision:     100,
		LedgerAccount: "1.1.1 Banco",
		Lines: []AdjustmentLine{
			{Account: "1.1.1 Banco", Amount: mustMoney("-999.00")},
			{Account: "3.1 Receita", Amount: mustMoney("999.00")},
		},
	}
	if got := FormatAmount(d.LedgerDelta(), 100); got != "-999.00" {
		t.Fatalf("delta = %s, want -999.00", got)
	}
	if (&AdjustmentDraft{}).LedgerDelta() != nil {
		t.Fatalf("an empty entry must have no delta")
	}
	var nilDraft *AdjustmentDraft
	if nilDraft.LedgerDelta() != nil {
		t.Fatalf("a nil entry must have no delta")
	}
}

// TestLedgerDeltaFindsTheAccountNotThePosition is the defect this was written
// for. The same entry, with its lines in the opposite order, must produce the
// same number — otherwise a signed close would report a residual that depends on
// an array index.
func TestLedgerDeltaFindsTheAccountNotThePosition(t *testing.T) {
	normal := &AdjustmentDraft{
		Precision:     100,
		LedgerAccount: "1.1.1 Banco",
		Lines: []AdjustmentLine{
			{Account: "1.1.1 Banco", Amount: mustMoney("-999.00")},
			{Account: "3.1 Receita", Amount: mustMoney("999.00")},
		},
	}
	reversed := &AdjustmentDraft{
		Precision:     100,
		LedgerAccount: "1.1.1 Banco",
		Lines: []AdjustmentLine{
			{Account: "3.1 Receita", Amount: mustMoney("999.00")},
			{Account: "1.1.1 Banco", Amount: mustMoney("-999.00")},
		},
	}

	got, want := reversed.LedgerDelta(), normal.LedgerDelta()
	if got == nil || want == nil {
		t.Fatalf("delta missing: reversed %v, normal %v", got, want)
	}
	if got.Cmp(want) != 0 {
		t.Fatalf("reversed delta = %s, normal = %s: the sign of the correction depends on line order",
			FormatAmount(got, 100), FormatAmount(want, 100))
	}
	if FormatAmount(got, 100) != "-999.00" {
		t.Fatalf("delta = %s, want -999.00 (the bank side)", FormatAmount(got, 100))
	}
}

// TestLedgerDeltaReportsNothingWhenTheAccountIsMissing refuses to guess. An
// entry that names an account no line uses is a row that does not say what it
// does, and the answer is nil, not "the first one".
func TestLedgerDeltaReportsNothingWhenTheAccountIsMissing(t *testing.T) {
	d := &AdjustmentDraft{
		Precision:     100,
		LedgerAccount: "9.9 Conta inexistente",
		Lines: []AdjustmentLine{
			{Account: "1.1.1 Banco", Amount: mustMoney("-10.00")},
			{Account: "3.1 Receita", Amount: mustMoney("10.00")},
		},
	}
	if got := d.LedgerDelta(); got != nil {
		t.Fatalf("delta = %s, want nil: guessing the first line would be inventing a number",
			FormatAmount(got, 100))
	}
}

// TestComputeCloseRefusesAdjustmentWithoutLedgerSide checks the consequence: an
// approved entry whose ledger side cannot be identified blocks the close instead
// of contributing zero. A residual that is wrong and looks authoritative is the
// one failure a signed record must not have.
func TestComputeCloseRefusesAdjustmentWithoutLedgerSide(t *testing.T) {
	rec := closeRecord("rec_1", "DOC-1", "100.00")
	p := closePair("pair_1", "rec_1", "DOC-1", PairConfirmed, nil)
	broken := &AdjustmentDraft{
		ID:            "adj_broken",
		RunID:         "run_test",
		Status:        AdjApproved,
		Precision:     100,
		LedgerAccount: "9.9 Conta inexistente",
		Lines: []AdjustmentLine{
			{Account: "1.1.1 Banco", Amount: mustMoney("10.00")},
			{Account: "3.1 Receita", Amount: mustMoney("-10.00")},
		},
	}

	_, err := ComputeClose(CloseInput{
		Run:         closeRun(),
		Source:      closeSource(),
		Records:     []*Record{rec},
		Pairs:       []*StoredPair{p},
		Adjustments: []*AdjustmentDraft{broken},
		ClosedBy:    "ana",
		Now:         day0,
	})
	if !errors.Is(err, ErrCloseBlocked) {
		t.Fatalf("err = %v, want ErrCloseBlocked", err)
	}
	if !strings.Contains(err.Error(), "adj_broken") {
		t.Fatalf("message %q does not name the entry", err)
	}
}

// --- the store -------------------------------------------------------------

// TestCloseStoreRefusesSecondClose is the invariant the whole table exists for.
func TestCloseStoreRefusesSecondClose(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	first := mustClose(t)
	if err := store.CreateClose(ctx, first); err != nil {
		t.Fatalf("first close: %v", err)
	}

	second := mustClose(t)
	err := store.CreateClose(ctx, second)
	if !errors.Is(err, ErrAlreadyClosed) {
		t.Fatalf("second close: err = %v, want ErrAlreadyClosed", err)
	}
	// The refusal names the signature that already exists, so the caller can go
	// and read it rather than trying again.
	if !strings.Contains(err.Error(), first.ID) {
		t.Fatalf("message %q does not name the existing close", err)
	}
}

// TestCloseStoreReportsAbsenceAsNoClose checks that "not closed yet" is an
// answer the caller can branch on, not an error to be logged.
func TestCloseStoreReportsAbsenceAsNoClose(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if _, err := store.CloseForRun(ctx, "run_test"); !errors.Is(err, ErrNoClose) {
		t.Fatalf("err = %v, want ErrNoClose", err)
	}
	if _, err := store.Close(ctx, "cls_missing"); !errors.Is(err, ErrNoClose) {
		t.Fatalf("err = %v, want ErrNoClose", err)
	}
}

// TestCloseStoreRejectsEditedArithmetic guards the definition of the residual.
// A row whose numbers do not follow from each other is refused rather than
// persisted as a record that does not add up.
func TestCloseStoreRejectsEditedArithmetic(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	c := mustClose(t)
	c.Residual = mustMoney("1.00") // difference − adjustments says otherwise
	if err := store.CreateClose(ctx, c); !errors.Is(err, ErrCloseBlocked) {
		t.Fatalf("err = %v, want ErrCloseBlocked", err)
	}
}

// TestCloseStoreRejectsUnsignedAndUndatedClose covers the remaining shape rules.
func TestCloseStoreRejectsUnsignedAndUndatedClose(t *testing.T) {
	ctx := context.Background()

	t.Run("no signer", func(t *testing.T) {
		c := mustClose(t)
		c.ClosedBy = " "
		if err := NewMemoryStore().CreateClose(ctx, c); !errors.Is(err, ErrMissingActor) {
			t.Fatalf("err = %v, want ErrMissingActor", err)
		}
	})

	t.Run("no date", func(t *testing.T) {
		c := mustClose(t)
		c.ClosedAt = time.Time{}
		if err := NewMemoryStore().CreateClose(ctx, c); !errors.Is(err, ErrCloseBlocked) {
			t.Fatalf("err = %v, want ErrCloseBlocked", err)
		}
	})

	t.Run("no run", func(t *testing.T) {
		c := mustClose(t)
		c.RunID = ""
		if err := NewMemoryStore().CreateClose(ctx, c); !errors.Is(err, ErrCloseBlocked) {
			t.Fatalf("err = %v, want ErrCloseBlocked", err)
		}
	})

	t.Run("not a close status", func(t *testing.T) {
		c := mustClose(t)
		c.Status = "pending"
		if err := NewMemoryStore().CreateClose(ctx, c); !errors.Is(err, ErrCloseBlocked) {
			t.Fatalf("err = %v, want ErrCloseBlocked", err)
		}
	})

	t.Run("unexplained residual without note", func(t *testing.T) {
		c := mustClose(t)
		c.Difference = mustMoney("41.20")
		c.Residual = mustMoney("41.20")
		if err := NewMemoryStore().CreateClose(ctx, c); !errors.Is(err, ErrCloseNeedsNote) {
			t.Fatalf("err = %v, want ErrCloseNeedsNote", err)
		}
	})
}

// TestCloseStoreReadsBackIdentically checks the round trip, including that a
// caller mutating what it read cannot rewrite history.
func TestCloseStoreReadsBackIdentically(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	saved := mustClose(t)
	if err := store.CreateClose(ctx, saved); err != nil {
		t.Fatalf("close: %v", err)
	}

	byID, err := store.Close(ctx, saved.ID)
	if err != nil {
		t.Fatalf("read by id: %v", err)
	}
	byRun, err := store.CloseForRun(ctx, saved.RunID)
	if err != nil {
		t.Fatalf("read by run: %v", err)
	}
	if byID.ID != byRun.ID || byID.ID != saved.ID {
		t.Fatalf("ids = %s / %s, want %s", byID.ID, byRun.ID, saved.ID)
	}
	if FormatAmount(byID.Residual, 100) != FormatAmount(saved.Residual, 100) {
		t.Fatalf("residual changed across the store")
	}

	// Mutation after reading must not leak back into the stored record.
	byID.StatementTotal.SetInt64(0)
	byID.OpenExceptionIDs = append(byID.OpenExceptionIDs, "exc_injected")

	again, err := store.Close(ctx, saved.ID)
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	if again.StatementTotal.Sign() == 0 {
		t.Fatalf("the store handed out a reference to its own amount")
	}
	if len(again.OpenExceptionIDs) != len(saved.OpenExceptionIDs) {
		t.Fatalf("the store handed out a reference to its own id list")
	}
}

// TestCloseStoreListsNewestFirstAndFiltersBySource checks listing order and the
// source filter, which is how a client asks "what have we closed this month".
func TestCloseStoreListsNewestFirstAndFiltersBySource(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	older := mustClose(t)
	older.RunID = "run_a"
	older.ClosedAt = day0
	if err := store.CreateClose(ctx, older); err != nil {
		t.Fatalf("older: %v", err)
	}

	newer := mustClose(t)
	newer.RunID = "run_b"
	newer.ClosedAt = day0.Add(24 * time.Hour)
	if err := store.CreateClose(ctx, newer); err != nil {
		t.Fatalf("newer: %v", err)
	}

	other := mustClose(t)
	other.RunID = "run_c"
	other.SourceID = "src_other"
	other.ClosedAt = day0.Add(48 * time.Hour)
	if err := store.CreateClose(ctx, other); err != nil {
		t.Fatalf("other: %v", err)
	}

	all, err := store.Closes(ctx, "", 0, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len = %d, want 3", len(all))
	}
	if all[0].ID != other.ID || all[1].ID != newer.ID || all[2].ID != older.ID {
		t.Fatalf("order = %s, %s, %s; want newest first", all[0].ID, all[1].ID, all[2].ID)
	}

	mine, err := store.Closes(ctx, "src_test", 0, 0)
	if err != nil {
		t.Fatalf("filtered list: %v", err)
	}
	if len(mine) != 2 {
		t.Fatalf("len = %d, want 2 for src_test", len(mine))
	}
	for _, c := range mine {
		if c.SourceID != "src_test" {
			t.Fatalf("filter leaked %s", c.SourceID)
		}
	}

	// limit 0 means "no limit" across this package; a page of 1 must still work.
	page, err := store.Closes(ctx, "", 1, 1)
	if err != nil {
		t.Fatalf("paged list: %v", err)
	}
	if len(page) != 1 || page[0].ID != newer.ID {
		t.Fatalf("page = %v, want the middle close", page)
	}
}

// --- CloseRun over a store -------------------------------------------------

// TestCloseRunStoresOnceAndRefusesSecond exercises the service path end to end:
// the run is read, the blockers are checked, and the close is written once.
func TestCloseRunStoresOnceAndRefusesSecond(t *testing.T) {
	ctx := context.Background()
	store, runID := seedClosableRun(t)
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	c, err := svc.CloseRun(ctx, closeSource(), runID, Actor{Name: "ana"}, "")
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if c.RunID != runID {
		t.Fatalf("run id = %s, want %s", c.RunID, runID)
	}
	if c.Status != CloseClosed {
		t.Fatalf("status = %q, want %q", c.Status, CloseClosed)
	}
	if !c.PeriodStart.Equal(midnight) {
		t.Fatalf("period start = %s, want %s", c.PeriodStart, midnight)
	}
	// The period is widened to whole days: a close names a day, not the instant
	// of the last transaction in it.
	if want := midnight.Add(24*time.Hour - time.Nanosecond); !c.PeriodEnd.Equal(want) {
		t.Fatalf("period end = %s, want %s", c.PeriodEnd, want)
	}

	if _, err := svc.CloseRun(ctx, closeSource(), runID, Actor{Name: "bruno"}, ""); !errors.Is(err, ErrAlreadyClosed) {
		t.Fatalf("second close: err = %v, want ErrAlreadyClosed", err)
	}
}

// TestComputeCloseRefusesMixedPrecision is the silent arithmetic error this
// module exists to prevent. A record's amount is minor units at its own
// precision, captured when it was parsed: 100 cents and 100 thousandths are both
// "100" and differ by a factor of ten. Summing them produces a total that looks
// like a total.
func TestComputeCloseRefusesMixedPrecision(t *testing.T) {
	fine := closeRecord("rec_2", "DOC-2", "250.00")
	fine.Precision = 1000 // the same source, re-scaled after this row was parsed

	_, err := ComputeClose(CloseInput{
		Run:      closeRun(),
		Source:   closeSource(), // precision 100
		Records:  []*Record{closeRecord("rec_1", "DOC-1", "100.00"), fine},
		ClosedBy: "ana",
		Now:      day0,
	})
	if !errors.Is(err, ErrPrecisionMismatch) {
		t.Fatalf("err = %v, want ErrPrecisionMismatch", err)
	}
	if !strings.Contains(err.Error(), "rec_2") {
		t.Fatalf("message %q does not name the offending row", err)
	}
}

// TestMatchRunRefusesMixedPrecision covers the same guard on the matching side:
// comparing a record stored at one precision against a pool fetched at another
// is a wrong pair that looks like a right one.
func TestMatchRunRefusesMixedPrecision(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	src := closeSource()
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save source: %v", err)
	}
	ing := &Ingest{ID: "ing_1", SourceID: src.ID, Status: IngestCompleted, CreatedAt: day0}
	if err := store.CreateIngest(ctx, ing); err != nil {
		t.Fatalf("create ingest: %v", err)
	}
	rec := closeRecord("rec_1", "DOC-1", "100.00")
	rec.Precision = 1000
	if _, _, err := store.AppendRecords(ctx, []*Record{rec}); err != nil {
		t.Fatalf("append: %v", err)
	}

	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	run, err := svc.MatchRun(ctx, src, ing.ID, RunConfig{}, stubPool{})
	if !errors.Is(err, ErrPrecisionMismatch) {
		t.Fatalf("err = %v, want ErrPrecisionMismatch", err)
	}
	// The run is still recorded as failed, so the attempt leaves a trace instead
	// of vanishing.
	if run == nil || run.Status != RunFailed {
		t.Fatalf("run = %+v, want a failed run recorded", run)
	}
}

// stubPool is a candidate source that must never be consulted: the precision
// check runs before the pool is fetched.
type stubPool struct{}

func (stubPool) Candidates(context.Context, string, int, time.Time, time.Time) ([]*Candidate, error) {
	return nil, errors.New("the pool must not be fetched for a mixed-precision pass")
}

// TestCloseRunRefusesAnotherSource stops one client's configuration from closing
// another client's run.
func TestCloseRunRefusesAnotherSource(t *testing.T) {
	ctx := context.Background()
	store, runID := seedClosableRun(t)
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	foreign := closeSource()
	foreign.ID = "src_other"

	if _, err := svc.CloseRun(ctx, foreign, runID, Actor{Name: "ana"}, ""); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("err = %v, want ErrInvalidSource", err)
	}
}

// TestCloseRunRefusesOpenHighFinding checks the blocker through the service, so
// the refusal is proven against a store and not only against the pure function.
func TestCloseRunRefusesOpenHighFinding(t *testing.T) {
	ctx := context.Background()
	store, runID := seedClosableRun(t)

	high := finding(ExcOrphanInLedger, "-999.00")
	high.ID = "exc_high"
	high.RunID = runID
	high.Severity = SeverityHigh
	if err := store.SaveExceptions(ctx, runID, []*Exception{high}); err != nil {
		t.Fatalf("save exception: %v", err)
	}

	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	if _, err := svc.CloseRun(ctx, closeSource(), runID, Actor{Name: "ana"}, ""); !errors.Is(err, ErrCloseBlocked) {
		t.Fatalf("err = %v, want ErrCloseBlocked", err)
	}
}

// --- fixtures --------------------------------------------------------------

// mustClose builds a balanced, signed close.
func mustClose(t *testing.T) *Close {
	t.Helper()
	return &Close{
		RunID:           "run_test",
		SourceID:        "src_test",
		Currency:        "BRL",
		Precision:       100,
		PeriodStart:     midnight,
		PeriodEnd:       midnight.Add(24*time.Hour - time.Nanosecond),
		StatementTotal:  mustMoney("1000.00"),
		LedgerTotal:     mustMoney("1000.00"),
		Difference:      mustMoney("0.00"),
		AdjustmentTotal: mustMoney("0.00"),
		Residual:        mustMoney("0.00"),
		Matched:         1,
		OpenExceptionIDs: []string{
			"exc_low",
		},
		ClosedBy: "ana",
		ClosedAt: day0,
	}
}

// seedClosableRun builds a source, an ingest, two records, a completed run with
// one confirmed pair, and returns the store and the run's identifier.
func seedClosableRun(t *testing.T) (*MemoryStore, string) {
	t.Helper()
	ctx := context.Background()
	store := NewMemoryStore()

	src := closeSource()
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save source: %v", err)
	}

	ing := &Ingest{ID: "ing_1", SourceID: src.ID, Status: IngestCompleted, CreatedAt: day0}
	if err := store.CreateIngest(ctx, ing); err != nil {
		t.Fatalf("create ingest: %v", err)
	}
	records := []*Record{
		closeRecord("rec_1", "DOC-1", "100.00"),
		closeRecord("rec_2", "DOC-2", "200.00"),
	}
	if _, _, err := store.AppendRecords(ctx, records); err != nil {
		t.Fatalf("append records: %v", err)
	}

	run := closeRun()
	run.IngestID = ing.ID
	run.CreatedAt = day0
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	pairs := []*StoredPair{
		closePair("pair_1", "rec_1", "DOC-1", PairConfirmed, nil),
		closePair("pair_2", "rec_2", "DOC-2", PairConfirmed, nil),
	}
	if err := store.SavePairs(ctx, run.ID, pairs); err != nil {
		t.Fatalf("save pairs: %v", err)
	}
	return store, run.ID
}
