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
package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// mismatchFixture is a source, a run and one finding whose amounts differ by
// 2.00, which is the case a fee adjustment exists for.
type mismatchFixture struct {
	router      *gin.Engine
	sourceID    string
	runID       string
	exceptionID string
}

// newMismatchFixture drives the real pipeline: upload, match against a ledger
// that is 2.00 short, and read back the finding the matcher reported.
func newMismatchFixture(t *testing.T) *mismatchFixture {
	t.Helper()

	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-1"},
		// 252.00 against a 250.00 statement line: the acquirer kept 2.00, which
		// is the fee this slice exists to book.
		{ID: "t2", Amount: matchMoney(t, "252.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-2"},
	}}
	router := reconMatchRouter(store, ledger)
	sourceID := seedMatchSource(t, router)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+sourceID+"/match",
		[]byte(`{"tolerance":"2.90"}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))
	require.NotEmpty(t, run.RunID)

	findings := reconDo(t, router, http.MethodGet,
		"/reconciliation/runs/"+run.RunID+"/exceptions?kind=amount_mismatch", nil, "")
	require.Equal(t, http.StatusOK, findings.Code, findings.Body.String())

	var list []struct {
		ExceptionID string `json:"exception_id"`
		Kind        string `json:"kind"`
		Amount      string `json:"amount"`
	}
	require.NoError(t, json.Unmarshal(findings.Body.Bytes(), &list))
	require.Len(t, list, 1, "the 2.00 fee must be reported as a finding: %s", findings.Body.String())
	assert.Equal(t, "-2.00", list[0].Amount)

	return &mismatchFixture{router: router, sourceID: sourceID, runID: run.RunID, exceptionID: list[0].ExceptionID}
}

// ruleBody builds a rule for a source.
func ruleBody(sourceID, kind, maxAmount string, approvers string) string {
	return `{
		"name": "Taxa do adquirente",
		"source_id": "` + sourceID + `",
		"kind": "` + kind + `",
		"ledger_account": "1.1.1 Banco",
		"offset_account": "4.1 Taxas",
		"max_amount": "` + maxAmount + `",
		"approvers": [` + approvers + `]
	}`
}

// createRule posts a rule and returns its id.
func createRule(t *testing.T, router *gin.Engine, body string) string {
	t.Helper()
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/adjustment-rules", []byte(body), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		RuleID string `json:"rule_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.NotEmpty(t, out.RuleID)
	return out.RuleID
}

// adjustmentResponse mirrors the endpoint's output.
type adjustmentResponse struct {
	AdjustmentID string `json:"adjustment_id"`
	ExceptionID  string `json:"exception_id"`
	RunID        string `json:"run_id"`
	RuleID       string `json:"rule_id"`
	Kind         string `json:"kind"`
	Amount       string `json:"amount"`
	AmountMinor  string `json:"amount_minor"`
	Lines        []struct {
		Account     string `json:"account"`
		Amount      string `json:"amount"`
		AmountMinor string `json:"amount_minor"`
	} `json:"lines"`
	Memo        string `json:"memo"`
	PostingDate string `json:"posting_date"`
	Status      string `json:"status"`
	ApprovedBy  string `json:"approved_by"`
	Rejection   string `json:"rejection"`
}

// prepare posts a preparation request and returns the draft it created.
func prepare(t *testing.T, router *gin.Engine, exceptionID, body string) *adjustmentResponse {
	t.Helper()
	var raw []byte
	ct := ""
	if body != "" {
		raw, ct = []byte(body), "application/json"
	}
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/exceptions/"+exceptionID+"/adjustment", raw, ct)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out adjustmentResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return &out
}

// TestReconAdjustmentRoutesAreRegistered pins the resolution route table.
func TestReconAdjustmentRoutesAreRegistered(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})

	got := map[string]bool{}
	for _, route := range router.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /reconciliation/adjustment-rules",
		"GET /reconciliation/adjustment-rules",
		"GET /reconciliation/adjustment-rules/:id",
		"POST /reconciliation/adjustment-rules/:id/deactivate",
		"POST /reconciliation/exceptions/:id/adjustment",
		"GET /reconciliation/exceptions/:id/adjustments",
		"GET /reconciliation/adjustments",
		"GET /reconciliation/adjustments/:id",
		"POST /reconciliation/adjustments/:id/approve",
		"POST /reconciliation/adjustments/:id/reject",
	} {
		assert.True(t, got[want], "route %q is not registered", want)
	}
}

