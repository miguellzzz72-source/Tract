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
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// closeResponse mirrors the endpoint's output.
type closeResponse struct {
	CloseID   string `json:"close_id"`
	RunID     string `json:"run_id"`
	SourceID  string `json:"source_id"`
	Currency  string `json:"currency"`
	Precision int    `json:"precision"`

	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`

	StatementTotal  string `json:"statement_total"`
	LedgerTotal     string `json:"ledger_total"`
	Difference      string `json:"difference"`
	AdjustmentTotal string `json:"adjustment_total"`
	Residual        string `json:"residual"`
	Balanced        bool   `json:"balanced"`

	Matched   int `json:"matched"`
	Review    int `json:"review"`
	Ambiguous int `json:"ambiguous"`
	Unmatched int `json:"unmatched"`

	ExceptionsOpen int `json:"exceptions_open"`
	ExceptionsHigh int `json:"exceptions_high"`

	OpenExceptionIDs []string `json:"open_exception_ids"`

	Note     string    `json:"note"`
	ClosedBy string    `json:"closed_by"`
	ClosedAt time.Time `json:"closed_at"`
	Status   string    `json:"status"`
}

// decodeClose reads a close response.
func decodeClose(t *testing.T, body []byte) closeResponse {
	t.Helper()
	var out closeResponse
	require.NoError(t, json.Unmarshal(body, &out), string(body))
	return out
}

// TestReconCloseRoutesAreRegistered pins the close route table. A route that
// silently stops being mounted is a feature that silently stops existing.
func TestReconCloseRoutesAreRegistered(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})

	got := map[string]bool{}
	for _, route := range router.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /reconciliation/runs/:id/close",
		"GET /reconciliation/runs/:id/close",
		"GET /reconciliation/closes",
		"GET /reconciliation/closes/:id",
	} {
		assert.True(t, got[want], "missing route %s", want)
	}
}

// cleanRunFixture matches a statement against a ledger that agrees with it
// exactly, which is the only state in which a close balances without a note.
func cleanRunFixture(t *testing.T) (*gin.Engine, *reconciliation.MemoryStore, string, string) {
	t.Helper()

	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-1"},
		{ID: "t2", Amount: matchMoney(t, "250.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-2"},
	}}
	router := reconMatchRouter(store, ledger)
	sourceID := seedMatchSource(t, router)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+sourceID+"/match", nil, "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))
	require.NotEmpty(t, run.RunID)
	return router, store, sourceID, run.RunID
}

// closeBody builds a close request.
func closeBody(closedBy, note string) []byte {
	b, _ := json.Marshal(map[string]string{"closed_by": closedBy, "note": note})
	return b
}

// TestReconCloseBalancedRun walks the happy path: every pair agreed, nothing
// outstanding, so the close is signed and the arithmetic says zero.
func TestReconCloseBalancedRun(t *testing.T) {
	router, _, sourceID, runID := cleanRunFixture(t)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("ana.silva", ""), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	got := decodeClose(t, rec.Body.Bytes())
	assert.NotEmpty(t, got.CloseID)
	assert.Equal(t, runID, got.RunID)
	assert.Equal(t, sourceID, got.SourceID)
	assert.Equal(t, "BRL", got.Currency)
	assert.Equal(t, 100, got.Precision)
	assert.Equal(t, reconciliation.CloseClosed, got.Status)
	assert.Equal(t, "ana.silva", got.ClosedBy)
	assert.False(t, got.ClosedAt.IsZero())

	// The period is a calendar day, widened from the statement's own instants.
	assert.Equal(t, "2026-01-05", got.PeriodStart)
	assert.Equal(t, "2026-01-05", got.PeriodEnd)

	assert.Equal(t, "350.00", got.StatementTotal)
	assert.Equal(t, "350.00", got.LedgerTotal)
	assert.Equal(t, "0.00", got.Difference)
	assert.Equal(t, "0.00", got.AdjustmentTotal)
	assert.Equal(t, "0.00", got.Residual)
	assert.True(t, got.Balanced)

	assert.Equal(t, 2, got.Matched)
	assert.Equal(t, 0, got.Review)
	assert.Equal(t, 0, got.Unmatched)
	assert.Equal(t, 0, got.ExceptionsOpen)
	assert.Equal(t, 0, got.ExceptionsHigh)
	assert.Empty(t, got.OpenExceptionIDs)
}

// TestReconCloseRequiresSignature covers the rule that makes a close a record:
// somebody has to put their name on it.
func TestReconCloseRequiresSignature(t *testing.T) {
	router, _, _, runID := cleanRunFixture(t)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		[]byte(`{}`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "closed_by")

	// A blank name is not a name.
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		[]byte(`{"closed_by":"   "}`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// TestReconCloseTwiceIsRefused is the invariant the whole table exists for. The
// second attempt must fail, and it must name the close that already exists so
// the caller can go and read it instead of retrying.
func TestReconCloseTwiceIsRefused(t *testing.T) {
	router, _, _, runID := cleanRunFixture(t)

	first := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("ana.silva", ""), "application/json")
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	closeID := decodeClose(t, first.Body.Bytes()).CloseID

	second := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("bruno.souza", "segunda tentativa"), "application/json")
	assert.Equal(t, http.StatusConflict, second.Code, second.Body.String())
	assert.Contains(t, second.Body.String(), "RECON_ALREADY_CLOSED")
	assert.Contains(t, second.Body.String(), closeID,
		"the refusal must name the close that already exists")
}

// TestReconCloseReadingAndListing covers the read side: one close by run, one by
// identifier, and the list a client pages through.
func TestReconCloseReadingAndListing(t *testing.T) {
	router, _, sourceID, runID := cleanRunFixture(t)

	created := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("ana.silva", ""), "application/json")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	closeID := decodeClose(t, created.Body.Bytes()).CloseID

	byRun := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+runID+"/close", nil, "")
	require.Equal(t, http.StatusOK, byRun.Code, byRun.Body.String())
	assert.Equal(t, closeID, decodeClose(t, byRun.Body.Bytes()).CloseID)

	byID := reconDo(t, router, http.MethodGet, "/reconciliation/closes/"+closeID, nil, "")
	require.Equal(t, http.StatusOK, byID.Code, byID.Body.String())
	assert.Equal(t, runID, decodeClose(t, byID.Body.Bytes()).RunID)

	listed := reconDo(t, router, http.MethodGet, "/reconciliation/closes?source_id="+sourceID, nil, "")
	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	var list []closeResponse
	require.NoError(t, json.Unmarshal(listed.Body.Bytes(), &list))
	require.Len(t, list, 1)
	assert.Equal(t, closeID, list[0].CloseID)

	// A source with no closes answers [] and not null.
	empty := reconDo(t, router, http.MethodGet, "/reconciliation/closes?source_id=src_nobody", nil, "")
	require.Equal(t, http.StatusOK, empty.Code, empty.Body.String())
	assert.JSONEq(t, `[]`, empty.Body.String())
}

// TestReconCloseReportsAbsencePrecisely separates the two 404s: a run that does
// not exist is a bad identifier, a run that is simply not closed is a normal
// state and must be reported as such.
func TestReconCloseReportsAbsencePrecisely(t *testing.T) {
	router, _, _, runID := cleanRunFixture(t)

	open := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+runID+"/close", nil, "")
	assert.Equal(t, http.StatusNotFound, open.Code, open.Body.String())
	assert.Contains(t, open.Body.String(), "RECON_CLOSE_NOT_FOUND")

	missingRun := reconDo(t, router, http.MethodGet, "/reconciliation/runs/run_nope/close", nil, "")
	assert.Equal(t, http.StatusNotFound, missingRun.Code, missingRun.Body.String())
	assert.Contains(t, missingRun.Body.String(), "RECON_NOT_FOUND")

	missingClose := reconDo(t, router, http.MethodGet, "/reconciliation/closes/cls_nope", nil, "")
	assert.Equal(t, http.StatusNotFound, missingClose.Code, missingClose.Body.String())
	assert.Contains(t, missingClose.Body.String(), "RECON_CLOSE_NOT_FOUND")
}

// TestReconCloseBlockedByUnjudgedPair covers the second blocker. A pair the
// matcher proposed and nobody judged is an open question; answering it by
// assumption is what a close must not do.
func TestReconCloseBlockedByUnjudgedPair(t *testing.T) {
	router, store, _, runID := cleanRunFixture(t)

	// A pair in review is injected directly: producing one through the matcher
	// depends on its scoring thresholds, which are covered by the matching
	// tests. What is under test here is the close endpoint's refusal.
	err := store.SavePairs(context.Background(), runID, []*reconciliation.StoredPair{{
		ID:         "pair_review",
		RunID:      runID,
		SourceID:   "src_test",
		RecordID:   "rec_injected",
		ExternalID: "DOC-9",
		Status:     reconciliation.PairReview,
		CreatedAt:  time.Now(),
	}})
	require.NoError(t, err)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("ana.silva", ""), "application/json")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_CLOSE_BLOCKED")
	assert.Contains(t, rec.Body.String(), "pair_review")
}

// TestReconCloseBlockedByHighFinding covers the first blocker: a statement line
// with no ledger side is a high-severity finding, and signing over it would be
// signing over money nobody accounted for.
func TestReconCloseBlockedByHighFinding(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	// The ledger knows nothing about either line, so both are unmatched.
	router := reconMatchRouter(store, stubCandidates{})
	sourceID := seedMatchSource(t, router)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+sourceID+"/match", nil, "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))

	blocked := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+run.RunID+"/close",
		closeBody("ana.silva", "fechando assim mesmo"), "application/json")
	assert.Equal(t, http.StatusConflict, blocked.Code, blocked.Body.String())
	assert.Contains(t, blocked.Body.String(), "RECON_CLOSE_BLOCKED")
	assert.Contains(t, blocked.Body.String(), reconciliation.ExcMissingInLedger)
}

// TestReconCloseNeedsNoteForResidual walks the case the whole module exists for:
// the acquirer kept 2.00, so the statement and the books disagree by exactly
// that. Once the pairs are judged the close is allowed — but not silently.
func TestReconCloseNeedsNoteForResidual(t *testing.T) {
	router, _, _, runID := mismatchFixtureRun(t)

	// Judge every pair the matcher proposed. Until they are judged the close is
	// blocked for a different reason, which the previous test already covers.
	pairs := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+runID+"/pairs", nil, "")
	require.Equal(t, http.StatusOK, pairs.Code, pairs.Body.String())
	var proposed []struct {
		PairID string `json:"pair_id"`
		Status string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(pairs.Body.Bytes(), &proposed))
	require.NotEmpty(t, proposed)
	for _, p := range proposed {
		if p.Status == reconciliation.PairReview || p.Status == reconciliation.PairAmbiguous {
			rec := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+p.PairID+"/review",
				[]byte(`{"decision":"confirmed","reviewer":"ana.silva"}`), "application/json")
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		}
	}

	silent := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("ana.silva", ""), "application/json")
	require.Equal(t, http.StatusUnprocessableEntity, silent.Code, silent.Body.String())
	assert.Contains(t, silent.Body.String(), "RECON_CLOSE_NEEDS_NOTE")
	// The refusal states the amount, so the note can be written without going
	// back to recompute anything.
	assert.Contains(t, silent.Body.String(), "2.00")

	noted := reconDo(t, router, http.MethodPost, "/reconciliation/runs/"+runID+"/close",
		closeBody("ana.silva", "taxa de 2,00 retida pelo adquirente; lancamento preparado a parte"),
		"application/json")
	require.Equal(t, http.StatusCreated, noted.Code, noted.Body.String())

	got := decodeClose(t, noted.Body.Bytes())
	// The statement carries both uploaded lines: 100.00 and 250.00. The ledger
	// holds 100.00 and 252.00, so the 2.00 the acquirer kept is the whole of the
	// disagreement.
	assert.Equal(t, "350.00", got.StatementTotal)
	assert.Equal(t, "352.00", got.LedgerTotal)
	assert.Equal(t, "-2.00", got.Difference)
	assert.Equal(t, "0.00", got.AdjustmentTotal)
	assert.Equal(t, "-2.00", got.Residual)
	assert.False(t, got.Balanced, "a residual of -2.00 is not balanced")
	assert.Equal(t, 1, got.ExceptionsOpen, "the fee finding is still open on the record")
	// amount_mismatch is a medium-severity finding, so it blocks nothing.
	assert.Equal(t, 0, got.ExceptionsHigh)
	assert.NotEmpty(t, got.Note)
}

// mismatchFixtureRun builds the fee scenario and returns the router and the run
// identifier, without resolving anything.
func mismatchFixtureRun(t *testing.T) (*gin.Engine, *reconciliation.MemoryStore, string, string) {
	t.Helper()

	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-1"},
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
	return router, store, sourceID, run.RunID
}
