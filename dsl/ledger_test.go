package dsl_test

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/dsl"
)

type fakeLedger map[string]dsl.AccountFacts

func (f fakeLedger) Account(_ context.Context, ref, _ string) (dsl.AccountFacts, bool, error) {
	fact, ok := f[ref]
	return fact, ok, nil
}

func account(id string, minor int64) dsl.AccountFacts {
	return dsl.AccountFacts{ID: id, Currency: "BRL", Precision: 100, AvailableMinor: big.NewInt(minor)}
}

func TestCompileChecksLedgerFacts(t *testing.T) {
	const config = "nodes[1].config"
	for _, tc := range []struct {
		name, target, code, path string
		change                   func(*dsl.AccountFacts)
	}{
		{"missing source", "@tract_demo_buyer", "ACCOUNT_NOT_FOUND", config + ".source", nil},
		{"missing destination", "@tract_demo_seller", "ACCOUNT_NOT_FOUND", config + ".destinations[0].identifier", nil},
		{"source policy conflicts", "@tract_demo_buyer", "FUNDS_OVERDRAFT_CONFLICT", config + ".require_funds", func(a *dsl.AccountFacts) { a.AllowOverdraft = true }},
		{"different ledger currency", "@tract_demo_seller", "CURRENCY_MISMATCH", config + ".destinations[0].identifier", func(a *dsl.AccountFacts) { a.Currency = "USD" }},
		{"different ledger precision", "@tract_demo_platform", "PRECISION_MISMATCH", config + ".destinations[1].identifier", func(a *dsl.AccountFacts) { a.Precision = 1000 }},
		{"aliases merge the split legs", "@tract_demo_platform", "REPEATED_ACCOUNT", config + ".destinations[1].identifier", func(a *dsl.AccountFacts) { a.ID = "seller" }},
		{"incomplete snapshot", "@tract_demo_buyer", "INCOMPLETE_ACCOUNT_FACTS", config + ".source", func(a *dsl.AccountFacts) { a.AvailableMinor = nil }},
		{"nonempty balance with no scale", "@tract_demo_buyer", "INCOMPLETE_ACCOUNT_FACTS", config + ".source", func(a *dsl.AccountFacts) { a.Precision = 0 }},
		{"insufficient starting balance", "@tract_demo_buyer", "POSSIBLE_NEGATIVE_BALANCE", config + ".source", func(a *dsl.AccountFacts) { a.AvailableMinor = big.NewInt(99999) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := fakeLedger{
				"@tract_demo_buyer":    account("buyer", 100000),
				"@tract_demo_seller":   account("seller", 0),
				"@tract_demo_platform": account("platform", 0),
			}
			if tc.change == nil {
				delete(facts, tc.target)
			} else {
				changed := facts[tc.target]
				tc.change(&changed)
				facts[tc.target] = changed
			}
			def, diagnostics := dsl.Compile(t.Context(), []byte(marketplace(t)), facts)
			if def != nil {
				t.Fatal("invalid input produced a definition")
			}
			assertDiagnostic(t, diagnostics, tc.code, tc.path)
		})
	}
}

func TestCompileAssignsConsistentPrecisionToEmptyAccounts(t *testing.T) {
	const source = `
id: wfd_empty_account
name: credit an empty account before spending
nodes:
  - {id: start, type: trigger}
  - id: fund
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: '@seller', currency: BRL, precision: 100, amount: 20}
  - id: spend
    type: action
    activity: ledger.transfer
    config: {source: bln_seller, destination: platform, currency: BRL, precision: 100, amount: 10}
edges:
  - {from: start, to: fund}
  - {from: fund, to: spend}
`
	empty := dsl.AccountFacts{ID: "bln_seller", Currency: "BRL", AvailableMinor: big.NewInt(0)}
	facts := fakeLedger{
		"buyer":      account("bln_buyer", 2000),
		"@seller":    empty,
		"bln_seller": empty,
		"platform":   {ID: "bln_platform", Currency: "BRL", AvailableMinor: big.NewInt(0)},
	}
	def, diagnostics := dsl.Compile(t.Context(), []byte(source), facts)
	if def == nil || len(diagnostics) != 0 {
		t.Fatalf("consistent units with sufficient preceding credit should pass, got %+v", diagnostics)
	}

	mismatch := strings.Replace(source, "precision: 100, amount: 10", "precision: 1000, amount: 10", 1)
	def, diagnostics = dsl.Compile(t.Context(), []byte(mismatch), facts)
	if def != nil {
		t.Fatal("aliases must not assign different scales to one account")
	}
	assertDiagnostic(t, diagnostics, "PRECISION_MISMATCH", "nodes[2].config.source")
}

type failedLedger struct{}

func (failedLedger) Account(context.Context, string, string) (dsl.AccountFacts, bool, error) {
	return dsl.AccountFacts{}, false, errors.New("snapshot unavailable")
}