// TestCreateAdjustmentRuleValidates covers the refusals that keep a rule from
// producing a meaningless entry.
func TestCreateAdjustmentRuleValidates(t *testing.T) {
	f := newMismatchFixture(t)

	cases := map[string]string{
		"same account both sides": ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`),
		"no approvers":            ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", ``),
		"no ceiling":              ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "", `"ana"`),
		"unbookable kind":         ruleBody(f.sourceID, reconciliation.ExcAmbiguousMatch, "50.00", `"ana"`),
	}
	// The "same account" case needs the two sides to actually match.
	cases["same account both sides"] = `{
		"name": "x", "kind": "amount_mismatch",
		"ledger_account": "1.1.1 Banco", "offset_account": "1.1.1 Banco",
		"max_amount": "50.00", "approvers": ["ana"]
	}`

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/adjustment-rules", []byte(body), "application/json")
			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, string(apierror.ErrReconRuleInvalid), reconErrorCode(t, rec))
		})
	}

	t.Run("unknown source", func(t *testing.T) {
		rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/adjustment-rules",
			[]byte(ruleBody("src_nope", reconciliation.ExcAmountMismatch, "50.00", `"ana"`)), "application/json")
		assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	})
}

// TestPrepareAdjustmentOverHTTP is the whole point of the slice: a finding
// becomes a balanced entry with a memo and a date, without touching the ledger.
func TestPrepareAdjustmentOverHTTP(t *testing.T) {
	f := newMismatchFixture(t)
	ruleID := createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana","bruno"`))

	draft := prepare(t, f.router, f.exceptionID, "")
	require.NotNil(t, draft)

	assert.NotEmpty(t, draft.AdjustmentID)
	assert.Equal(t, f.exceptionID, draft.ExceptionID)
	assert.Equal(t, f.runID, draft.RunID)
	assert.Equal(t, ruleID, draft.RuleID)
	assert.Equal(t, reconciliation.AdjDraft, draft.Status)
	assert.Equal(t, "2.00", draft.Amount)

	require.Len(t, draft.Lines, 2)
	assert.Equal(t, "1.1.1 Banco", draft.Lines[0].Account)
	assert.Equal(t, "-2.00", draft.Lines[0].Amount, "the ledger side is credited the missing fee")
	assert.Equal(t, "4.1 Taxas", draft.Lines[1].Account)
	assert.Equal(t, "2.00", draft.Lines[1].Amount)
	assert.Equal(t, "-200", draft.Lines[0].AmountMinor, "money must cross the wire as exact minor units")

	// The entry has to carry its own justification and its own period.
	assert.Contains(t, draft.Memo, "DOC-2")
	assert.Equal(t, "2026-01-05", draft.PostingDate)

	// And it must be readable on its own afterwards.
	one := reconDo(t, f.router, http.MethodGet, "/reconciliation/adjustments/"+draft.AdjustmentID, nil, "")
	require.Equal(t, http.StatusOK, one.Code, one.Body.String())

	var again adjustmentResponse
	require.NoError(t, json.Unmarshal(one.Body.Bytes(), &again))
	assert.Equal(t, draft.AdjustmentID, again.AdjustmentID)
	assert.Equal(t, draft.Lines[0].Amount, again.Lines[0].Amount)
}

// TestPrepareAdjustmentNeedsARule: without a rule the module does not know which
// accounts this client uses, so it says so instead of guessing.
func TestPrepareAdjustmentNeedsARule(t *testing.T) {
	f := newMismatchFixture(t)

	rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/adjustment", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconRuleNotFound), reconErrorCode(t, rec))
	assert.Contains(t, rec.Body.String(), "create one with the accounts")
}

