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

// Adjustment drafts are the bridge between "this does not add up" and a
// journal entry. The bridge stops halfway on purpose: this module prepares the
// entry, records who authorised it, and goes no further. It never writes to the
// ledger.
//
// That boundary is the whole design. A reconciler that posts by itself is a
// program that decides, at three in the morning and without a human, that the
// books were wrong and its own arithmetic was right. Every real reconciliation
// incident starts that way. So a draft is a *proposal to post*, and three things
// stand between it and money:
//
//   - An explicit rule. There is no default account and no inferred
//     counterparty. A rule names both sides, the ceiling it may move, and the
//     people allowed to approve it. Without a matching rule the finding stays a
//     finding — the honest outcome, because the module genuinely does not know
//     where this client books a fee.
//   - A ceiling. A rule may move at most max_amount per entry. A rule that can
//     move any amount is a rule that can empty an account after one bad parse.
//   - A named approver, drawn from the rule's own list. Approval is authorised
//     by the rule, re-checked when it happens, not granted by whoever happens to
//     hold an API key.
//
// Only money differences are bookable. An ambiguous match and a late settlement
// are questions about *which* transaction this is; booking an entry would answer
// a question nobody asked and leave the real one open. Those kinds are refused
// with ErrNotAdjustable, and a rule cannot be created for them at all.

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Adjustment draft statuses.
const (
	// AdjDraft is a prepared entry awaiting a decision.
	AdjDraft = "draft"
	// AdjApproved is an entry a named, authorised human allowed to be posted.
	// It is still not posted: posting is the ledger's job, not this module's.
	AdjApproved = "approved"
	// AdjRejected is an entry a human refused. The finding keeps its problem
	// and the next draft has to be prepared against a better rule.
	AdjRejected = "rejected"
)

// maxMemoLength bounds a memo. A journal entry's description is read by humans
// and stored in the ledger; an unbounded one is a way to smuggle a payload into
// an audit trail.
const maxMemoLength = 512

