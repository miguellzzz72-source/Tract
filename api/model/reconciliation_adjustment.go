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

// AdjustmentRuleRequest creates a rule.
//
// Active is a pointer so that "not sent" means enabled while "false" means
// disabled. A bool would make a rule created with an explicit false
// indistinguishable from one created without the field, and a silently disabled
// rule is a rule that never produces a draft.
type AdjustmentRuleRequest struct {
	Name          string   `json:"name"`
	SourceID      string   `json:"source_id,omitempty"`
	Kind          string   `json:"kind"`
	LedgerAccount string   `json:"ledger_account"`
	OffsetAccount string   `json:"offset_account"`
	Memo          string   `json:"memo,omitempty"`
	MaxAmount     string   `json:"max_amount"`
	Approvers     []string `json:"approvers"`
	Active        *bool    `json:"active,omitempty"`
}

// ToRule converts the request into a rule. Validation is the caller's job so the
// error carries the same message as every other rule path.
func (r AdjustmentRuleRequest) ToRule() *reconciliation.AdjustmentRule {
	active := true
	if r.Active != nil {
		active = *r.Active
	}
	return &reconciliation.AdjustmentRule{
		Name:          r.Name,
		SourceID:      r.SourceID,
		Kind:          r.Kind,
		LedgerAccount: r.LedgerAccount,
		OffsetAccount: r.OffsetAccount,
		Memo:          r.Memo,
		MaxAmount:     r.MaxAmount,
		Approvers:     r.Approvers,
		Active:        active,
	}
}

// AdjustmentRuleResponse describes a rule.
type AdjustmentRuleResponse struct {
	RuleID        string    `json:"rule_id"`
	Name          string    `json:"name"`
	SourceID      string    `json:"source_id,omitempty"`
	Kind          string    `json:"kind"`
	LedgerAccount string    `json:"ledger_account"`
	OffsetAccount string    `json:"offset_account"`
	Memo          string    `json:"memo,omitempty"`
	MaxAmount     string    `json:"max_amount"`
	Approvers     []string  `json:"approvers"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// NewAdjustmentRuleResponse converts a rule for output.
func NewAdjustmentRuleResponse(r *reconciliation.AdjustmentRule) AdjustmentRuleResponse {
	return AdjustmentRuleResponse{
		RuleID:        r.ID,
		Name:          r.Name,
		SourceID:      r.SourceID,
		Kind:          r.Kind,
		LedgerAccount: r.LedgerAccount,
		OffsetAccount: r.OffsetAccount,
		Memo:          r.Memo,
		MaxAmount:     r.MaxAmount,
		Approvers:     r.Approvers,
		Active:        r.Active,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

// NewAdjustmentRuleResponses converts a slice for output.
func NewAdjustmentRuleResponses(list []*reconciliation.AdjustmentRule) []AdjustmentRuleResponse {
	out := make([]AdjustmentRuleResponse, 0, len(list))
	for _, r := range list {
		out = append(out, NewAdjustmentRuleResponse(r))
	}
	return out
}

// PrepareAdjustmentRequest prepares an entry for one finding.
//
// RuleID is optional: with one active rule covering the finding there is nothing
// to choose, and requiring the caller to look it up first would be ceremony.
// With several, the call is refused rather than resolved by picking the first —
// which account money lands in is not a detail to guess.
type PrepareAdjustmentRequest struct {
	RuleID string `json:"rule_id,omitempty"`
}

// AdjustmentLineResponse is one side of a prepared entry.
type AdjustmentLineResponse struct {
	Account     string `json:"account"`
	Amount      string `json:"amount"`
	AmountMinor string `json:"amount_minor"`
}

// AdjustmentResponse is a prepared journal entry.
//
// PostingDate is a calendar date, not an instant: a journal entry belongs to a
// period, and sending "2026-01-31T00:00:00Z" invites a client in another zone to
// file it under February.
type AdjustmentResponse struct {
	AdjustmentID string `json:"adjustment_id"`
	ExceptionID  string `json:"exception_id"`
	RunID        string `json:"run_id"`
	SourceID     string `json:"source_id"`
	RuleID       string `json:"rule_id"`
	Kind         string `json:"kind"`
	Currency     string `json:"currency"`
	Precision    int    `json:"precision"`
	// LedgerAccount is the account the correction lands in. It is stated here
	// rather than left to be inferred from the first line, because the reader
	// of a draft should not have to know how the lines were ordered.
	LedgerAccount string                   `json:"ledger_account"`
	Amount        string                   `json:"amount"`
	AmountMinor   string                   `json:"amount_minor"`
	Lines         []AdjustmentLineResponse `json:"lines"`
	Memo          string                   `json:"memo"`
	PostingDate   string                   `json:"posting_date"`
	Status        string                   `json:"status"`
	PreparedAt    time.Time                `json:"prepared_at"`

	ApprovedBy string     `json:"approved_by,omitempty"`
	ApprovedAt *time.Time `json:"approved_at,omitempty"`

	Rejection  string     `json:"rejection,omitempty"`
	RejectedBy string     `json:"rejected_by,omitempty"`
	RejectedAt *time.Time `json:"rejected_at,omitempty"`
}

// NewAdjustmentResponse converts a draft for output.
func NewAdjustmentResponse(d *reconciliation.AdjustmentDraft) AdjustmentResponse {
	lines := make([]AdjustmentLineResponse, 0, len(d.Lines))
	for _, l := range d.Lines {
		lines = append(lines, AdjustmentLineResponse{
			Account:     l.Account,
			Amount:      reconciliation.FormatAmount(l.Amount, d.Precision),
			AmountMinor: l.Amount.String(),
		})
	}

	out := AdjustmentResponse{
		AdjustmentID:  d.ID,
		ExceptionID:   d.ExceptionID,
		RunID:         d.RunID,
		SourceID:      d.SourceID,
		RuleID:        d.RuleID,
		Kind:          d.Kind,
		Currency:      d.Currency,
		Precision:     d.Precision,
		LedgerAccount: d.LedgerAccount,
		Amount:        reconciliation.FormatAmount(d.Amount, d.Precision),
		Lines:         lines,
		Memo:          d.Memo,
		PostingDate:   d.PostingDate.UTC().Format("2006-01-02"),
		Status:        d.Status,
		PreparedAt:    d.PreparedAt,
		ApprovedBy:    d.ApprovedBy,
		ApprovedAt:    d.ApprovedAt,
		Rejection:     d.Rejection,
		RejectedBy:    d.RejectedBy,
		RejectedAt:    d.RejectedAt,
	}
	if d.Amount != nil {
		out.AmountMinor = d.Amount.String()
	}
	return out
}

// NewAdjustmentResponses converts a slice for output.
func NewAdjustmentResponses(list []*reconciliation.AdjustmentDraft) []AdjustmentResponse {
	out := make([]AdjustmentResponse, 0, len(list))
	for _, d := range list {
		out = append(out, NewAdjustmentResponse(d))
	}
	return out
}

// ApproveAdjustmentRequest approves a prepared entry.
type ApproveAdjustmentRequest struct {
	// Approver must be on the rule's own approver list. The list is the
	// authorisation; the API key is only authentication.
	Approver string `json:"approver"`
}

// RejectAdjustmentRequest refuses a prepared entry.
type RejectAdjustmentRequest struct {
	Reviewer string `json:"reviewer"`
	Reason   string `json:"reason"`
}
