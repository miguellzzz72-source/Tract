package reconciliation

// Why a difference is there.
//
// A case says what does not add up. A cause says why, and shows the rows that prove it: this
// deposit is those four sales together, this amount was typed with two digits swapped. It is
// worked out from the files and nothing else, so the same files always have the same causes and
// anybody can check one with a calculator.
//
// Arithmetic can lie: with enough sales, some four of them add up to anything. So each search
// counts how many combinations it tried and how likely one was to fit by chance. What would
// rarely fit by chance is proved, what might is likely, and the rest is not said.

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"
)

// What a cause can be.
const (
	CauseFee            = "fee"
	CauseRefund         = "refund"
	CauseReturned       = "returned"
	CausePaidTogether   = "paid_together"
	CauseFeeWithheld    = "fee_withheld"
	CauseTyping         = "typing_error"
	CauseOpposite       = "opposite_direction"
	CauseInstallment    = "installment"
	CauseStillToCome    = "still_to_come"
	CauseWaiting        = "waiting_payment"
	CausePaymentFailed  = "payment_failed"
	CauseNotYetReleased = "not_yet_released"
)

// How sure a cause is.
const (
	CauseProved = "proved"
	CauseLikely = "likely"
)

// Cause is one explanation of a case. Statement and Ledger are the rows it stands on that are
// not already in the case.
type Cause struct {
	Kind           string       `json:"kind"`
	Certainty      string       `json:"certainty"`
	Title          string       `json:"title"`
	Explanation    string       `json:"explanation"`
	Suggestion     string       `json:"suggestion"`
	Statement      []LocalLine  `json:"statement,omitempty"`
	StatementCount int          `json:"statement_count,omitempty"`
	Ledger         []LocalEntry `json:"ledger,omitempty"`
	LedgerCount    int          `json:"ledger_count,omitempty"`
	// Findings are those of the other cases this cause explains too, so one decision can close
	// them all. A deposit lists its sales. A sale lists nothing, or closing one would leave the
	// rest without the deposit that explains them.
	Findings []string `json:"exception_ids,omitempty"`
}

const (
	// maxCauseFindings is what one request to decide takes.
	maxCauseFindings = 1000
	// maxCauses is how many a case shows. Past that they are guesses and not help.
	maxCauses = 2
	// nearDays is how far apart two rows of the same event may be without a reference.
	nearDays = 10
	// slipDays is the same for an amount that was typed wrong.
	slipDays = 4
	// seenRates is how many sales have to show a fee before it counts as the fee of the others.
	seenRates = 3
	// lumpDays is how far back a deposit may reach for the sales it pays.
	lumpDays = 45
	// returnDays is how long after a payment its refund is looked for.
	returnDays = 180
	// maxLooks bounds the work of a pass. A file where nothing matches has nothing to explain one
	// by one, and the same files always stop at the same place.
	maxLooks = 4_000_000
)

// chance is the odds, in parts per million, that an amount fits one of so many tries by luck.
// A round amount is common, so 200.00 proves much less than 187.43. About half the prices are
// taken to be round.
func chance(tries int, amount *big.Int) int {
	space := new(big.Int).Abs(amount)
	ten, rest := big.NewInt(10), new(big.Int)
	for space.Cmp(ten) > 0 {
		next, _ := new(big.Int).QuoRem(space, ten, rest)
		if rest.Sign() != 0 {
			break
		}
		space = next
	}
	if space.Cmp(new(big.Int).Abs(amount)) != 0 {
		space = new(big.Int).Lsh(space, 1)
	}
	if space.Sign() == 0 {
		return 1_000_000
	}
	odds := new(big.Int).Div(big.NewInt(int64(tries)*1_000_000), space)
	if !odds.IsInt64() || odds.Int64() > 1_000_000 {
		return 1_000_000
	}
	return int(odds.Int64())
}

// certaintyOf turns the odds into what may be said. Empty means nothing.
func certaintyOf(odds int) string {
	switch {
	case odds <= 2_000: // one in five hundred
		return CauseProved
	case odds <= 100_000: // one in ten
		return CauseLikely
	}
	return ""
}

