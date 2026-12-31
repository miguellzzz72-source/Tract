package model

import (
	"math/big"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// PaymentResponse is one payment, whichever provider it came from. Net is
// gross − fee − refunded − disputed + other.
type PaymentResponse struct {
	SourceID    string `json:"source_id"`
	Provider    string `json:"provider"`
	PaymentID   string `json:"payment_id"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Method      string `json:"method"`
	Status      string `json:"status"`
	Currency    string `json:"currency"`
	Gross       string `json:"gross"`
	Fee         string `json:"fee"`
	Refunded    string `json:"refunded"`
	Disputed    string `json:"disputed"`
	Other       string `json:"other"`
	Net         string `json:"net"`
	// Open is what did not arrive yet, and is not in Net. DueAt is when, and AsOf when the
	// provider said so.
	Open       string     `json:"open"`
	DueAt      *time.Time `json:"due_at"`
	AsOf       *time.Time `json:"as_of"`
	OccurredAt time.Time  `json:"occurred_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	// Book is what the latest run says about the payment, fees aside.
	Book      string                    `json:"book"`
	Movements []PaymentMovementResponse `json:"movements"`
}

// PaymentMovementResponse is one line of the provider's statement.
type PaymentMovementResponse struct {
	RecordID      string                `json:"record_id"`
	Movement      string                `json:"movement"`
	Description   string                `json:"description"`
	Amount        string                `json:"amount"`
	OccurredAt    time.Time             `json:"occurred_at"`
	Book          string                `json:"book"`
	InternalIDs   []string              `json:"internal_ids"`
	LedgerEntries []LedgerEntryResponse `json:"ledger_entries"`
}

// NewPaymentResponses renders payments. named gives the entries of the book their names.
func NewPaymentResponses(list []*reconciliation.Payment, named map[string]*reconciliation.LedgerEntry) []PaymentResponse {
	out := make([]PaymentResponse, 0, len(list))
	for _, p := range list {
		amount := func(v *big.Int) string { return reconciliation.FormatAmount(v, p.Precision) }
		movements := make([]PaymentMovementResponse, 0, len(p.Movements))
		for _, m := range p.Movements {
			movements = append(movements, PaymentMovementResponse{
				RecordID: m.RecordID, Movement: m.Kind, Description: m.Description, Amount: amount(m.Amount),
				OccurredAt: m.OccurredAt, Book: m.Book, InternalIDs: append([]string{}, m.InternalIDs...),
				LedgerEntries: NewLedgerEntryResponses(m.InternalIDs, named),
			})
		}
		out = append(out, PaymentResponse{
			SourceID: p.SourceID, Provider: p.Provider, PaymentID: p.PaymentID, Reference: p.Reference,
			Description: p.Description, Method: p.Method, Status: p.Status, Currency: p.Currency,
			Gross: amount(p.Gross), Fee: amount(p.Fee), Refunded: amount(p.Refunded), Disputed: amount(p.Disputed),
			Other: amount(p.Other), Net: amount(p.Net), Open: amount(p.Open), DueAt: known(p.DueAt), AsOf: known(p.AsOf), OccurredAt: p.OccurredAt, UpdatedAt: p.UpdatedAt,
			Book: p.Book(), Movements: movements,
		})
	}
	return out
}

func known(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// PaymentTotalResponse adds up the payments of one currency.
type PaymentTotalResponse struct {
	Currency string `json:"currency"`
	Count    int    `json:"count"`
	Gross    string `json:"gross"`
	Fee      string `json:"fee"`
	Refunded string `json:"refunded"`
	Disputed string `json:"disputed"`
	Other    string `json:"other"`
	Net      string `json:"net"`
	// What did not arrive yet, and is not in Net.
	Pending    string `json:"pending"`
	Overdue    string `json:"overdue"`
	Receivable string `json:"receivable"`
}

// NewPaymentTotalResponses renders the totals.
func NewPaymentTotalResponses(list []*reconciliation.PaymentTotal) []PaymentTotalResponse {
	out := make([]PaymentTotalResponse, 0, len(list))
	for _, t := range list {
		amount := func(v *big.Int) string { return reconciliation.FormatAmount(v, t.Precision) }
		out = append(out, PaymentTotalResponse{Currency: t.Currency, Count: t.Count, Gross: amount(t.Gross), Fee: amount(t.Fee),
			Refunded: amount(t.Refunded), Disputed: amount(t.Disputed), Other: amount(t.Other), Net: amount(t.Net),
			Pending: amount(t.Pending), Overdue: amount(t.Overdue), Receivable: amount(t.Receivable)})
	}
	return out
}
