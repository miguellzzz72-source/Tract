package model

import (
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// RunRequest starts a matching pass.
//
// Tolerance is a decimal string in major units ("2.90"), parsed against the
// source precision. It is not a number here for the same reason amounts are not:
// a client that sends 2.9 as a float has already lost the exact value.
type RunRequest struct {
	IngestID         string `json:"ingest_id,omitempty"`
	Tolerance        string `json:"tolerance,omitempty"`
	TolerancePercent string `json:"tolerance_percent,omitempty"`
	WindowSec        int64  `json:"window_sec,omitempty"`
	MinScore         int    `json:"min_score,omitempty"`
	AutoScore        int    `json:"auto_score,omitempty"`
	AllowGroups      bool   `json:"allow_groups,omitempty"`
	MaxGroupSize     int    `json:"max_group_size,omitempty"`
	RequireReference bool   `json:"require_reference,omitempty"`
}

// ToRunConfig converts the request into the stored configuration.
func (r RunRequest) ToRunConfig() reconciliation.RunConfig {
	return reconciliation.RunConfig{
		Tolerance:        r.Tolerance,
		TolerancePercent: r.TolerancePercent,
		Window:           time.Duration(r.WindowSec) * time.Second,
		MinScore:         r.MinScore,
		AutoScore:        r.AutoScore,
		AllowGroups:      r.AllowGroups,
		MaxGroupSize:     r.MaxGroupSize,
		RequireReference: r.RequireReference,
	}
}

// RunResponse describes one matching pass.
type RunResponse struct {
	RunID          string                   `json:"run_id"`
	SourceID       string                   `json:"source_id"`
	IngestID       string                   `json:"ingest_id,omitempty"`
	Status         string                   `json:"status"`
	Config         reconciliation.RunConfig `json:"config"`
	Matched        int                      `json:"matched"`
	Review         int                      `json:"review"`
	Ambiguous      int                      `json:"ambiguous"`
	Unmatched      int                      `json:"unmatched"`
	RecordCount    int                      `json:"record_count"`
	CandidateCount int                      `json:"candidate_count"`
	Error          string                   `json:"error,omitempty"`
	CreatedAt      time.Time                `json:"created_at"`
	FinishedAt     *time.Time               `json:"finished_at,omitempty"`
}

// NewRunResponse converts a run for output.
func NewRunResponse(r *reconciliation.Run) RunResponse {
	return RunResponse{
		RunID:          r.ID,
		SourceID:       r.SourceID,
		IngestID:       r.IngestID,
		Status:         r.Status,
		Config:         r.Config,
		Matched:        r.Matched,
		Review:         r.Review,
		Ambiguous:      r.Ambiguous,
		Unmatched:      r.Unmatched,
		RecordCount:    r.RecordCount,
		CandidateCount: r.CandidateCnt,
		Error:          r.Error,
		CreatedAt:      r.CreatedAt,
		FinishedAt:     r.FinishedAt,
	}
}

// NewRunResponses converts a slice for output.
func NewRunResponses(runs []*reconciliation.Run) []RunResponse {
	out := make([]RunResponse, 0, len(runs))
	for _, r := range runs {
		out = append(out, NewRunResponse(r))
	}
	return out
}

// PairResponse is one proposed match with the evidence behind it.
//
// Score and Signals are the point of this endpoint: a caller can show an
// operator why the matcher paired two rows without re-deriving it. AmountDiff
// is a signed decimal string for the same reason every other amount is.
type PairResponse struct {
	PairID      string   `json:"pair_id"`
	RunID       string   `json:"run_id"`
	SourceID    string   `json:"source_id"`
	RecordID    string   `json:"record_id"`
	ExternalID  string   `json:"external_id"`
	InternalIDs []string `json:"internal_ids"`
	// LedgerEntries names the internal ids, in the same order. One that can no longer be
	// named is left out.
	LedgerEntries []LedgerEntryResponse   `json:"ledger_entries,omitempty"`
	Score         int                     `json:"score"`
	Status        string                  `json:"status"`
	Signals       []reconciliation.Signal `json:"signals"`
	AmountDiff    string                  `json:"amount_diff"`
	TimeDiffSec   int64                   `json:"time_diff_sec"`
	Grouped       bool                    `json:"grouped"`
	ReviewedBy    string                  `json:"reviewed_by,omitempty"`
	// ReviewedByKey is the credential that authenticated the decision. Empty
	// means the master key, which names nobody.
	ReviewedByKey string     `json:"reviewed_by_key,omitempty"`
	ReviewedAt    *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// NewPairResponse converts a pair for output. Precision comes from the caller
// because a pair stores minor units, not the scale they belong to.
func NewPairResponse(p *reconciliation.StoredPair, precision int) PairResponse {
	return PairResponse{
		PairID:        p.ID,
		RunID:         p.RunID,
		SourceID:      p.SourceID,
		RecordID:      p.RecordID,
		ExternalID:    p.ExternalID,
		InternalIDs:   p.InternalIDs,
		Score:         p.Score,
		Status:        p.Status,
		Signals:       p.Signals,
		AmountDiff:    reconciliation.FormatAmount(p.AmountDiff, precision),
		TimeDiffSec:   int64(p.TimeDiff.Seconds()),
		Grouped:       p.Grouped,
		ReviewedBy:    p.ReviewedBy,
		ReviewedByKey: p.ReviewedByKey,
		ReviewedAt:    p.ReviewedAt,
		CreatedAt:     p.CreatedAt,
	}
}

// NewPairResponses converts a slice for output.
func NewPairResponses(pairs []*reconciliation.StoredPair, precision int) []PairResponse {
	out := make([]PairResponse, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, NewPairResponse(p, precision))
	}
	return out
}

// ReviewRequest records a human decision on a pair.
type ReviewRequest struct {
	// Decision is "confirmed" or "rejected".
	Decision string `json:"decision"`
	// Reviewer names the human. It is the declaration; the authenticated key is
	// recorded beside it, and a named key stands in when this is empty. An
	// approval without a name is not an audit trail.
	Reviewer string `json:"reviewer"`
}

// ExceptionResponse is one thing that does not add up, with the explanation and
// the suggested next step.
//
// The explanation is not optional and not generic: it names the reference, the
// amount and the date involved. A finding that says "unmatched" without saying
// what is unmatched is a count with extra steps.
type ExceptionResponse struct {
	ExceptionID string   `json:"exception_id"`
	RunID       string   `json:"run_id"`
	SourceID    string   `json:"source_id"`
	Kind        string   `json:"kind"`
	Severity    string   `json:"severity"`
	RecordID    string   `json:"record_id,omitempty"`
	ExternalID  string   `json:"external_id,omitempty"`
	InternalIDs []string `json:"internal_ids,omitempty"`
	// LedgerEntries names the internal ids, as in PairResponse.
	LedgerEntries []LedgerEntryResponse `json:"ledger_entries,omitempty"`
	Amount        string                `json:"amount"`
	AmountMinor   string                `json:"amount_minor"`
	Currency      string                `json:"currency"`
	Precision     int                   `json:"precision"`
	// OccurredAt is when the money moved, which is what dates a prepared
	// adjustment. A panel that only knows when the run happened cannot answer
	// "which period does this belong to?".
	OccurredAt  time.Time `json:"occurred_at"`
	Explanation string    `json:"explanation"`
	Suggestion  string    `json:"suggestion"`
	Status      string    `json:"status"`
	Resolution  string    `json:"resolution,omitempty"`
	ResolvedBy  string    `json:"resolved_by,omitempty"`
	// ResolvedByKey is the credential that authenticated the resolution. Empty
	// means the master key, which names nobody.
	ResolvedByKey string     `json:"resolved_by_key,omitempty"`
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// NewExceptionResponse converts an exception for output.
func NewExceptionResponse(e *reconciliation.Exception) ExceptionResponse {
	out := ExceptionResponse{
		ExceptionID:   e.ID,
		RunID:         e.RunID,
		SourceID:      e.SourceID,
		Kind:          e.Kind,
		Severity:      e.Severity,
		RecordID:      e.RecordID,
		ExternalID:    e.ExternalID,
		InternalIDs:   e.InternalIDs,
		Amount:        reconciliation.FormatAmount(e.Amount, e.Precision),
		Currency:      e.Currency,
		Precision:     e.Precision,
		OccurredAt:    e.OccurredAt,
		Explanation:   e.Explanation,
		Suggestion:    e.Suggestion,
		Status:        e.Status,
		Resolution:    e.Resolution,
		ResolvedBy:    e.ResolvedBy,
		ResolvedByKey: e.ResolvedByKey,
		ResolvedAt:    e.ResolvedAt,
		CreatedAt:     e.CreatedAt,
	}
	if e.Amount != nil {
		out.AmountMinor = e.Amount.String()
	}
	return out
}

// NewExceptionResponses converts a slice for output.
func NewExceptionResponses(list []*reconciliation.Exception) []ExceptionResponse {
	out := make([]ExceptionResponse, 0, len(list))
	for _, e := range list {
		out = append(out, NewExceptionResponse(e))
	}
	return out
}

// ResolveExceptionRequest closes a finding.
//
// Resolution is required and must say what was done. "Resolved" with no
// explanation is indistinguishable from "ignored without looking", and this
// record is what an auditor reads. Reviewer is the declaration; the API key
// that authenticated is recorded beside it, and a named key stands in when the
// declaration is empty.
type ResolveExceptionRequest struct {
	// Status is "resolved" or "ignored".
	Status     string `json:"status"`
	Resolution string `json:"resolution"`
	Reviewer   string `json:"reviewer"`
}
