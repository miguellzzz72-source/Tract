package dsl

import (
	"context"
	"errors"
	"math/big"
	"strings"

	"github.com/miguellzzz72-source/tract/workflow"
)

// LedgerFacts supplies a consistent, read-only account snapshot for one check.
// Account distinguishes a missing account (found=false) from a lookup failure.
// Two references to the same balance must return the same canonical ID.
type LedgerFacts interface {
	Account(ctx context.Context, reference, currency string) (facts AccountFacts, found bool, err error)
}

type AccountFacts struct {
	ID       string
	Currency string
	// Precision is zero only for a verified empty account with no posting
	// history. The compiler then checks for a single scale across its uses.
	Precision      int
	AllowOverdraft bool
	AvailableMinor *big.Int
}

type posting struct {
	debitID string
	credits map[string]*big.Int
}

func (c *compiler) checkLedger(ctx context.Context, ledger LedgerFacts, def *workflow.Definition, transfers []*transfer, graphOK bool) {
	type request struct{ ref, currency string }
	type result struct {
		facts AccountFacts
		found bool
		err   error
	}
	cache := make(map[request]result)
	assignedPrecision := make(map[string]int)
	lookup := func(t *transfer, field value, ref string) (AccountFacts, bool) {
		if ref == "" || t.config.Currency == "" {
			return AccountFacts{}, false
		}
		key := request{ref, t.config.Currency}
		r, cached := cache[key]
		if !cached {
			r.facts, r.found, r.err = ledger.Account(ctx, key.ref, key.currency)
			cache[key] = r
		}
		if r.err != nil {
			code := "LEDGER_FACTS_UNAVAILABLE"
			if errors.Is(r.err, errAccountPrecision) {
				code = "ACCOUNT_PRECISION_UNCERTAIN"
			}
			field.error(code, "lookup account %q: %v", ref, r.err)
			return AccountFacts{}, false
		}
		if !r.found {
			field.error("ACCOUNT_NOT_FOUND", "account %q does not exist for %s", ref, t.config.Currency)
			return AccountFacts{}, false
		}
		a := r.facts
		if a.ID == "" || a.Currency == "" {
			field.error("INCOMPLETE_ACCOUNT_FACTS", "account %q needs a canonical ID and currency", ref)
			return AccountFacts{}, false
		}
		if a.Currency != t.config.Currency {
			field.error("CURRENCY_MISMATCH", "account %q uses %s, not %s", ref, a.Currency, t.config.Currency)
			return a, false
		}
		if a.AvailableMinor == nil || a.Precision < 0 || (a.Precision == 0 && a.AvailableMinor.Sign() != 0) {
			field.error("INCOMPLETE_ACCOUNT_FACTS", "account %q needs a known available balance and an unambiguous precision", ref)
			return a, false
		}
		precision := t.config.Precision
		if a.Precision == 0 && precision > 0 {
			// Use the canonical ID so an indicator and an explicit balance ID
			// cannot give the same empty account different units.
			if assignedPrecision[a.ID] == 0 {
				assignedPrecision[a.ID] = precision
			}
			a.Precision = assignedPrecision[a.ID]
		}
		if precision != 0 && a.Precision != precision {
			field.error("PRECISION_MISMATCH", "account %q uses precision %d, not %d", ref, a.Precision, precision)
		}
		return a, precision > 0 && a.Precision == precision
	}

	openings := make(map[string]*big.Int)
	postings := make([]*posting, len(transfers))
	for i, t := range transfers {
		if t == nil {
			continue
		}
		source, ok := lookup(t, t.source, t.config.Source)
		if t.fundsNeeded && source.AllowOverdraft && !t.config.AllowOverdraft {
			t.requireFunds.error("FUNDS_OVERDRAFT_CONFLICT", "source account %q permits overdraft", t.config.Source)
		}
		resolved := ok && len(def.Nodes[i].Config) != 0
		seen := map[string]string{source.ID: t.config.Source}
		credits := make(map[string]*big.Int, len(t.legs))
		for _, leg := range t.legs {
			dest, ok := lookup(t, leg.field, leg.ref)
			if previous, repeated := seen[dest.ID]; repeated && dest.ID != "" {
				if previous != leg.ref {
					leg.field.error("REPEATED_ACCOUNT", "accounts %q and %q resolve to the same balance", previous, leg.ref)
				}
				resolved = false
			}
			if ok && leg.minor != nil {
				seen[dest.ID] = leg.ref
				credits[dest.ID] = leg.minor
			} else {
				resolved = false
			}
		}
		if resolved {
			openings[source.ID] = source.AvailableMinor
			postings[i] = &posting{source.ID, credits}
		}
	}
	if graphOK && len(openings) > 0 {
		checkBalances(def, transfers, postings, openings)
	}
}

func checkBalances(def *workflow.Definition, transfers []*transfer, postings []*posting, openings map[string]*big.Int) {
	idx := make(map[string]int, len(def.Nodes))
	outgoing := make([][]workflow.Edge, len(def.Nodes))
	incoming := make([]int, len(def.Nodes))
	start := 0
	for i, node := range def.Nodes {
		idx[node.ID] = i
		if node.Type == workflow.NodeTrigger {
			start = i
		}
	}
	for _, edge := range def.Edges {
		from, to := idx[edge.From], idx[edge.To]
		outgoing[from] = append(outgoing[from], edge)
		incoming[to]++
	}
	// The shared validator already established a reachable DAG. Topological
	// order makes every predecessor available before a join.
	order := []int{start}
	for i := 0; i < len(order); i++ {
		for _, edge := range outgoing[order[i]] {
			next := idx[edge.To]
			incoming[next]--
			if incoming[next] == 0 {
				order = append(order, next)
			}
		}
	}

	// Work one debited account at a time. The minimum at a join is the worst
	// starting balance for its next debit; summing branches would invent a
	// route the executor can never take. Consider each conditional edge as
	// possible, but nothing after the first unconditional one can be taken.
	checked := make(map[string]bool, len(openings))
	for _, p := range postings {
		if p == nil || checked[p.debitID] {
			continue
		}
		id := p.debitID
		checked[id] = true
		balance := make([]*big.Int, len(def.Nodes))
		balance[start] = openings[id]
		for _, i := range order {
			current := balance[i]
			if current == nil || (postings[i] == nil && def.Nodes[i].Type == workflow.NodeAction) {
				// An uncheckable action blocks only the paths through it.
				continue
			}
			if p := postings[i]; p != nil {
				t := transfers[i]
				if p.debitID == id {
					current = new(big.Int).Sub(current, t.minor)
					if current.Sign() < 0 && !t.config.AllowOverdraft {
						t.source.error("POSSIBLE_NEGATIVE_BALANCE", "a path can leave %q at %s minor units without allow_overdraft", t.config.Source, current)
					}
				}
				if credit := p.credits[id]; credit != nil {
					current = new(big.Int).Add(current, credit)
				}
			}
			// The executor takes the first edge whose condition is true, so a
			// later edge repeating a predicate already seen at this node is
			// unreachable: when the predicate holds the first copy wins, and
			// when it does not, neither can. Following it would let a debit
			// that never runs reject the workflow.
			seen := make(map[string]bool, len(outgoing[i]))
			for _, edge := range outgoing[i] {
				condition := strings.TrimSpace(edge.Condition)
				if condition != "" {
					if seen[condition] {
						continue
					}
					seen[condition] = true
				}
				next := idx[edge.To]
				if balance[next] == nil || current.Cmp(balance[next]) < 0 {
					balance[next] = current
				}
				if condition == "" {
					break
				}
			}
		}
	}
}
