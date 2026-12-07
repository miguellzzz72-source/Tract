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
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"
)

// adjRule builds a usable rule for a kind.
func adjRule(kind string) *AdjustmentRule {
	return &AdjustmentRule{
		ID:            "arule_1",
		Name:          "Taxa bancaria",
		Kind:          kind,
		SourceID:      "src_test",
		LedgerAccount: "1.1.1 Banco",
		OffsetAccount: "4.1 Taxas",
		MaxAmount:     "1000.00",
		Approvers:     []string{"ana", "bruno"},
		Active:        true,
	}
}

// finding builds an open exception with an amount and a date.
func finding(kind string, amount string) *Exception {
	return &Exception{
		ID:         "exc_1",
		RunID:      "run_test",
		SourceID:   "src_test",
		Kind:       kind,
		Severity:   SeverityMedium,
		Amount:     mustMoney(amount),
		Currency:   "BRL",
		Precision:  100,
		OccurredAt: midnight,
		Explanation: "statement line \"DOC-7\" differs from ledger tx_1 by " + amount +
			" (statement 248.00, ledger 250.00)",
		Status: ExcOpen,
	}
}

// mustMoney parses without a *testing.T, for table construction.
func mustMoney(s string) *big.Int {
	v, err := ParseAmount(s, 100, FormatPlain)
	if err != nil {
		panic(err)
	}
	return v
}

// lineAmounts renders a draft's lines as account=amount pairs for assertions.
func lineAmounts(d *AdjustmentDraft) []string {
	out := make([]string, 0, len(d.Lines))
	for _, l := range d.Lines {
		out = append(out, l.Account+"="+FormatAmount(l.Amount, d.Precision))
	}
	return out
}