// explained says how many of the cases have a cause, and nothing when none has.
func (l Language) explained(cases []LocalCase) string {
	known := 0
	for _, c := range cases {
		if len(c.Causes) > 0 {
			known++
		}
	}
	switch {
	case known == 0:
		return ""
	case known == len(cases):
		return l.T("A causa de todos foi encontrada.")
	}
	return fmt.Sprintf(l.T("A causa de %d deles foi encontrada."), known)
}

// investigator looks for the causes of the cases of one pass.
type investigator struct {
	b *caseBuilder
	// lines and entries are the rows without a pair, in order of day.
	lines, entries []*Record
	// loose are entries paired by amount and date alone. A deposit that pays a whole day may
	// show that one of them went to the wrong line.
	loose     []*Record
	statement []*Record
	// rates are the fees seen in other pairs of this pass, in basis points, the commonest first.
	rates []int
	// wait is the longest a matched sale took to be paid, and waits how many were measured.
	wait, waits int
	last        time.Time
	// payers and paidBy are the deposits that pay several sales at once.
	payers map[string]*lump
	paidBy map[string]*lump
	looks  int
}

// look spends n of the work left, and says whether there was enough.
func (in *investigator) look(n int) bool {
	in.looks += n
	return in.looks <= maxLooks
}

// lump is one deposit that pays several sales.
type lump struct {
	line  *Record
	sales []*Record
	// left is a sale of those days that the deposit does not pay.
	left *Record
	// loose is how many of the sales were paired with another line.
	loose     int
	rate      int
	certainty string
}

// sameReference says whether two rows name the same thing.
func sameReference(a, b *Record) bool {
	x, y := strings.TrimSpace(a.Reference), strings.TrimSpace(b.Reference)
	return x != "" && strings.EqualFold(x, y)
}