// TestPrepareAdjustmentRefusesAmbiguousRules: two rules mean the account is
// genuinely unknown, so the call is refused and both are named.
func TestPrepareAdjustmentRefusesAmbiguousRules(t *testing.T) {
	f := newMismatchFixture(t)
	first := createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`))
	second := createRule(t, f.router, `{
		"name": "Taxa alternativa", "source_id": "`+f.sourceID+`", "kind": "amount_mismatch",
		"ledger_account": "1.1.2 Banco secundario", "offset_account": "4.2 Taxas",
		"max_amount": "50.00", "approvers": ["ana"]
	}`)

	rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/adjustment", nil, "")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconRuleAmbiguous), reconErrorCode(t, rec))
	body := rec.Body.String()
	assert.Contains(t, body, first)
	assert.Contains(t, body, second)
	assert.Contains(t, body, "rule_id")

	// Naming one resolves it.
	draft := prepare(t, f.router, f.exceptionID, `{"rule_id":"`+second+`"}`)
	assert.Equal(t, second, draft.RuleID)
	assert.Equal(t, "1.1.2 Banco secundario", draft.Lines[0].Account)
}

// TestPrepareAdjustmentEnforcesCeiling: a 2.00 difference under a 1.00 ceiling
// must be refused, and the error must name both numbers.
func TestPrepareAdjustmentEnforcesCeiling(t *testing.T) {
	f := newMismatchFixture(t)
	createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "1.00", `"ana"`))

	rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/adjustment", nil, "")
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconAdjustmentTooLarge), reconErrorCode(t, rec))
	assert.Contains(t, rec.Body.String(), "2.00")
	assert.Contains(t, rec.Body.String(), "1.00")
}

// TestPrepareAdjustmentRefusesSecondDraft: one finding, one live entry.
func TestPrepareAdjustmentRefusesSecondDraft(t *testing.T) {
	f := newMismatchFixture(t)
	createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`))

	first := prepare(t, f.router, f.exceptionID, "")

	rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/adjustment", nil, "")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconAdjustmentExists), reconErrorCode(t, rec))
	assert.Contains(t, rec.Body.String(), first.AdjustmentID)
}

// TestPrepareAdjustmentRefusesClosedFinding: a settled finding is not something
// to book a correction for.
func TestPrepareAdjustmentRefusesClosedFinding(t *testing.T) {
	f := newMismatchFixture(t)
	createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`))

	resolved := reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/resolve",
		[]byte(`{"status":"resolved","resolution":"fee booked by hand","reviewer":"ana"}`), "application/json")
	require.Equal(t, http.StatusOK, resolved.Code, resolved.Body.String())

	rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/adjustment", nil, "")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconAlreadyReviewed), reconErrorCode(t, rec))
}

// TestApproveAdjustmentOverHTTP walks the authorisation gate end to end.
func TestApproveAdjustmentOverHTTP(t *testing.T) {
	f := newMismatchFixture(t)
	createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana","bruno"`))
	draft := prepare(t, f.router, f.exceptionID, "")

	path := "/reconciliation/adjustments/" + draft.AdjustmentID + "/approve"

	rec := reconDo(t, f.router, http.MethodPost, path, []byte(`{}`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCode(t, rec))

	rec = reconDo(t, f.router, http.MethodPost, path, []byte(`{"approver":"carol"}`), "application/json")
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconNotAuthorized), reconErrorCode(t, rec))

	rec = reconDo(t, f.router, http.MethodPost, path, []byte(`{"approver":"ana"}`), "application/json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var approved adjustmentResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &approved))
	assert.Equal(t, reconciliation.AdjApproved, approved.Status)
	assert.Equal(t, "ana", approved.ApprovedBy)

	// A signature is final.
	rec = reconDo(t, f.router, http.MethodPost, path, []byte(`{"approver":"bruno"}`), "application/json")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconAlreadyReviewed), reconErrorCode(t, rec))
}