// TestPrepareAdjustmentBooksMissingLine covers the most common correction: the
// bank moved money and the books never recorded it, so the ledger receives the
// statement's own signed amount.
func TestPrepareAdjustmentBooksMissingLine(t *testing.T) {
	exc := finding(ExcMissingInLedger, "-999.00")
	d, err := PrepareAdjustment(exc, adjRule(ExcMissingInLedger), day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	got := lineAmounts(d)
	want := []string{"1.1.1 Banco=-999.00", "4.1 Taxas=999.00"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	if d.Balance().Sign() != 0 {
		t.Fatalf("entry does not balance: %s", d.Balance())
	}
	if d.Status != AdjDraft {
		t.Fatalf("status = %q, want draft", d.Status)
	}
	// The account is recorded on the draft, so a later close can find the
	// ledger side by identity instead of by position.
	if d.LedgerAccount != "1.1.1 Banco" {
		t.Fatalf("ledger account = %q, want the rule's ledger account", d.LedgerAccount)
	}
	if FormatAmount(d.Amount, d.Precision) != "999.00" {
		t.Fatalf("amount = %s, want 999.00", FormatAmount(d.Amount, d.Precision))
	}
	// The memo has to carry the finding's own numbers, or the entry in the
	// ledger cannot be traced back to the line that caused it.
	if !strings.Contains(d.Memo, "DOC-7") || !strings.Contains(d.Memo, "-999.00") {
		t.Fatalf("memo %q does not name the finding", d.Memo)
	}
	if !d.PostingDate.Equal(midnight) {
		t.Fatalf("posting date = %s, want %s", d.PostingDate, midnight)
	}
}

// TestPrepareAdjustmentReversesOrphan checks the opposite direction: the ledger
// holds something the bank never showed, so the correction negates it.
func TestPrepareAdjustmentReversesOrphan(t *testing.T) {
	exc := finding(ExcOrphanInLedger, "-100.00")
	d, err := PrepareAdjustment(exc, adjRule(ExcOrphanInLedger), day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	got := lineAmounts(d)
	if got[0] != "1.1.1 Banco=100.00" || got[1] != "4.1 Taxas=-100.00" {
		t.Fatalf("lines = %v, want the reversal of -100.00", got)
	}
	if d.Balance().Sign() != 0 {
		t.Fatalf("entry does not balance: %s", d.Balance())
	}
}

// TestPrepareAdjustmentBooksTheFee checks the difference case: statement 248.00
// against ledger 250.00 is a difference of -2.00, so the ledger is credited two
// more reais and the fee account is debited.
func TestPrepareAdjustmentBooksTheFee(t *testing.T) {
	exc := finding(ExcAmountMismatch, "-2.00")
	d, err := PrepareAdjustment(exc, adjRule(ExcAmountMismatch), day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	got := lineAmounts(d)
	if got[0] != "1.1.1 Banco=-2.00" || got[1] != "4.1 Taxas=2.00" {
		t.Fatalf("lines = %v, want the 2.00 fee", got)
	}
}

// TestPrepareAdjustmentRefusesQuestionsNotMoney is the design boundary: an
// ambiguity and a late settlement are about which transaction this is, and an
// entry cannot answer that.
func TestPrepareAdjustmentRefusesQuestionsNotMoney(t *testing.T) {
	for _, kind := range []string{ExcAmbiguousMatch, ExcDateMismatch} {
		exc := finding(kind, "-10.00")
		rule := adjRule(kind) // built directly: Validate would refuse it too
		if _, err := PrepareAdjustment(exc, rule, day0); !errors.Is(err, ErrNotAdjustable) {
			t.Fatalf("%s: err = %v, want ErrNotAdjustable", kind, err)
		}
	}
}

// TestPrepareAdjustmentRefusesWithoutRule covers the central safety property:
// no rule means no account to book to, so the finding stays a finding.
func TestPrepareAdjustmentRefusesWithoutRule(t *testing.T) {
	if _, err := PrepareAdjustment(finding(ExcMissingInLedger, "-1.00"), nil, day0); !errors.Is(err, ErrNoRule) {
		t.Fatalf("err = %v, want ErrNoRule", err)
	}
}

// TestPrepareAdjustmentRefusesStaleStates walks the guards that keep a draft
// from being prepared against a finding or a rule that has moved on.
func TestPrepareAdjustmentRefusesStaleStates(t *testing.T) {
	closed := finding(ExcMissingInLedger, "-1.00")
	closed.Status = ExcResolved
	if _, err := PrepareAdjustment(closed, adjRule(ExcMissingInLedger), day0); !errors.Is(err, ErrExceptionClosed) {
		t.Fatalf("closed finding: err = %v, want ErrExceptionClosed", err)
	}

	off := adjRule(ExcMissingInLedger)
	off.Active = false
	if _, err := PrepareAdjustment(finding(ExcMissingInLedger, "-1.00"), off, day0); !errors.Is(err, ErrRuleInactive) {
		t.Fatalf("inactive rule: err = %v, want ErrRuleInactive", err)
	}

	if _, err := PrepareAdjustment(finding(ExcAmountMismatch, "-1.00"), adjRule(ExcMissingInLedger), day0); !errors.Is(err, ErrRuleMismatch) {
		t.Fatalf("wrong kind: err = %v, want ErrRuleMismatch", err)
	}

	foreign := adjRule(ExcMissingInLedger)
	foreign.SourceID = "src_other"
	if _, err := PrepareAdjustment(finding(ExcMissingInLedger, "-1.00"), foreign, day0); !errors.Is(err, ErrRuleMismatch) {
		t.Fatalf("foreign source: err = %v, want ErrRuleMismatch", err)
	}
}

// TestPrepareAdjustmentEnforcesCeiling proves the ceiling is exact and applied
// at the finding's own precision.
func TestPrepareAdjustmentEnforcesCeiling(t *testing.T) {
	rule := adjRule(ExcMissingInLedger)
	rule.MaxAmount = "50.00"

	if _, err := PrepareAdjustment(finding(ExcMissingInLedger, "-50.00"), rule, day0); err != nil {
		t.Fatalf("exactly at the ceiling must pass: %v", err)
	}
	_, err := PrepareAdjustment(finding(ExcMissingInLedger, "-50.01"), rule, day0)
	if !errors.Is(err, ErrAdjustmentTooLarge) {
		t.Fatalf("one cent over: err = %v, want ErrAdjustmentTooLarge", err)
	}
	if err != nil && !strings.Contains(err.Error(), "50.01") {
		t.Fatalf("error %q should name the amount that was refused", err)
	}
}

// TestCeilingUsesTheFindingsPrecision is the factor-of-a-hundred guard: the same
// declared ceiling means different minor units at different precisions.
func TestCeilingUsesTheFindingsPrecision(t *testing.T) {
	rule := adjRule(ExcMissingInLedger)
	rule.MaxAmount = "0.50"

	exc := finding(ExcMissingInLedger, "-0.49")
	if _, err := PrepareAdjustment(exc, rule, day0); err != nil {
		t.Fatalf("0.49 under a 0.50 ceiling: %v", err)
	}

	// The same 0.49 is 490 minor units at precision 1000, and 0.50 is 500.
	// Reading the ceiling as cents would let 0.51 through.
	exc.Precision = 1000
	exc.Amount = big.NewInt(-510)
	if _, err := PrepareAdjustment(exc, rule, day0); !errors.Is(err, ErrAdjustmentTooLarge) {
		t.Fatalf("0.51 at precision 1000: err = %v, want ErrAdjustmentTooLarge", err)
	}
}

// TestCeilingDotGroupingFailsSafe pins the reading of "1.500": one and a half,
// not fifteen hundred. Guessing the other way would authorise a thousand times
// more money than the rule's author wrote.
func TestCeilingDotGroupingFailsSafe(t *testing.T) {
	rule := adjRule(ExcMissingInLedger)
	rule.MaxAmount = "1.500"

	if _, err := PrepareAdjustment(finding(ExcMissingInLedger, "-1.49"), rule, day0); err != nil {
		t.Fatalf("1.49 under a 1.50 ceiling: %v", err)
	}
	if _, err := PrepareAdjustment(finding(ExcMissingInLedger, "-1.51"), rule, day0); !errors.Is(err, ErrAdjustmentTooLarge) {
		t.Fatalf("1.51 must exceed a ceiling read as 1.50: err = %v", err)
	}
}

// TestPrepareAdjustmentRefusesZeroAmount keeps noise out of the ledger: an entry
// that moves nothing is not a correction.
func TestPrepareAdjustmentRefusesZeroAmount(t *testing.T) {
	exc := finding(ExcAmountMismatch, "-1.00")
	exc.Amount = big.NewInt(0)
	if _, err := PrepareAdjustment(exc, adjRule(ExcAmountMismatch), day0); !errors.Is(err, ErrNothingToAdjust) {
		t.Fatalf("err = %v, want ErrNothingToAdjust", err)
	}
}

// TestPrepareAdjustmentIsDeterministic: the same finding and rule must yield the
// same entry, or two reviewers would be looking at different numbers.
func TestPrepareAdjustmentIsDeterministic(t *testing.T) {
	exc := finding(ExcAmountMismatch, "-2.00")
	rule := adjRule(ExcAmountMismatch)

	first, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if strings.Join(lineAmounts(first), "|") != strings.Join(lineAmounts(second), "|") {
		t.Fatalf("lines differ: %v vs %v", lineAmounts(first), lineAmounts(second))
	}
	if first.Memo != second.Memo || !first.PostingDate.Equal(second.PostingDate) {
		t.Fatalf("memo or date differ between identical calls")
	}
	if first.ID == second.ID {
		t.Fatalf("two drafts share the id %q", first.ID)
	}
}

// TestRuleValidation refuses the rules that would make an entry meaningless.
func TestRuleValidation(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*AdjustmentRule)
		wantErr bool
	}{
		{"valid", func(*AdjustmentRule) {}, false},
		{"no name", func(r *AdjustmentRule) { r.Name = " " }, true},
		{"unbookable kind", func(r *AdjustmentRule) { r.Kind = ExcAmbiguousMatch }, true},
		{"no ledger account", func(r *AdjustmentRule) { r.LedgerAccount = "" }, true},
		{"no offset account", func(r *AdjustmentRule) { r.OffsetAccount = "" }, true},
		{"same account both sides", func(r *AdjustmentRule) { r.OffsetAccount = r.LedgerAccount }, true},
		{"no approvers", func(r *AdjustmentRule) { r.Approvers = nil }, true},
		{"blank approver", func(r *AdjustmentRule) { r.Approvers = []string{"ana", " "} }, true},
		{"no ceiling", func(r *AdjustmentRule) { r.MaxAmount = "" }, true},
		{"zero ceiling", func(r *AdjustmentRule) { r.MaxAmount = "0.00" }, true},
		{"negative ceiling", func(r *AdjustmentRule) { r.MaxAmount = "-5.00" }, true},
		{"thousands separator in ceiling", func(r *AdjustmentRule) { r.MaxAmount = "1 500" }, true},
		{"comma ceiling", func(r *AdjustmentRule) { r.MaxAmount = "50,00" }, true},
		{"not a number", func(r *AdjustmentRule) { r.MaxAmount = "abc" }, true},
		{"memo too long", func(r *AdjustmentRule) { r.Memo = strings.Repeat("x", maxMemoLength+1) }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := adjRule(ExcMissingInLedger)
			tc.mutate(rule)
			err := rule.Validate()
			if tc.wantErr && !errors.Is(err, ErrInvalidRule) {
				t.Fatalf("err = %v, want ErrInvalidRule", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// TestMemoTemplate covers the template, including a placeholder the renderer
// does not know: leaving it visible is how a typo gets noticed.
func TestMemoTemplate(t *testing.T) {
	exc := finding(ExcAmountMismatch, "-2.00")
	exc.ExternalID = "TX-77"

	rule := adjRule(ExcAmountMismatch)
	rule.Memo = "fee {{amount}} on {{date}} for {{external_id}} ({{kind}})"
	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	want := "fee -2.00 on 2026-01-05 for TX-77 (amount_mismatch)"
	if d.Memo != want {
		t.Fatalf("memo = %q, want %q", d.Memo, want)
	}

	rule.Memo = "see {{ref}}"
	d, err = PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if !strings.Contains(d.Memo, "{{ref}}") {
		t.Fatalf("memo %q silently dropped an unknown placeholder", d.Memo)
	}
}

// TestMemoFallsBackToExplanation: an untemplated rule still produces a memo that
// says why the entry exists.
func TestMemoFallsBackToExplanation(t *testing.T) {
	exc := finding(ExcMissingInLedger, "-999.00")
	rule := adjRule(ExcMissingInLedger)
	rule.Memo = ""

	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if d.Memo != exc.Explanation {
		t.Fatalf("memo = %q, want the finding's explanation", d.Memo)
	}
}

// TestAdjustmentLineJSONKeepsExactMinorUnits proves the wire format never routes
// an amount through a float: this value is far beyond float64's exact range.
func TestAdjustmentLineJSONKeepsExactMinorUnits(t *testing.T) {
	huge, ok := new(big.Int).SetString("9007199254740993", 10) // 2^53 + 1
	if !ok {
		t.Fatal("bad fixture")
	}
	line := AdjustmentLine{Account: "1.1.1 Banco", Amount: huge}

	raw, err := json.Marshal(line)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"amount_minor":"9007199254740993"`) {
		t.Fatalf("wire form = %s, want a string amount", raw)
	}

	var back AdjustmentLine
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Amount.Cmp(huge) != 0 || back.Account != line.Account {
		t.Fatalf("round trip lost data: %+v", back)
	}

	var bad AdjustmentLine
	if err := json.Unmarshal([]byte(`{"account":"x","amount_minor":"1.5"}`), &bad); err == nil {
		t.Fatal("a fractional minor amount must be refused")
	}
}

// --- store ----------------------------------------------------------------

// seedFinding stores a run, a finding and a rule, so the store tests start from
// a state the API could actually produce.
func seedFinding(t *testing.T, store *MemoryStore, kind, amount string) (*Exception, *AdjustmentRule) {
	t.Helper()
	ctx := context.Background()

	run := &Run{ID: "run_test", SourceID: "src_test", Status: RunCompleted, CreatedAt: day0}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	exc := finding(kind, amount)
	if err := store.SaveExceptions(ctx, run.ID, []*Exception{exc}); err != nil {
		t.Fatalf("save exception: %v", err)
	}
	rule := adjRule(kind)
	if err := store.SaveAdjustmentRule(ctx, rule); err != nil {
		t.Fatalf("save rule: %v", err)
	}
	return exc, rule
}

// TestSaveAdjustmentRefusesSecondLiveDraft is the double-booking guard: a
// finding may have one draft that is not rejected.
func TestSaveAdjustmentRefusesSecondLiveDraft(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

	first, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := store.SaveAdjustment(ctx, first); err != nil {
		t.Fatalf("save first: %v", err)
	}

	second, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare second: %v", err)
	}
	if err := store.SaveAdjustment(ctx, second); !errors.Is(err, ErrAdjustmentExists) {
		t.Fatalf("second live draft: err = %v, want ErrAdjustmentExists", err)
	}

	// Rejecting the first frees the finding: a refusal is history, not a lock.
	if _, err := store.RejectAdjustment(ctx, first.ID, "ana", "rule points at the wrong fee account", day0); err != nil {
		t.Fatalf("reject: %v", err)
	}
	third, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare third: %v", err)
	}
	if err := store.SaveAdjustment(ctx, third); err != nil {
		t.Fatalf("save after rejection: %v", err)
	}

	history, err := store.AdjustmentsByException(ctx, exc.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history has %d entries, want 2", len(history))
	}
}

// TestSaveAdjustmentRefusesUnbalancedEntry: an entry whose lines do not sum to
// zero is not an entry.
func TestSaveAdjustmentRefusesUnbalancedEntry(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	d.Lines[1].Amount = big.NewInt(100) // break the pair

	if err := store.SaveAdjustment(ctx, d); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("err = %v, want ErrInvalidDecision", err)
	}
	// The error has to say what is wrong, or a caller sees "invalid decision"
	// on a draft nobody reviewed.
	serr := store.SaveAdjustment(ctx, d)
	if serr == nil || !strings.Contains(serr.Error(), "does not balance") {
		t.Fatalf("error %v should say the entry does not balance", serr)
	}
}

// TestSaveAdjustmentRefusesUnfinishedDrafts covers the two fields a draft
// cannot go without: a decision nobody signed, and an entry with no period.
func TestSaveAdjustmentRefusesUnfinishedDrafts(t *testing.T) {
	ctx := context.Background()

	t.Run("already decided", func(t *testing.T) {
		store := NewMemoryStore()
		exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

		d, err := PrepareAdjustment(exc, rule, day0)
		if err != nil {
			t.Fatalf("prepare: %v", err)
		}
		d.Status = AdjApproved // no approver, no timestamp
		if err := store.SaveAdjustment(ctx, d); !errors.Is(err, ErrInvalidDecision) {
			t.Fatalf("err = %v, want ErrInvalidDecision", err)
		}
	})

	t.Run("no posting date", func(t *testing.T) {
		store := NewMemoryStore()
		exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

		d, err := PrepareAdjustment(exc, rule, day0)
		if err != nil {
			t.Fatalf("prepare: %v", err)
		}
		d.PostingDate = time.Time{}
		if err := store.SaveAdjustment(ctx, d); !errors.Is(err, ErrInvalidDecision) {
			t.Fatalf("err = %v, want ErrInvalidDecision", err)
		}
	})
}

// TestApproveAdjustmentRequiresAuthorisedName walks the approval gate.
func TestApproveAdjustmentRequiresAuthorisedName(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := store.SaveAdjustment(ctx, d); err != nil {
		t.Fatalf("save: %v", err)
	}

	if _, err := store.ApproveAdjustment(ctx, d.ID, "", day0); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("anonymous approval: err = %v, want ErrNotAuthorized", err)
	}
	if _, err := store.ApproveAdjustment(ctx, d.ID, "carol", day0); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("stranger approval: err = %v, want ErrNotAuthorized", err)
	}
	// The list is matched case-insensitively and ignoring surrounding space,
	// because the name arrives from a form and the rule from a config file.
	approved, err := store.ApproveAdjustment(ctx, d.ID, "  Ana ", day0)
	if err != nil {
		t.Fatalf("authorised approval: %v", err)
	}
	if approved.Status != AdjApproved || approved.ApprovedBy != "Ana" || approved.ApprovedAt == nil {
		t.Fatalf("approved draft = %+v", approved)
	}

	// A decision is final: re-approving would let a second signature appear on
	// an entry that already has one.
	if _, err := store.ApproveAdjustment(ctx, d.ID, "bruno", day0); !errors.Is(err, ErrAdjustmentDecided) {
		t.Fatalf("second approval: err = %v, want ErrAdjustmentDecided", err)
	}
}

// TestApprovalRechecksAuthorisation: shrinking the approver list after a draft
// was prepared must take effect, or a revoked permission outlives its
// revocation.
func TestApprovalRechecksAuthorisation(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := store.SaveAdjustment(ctx, d); err != nil {
		t.Fatalf("save: %v", err)
	}

	rule.Approvers = []string{"ana"}
	if err := store.SaveAdjustmentRule(ctx, rule); err != nil {
		t.Fatalf("update rule: %v", err)
	}

	if _, err := store.ApproveAdjustment(ctx, d.ID, "bruno", day0); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("revoked approver: err = %v, want ErrNotAuthorized", err)
	}
	if _, err := store.ApproveAdjustment(ctx, d.ID, "ana", day0); err != nil {
		t.Fatalf("remaining approver: %v", err)
	}
}

// TestRejectAdjustmentNeedsReason mirrors the exception panel's rule: a refusal
// that does not say why leaves the next person with nothing.
func TestRejectAdjustmentNeedsReason(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := store.SaveAdjustment(ctx, d); err != nil {
		t.Fatalf("save: %v", err)
	}

	if _, err := store.RejectAdjustment(ctx, d.ID, "ana", "   ", day0); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("reasonless rejection: err = %v, want ErrInvalidDecision", err)
	}
	rejected, err := store.RejectAdjustment(ctx, d.ID, "ana", "the fee belongs to the acquirer", day0)
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.Status != AdjRejected || rejected.RejectedBy != "ana" ||
		rejected.Rejection != "the fee belongs to the acquirer" || rejected.RejectedAt == nil {
		t.Fatalf("rejected draft = %+v", rejected)
	}
}

// TestAdjustmentRuleLifecycle covers storage, lookup and deactivation.
func TestAdjustmentRuleLifecycle(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	rule := adjRule(ExcMissingInLedger)
	if err := store.SaveAdjustmentRule(ctx, rule); err != nil {
		t.Fatalf("save: %v", err)
	}
	if rule.ID == "" || rule.CreatedAt.IsZero() {
		t.Fatalf("store did not fill the identifier and timestamp: %+v", rule)
	}

	// Validation is enforced at the store too, so no code path can persist a
	// rule that would produce a meaningless entry.
	bad := adjRule(ExcMissingInLedger)
	bad.OffsetAccount = bad.LedgerAccount
	if err := store.SaveAdjustmentRule(ctx, bad); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("invalid rule: err = %v, want ErrInvalidRule", err)
	}

	all, err := store.AdjustmentRules(ctx, "", "", false, 0, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("got %d rules, want 1", len(all))
	}

	off, err := store.DeactivateAdjustmentRule(ctx, rule.ID, day0)
	if err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if off.Active {
		t.Fatal("rule is still active")
	}
	active, err := store.AdjustmentRules(ctx, "", "", true, 0, 0)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("deactivated rule still listed as active: %d", len(active))
	}
	if _, err := store.DeactivateAdjustmentRule(ctx, "missing", day0); !errors.Is(err, ErrNoRule) {
		t.Fatalf("unknown rule: err = %v, want ErrNoRule", err)
	}
}

// TestAdjustmentsByRunListsDrafts checks the run-level view the close will read.
func TestAdjustmentsByRunListsDrafts(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exc, rule := seedFinding(t, store, ExcAmountMismatch, "-2.00")

	d, err := PrepareAdjustment(exc, rule, day0)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := store.SaveAdjustment(ctx, d); err != nil {
		t.Fatalf("save: %v", err)
	}

	drafts, err := store.AdjustmentsByRun(ctx, exc.RunID, "", 0, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(drafts) != 1 || drafts[0].ID != d.ID {
		t.Fatalf("drafts = %+v", drafts)
	}

	if _, err := store.AdjustmentsByRun(ctx, exc.RunID, AdjApproved, 0, 0); err != nil {
		t.Fatalf("filter: %v", err)
	}
	if got, _ := store.AdjustmentsByRun(ctx, exc.RunID, AdjApproved, 0, 0); len(got) != 0 {
		t.Fatalf("status filter returned %d drafts, want 0", len(got))
	}
}

// TestDetectExceptionsCarriesOccurredAt proves the finding knows when the money
// moved, which is what dates the draft.
func TestDetectExceptionsCarriesOccurredAt(t *testing.T) {
	run, src := exceptionRun()
	rec := &Record{ID: "r1", ExternalID: "EXT-1", Reference: "DOC-7",
		Amount: mustMoney("-999.00"), Precision: 100, OccurredAt: midnight}

	out := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Unmatched: []string{"r1"}, Now: day0,
	})
	if len(out) != 1 {
		t.Fatalf("got %d findings, want 1", len(out))
	}
	if !out[0].OccurredAt.Equal(midnight) {
		t.Fatalf("occurred_at = %s, want %s", out[0].OccurredAt, midnight)
	}
}

// TestPrepareAdjustmentDatesTheEntryToTheTransaction: a draft must not be dated
// to the day someone reconciled, or the correction lands in the wrong period.
func TestPrepareAdjustmentDatesTheEntryToTheTransaction(t *testing.T) {
	exc := finding(ExcMissingInLedger, "-10.00")
	exc.OccurredAt = time.Date(2026, 1, 31, 23, 45, 0, 0, time.UTC)
	// Reconciled in February, about a January transaction.
	preparedAt := time.Date(2026, 2, 3, 9, 0, 0, 0, time.UTC)

	d, err := PrepareAdjustment(exc, adjRule(ExcMissingInLedger), preparedAt)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	want := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	if !d.PostingDate.Equal(want) {
		t.Fatalf("posting date = %s, want %s", d.PostingDate, want)
	}
	if !d.PreparedAt.Equal(preparedAt) {
		t.Fatalf("prepared at = %s, want %s", d.PreparedAt, preparedAt)
	}
}

// TestMatchRunReportsSameDayOrphans is the end-to-end guard for the period fix:
// a ledger transaction posted later on the statement's own date must be
// reported, not silently excluded by a period that collapsed to one instant.
func TestMatchRunReportsSameDayOrphans(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;documento;id\n05/01/2026;100,00;DOC-1;TX-1\n")

	ledger := &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight, Reference: "DOC-1"},
		// Same day, hours later, and the statement never mentions it.
		{ID: "t2", Amount: money(t, "75.00"), Currency: "BRL", OccurredAt: midnight.Add(14 * time.Hour)},
	}}

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, ledger)
	if err != nil {
		t.Fatalf("match: %v", err)
	}

	excs, err := store.Exceptions(ctx, run.ID, "", "", 0, 0)
	if err != nil {
		t.Fatalf("list exceptions: %v", err)
	}

	var orphans []*Exception
	for _, e := range excs {
		if e.Kind == ExcOrphanInLedger {
			orphans = append(orphans, e)
		}
	}
	if len(orphans) != 1 {
		t.Fatalf("orphans = %d, want 1 (the 75.00 nobody explained)", len(orphans))
	}
	if len(orphans[0].InternalIDs) != 1 || orphans[0].InternalIDs[0] != "t2" {
		t.Fatalf("orphan points at %v, want t2", orphans[0].InternalIDs)
	}
	if !orphans[0].OccurredAt.Equal(midnight.Add(14 * time.Hour)) {
		t.Fatalf("orphan occurred_at = %s, want the afternoon", orphans[0].OccurredAt)
	}
}