func TestCompileDistinguishesLedgerFailureFromMissingAccount(t *testing.T) {
	def, diagnostics := dsl.Compile(t.Context(), []byte(marketplace(t)), failedLedger{})
	if def != nil {
		t.Fatal("an unavailable ledger must not produce a checked definition")
	}
	assertDiagnostic(t, diagnostics, "LEDGER_FACTS_UNAVAILABLE", "nodes[1].config.source")
}

func TestCompileIgnoresPathsAfterAnUnconditionalEdge(t *testing.T) {
	const source = `
id: wfd_priority
name: priority payments
nodes:
  - {id: start, type: trigger}
  - id: first
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 20}
  - id: unreachable
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 200}
  - id: finish
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 80}
edges:
  - {from: start, to: first}
  - {from: start, to: unreachable}
  - {from: first, to: finish}
  - {from: unreachable, to: finish}
`
	facts := fakeLedger{"buyer": account("buyer-id", 10000), "seller": account("seller-id", 0)}
	def, diagnostics := dsl.Compile(t.Context(), []byte(source), facts)
	if def == nil || len(diagnostics) != 0 {
		t.Fatalf("the first edge always wins and leaves enough to finish, got %+v", diagnostics)
	}
	moreExpensive := strings.Replace(source, "amount: 80", "amount: 81", 1)
	_, diagnostics = dsl.Compile(t.Context(), []byte(moreExpensive), facts)
	assertDiagnostic(t, diagnostics, "POSSIBLE_NEGATIVE_BALANCE", "nodes[3].config.source")
}

func TestCompileIgnoresEdgesThatRepeatACondition(t *testing.T) {
	const source = `
id: wfd_duplicate_predicate
name: duplicate predicate
nodes:
  - {id: start, type: trigger}
  - {id: route, type: condition}
  - id: first
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 20}
  - id: duplicate
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 200}
  - id: finish
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 80}
edges:
  - {from: start, to: route}
  - {from: route, to: first, condition: 'route == first'}
  - {from: route, to: duplicate, condition: 'route == first'}
  - {from: first, to: finish}
  - {from: duplicate, to: finish}
`
	// The second edge repeats the first one's predicate, so it can never be
	// taken: its 200.00 must not count against a buyer holding 100.00, which
	// covers exactly 20.00 + 80.00 along the only live path.
	facts := fakeLedger{"buyer": account("buyer-id", 10000), "seller": account("seller-id", 0)}
	def, diagnostics := dsl.Compile(t.Context(), []byte(source), facts)
	if def == nil || len(diagnostics) != 0 {
		t.Fatalf("the repeated predicate is unreachable and must not be checked, got %+v", diagnostics)
	}

	// The same shape with a distinct predicate is reachable, and then the
	// debit does count — which is what makes the test above mean something.
	reachable := strings.Replace(source, "to: duplicate, condition: 'route == first'", "to: duplicate, condition: 'route == second'", 1)
	_, diagnostics = dsl.Compile(t.Context(), []byte(reachable), facts)
	assertDiagnostic(t, diagnostics, "POSSIBLE_NEGATIVE_BALANCE", "nodes[3].config.source")
}

func TestCompileChecksBalanceAlongAlternativePaths(t *testing.T) {
	const source = `
id: wfd_branch
name: branching payments
nodes:
  - {id: start, type: trigger}
  - {id: route, type: condition}
  - id: first
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 60}
  - id: second
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 20}
  - id: finish
    type: action
    activity: ledger.transfer
    config: {source: buyer, destination: seller, currency: BRL, precision: 100, amount: 40}
edges:
  - {from: start, to: route}
  - {from: route, to: first, condition: 'route == first'}
  - {from: route, to: second, condition: 'route == second'}
  - {from: first, to: finish}
  - {from: second, to: finish}
`
	for _, tc := range []struct{ name, before, after, code string }{
		{"alternative paths not added together", "amount: 40", "amount: 40", ""},
		{"one path overdraws", "amount: 40", "amount: 50", "POSSIBLE_NEGATIVE_BALANCE"},
		{"explicit overdraft", "amount: 40", "amount: 50, allow_overdraft: true", ""},
		{"credit from predecessor is available", "source: buyer, destination: seller, currency: BRL, precision: 100, amount: 60", "source: seller, destination: buyer, currency: BRL, precision: 100, amount: 60", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Deliberately reuse these pointers: the checker must not mutate facts.
			facts := fakeLedger{"buyer": account("buyer-id", 10000), "seller": account("seller-id", 10000)}
			def, diagnostics := dsl.Compile(t.Context(), []byte(strings.Replace(source, tc.before, tc.after, 1)), facts)
			if tc.code != "" {
				if def != nil {
					t.Fatal("invalid path produced a definition")
				}
				assertDiagnostic(t, diagnostics, tc.code, "nodes[4].config.source")
			} else if def == nil || len(diagnostics) != 0 {
				t.Fatalf("expected a definition, got %+v", diagnostics)
			}
			if facts["buyer"].AvailableMinor.Int64() != 10000 || facts["seller"].AvailableMinor.Int64() != 10000 {
				t.Fatal("compile mutated the ledger snapshot")
			}
		})
	}
}
