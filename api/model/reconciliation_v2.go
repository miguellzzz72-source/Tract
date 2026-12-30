package model

import (
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// SourceRequest is the body for creating or updating a reconciliation source.
//
// Active is a pointer so "omitted" means "leave the default" and an explicit
// false actually deactivates the source. With a plain bool the two are the same
// request, and a PATCH-shaped update could never switch a source off.
type SourceRequest struct {
	Name      string                      `json:"name"`
	Kind      string                      `json:"kind"`
	Config    reconciliation.SourceConfig `json:"config"`
	Currency  string                      `json:"currency"`
	Precision int                         `json:"precision"`
	Active    *bool                       `json:"active"`
}

// ToSource builds the domain object.
func (r SourceRequest) ToSource() *reconciliation.Source {
	active := true
	if r.Active != nil {
		active = *r.Active
	}
	// The contract has its own endpoint, which validates it.
	r.Config.FeeContract = nil
	return &reconciliation.Source{
		Name:      r.Name,
		Kind:      r.Kind,
		Config:    r.Config,
		Currency:  r.Currency,
		Precision: r.Precision,
		Active:    active,
	}
}

// SourceResponse is what the API returns for a source.
type SourceResponse struct {
	SourceID  string                      `json:"source_id"`
	Name      string                      `json:"name"`
	Kind      string                      `json:"kind"`
	Config    reconciliation.SourceConfig `json:"config"`
	Currency  string                      `json:"currency"`
	Precision int                         `json:"precision"`
	Active    bool                        `json:"active"`
	CreatedAt time.Time                   `json:"created_at"`
	UpdatedAt time.Time                   `json:"updated_at"`
}

// NewSourceResponse converts a source for output.
//
// The configuration is redacted before it leaves the process. A source's headers
// routinely hold a provider's bearer token, and this response used to carry them
// verbatim: a credential in the body of a GET. The header names survive so an
// operator can see that one is configured; the values become a mask.
func NewSourceResponse(s *reconciliation.Source) SourceResponse {
	return SourceResponse{
		SourceID:  s.ID,
		Name:      s.Name,
		Kind:      s.Kind,
		Config:    s.Config.Redacted(),
		Currency:  s.Currency,
		Precision: s.Precision,
		Active:    s.Active,
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	}
}

// IngestResponse describes one ingest.
//
// The window fields are pointers because "no window" and "the zero instant" are
// different facts, and a client should not have to treat 0001-01-01 as a null.
type IngestResponse struct {
	IngestID     string     `json:"ingest_id"`
	SourceID     string     `json:"source_id"`
	Status       string     `json:"status"`
	WindowStart  *time.Time `json:"window_start,omitempty"`
	WindowEnd    *time.Time `json:"window_end,omitempty"`
	RecordCount  int        `json:"record_count"`
	SkippedCount int        `json:"skipped_count"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	// RejectedCount is how many rows could not be read. Rejected names the first ones.
	RejectedCount int                           `json:"rejected_count"`
	Rejected      []reconciliation.RejectedLine `json:"rejected,omitempty"`
}

// NewIngestResponse converts an ingest for output.
func NewIngestResponse(i *reconciliation.Ingest) IngestResponse {
	out := IngestResponse{
		IngestID:     i.ID,
		SourceID:     i.SourceID,
		Status:       i.Status,
		RecordCount:  i.RecordCount,
		SkippedCount: i.SkippedCount,
		Error:        i.Error,
		CreatedAt:    i.CreatedAt,
		FinishedAt:   i.FinishedAt,

		RejectedCount: i.RejectedCount,
		Rejected:      i.Rejected,
	}
	if !i.WindowStart.IsZero() {
		start := i.WindowStart
		out.WindowStart = &start
	}
	if !i.WindowEnd.IsZero() {
		end := i.WindowEnd
		out.WindowEnd = &end
	}
	return out
}

// RecordResponse exposes a normalized external record.
//
// Money crosses this boundary as two strings, never as a number: any JSON
// client that parses numbers into a float would round the value, and this is
// the one field where rounding silently changes the answer.
type RecordResponse struct {
	RecordID    string    `json:"record_id"`
	IngestID    string    `json:"ingest_id"`
	SourceID    string    `json:"source_id"`
	ExternalID  string    `json:"external_id"`
	Reference   string    `json:"reference"`
	Amount      string    `json:"amount"`
	AmountMinor string    `json:"amount_minor"`
	Precision   int       `json:"precision"`
	Currency    string    `json:"currency"`
	Description string    `json:"description"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// NewRecordResponse converts a record for output.
func NewRecordResponse(r *reconciliation.Record) RecordResponse {
	out := RecordResponse{
		RecordID:    r.ID,
		IngestID:    r.IngestID,
		SourceID:    r.SourceID,
		ExternalID:  r.ExternalID,
		Reference:   r.Reference,
		Amount:      reconciliation.FormatAmount(r.Amount, r.Precision),
		Precision:   r.Precision,
		Currency:    r.Currency,
		Description: r.Description,
		OccurredAt:  r.OccurredAt,
	}
	if r.Amount != nil {
		out.AmountMinor = r.Amount.String()
	}
	return out
}

// NewRecordResponses converts a slice for output.
func NewRecordResponses(records []*reconciliation.Record) []RecordResponse {
	out := make([]RecordResponse, 0, len(records))
	for _, r := range records {
		out = append(out, NewRecordResponse(r))
	}
	return out
}