// AdjustmentRule is the explicit permission to prepare one kind of entry.
//
// Rules are stored, not configured in code, because the accounts are the
// client's chart of accounts and change without a deploy.
type AdjustmentRule struct {
	ID   string `json:"rule_id"`
	Name string `json:"name"`
	// SourceID scopes the rule to one source. Empty means every source, which
	// is only sensible for a single-account deployment.
	SourceID string `json:"source_id,omitempty"`
	// Kind is the exception kind the rule books. A rule books exactly one kind:
	// a fee and a missing payout are different entries with different accounts.
	Kind string `json:"kind"`
	// LedgerAccount receives the correction — the account the statement's own
	// money lands in. OffsetAccount is the other side.
	LedgerAccount string `json:"ledger_account"`
	OffsetAccount string `json:"offset_account"`
	// Memo is the entry description. Empty means "use the finding's own
	// explanation", which is the best text available and needs no template.
	Memo string `json:"memo,omitempty"`
	// MaxAmount is the ceiling per entry, as a decimal string in major units
	// ("50.00"). It is a string because a ceiling compared as a float is a
	// ceiling that lets 49.999999 through.
	MaxAmount string `json:"max_amount"`
	// Approvers names the humans allowed to approve. Required and non-empty:
	// a rule nobody may approve is a rule that only produces dead drafts.
	Approvers []string  `json:"approvers"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Validate reports whether the rule can be used safely.
func (r *AdjustmentRule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidRule)
	}
	if !bookableKind(r.Kind) {
		return fmt.Errorf("%w: kind %q cannot be booked; only money differences can",
			ErrInvalidRule, r.Kind)
	}
	if strings.TrimSpace(r.LedgerAccount) == "" {
		return fmt.Errorf("%w: ledger_account is required", ErrInvalidRule)
	}
	if strings.TrimSpace(r.OffsetAccount) == "" {
		return fmt.Errorf("%w: offset_account is required", ErrInvalidRule)
	}
	if strings.TrimSpace(r.LedgerAccount) == strings.TrimSpace(r.OffsetAccount) {
		return fmt.Errorf("%w: ledger_account and offset_account are the same; the entry would adjust nothing",
			ErrInvalidRule)
	}
	if len(r.Approvers) == 0 {
		return fmt.Errorf("%w: approvers must name at least one person", ErrInvalidRule)
	}
	for _, a := range r.Approvers {
		if strings.TrimSpace(a) == "" {
			return fmt.Errorf("%w: approvers contains an empty name", ErrInvalidRule)
		}
	}
	if err := validateCap(r.MaxAmount); err != nil {
		return err
	}
	if len(r.Memo) > maxMemoLength {
		return fmt.Errorf("%w: memo is longer than %d characters", ErrInvalidRule, maxMemoLength)
	}
	return nil
}

// allows reports whether a named human may approve under this rule.
func (r *AdjustmentRule) allows(approver string) bool {
	want := strings.TrimSpace(approver)
	if want == "" {
		return false
	}
	for _, a := range r.Approvers {
		if strings.EqualFold(strings.TrimSpace(a), want) {
			return true
		}
	}
	return false
}

// clone copies a rule, including the slice it owns.
func (r *AdjustmentRule) clone() *AdjustmentRule {
	out := *r
	if r.Approvers != nil {
		out.Approvers = append([]string(nil), r.Approvers...)
	}
	return &out
}

// bookableKind reports whether a finding is a money difference that an entry can
// correct.
func bookableKind(kind string) bool {
	switch kind {
	case ExcMissingInLedger, ExcOrphanInLedger, ExcAmountMismatch:
		return true
	}
	return false
}

// validateCap checks a ceiling without knowing the precision it will be
// compared at.
//
// The precision is a property of the source, and a rule may serve several
// sources, so the exact comparison happens in PrepareAdjustment where both
// numbers exist. What can be checked here is the shape: a positive plain decimal
// with no thousands separator, because "1 500" is a grouping attempt that would
// otherwise read as a hundredth of what its author meant.
//
// A dot-grouped thousand is accepted and read the plain way: "1.500" is one and
// a half. That is the safe reading of the two. Someone who meant 1500 gets a
// ceiling a thousand times lower than they wanted, which blocks an adjustment
// and gets noticed; the other reading would let a thousand times more money
// through than they authorised, and nothing would notice.
func validateCap(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fmt.Errorf("%w: max_amount is required; a rule without a ceiling can move any amount",
			ErrInvalidRule)
	}
	if strings.ContainsAny(s, ", \t") {
		return fmt.Errorf("%w: max_amount %q must be a plain decimal such as \"50.00\"",
			ErrInvalidRule, raw)
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return fmt.Errorf("%w: max_amount %q is not a number", ErrInvalidRule, raw)
	}
	if d.Sign() <= 0 {
		return fmt.Errorf("%w: max_amount must be greater than zero", ErrInvalidRule)
	}
	return nil
}

// AdjustmentLine is one side of a prepared entry.
//
// Amount is signed minor units at the draft's precision, in debit-positive
// notation: a positive amount debits the account, a negative one credits it. The
// lines of an entry always sum to zero — that is what makes it an entry and not
// a list of amounts — and SaveAdjustment refuses one that does not.
type AdjustmentLine struct {
	Account string   `json:"-"`
	Amount  *big.Int `json:"-"`
}

// adjustmentLineWire is the JSON shape of a line. Money crosses every boundary
// as a string, including this one, because a JSON number is a float to every
// client runtime that reads it.
type adjustmentLineWire struct {
	Account     string `json:"account"`
	AmountMinor string `json:"amount_minor"`
}

// MarshalJSON renders the amount as an exact string.
func (l AdjustmentLine) MarshalJSON() ([]byte, error) {
	amount := "0"
	if l.Amount != nil {
		amount = l.Amount.String()
	}
	return json.Marshal(adjustmentLineWire{Account: l.Account, AmountMinor: amount})
}

// UnmarshalJSON reads the amount back without ever touching a float.
func (l *AdjustmentLine) UnmarshalJSON(data []byte) error {
	var wire adjustmentLineWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	minor, ok := new(big.Int).SetString(strings.TrimSpace(wire.AmountMinor), 10)
	if !ok {
		return fmt.Errorf("reconciliation: adjustment line amount %q is not an integer",
			wire.AmountMinor)
	}
	l.Account = wire.Account
	l.Amount = minor
	return nil
}

// clone copies a line.
func (l AdjustmentLine) clone() AdjustmentLine {
	out := l
	if l.Amount != nil {
		out.Amount = new(big.Int).Set(l.Amount)
	}
	return out
}

// AdjustmentDraft is a prepared journal entry awaiting a decision.
type AdjustmentDraft struct {
	ID          string `json:"adjustment_id"`
	ExceptionID string `json:"exception_id"`
	RunID       string `json:"run_id"`
	SourceID    string `json:"source_id"`
	RuleID      string `json:"rule_id"`
	Kind        string `json:"kind"`
	Currency    string `json:"currency"`
	Precision   int    `json:"precision"`
	// LedgerAccount is the account the correction lands in, recorded on the
	// draft itself rather than looked up through RuleID later.
	//
	// Without it, "which line is the ledger side" would be answered by position
	// — the first element of a JSON array — and the sign of a correction inside
	// a signed close would depend on the order a caller happened to serialise
	// two lines in. A rule can be edited or switched off after a draft is
	// prepared; the draft has to keep saying what it meant when it was built.
	LedgerAccount string `json:"ledger_account"`
	// Amount is the size of the correction in minor units, unsigned. The
	// direction lives in Lines, where it can be read against an account.
	Amount *big.Int         `json:"-"`
	Lines  []AdjustmentLine `json:"lines"`
	Memo   string           `json:"memo"`
	// PostingDate is the day the entry belongs to: the day the money moved,
	// not the day someone got around to reconciling it. A correction dated to
	// the reconciliation date would land in the wrong period and turn a
	// finding about last month into a discrepancy in this one.
	PostingDate time.Time `json:"-"`
	Status      string    `json:"status"`
	PreparedAt  time.Time `json:"prepared_at"`

	ApprovedBy string     `json:"approved_by,omitempty"`
	ApprovedAt *time.Time `json:"approved_at,omitempty"`

	Rejection  string     `json:"rejection,omitempty"`
	RejectedBy string     `json:"rejected_by,omitempty"`
	RejectedAt *time.Time `json:"rejected_at,omitempty"`
}

// Balance sums the lines. A non-zero balance is not an entry.
func (d *AdjustmentDraft) Balance() *big.Int {
	sum := new(big.Int)
	for _, l := range d.Lines {
		if l.Amount == nil {
			continue
		}
		sum.Add(sum, l.Amount)
	}
	return sum
}

// clone copies a draft, including every big.Int and slice it owns.
func (d *AdjustmentDraft) clone() *AdjustmentDraft {
	out := *d
	if d.Amount != nil {
		out.Amount = new(big.Int).Set(d.Amount)
	}
	if d.Lines != nil {
		out.Lines = make([]AdjustmentLine, len(d.Lines))
		for i, l := range d.Lines {
			out.Lines[i] = l.clone()
		}
	}
	if d.ApprovedAt != nil {
		t := *d.ApprovedAt
		out.ApprovedAt = &t
	}
	if d.RejectedAt != nil {
		t := *d.RejectedAt
		out.RejectedAt = &t
	}
	return &out
}

// PrepareAdjustment turns a finding into a draft entry. It is pure: nothing is
// stored, nothing is posted, and calling it twice yields the same entry.
//
// The direction of the correction is derived, not configured:
//
//	missing_in_ledger  the ledger must record the statement's amount  → +A
//	amount_mismatch    the ledger is off by the difference             → +D
//	orphan_in_ledger   the ledger must reverse an entry the bank never
//	                   showed, so it moves the opposite way           → -C
//
// A statement line is signed the way the bank signs it: negative for money
// leaving the account. The ledger has to agree with that, so for a missing line
// the ledger receives the same signed amount. For an orphan the ledger holds an
// amount the bank never saw, so the correction is its negation.
func PrepareAdjustment(exc *Exception, rule *AdjustmentRule, now time.Time) (*AdjustmentDraft, error) {
	if exc == nil {
		return nil, ErrNoException
	}
	if rule == nil {
		return nil, ErrNoRule
	}
	if exc.Status != ExcOpen {
		return nil, fmt.Errorf("%w: the finding is %s", ErrExceptionClosed, exc.Status)
	}
	if !rule.Active {
		return nil, fmt.Errorf("%w: rule %s is switched off", ErrRuleInactive, rule.ID)
	}
	if rule.Kind != exc.Kind {
		return nil, fmt.Errorf("%w: rule %s books %s, the finding is %s",
			ErrRuleMismatch, rule.ID, rule.Kind, exc.Kind)
	}
	if rule.SourceID != "" && rule.SourceID != exc.SourceID {
		return nil, fmt.Errorf("%w: rule %s belongs to source %s",
			ErrRuleMismatch, rule.ID, rule.SourceID)
	}

	precision := exc.Precision
	if precision <= 0 {
		precision = 100
	}

	delta, err := primaryDelta(exc)
	if err != nil {
		return nil, err
	}

	ceiling, err := ParseAmount(rule.MaxAmount, precision, FormatPlain)
	if err != nil {
		// The rule's ceiling cannot be compared at this precision, so the
		// ceiling cannot be enforced. Refusing is the only safe answer: the
		// alternative is an entry with no upper bound.
		return nil, fmt.Errorf("%w: max_amount %q at precision %d: %v",
			ErrInvalidRule, rule.MaxAmount, precision, err)
	}
	ceiling.Abs(ceiling)

	magnitude := new(big.Int).Abs(delta)
	if magnitude.Cmp(ceiling) > 0 {
		return nil, fmt.Errorf("%w: the entry moves %s, rule %s allows at most %s",
			ErrAdjustmentTooLarge, FormatAmount(magnitude, precision), rule.ID,
			FormatAmount(ceiling, precision))
	}

	postingDate := exc.OccurredAt.UTC()
	if postingDate.IsZero() {
		// Without an occurrence date the entry cannot be dated, and an entry
		// dated "now" would land in the wrong period. Falling back to the
		// finding's own timestamp keeps the draft reviewable instead of
		// refusing it, and the memo still names the original date.
		postingDate = exc.CreatedAt.UTC()
	}
	// Dates only. An entry posted at 00:00 and one posted at 23:59 belong to the
	// same period; keeping the clock would make two otherwise identical drafts
	// compare unequal.
	postingDate = time.Date(postingDate.Year(), postingDate.Month(), postingDate.Day(),
		0, 0, 0, 0, time.UTC)

	return &AdjustmentDraft{
		ID:          newID("adj_"),
		ExceptionID: exc.ID,
		RunID:       exc.RunID,
		SourceID:    exc.SourceID,
		RuleID:      rule.ID,
		Kind:        exc.Kind,
		Currency:    exc.Currency,
		Precision:   precision,
		// Recorded, not implied. The entry's ledger side is the account the
		// money lands in, and naming it here is what lets LedgerDelta find it by
		// identity instead of by position.
		LedgerAccount: strings.TrimSpace(rule.LedgerAccount),
		Amount:        magnitude,
		Lines: []AdjustmentLine{
			{Account: strings.TrimSpace(rule.LedgerAccount), Amount: delta},
			{Account: strings.TrimSpace(rule.OffsetAccount), Amount: new(big.Int).Neg(delta)},
		},
		Memo:        renderMemo(rule.Memo, exc, precision),
		PostingDate: postingDate,
		Status:      AdjDraft,
		PreparedAt:  now,
	}, nil
}

// primaryDelta is the signed correction the ledger account must receive.
func primaryDelta(exc *Exception) (*big.Int, error) {
	if !bookableKind(exc.Kind) {
		return nil, fmt.Errorf("%w: %s is a question about which transaction this is, "+
			"not a difference an entry can correct", ErrNotAdjustable, exc.Kind)
	}
	if exc.Amount == nil || exc.Amount.Sign() == 0 {
		return nil, fmt.Errorf("%w: the finding carries no amount", ErrNothingToAdjust)
	}
	switch exc.Kind {
	case ExcOrphanInLedger:
		return new(big.Int).Neg(exc.Amount), nil
	default:
		return new(big.Int).Set(exc.Amount), nil
	}
}

// renderMemo builds the entry description.
//
// An empty template uses the finding's own explanation, which already names the
// reference, the amount and the date. That is better than any boilerplate: the
// entry carries its own justification into the ledger.
//
// Unknown placeholders are left untouched rather than dropped. A memo that still
// reads "fee {{ref}}" tells the operator their template is wrong; a memo that
// silently loses the reference looks correct and is not.
func renderMemo(template string, exc *Exception, precision int) string {
	tpl := strings.TrimSpace(template)
	if tpl == "" {
		return truncateMemo(exc.Explanation)
	}
	amount := FormatAmount(exc.Amount, precision)
	replacer := strings.NewReplacer(
		"{{external_id}}", exc.ExternalID,
		"{{amount}}", amount,
		"{{date}}", calendarDate(exc.OccurredAt),
		"{{kind}}", exc.Kind,
		"{{exception_id}}", exc.ID,
		"{{run_id}}", exc.RunID,
		"{{source_id}}", exc.SourceID,
	)
	return truncateMemo(replacer.Replace(tpl))
}

// truncateMemo keeps a memo inside the column without cutting a UTF-8 sequence
// in half.
func truncateMemo(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxMemoLength {
		return s
	}
	cut := maxMemoLength
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return strings.TrimSpace(s[:cut])
}
