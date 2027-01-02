package reconciliation

// Cases put the findings of a local report in the words of whoever has to act on them.
//
// A finding is about one row. One mistake often leaves two: a refund of 899,00 where the
// book says 89,90 is a line without an entry and an entry without a line. A case holds
// both, says what happened and how much money is in it.
//
// The matcher has already decided what matches. Nothing here pairs rows again: findings
// are only joined when they carry the very same reference, currency and direction, and
// every finding belongs to exactly one case.

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// Case kinds.
const (
	CaseAmountDiffers       = "amount_differs"
	CaseRepeatedInStatement = "repeated_in_statement"
	CaseRepeatedInLedger    = "repeated_in_ledger"
	CaseNotInStatement      = "not_in_statement"
	CaseNotInLedger         = "not_in_ledger"
	CaseAmbiguous           = "ambiguous"
	CaseDatesApart          = "dates_apart"
)

// LocalCase is one thing to look into, with the rows of both sides that prove it.
type LocalCase struct {
	ID            string       `json:"id"`
	Kind          string       `json:"kind"`
	Title         string       `json:"title"`
	Severity      string       `json:"severity"`
	SeverityLabel string       `json:"severity_label"`
	Explanation   string       `json:"explanation"`
	Suggestion    string       `json:"suggestion"`
	Statement     []LocalLine  `json:"statement"`
	Ledger        []LocalEntry `json:"ledger"`
	Findings      []string     `json:"findings"`
	// Unrecorded is money the statement moved and the ledger does not explain;
	// Unconfirmed is money the ledger claims and the statement does not show.
	Unrecorded  string `json:"unrecorded"`
	Unconfirmed string `json:"unconfirmed"`
	Currency    string `json:"currency"`
	MoneyIn     bool   `json:"money_in"`
	// Causes say why, the surest first. See cause.go.
	Causes []Cause `json:"causes,omitempty"`
	// claimedIn is the direction of the ledger side. It only differs from MoneyIn for
	// cents, when the matcher's tolerance pairs 0,10 in with 0,10 out.
	claimedIn bool
}

