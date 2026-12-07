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
package model

import (
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// CloseRunRequest signs a run closed.
//
// ClosedBy is the signature, so it is required and it is not defaulted from the
// API key. The key says which application is calling; the signature says which
// person is willing to put their name on the numbers.
type CloseRunRequest struct {
	ClosedBy string `json:"closed_by"`
	// Note is required when the residual is not zero, and ignored otherwise.
	// It is the sentence that turns "we closed with 41.20 unaccounted" into
	// something an auditor can follow.
	Note string `json:"note,omitempty"`
}

// CloseResponse is a signed, immutable snapshot of one run.
//
// The five amounts are decimal strings at the close's own precision, and there
// is deliberately no second "minor units" field beside them: a close has five
// of them, and doubling every one would make the record harder to read without
// adding a single bit of precision. The pair (amount, precision) is lossless,
// which is exactly what a snapshot has to be.
//
// PeriodStart and PeriodEnd are calendar dates, not instants. A close covers
// days; sending "2026-12-01T00:00:00Z" invites a client in another timezone to
// display the period starting a day early.
type CloseResponse struct {
	CloseID   string `json:"close_id"`
	RunID     string `json:"run_id"`
	SourceID  string `json:"source_id"`
	Currency  string `json:"currency"`
	Precision int    `json:"precision"`

	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`

	// The arithmetic the closer accepted.
	StatementTotal  string `json:"statement_total"`
	LedgerTotal     string `json:"ledger_total"`
	Difference      string `json:"difference"`
	AdjustmentTotal string `json:"adjustment_total"`
	Residual        string `json:"residual"`
	// Balanced is the one thing a reader looks for. It is redundant with
	// Residual == 0 on purpose: a boolean cannot be misread as a rounding
	// artifact the way "0.00" occasionally is.
	Balanced bool `json:"balanced"`

	Matched   int `json:"matched"`
	Review    int `json:"review"`
	Ambiguous int `json:"ambiguous"`
	Unmatched int `json:"unmatched"`

	ExceptionsTotal  int `json:"exceptions_total"`
	ExceptionsOpen   int `json:"exceptions_open"`
	ExceptionsHigh   int `json:"exceptions_high"`
	ExceptionsMedium int `json:"exceptions_medium"`
	ExceptionsLow    int `json:"exceptions_low"`

	AdjustmentsDraft    int `json:"adjustments_draft"`
	AdjustmentsApproved int `json:"adjustments_approved"`
	AdjustmentsRejected int `json:"adjustments_rejected"`

	OpenExceptionIDs      []string `json:"open_exception_ids"`
	ApprovedAdjustmentIDs []string `json:"approved_adjustment_ids"`

	Note     string    `json:"note,omitempty"`
	ClosedBy string    `json:"closed_by"`
	ClosedAt time.Time `json:"closed_at"`
	Status   string    `json:"status"`
}

// NewCloseResponse converts a close for output.
func NewCloseResponse(c *reconciliation.Close) CloseResponse {
	return CloseResponse{
		CloseID:   c.ID,
		RunID:     c.RunID,
		SourceID:  c.SourceID,
		Currency:  c.Currency,
		Precision: c.Precision,

		PeriodStart: c.PeriodStart.UTC().Format("2006-01-02"),
		PeriodEnd:   c.PeriodEnd.UTC().Format("2006-01-02"),

		StatementTotal:  reconciliation.FormatAmount(c.StatementTotal, c.Precision),
		LedgerTotal:     reconciliation.FormatAmount(c.LedgerTotal, c.Precision),
		Difference:      reconciliation.FormatAmount(c.Difference, c.Precision),
		AdjustmentTotal: reconciliation.FormatAmount(c.AdjustmentTotal, c.Precision),
		Residual:        reconciliation.FormatAmount(c.Residual, c.Precision),
		Balanced:        c.Residual == nil || c.Residual.Sign() == 0,

		Matched:   c.Matched,
		Review:    c.Review,
		Ambiguous: c.Ambiguous,
		Unmatched: c.Unmatched,

		ExceptionsTotal:  c.ExceptionsTotal,
		ExceptionsOpen:   c.ExceptionsOpen,
		ExceptionsHigh:   c.ExceptionsHigh,
		ExceptionsMedium: c.ExceptionsMedium,
		ExceptionsLow:    c.ExceptionsLow,

		AdjustmentsDraft:    c.AdjustmentsDraft,
		AdjustmentsApproved: c.AdjustmentsApproved,
		AdjustmentsRejected: c.AdjustmentsRejected,

		OpenExceptionIDs:      emptyIfNil(c.OpenExceptionIDs),
		ApprovedAdjustmentIDs: emptyIfNil(c.ApprovedAdjustmentIDs),

		Note:     c.Note,
		ClosedBy: c.ClosedBy,
		ClosedAt: c.ClosedAt,
		Status:   c.Status,
	}
}

// NewCloseResponses converts a slice for output.
func NewCloseResponses(list []*reconciliation.Close) []CloseResponse {
	out := make([]CloseResponse, 0, len(list))
	for _, c := range list {
		out = append(out, NewCloseResponse(c))
	}
	return out
}

// emptyIfNil keeps JSON rendering [] instead of null. An empty list of open
// findings is a meaningful statement about a close; null reads as "unknown".
func emptyIfNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
