package reconciliation

// The cases of a run on the server. They are built once, by the same code as the local
// report, and stored with the run: the ledger may change later, and what was wrong at
// the time must not change with it.

import (
	"fmt"
	"math/big"
	"slices"
	"time"
)

// Case statuses. A case is open while any of its findings is.
const (
	CaseOpen    = "open"
	CaseDecided = "decided"
)

// maxCaseRows bounds the rows a case carries for each side. A line repeated a thousand
// times is one case; the first rows show it and the counts say how many there are.
const maxCaseRows = 20

// Case is one case of a run.
type Case struct {
	LocalCase
	RunID string `json:"run_id"`
	// Position is the order by severity and money, from 1.
	Position       int       `json:"position"`
	StatementCount int       `json:"statement_count"`
	LedgerCount    int       `json:"ledger_count"`
	Precision      int       `json:"precision"`
	CreatedAt      time.Time `json:"created_at"`

	// UnrecordedMinor and UnconfirmedMinor are the money of the case in minor units.
	UnrecordedMinor  *big.Int `json:"-"`
	UnconfirmedMinor *big.Int `json:"-"`

	// Status and Decision come from the findings when the case is read.
	Status   string        `json:"-"`
	Decision *CaseDecision `json:"-"`
}

// CaseDecision is the latest decision on the findings of a case.
type CaseDecision struct {
	Status     string    `json:"status"`
	Resolution string    `json:"resolution"`
	ResolvedBy string    `json:"resolved_by"`
	ResolvedAt time.Time `json:"resolved_at"`
}

// CaseSummary says how much of a run is still open.
type CaseSummary struct {
	Open    int `json:"open"`
	Decided int `json:"decided"`
	// Explained is how many of the open ones have a cause.
	Explained int              `json:"explained"`
	Totals    []LocalCaseTotal `json:"totals"`
	// Offsetting is true when the open differences cancel each other out: the balances
	// agree and the money does not.
	Offsetting bool `json:"offsetting"`
}

// BuildCases puts together the findings of a run. Pool is every candidate the matcher
// saw, and exceptions the findings as they were stored.
func BuildCases(run *Run, records []*Record, pool []*Candidate, pairs []*Pair, exceptions []*Exception, precision int) []*Case {
	if len(exceptions) == 0 {
		return nil
	}
	ledger := make([]*Record, 0, len(pool))
	for _, c := range pool {
		if c != nil && c.Amount != nil {
			ledger = append(ledger, &Record{
				ID: c.ID, Reference: c.Reference, Description: c.Description, Amount: c.Amount,
				Precision: precision, Currency: c.Currency, OccurredAt: c.OccurredAt, LedgerID: c.LedgerID,
			})
		}
	}
	b := draftCases(records, ledger, pairs, exceptions, precision)
	b.why = newInvestigator(b, records, ledger)
	built, _ := b.ordered()
	out := make([]*Case, len(built))
	for i, b := range built {
		out[i] = &Case{
			LocalCase: b.LocalCase, RunID: run.ID, Position: i + 1,
			StatementCount: len(b.Statement), LedgerCount: len(b.Ledger),
			Precision: precision, CreatedAt: run.CreatedAt,
			UnrecordedMinor: b.unrecorded, UnconfirmedMinor: b.unconfirmed,
		}
		out[i].Statement = slices.Clone(b.Statement[:min(len(b.Statement), maxCaseRows)])
		out[i].Ledger = slices.Clone(b.Ledger[:min(len(b.Ledger), maxCaseRows)])
	}
	return out
}

// summarizeCases adds up the open money. sums holds only open cases.
func summarizeCases(open, explained, decided int, sums caseSums, precision int) *CaseSummary {
	return &CaseSummary{Open: open, Explained: explained, Decided: decided, Totals: sums.list(precision, Portuguese), Offsetting: sums.offsetting()}
}

// offsetting reports whether the differences of every currency add up to zero. Money
// that came in or was not paid out leaves more than the ledger says; the rest, less.
func (s caseSums) offsetting() bool {
	net := map[string]*big.Int{}
	for key, tally := range s {
		if net[key.currency] == nil {
			net[key.currency] = new(big.Int)
		}
		if key.in == key.unrecorded {
			net[key.currency].Add(net[key.currency], tally.total)
		} else {
			net[key.currency].Sub(net[key.currency], tally.total)
		}
	}
	for _, sum := range net {
		if sum.Sign() != 0 {
			return false
		}
	}
	return len(net) > 0
}

// checkCaseStatus refuses a filter that no case could satisfy.
func checkCaseStatus(status string) error {
	switch status {
	case "", CaseOpen, CaseDecided:
		return nil
	}
	return fmt.Errorf("unknown case status %q", status)
}

func (c *Case) clone() *Case {
	out := *c
	out.Statement, out.Ledger, out.Findings = slices.Clone(c.Statement), slices.Clone(c.Ledger), slices.Clone(c.Findings)
	out.Causes = slices.Clone(c.Causes)
	out.UnrecordedMinor, out.UnconfirmedMinor = new(big.Int).Set(c.UnrecordedMinor), new(big.Int).Set(c.UnconfirmedMinor)
	if c.Decision != nil {
		decision := *c.Decision
		out.Decision = &decision
	}
	return &out
}