func dayOf(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

func daysBetween(from, to time.Time) int { return int(dayOf(to).Sub(dayOf(from)).Hours() / 24) }

func newInvestigator(b *caseBuilder, statement, ledger []*Record) *investigator {
	in := &investigator{b: b, statement: statement, payers: map[string]*lump{}, paidBy: map[string]*lump{}}
	byDay := func(x, y *Record) int { return cmp.Or(x.OccurredAt.Compare(y.OccurredAt), cmp.Compare(x.ID, y.ID)) }
	rates := map[int]int{}
	for _, r := range statement {
		if r.OccurredAt.After(in.last) {
			in.last = r.OccurredAt
		}
		pair := b.pairs[r.ID]
		if pair == nil {
			in.lines = append(in.lines, r)
			continue
		}
		if len(pair.InternalIDs) != 1 || b.entries[pair.InternalIDs[0]] == nil || r.Amount.Sign() <= 0 {
			continue
		}
		entry := b.entries[pair.InternalIDs[0]]
		if days := daysBetween(entry.OccurredAt, r.OccurredAt); days >= 0 {
			in.waits++
			in.wait = max(in.wait, days)
		}
		if sameReference(r, entry) {
			rates[rateOf(r.Amount, entry.Amount)]++
		}
	}
	// A sale whose payment is too short to be a pair shows the fee as well.
	for key, lines := range b.statement {
		if entries := b.ledger[key]; key.reference != "" && len(lines) == 1 && len(entries) == 1 && b.pairs[lines[0].ID] == nil {
			rates[rateOf(lines[0].Amount, entries[0].Amount)]++
		}
	}
	delete(rates, 0)
	for _, r := range ledger {
		if line := b.takenBy[r.ID]; line == nil {
			in.entries = append(in.entries, r)
		} else if !sameReference(line, r) && len(b.pairs[line.ID].InternalIDs) == 1 {
			in.loose = append(in.loose, r)
		}
	}
	slices.SortFunc(in.lines, byDay)
	slices.SortFunc(in.entries, byDay)
	for bps, seen := range rates {
		if seen >= seenRates {
			in.rates = append(in.rates, bps)
		}
	}
	slices.SortFunc(in.rates, func(x, y int) int { return cmp.Or(cmp.Compare(rates[y], rates[x]), cmp.Compare(x, y)) })
	in.rates = in.rates[:min(len(in.rates), 5)]
	in.findLumps()
	return in
}

// of lists the causes of a case, the surest first.
func (in *investigator) of(d *draftCase) []Cause {
	var found []Cause
	add := func(c *Cause) {
		if c != nil && c.Certainty != "" {
			found = append(found, *c)
		}
	}
	switch d.kind {
	case CaseNotInLedger:
		line := d.statement[0]
		add(in.lumpOfLine(line))
		add(in.refund(line))
		add(in.fee(line))
		add(in.returned(line))
		add(in.slipOfLine(line))
	case CaseNotInStatement:
		entry := d.ledger[0]
		add(in.lumpOfEntry(entry))
		add(in.slipOfEntry(entry))
		add(in.stillToCome(entry))
	case CaseAmountDiffers:
		if len(d.statement) == 1 && len(d.ledger) == 1 {
			line, entry := d.statement[0], d.ledger[0]
			add(in.slipOfPair(line, entry))
			add(in.twoSales(line, entry))
			add(in.installment(line, entry))
			add(in.withheld(line, entry))
		}
	}
	slices.SortStableFunc(found, func(x, y Cause) int {
		return cmp.Compare(boolRank(x.Certainty == CauseProved), boolRank(y.Certainty == CauseProved))
	})
	if len(found) > 0 && found[0].Certainty == CauseProved {
		// A proof leaves no room for a guess.
		found = slices.DeleteFunc(found, func(c Cause) bool { return c.Certainty != CauseProved })
	}
	return found[:min(len(found), maxCauses)]
}

func boolRank(first bool) int {
	if first {
		return 0
	}
	return 1
}

// cause builds one, with the rows that prove it.
func (in *investigator) cause(kind, certainty, title, explanation, suggestion string, lines, entries []*Record) *Cause {
	c := &Cause{Kind: kind, Certainty: certainty, Title: title, Explanation: explanation, Suggestion: suggestion,
		StatementCount: len(lines), LedgerCount: len(entries)}
	for _, r := range lines[:min(len(lines), maxCaseRows)] {
		c.Statement = append(c.Statement, localLine(r, in.b.precision))
	}
	for _, r := range entries[:min(len(entries), maxCaseRows)] {
		c.Ledger = append(c.Ledger, localEntry(r, in.b.precision))
	}
	return c
}

// closes adds the findings of the cases those rows are in. A row two mistakes share keeps its own
// case: only the plain "one side has it" ones end with this cause.
func (in *investigator) closes(c *Cause, rows ...*Record) *Cause {
	for _, r := range rows {
		d := in.b.draftOf[r.ID]
		if d == nil || (d.kind != CaseNotInLedger && d.kind != CaseNotInStatement) {
			continue
		}
		for _, exc := range d.findings {
			if len(c.Findings) < maxCauseFindings {
				c.Findings = append(c.Findings, exc.ID)
			}
		}
	}
	return c
}

func (in *investigator) money(amount *big.Int, r *Record) string {
	return in.b.l.Money(FormatAmount(new(big.Int).Abs(amount), in.b.precision), r.Currency)
}

func (in *investigator) day(r *Record) string { return in.b.l.day(r.OccurredAt) }

// name is how a row is called in a sentence.
func (in *investigator) name(r *Record) string {
	if ref := strings.TrimSpace(r.Reference); ref != "" {
		return ref
	}
	return in.b.l.T("de") + " " + in.day(r)
}

// rateOf is what was kept from a sale, in basis points, when it looks like a fee.
func rateOf(paid, sale *big.Int) int {
	if sale.Sign() <= 0 || paid.Sign() <= 0 || paid.Cmp(sale) >= 0 {
		return 0
	}
	kept := new(big.Int).Sub(sale, paid)
	// Half a basis point up, so 2.99% does not read as 2.98%.
	bps := new(big.Int).Mul(kept, big.NewInt(20_000))
	bps.Add(bps, sale).Div(bps, new(big.Int).Mul(sale, big.NewInt(2)))
	if !bps.IsInt64() || bps.Int64() > 1500 {
		return 0
	}
	return int(bps.Int64())
}

// netOf takes a fee off a sale, rounded to the cent as providers do.
func netOf(sale *big.Int, bps int) *big.Int {
	fee := new(big.Int).Mul(sale, big.NewInt(int64(bps)))
	fee.Add(fee, big.NewInt(5_000)).Div(fee, big.NewInt(10_000))
	return fee.Sub(sale, fee)
}
