package model

import (
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// LedgerEntryResponse is how a person recognises one of the internal ids of a pair or a
// finding.
type LedgerEntryResponse struct {
	InternalID  string    `json:"internal_id"`
	ExternalID  string    `json:"external_id,omitempty"`
	Reference   string    `json:"reference,omitempty"`
	Description string    `json:"description,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// NewLedgerEntryResponses names the ids it can, in their order.
func NewLedgerEntryResponses(ids []string, named map[string]*reconciliation.LedgerEntry) []LedgerEntryResponse {
	out := make([]LedgerEntryResponse, 0, len(ids))
	for _, id := range ids {
		if e := named[id]; e != nil {
			out = append(out, LedgerEntryResponse{InternalID: id, ExternalID: e.ExternalID,
				Reference: e.Reference, Description: e.Description, OccurredAt: e.OccurredAt})
		}
	}
	return out
}

// ResolveExceptionsRequest closes several findings of one run with the same decision.
type ResolveExceptionsRequest struct {
	ResolveExceptionRequest
	ExceptionIDs []string `json:"exception_ids"`
}

// ResolveExceptionsResponse says what a bulk decision did. Skipped findings were not
// open, or not of the run, and stay as they were.
type ResolveExceptionsResponse struct {
	RunID         string    `json:"run_id"`
	Status        string    `json:"status"`
	Requested     int       `json:"requested"`
	Changed       int       `json:"changed"`
	Skipped       int       `json:"skipped"`
	ResolvedBy    string    `json:"resolved_by"`
	ResolvedByKey string    `json:"resolved_by_key,omitempty"`
	ResolvedAt    time.Time `json:"resolved_at"`
}
