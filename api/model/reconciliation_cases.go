package model

import (
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// CaseResponse is one case of a run: the findings one mistake left, the rows of both
// sides that prove it and the money in it. Title, explanation and suggestion are the
// words of the report, in Brazilian Portuguese.
type CaseResponse struct {
	CaseID      string `json:"case_id"`
	RunID       string `json:"run_id"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
	Suggestion  string `json:"suggestion"`
	// Statement and Ledger hold the first rows. The counts say how many there are.
	Statement      []reconciliation.LocalLine   `json:"statement"`
	StatementCount int                          `json:"statement_count"`
	Ledger         []reconciliation.LocalEntry  `json:"ledger"`
	LedgerCount    int                          `json:"ledger_count"`
	ExceptionIDs   []string                     `json:"exception_ids"`
	Unrecorded     string                       `json:"unrecorded"`
	Unconfirmed    string                       `json:"unconfirmed"`
	Currency       string                       `json:"currency"`
	MoneyIn        bool                         `json:"money_in"`
	Decision       *reconciliation.CaseDecision `json:"decision,omitempty"`
	CreatedAt      time.Time                    `json:"created_at"`
}

// NewCaseResponses renders the cases of a run. named gives the ledger entries the
// identifier of the client's own system, when it is known.
func NewCaseResponses(list []*reconciliation.Case, named map[string]*reconciliation.LedgerEntry) []CaseResponse {
	out := make([]CaseResponse, 0, len(list))
	for _, c := range list {
		ledger := make([]reconciliation.LocalEntry, 0, len(c.Ledger))
		for _, entry := range c.Ledger {
			if e := named[entry.ID]; e != nil {
				entry.ExternalID = e.ExternalID
			}
			ledger = append(ledger, entry)
		}
		out = append(out, CaseResponse{
			CaseID: c.ID, RunID: c.RunID, Kind: c.Kind, Status: c.Status, Severity: c.Severity,
			Title: c.Title, Explanation: c.Explanation, Suggestion: c.Suggestion,
			Statement: append([]reconciliation.LocalLine{}, c.Statement...), StatementCount: c.StatementCount,
			Ledger: ledger, LedgerCount: c.LedgerCount, ExceptionIDs: c.Findings,
			Unrecorded: c.Unrecorded, Unconfirmed: c.Unconfirmed, Currency: c.Currency, MoneyIn: c.MoneyIn,
			Decision: c.Decision, CreatedAt: c.CreatedAt,
		})
	}
	return out
}

// CaseSummaryResponse says what is still open in a run. A run from before cases were
// kept has none, open or decided.
type CaseSummaryResponse struct {
	RunID string `json:"run_id"`
	reconciliation.CaseSummary
}