// LocalCaseTotal adds up one kind of difference in one currency.
type LocalCaseTotal struct {
	Label    string `json:"label"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Cases    int    `json:"cases"`
}

// refKey is what two rows must share to be about the same thing.
type refKey struct {
	reference, currency string
	in                  bool
}

type amountKey struct {
	refKey
	amount string
}

func keyOf(r *Record) refKey {
	return refKey{strings.ToUpper(strings.TrimSpace(r.Reference)), r.Currency, r.Amount.Sign() > 0}
}

func amountKeyOf(r *Record) amountKey { return amountKey{keyOf(r), r.Amount.String()} }

// draftCase is a case while its rows are still records.
type draftCase struct {
	kind              string
	statement, ledger []*Record
	// surplus holds the repeated rows nothing explains. Only they count as money: the
	// others have a pair, and any difference in it is a case of its own.
	surplus  []*Record
	findings []*Exception
}

type caseBuilder struct {
	// why finds the causes. It is set once every row has its case.
	why       *investigator
	l         Language
	precision int
	pairs     map[string]*Pair // by statement id
	entries   map[string]*Record
	statement map[refKey][]*Record
	ledger    map[refKey][]*Record
	takenBy   map[string]*Record // ledger id to the statement line that took it
	// Rows with a pair and a reference, to find what a row without one repeats.
	pairedLines, pairedEntries map[amountKey][]*Record
	drafts                     []*draftCase
	draftOf                    map[string]*draftCase // by statement or ledger id
	byRepeated                 map[string]*draftCase
	ofPair                     map[string]*draftCase // by statement id, for findings about the pair itself
}

// buildCases groups the findings. Exceptions must be the ones the report lists.
func buildCases(statement, ledger []*Record, pairs []*Pair, exceptions []*Exception, precision int, l Language) ([]LocalCase, []LocalCaseTotal) {
	b := draftCases(statement, ledger, pairs, exceptions, precision)
	b.l = l
	b.why = newInvestigator(b, statement, ledger)
	built, sums := b.ordered()
	out := make([]LocalCase, len(built))
	for i, c := range built {
		out[i] = c.LocalCase
	}
	return out, sums.list(precision, l)
}

// draftCases decides which findings and rows belong together.
func draftCases(statement, ledger []*Record, pairs []*Pair, exceptions []*Exception, precision int) *caseBuilder {
	b := &caseBuilder{
		precision: precision, pairs: map[string]*Pair{}, entries: map[string]*Record{},
		statement: map[refKey][]*Record{}, ledger: map[refKey][]*Record{},
		takenBy: map[string]*Record{}, draftOf: map[string]*draftCase{}, byRepeated: map[string]*draftCase{},
		ofPair: map[string]*draftCase{}, pairedLines: map[amountKey][]*Record{}, pairedEntries: map[amountKey][]*Record{},
	}
	lines := map[string]*Record{}
	for _, r := range statement {
		lines[r.ID] = r
		b.statement[keyOf(r)] = append(b.statement[keyOf(r)], r)
	}
	for _, r := range ledger {
		b.entries[r.ID] = r
		b.ledger[keyOf(r)] = append(b.ledger[keyOf(r)], r)
	}
	for _, p := range pairs {
		b.pairs[p.ExternalID] = p
		for _, id := range p.InternalIDs {
			b.takenBy[id] = lines[p.ExternalID]
		}
	}
	for _, r := range statement {
		if key := amountKeyOf(r); key.reference != "" && b.pairs[r.ID] != nil {
			b.pairedLines[key] = append(b.pairedLines[key], r)
		}
	}
	for _, r := range ledger {
		if key := amountKeyOf(r); key.reference != "" && b.takenBy[r.ID] != nil {
			b.pairedEntries[key] = append(b.pairedEntries[key], r)
		}
	}

	// Rows without a pair first: they may bring a pair's own finding into their case.
	for _, exc := range exceptions {
		switch exc.Kind {
		case ExcMissingInLedger:
			b.addLine(lines[exc.RecordID], exc)
		case ExcOrphanInLedger:
			b.addEntry(b.entries[firstID(exc.InternalIDs)], exc)
		}
	}
	for _, exc := range exceptions {
		if exc.Kind != ExcMissingInLedger && exc.Kind != ExcOrphanInLedger {
			b.addPaired(lines[exc.RecordID], exc)
		}
	}
	return b
}

func (b *caseBuilder) open(kind string, exc *Exception, statement, ledger []*Record) *draftCase {
	d := &draftCase{kind: kind, statement: statement, ledger: ledger, findings: []*Exception{exc}}
	b.drafts = append(b.drafts, d)
	for _, r := range slices.Concat(statement, ledger) {
		if _, taken := b.draftOf[r.ID]; !taken {
			b.draftOf[r.ID] = d
		}
	}
	return d
}

// addLine places a statement line that no ledger entry explains.
func (b *caseBuilder) addLine(line *Record, exc *Exception) {
	if line == nil {
		return
	}
	if d := b.joinCounterpart(line, exc); d != nil {
		return
	}
	if entry := b.onlyCounterpart(line); entry != nil {
		b.open(b.counterpartKind(line, entry), exc, []*Record{line}, []*Record{entry})
		return
	}
	paired := b.pairedLines[amountKeyOf(line)]
	if len(paired) == 0 {
		b.open(CaseNotInLedger, exc, []*Record{line}, nil)
		return
	}
	id := fmt.Sprintf("s%v", amountKeyOf(line))
	if d := b.byRepeated[id]; d != nil {
		d.statement, d.surplus, d.findings = append(d.statement, line), append(d.surplus, line), append(d.findings, exc)
		b.draftOf[line.ID] = d
		return
	}
	var entries []*Record
	for _, r := range paired {
		for _, entryID := range b.pairs[r.ID].InternalIDs {
			entries = append(entries, b.entries[entryID])
		}
	}
	d := b.open(CaseRepeatedInStatement, exc, append(slices.Clone(paired), line), entries)
	d.surplus = []*Record{line}
	b.byRepeated[id] = d
}

// addEntry places a ledger entry the statement does not show.
func (b *caseBuilder) addEntry(entry *Record, exc *Exception) {
	if entry == nil {
		return
	}
	if d := b.joinCounterpart(entry, exc); d != nil {
		return
	}
	if line := b.onlyCounterpart(entry); line != nil {
		b.open(b.counterpartKind(line, entry), exc, []*Record{line}, []*Record{entry})
		return
	}
	paired := b.pairedEntries[amountKeyOf(entry)]
	if len(paired) == 0 {
		b.open(CaseNotInStatement, exc, nil, []*Record{entry})
		return
	}
	id := fmt.Sprintf("l%v", amountKeyOf(entry))
	if d := b.byRepeated[id]; d != nil {
		d.ledger, d.surplus, d.findings = append(d.ledger, entry), append(d.surplus, entry), append(d.findings, exc)
		b.draftOf[entry.ID] = d
		return
	}
	var lines []*Record
	for _, r := range paired {
		if line := b.takenBy[r.ID]; !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	d := b.open(CaseRepeatedInLedger, exc, lines, append(slices.Clone(paired), entry))
	d.surplus = []*Record{entry}
	b.byRepeated[id] = d
}

// joinCounterpart adds the second finding of a case that already has both rows.
func (b *caseBuilder) joinCounterpart(r *Record, exc *Exception) *draftCase {
	d := b.draftOf[r.ID]
	if d == nil || (d.kind != CaseAmountDiffers && d.kind != CaseDatesApart) {
		return nil
	}
	d.findings = append(d.findings, exc)
	return d
}

// onlyCounterpart is the row on the other side with the same reference, when the
// reference names one row on each side of the whole input and neither has a pair. With
// more rows the reference is a customer's or a batch's, and choosing would be a guess.
func (b *caseBuilder) onlyCounterpart(r *Record) *Record {
	key := keyOf(r)
	if key.reference == "" || len(b.statement[key]) != 1 || len(b.ledger[key]) != 1 {
		return nil
	}
	line, entry := b.statement[key][0], b.ledger[key][0]
	if b.pairs[line.ID] != nil || b.takenBy[entry.ID] != nil {
		return nil
	}
	if r == line {
		return entry
	}
	return line
}

func (b *caseBuilder) counterpartKind(line, entry *Record) string {
	if line.Amount.Cmp(entry.Amount) == 0 {
		return CaseDatesApart
	}
	return CaseAmountDiffers
}

// addPaired places a finding about a pair: ambiguous, amount or date.
func (b *caseBuilder) addPaired(line *Record, exc *Exception) {
	if line == nil {
		return
	}
	pair := b.pairs[line.ID]
	if d := b.draftOf[line.ID]; d != nil && b.covers(d, exc, pair) {
		d.findings = append(d.findings, exc)
		return
	}
	kind := map[string]string{
		ExcAmountMismatch: CaseAmountDiffers, ExcAmbiguousMatch: CaseAmbiguous, ExcDateMismatch: CaseDatesApart,
	}[exc.Kind]
	var entries []*Record
	for _, id := range exc.InternalIDs {
		if entry := b.entries[id]; entry != nil {
			entries = append(entries, entry)
		}
	}
	if d := b.ofPair[line.ID]; d != nil {
		d.findings = append(d.findings, exc)
		if kind == CaseAmountDiffers {
			d.kind, d.ledger = kind, entries
		}
		return
	}
	if kind == CaseAmbiguous && pair != nil {
		for _, alt := range pair.Alternatives {
			if entry := b.entries[alt.InternalID]; entry != nil {
				entries = append(entries, entry)
			}
		}
	}
	b.ofPair[line.ID] = b.open(kind, exc, []*Record{line}, entries)
}

// covers reports whether a case already tells what a pair's finding says: an ambiguity
// between the very entries it lists. Anything else gets a case of its own.
func (b *caseBuilder) covers(d *draftCase, exc *Exception, pair *Pair) bool {
	if d.kind != CaseRepeatedInLedger || exc.Kind != ExcAmbiguousMatch || pair == nil {
		return false
	}
	return !slices.ContainsFunc(pair.Alternatives, func(alt Alternative) bool {
		return !slices.Contains(d.ledger, b.entries[alt.InternalID])
	})
}

// builtCase is a finished case with its money in minor units.
type builtCase struct {
	LocalCase
	unrecorded, unconfirmed *big.Int
}

func (c builtCase) money() *big.Int { return new(big.Int).Add(c.unrecorded, c.unconfirmed) }

// ordered finishes the cases, the most serious and the most money first.
func (b *caseBuilder) ordered() ([]builtCase, caseSums) {
	rank := map[string]int{SeverityHigh: 0, SeverityMedium: 1, SeverityLow: 2}
	list := make([]builtCase, 0, len(b.drafts))
	sums := caseSums{}
	for _, d := range b.drafts {
		c, unrecorded, unconfirmed := b.describe(d)
		sums.add(c, unrecorded, unconfirmed)
		list = append(list, builtCase{c, unrecorded, unconfirmed})
	}
	slices.SortStableFunc(list, func(x, y builtCase) int {
		return cmp.Or(cmp.Compare(rank[x.Severity], rank[y.Severity]), y.money().Cmp(x.money()))
	})
	for i := range list {
		list[i].ID = fmt.Sprintf("caso_%04d", i+1)
	}
	return list, sums
}

// describe turns a draft into the case of the report, with the money in it.
func (b *caseBuilder) describe(d *draftCase) (c LocalCase, unrecorded, unconfirmed *big.Int) {
	first := slices.Concat(d.statement, d.ledger)[0]
	c = LocalCase{
		Kind: d.kind, Severity: SeverityLow, Currency: first.Currency, MoneyIn: first.Amount.Sign() > 0,
		Statement: make([]LocalLine, 0, len(d.statement)), Ledger: make([]LocalEntry, 0, len(d.ledger)),
	}
	for _, r := range d.statement {
		c.Statement = append(c.Statement, localLine(r, b.precision))
	}
	for _, r := range d.ledger {
		c.Ledger = append(c.Ledger, localEntry(r, b.precision))
	}
	for _, exc := range d.findings {
		c.Findings = append(c.Findings, exc.ID)
		if exc.Severity == SeverityHigh || (exc.Severity == SeverityMedium && c.Severity == SeverityLow) {
			c.Severity = exc.Severity
		}
	}
	c.SeverityLabel = b.l.T(LocalSeverityLabel(c.Severity))
	c.claimedIn = c.MoneyIn
	if len(d.ledger) > 0 {
		c.claimedIn = sumRecordAmounts(d.ledger).Sign() > 0
	}

	unrecorded, unconfirmed = new(big.Int), new(big.Int)
	switch d.kind {
	case CaseAmbiguous, CaseDatesApart:
	case CaseRepeatedInStatement:
		unrecorded.Abs(sumRecordAmounts(d.surplus))
	case CaseRepeatedInLedger:
		unconfirmed.Abs(sumRecordAmounts(d.surplus))
	default:
		unrecorded, unconfirmed = difference(sumRecordAmounts(d.statement), sumRecordAmounts(d.ledger))
	}
	c.Unrecorded, c.Unconfirmed = FormatAmount(unrecorded, b.precision), FormatAmount(unconfirmed, b.precision)
	b.write(&c, d)
	if b.why != nil {
		c.Causes = b.why.of(d)
	}
	return c, unrecorded, unconfirmed
}

// difference splits what the two sides disagree about. Amounts in opposite directions
// share nothing, so each one stands in full.
func difference(statement, ledger *big.Int) (unrecorded, unconfirmed *big.Int) {
	moved, claimed := new(big.Int).Abs(statement), new(big.Int).Abs(ledger)
	if statement.Sign()*ledger.Sign() < 0 {
		return moved, claimed
	}
	gap := new(big.Int).Sub(moved, claimed)
	if gap.Sign() >= 0 {
		return gap, new(big.Int)
	}
	return new(big.Int), gap.Neg(gap)
}