// TestRejectAdjustmentOverHTTP covers the refusal path and the retry it enables.
func TestRejectAdjustmentOverHTTP(t *testing.T) {
	f := newMismatchFixture(t)
	ruleID := createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`))
	draft := prepare(t, f.router, f.exceptionID, "")

	path := "/reconciliation/adjustments/" + draft.AdjustmentID + "/reject"

	rec := reconDo(t, f.router, http.MethodPost, path, []byte(`{"reviewer":"ana"}`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCode(t, rec))

	rec = reconDo(t, f.router, http.MethodPost, path,
		[]byte(`{"reviewer":"ana","reason":"wrong fee account for this acquirer"}`), "application/json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var rejected adjustmentResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rejected))
	assert.Equal(t, reconciliation.AdjRejected, rejected.Status)
	assert.Equal(t, "wrong fee account for this acquirer", rejected.Rejection)

	// A rejection frees the finding for a better draft, and the history keeps
	// both so the retry has a reason attached to it.
	again := prepare(t, f.router, f.exceptionID, `{"rule_id":"`+ruleID+`"}`)
	assert.NotEqual(t, draft.AdjustmentID, again.AdjustmentID)

	history := reconDo(t, f.router, http.MethodGet,
		"/reconciliation/exceptions/"+f.exceptionID+"/adjustments", nil, "")
	require.Equal(t, http.StatusOK, history.Code, history.Body.String())

	var list []adjustmentResponse
	require.NoError(t, json.Unmarshal(history.Body.Bytes(), &list))
	assert.Len(t, list, 2)
}

// TestAdjustmentListingOverHTTP covers the run view the close will read.
func TestAdjustmentListingOverHTTP(t *testing.T) {
	f := newMismatchFixture(t)
	createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`))
	draft := prepare(t, f.router, f.exceptionID, "")

	rec := reconDo(t, f.router, http.MethodGet, "/reconciliation/adjustments?run_id="+f.runID, nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var list []adjustmentResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list, 1)
	assert.Equal(t, draft.AdjustmentID, list[0].AdjustmentID)

	// A status filter that matches nothing returns [], not null.
	rec = reconDo(t, f.router, http.MethodGet,
		"/reconciliation/adjustments?run_id="+f.runID+"&status=approved", nil, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `[]`, rec.Body.String())

	// Without a run the list would be every draft in the deployment.
	rec = reconDo(t, f.router, http.MethodGet, "/reconciliation/adjustments", nil, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	// An unknown run is a 404, not an empty list: the two must not look alike.
	rec = reconDo(t, f.router, http.MethodGet, "/reconciliation/adjustments?run_id=run_nope", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}

// TestDeactivatedRuleStopsPreparation: switching a rule off must take effect on
// the next call, not on the next deploy.
func TestDeactivatedRuleStopsPreparation(t *testing.T) {
	f := newMismatchFixture(t)
	ruleID := createRule(t, f.router, ruleBody(f.sourceID, reconciliation.ExcAmountMismatch, "50.00", `"ana"`))

	rec := reconDo(t, f.router, http.MethodPost, "/reconciliation/adjustment-rules/"+ruleID+"/deactivate", nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var rule struct {
		Active bool `json:"active"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rule))
	assert.False(t, rule.Active)

	rec = reconDo(t, f.router, http.MethodPost, "/reconciliation/exceptions/"+f.exceptionID+"/adjustment", nil, "")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconAdjustmentNotAllowed), reconErrorCode(t, rec))
}

// TestAdjustmentNotFound covers the identifiers that do not resolve.
func TestAdjustmentNotFound(t *testing.T) {
	f := newMismatchFixture(t)

	rec := reconDo(t, f.router, http.MethodGet, "/reconciliation/adjustments/adj_nope", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCode(t, rec))

	rec = reconDo(t, f.router, http.MethodGet, "/reconciliation/adjustment-rules/arule_nope", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconRuleNotFound), reconErrorCode(t, rec))

	rec = reconDo(t, f.router, http.MethodPost, "/reconciliation/adjustments/adj_nope/approve",
		[]byte(`{"approver":"ana"}`), "application/json")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	rec = reconDo(t, f.router, http.MethodGet, "/reconciliation/exceptions/exc_nope/adjustments", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}
