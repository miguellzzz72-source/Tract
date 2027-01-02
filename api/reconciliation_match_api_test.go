package api

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubCandidates is a CandidateSource with no ledger behind it.
type stubCandidates struct {
	list []*reconciliation.Candidate
	err  error
}

func (s stubCandidates) Candidates(_ context.Context, _ string, _ int, _, _ time.Time) ([]*reconciliation.Candidate, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.list, nil
}

// reconMatchRouter mounts the ingestion, matching, exception and adjustment
// routes on one router.
func reconMatchRouter(store reconciliation.Store, ledger reconciliation.CandidateSource) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: ledger}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationMatchRoutes(router)
	apiInstance.registerReconciliationExceptionRoutes(router)
	apiInstance.registerReconciliationAdjustmentRoutes(router)
	apiInstance.registerReconciliationCloseRoutes(router)
	apiInstance.registerReconciliationPilotReportRoutes(router)
	return router
}

// matchMoney parses a decimal into minor units at precision 100.
func matchMoney(t *testing.T, s string) *big.Int {
	t.Helper()
	v, err := reconciliation.ParseAmount(s, 100, reconciliation.FormatPlain)
	require.NoError(t, err)
	return v
}

// midnightUTC is what a date-only CSV row parses to.
var midnightUTC = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

// TestReconMatchRoutesAreRegistered pins the matching route table.
func TestReconMatchRoutesAreRegistered(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})

	got := map[string]bool{}
	for _, route := range router.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /reconciliation/sources/:id/match",
		"GET /reconciliation/runs",
		"GET /reconciliation/runs/:id",
		"GET /reconciliation/runs/:id/pairs",
		"GET /reconciliation/pairs/:id",
		"POST /reconciliation/pairs/:id/review",
		"GET /reconciliation/runs/:id/exceptions",
		"GET /reconciliation/runs/:id/exceptions/summary",
		"GET /reconciliation/exceptions/:id",
		"POST /reconciliation/exceptions/:id/resolve",
	} {
		assert.True(t, got[want], "route %q is not registered", want)
	}
}

// TestReconMatchNeedsStoreAndLedger covers both halves of the 503: the module can
// exist without a ledger, and matching is the part that cannot.
func TestReconMatchNeedsStoreAndLedger(t *testing.T) {
	t.Run("no store", func(t *testing.T) {
		router := reconMatchRouter(nil, stubCandidates{})
		rec := reconDo(t, router, http.MethodGet, "/reconciliation/runs", nil, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Equal(t, string(apierror.ErrReconUnavailable), reconErrorCodeOf(t, rec))
	})

	t.Run("no ledger", func(t *testing.T) {
		router := reconMatchRouter(reconciliation.NewMemoryStore(), nil)
		rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/abc/match", nil, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Equal(t, string(apierror.ErrReconUnavailable), reconErrorCodeOf(t, rec))
	})
}

// seedMatchSource creates a source and uploads a statement through the API.
func seedMatchSource(t *testing.T, router *gin.Engine) string {
	t.Helper()
	id := createReconSource(t, router, fileSourceBody)

	body, ct := reconUpload(t, "extrato.csv",
		"data;valor;documento;id\n"+
			"05/01/2026;100,00;DOC-1;TX-1\n"+
			"05/01/2026;250,00;DOC-2;TX-2\n")
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return id
}

// TestStartMatchProducesExplainedPairs is the point of the endpoint: a run whose
// pairs say why.
func TestStartMatchProducesExplainedPairs(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-1"},
		{ID: "t2", Amount: matchMoney(t, "250.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-2"},
	}}
	router := reconMatchRouter(store, ledger)
	sourceID := seedMatchSource(t, router)

	// An empty body means "match with the defaults".
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+sourceID+"/match", nil, "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var run struct {
		RunID          string `json:"run_id"`
		SourceID       string `json:"source_id"`
		Status         string `json:"status"`
		Matched        int    `json:"matched"`
		Review         int    `json:"review"`
		Ambiguous      int    `json:"ambiguous"`
		Unmatched      int    `json:"unmatched"`
		RecordCount    int    `json:"record_count"`
		CandidateCount int    `json:"candidate_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))
	assert.Equal(t, reconciliation.RunCompleted, run.Status)
	assert.Equal(t, sourceID, run.SourceID)
	assert.Equal(t, 2, run.RecordCount)
	assert.Equal(t, 2, run.CandidateCount)
	assert.Equal(t, 0, run.Unmatched)
	assert.Equal(t, 2, run.Matched, "amount + reference + date must auto-match")
	assert.NotEmpty(t, run.RunID)

	pairs := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs", nil, "")
	require.Equal(t, http.StatusOK, pairs.Code, pairs.Body.String())

	var out []struct {
		PairID      string   `json:"pair_id"`
		ExternalID  string   `json:"external_id"`
		InternalIDs []string `json:"internal_ids"`
		Score       int      `json:"score"`
		Status      string   `json:"status"`
		Signals     []struct {
			Name   string `json:"name"`
			Points int    `json:"points"`
			Detail string `json:"detail"`
		} `json:"signals"`
		AmountDiff  string `json:"amount_diff"`
		TimeDiffSec int64  `json:"time_diff_sec"`
	}
	require.NoError(t, json.Unmarshal(pairs.Body.Bytes(), &out))
	require.Len(t, out, 2)

	for _, p := range out {
		assert.NotEmpty(t, p.ExternalID, "the provider id must be attached to the pair")
		require.Len(t, p.InternalIDs, 1)
		// 60 amount + 20 reference + 15 date; no description column in the CSV.
		assert.Equal(t, 95, p.Score)
		assert.Equal(t, "0.00", p.AmountDiff)
		sum := 0
		for _, s := range p.Signals {
			assert.NotEmpty(t, s.Detail, "signal %q has no explanation", s.Name)
			sum += s.Points
		}
		assert.Equal(t, p.Score, sum, "the explanation must account for the score")
	}
}

// TestStartMatchWithToleranceAcceptsTheFee covers the settlement case end to end.
func TestStartMatchWithToleranceAcceptsTheFee(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC},
	}}
	router := reconMatchRouter(store, ledger)
	id := createReconSource(t, router, fileSourceBody)

	body, ct := reconUpload(t, "extrato.csv", "data;valor;id\n05/01/2026;97,10;TX-1\n")
	require.Equal(t, http.StatusCreated,
		reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct).Code)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match",
		[]byte(`{"tolerance":"2.90","allow_groups":false}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var run struct {
		RunID     string `json:"run_id"`
		Unmatched int    `json:"unmatched"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))
	assert.Equal(t, 0, run.Unmatched, "a 2.90 fee under a 2.90 tolerance must match")

	pairs := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs", nil, "")
	require.Equal(t, http.StatusOK, pairs.Code)

	var out []struct {
		AmountDiff string `json:"amount_diff"`
	}
	require.NoError(t, json.Unmarshal(pairs.Body.Bytes(), &out))
	require.Len(t, out, 1)
	assert.Equal(t, "-2.90", out[0].AmountDiff)
}

// TestStartMatchWithProportionalToleranceAcceptsTheNetLedger covers the API
// path for tolerance_percent: 100.00 gross against 95.62 net (4.38 fee) fits
// 0.50 plus 4% of 100.00.
func TestStartMatchWithProportionalToleranceAcceptsTheNetLedger(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "95.62"), Currency: "BRL", OccurredAt: midnightUTC},
	}}
	router := reconMatchRouter(store, ledger)
	id := createReconSource(t, router, fileSourceBody)

	body, ct := reconUpload(t, "extrato.csv", "data;valor;id\n05/01/2026;100,00;TX-1\n")
	require.Equal(t, http.StatusCreated,
		reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct).Code)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match",
		[]byte(`{"tolerance":"0.50","tolerance_percent":"4"}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var run struct {
		RunID     string `json:"run_id"`
		Unmatched int    `json:"unmatched"`
		Config    struct {
			TolerancePercent string `json:"tolerance_percent"`
		} `json:"config"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))
	assert.Equal(t, 0, run.Unmatched, "the 4.38 fee must fit 0.50 + 4% of 100.00")
	assert.Equal(t, "4", run.Config.TolerancePercent)
}

// TestStartMatchValidatesTheConfig covers the values that would make a run
// meaningless.
func TestStartMatchValidatesTheConfig(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})
	id := seedMatchSource(t, router)

	cases := map[string]string{
		"min above 100":          `{"min_score":200}`,
		"auto below min":         `{"min_score":80,"auto_score":50}`,
		"negative window":        `{"window_sec":-1}`,
		"group too big":          `{"max_group_size":11}`,
		"tolerance percent text": `{"tolerance_percent":"abc"}`,
		"tolerance percent high": `{"tolerance_percent":"101"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match",
				[]byte(body), "application/json")
			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, rec))
		})
	}
}

// TestStartMatchOnInactiveSourceIsRefused checks the 409.
func TestStartMatchOnInactiveSourceIsRefused(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})
	id := createReconSource(t, router,
		`{"name":"off","kind":"file","currency":"BRL","precision":100,"active":false}`)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconSourceInactive), reconErrorCodeOf(t, rec))
}

// TestStartMatchRecordsLedgerFailure checks a broken ledger leaves a run that
// says so, and that the caller can read it.
func TestStartMatchRecordsLedgerFailure(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{err: errors.New("ledger unavailable")})
	id := seedMatchSource(t, router)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())

	var payload struct {
		Error string `json:"error"`
		Run   struct {
			RunID  string `json:"run_id"`
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"run"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	assert.Contains(t, payload.Error, "ledger unavailable")
	assert.Equal(t, reconciliation.RunFailed, payload.Run.Status)
	assert.NotEmpty(t, payload.Run.RunID)

	read := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+payload.Run.RunID, nil, "")
	assert.Equal(t, http.StatusOK, read.Code, read.Body.String())
}

// TestRunListingAndFilters covers the run index.
func TestRunListingAndFilters(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})
	id := seedMatchSource(t, router)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	list := reconDo(t, router, http.MethodGet, "/reconciliation/runs", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	var runs []struct {
		RunID    string `json:"run_id"`
		Status   string `json:"status"`
		SourceID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &runs))
	require.Len(t, runs, 1)
	assert.Equal(t, id, runs[0].SourceID)
	assert.Equal(t, reconciliation.RunCompleted, runs[0].Status)

	filtered := reconDo(t, router, http.MethodGet,
		"/reconciliation/runs?source_id="+id+"&status=completed", nil, "")
	assert.Equal(t, http.StatusOK, filtered.Code, filtered.Body.String())

	bogus := reconDo(t, router, http.MethodGet, "/reconciliation/runs?status=maybe", nil, "")
	assert.Equal(t, http.StatusBadRequest, bogus.Code, bogus.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, bogus))
}

// TestRunNotFound covers the missing-run path.
func TestRunNotFound(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})
	for _, path := range []string{
		"/reconciliation/runs/missing",
		"/reconciliation/runs/missing/pairs",
	} {
		rec := reconDo(t, router, http.MethodGet, path, nil, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "%s: %s", path, rec.Body.String())
		assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCodeOf(t, rec))
	}
}

// TestPairReviewIsSignedAndFinal covers the review lifecycle over HTTP.
func TestPairReviewIsSignedAndFinal(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC},
	}}
	router := reconMatchRouter(store, ledger)
	id := createReconSource(t, router, fileSourceBody)

	body, ct := reconUpload(t, "extrato.csv", "data;valor;id\n05/01/2026;100,00;TX-1\n")
	require.Equal(t, http.StatusCreated,
		reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct).Code)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", []byte(`{"require_reference":true}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))

	pairs := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs", nil, "")
	require.Equal(t, http.StatusOK, pairs.Code)
	var list []struct {
		PairID string `json:"pair_id"`
		Status string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(pairs.Body.Bytes(), &list))
	require.Len(t, list, 1)
	assert.Equal(t, reconciliation.PairReview, list[0].Status, "the request asked for the order number")
	pairID := list[0].PairID

	t.Run("reviewer is required", func(t *testing.T) {
		r := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+pairID+"/review",
			[]byte(`{"decision":"confirmed"}`), "application/json")
		assert.Equal(t, http.StatusBadRequest, r.Code, r.Body.String())
		assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, r))
	})

	t.Run("decision must be a verdict", func(t *testing.T) {
		r := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+pairID+"/review",
			[]byte(`{"decision":"maybe","reviewer":"ana"}`), "application/json")
		assert.Equal(t, http.StatusBadRequest, r.Code, r.Body.String())
		assert.Equal(t, string(apierror.ErrReconInvalidDecision), reconErrorCodeOf(t, r))
	})

	t.Run("confirm", func(t *testing.T) {
		r := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+pairID+"/review",
			[]byte(`{"decision":"confirmed","reviewer":"ana@finance"}`), "application/json")
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())

		var p struct {
			Status        string `json:"status"`
			ReviewedBy    string `json:"reviewed_by"`
			ReviewedByKey string `json:"reviewed_by_key"`
			ReviewedAt    string `json:"reviewed_at"`
		}
		require.NoError(t, json.Unmarshal(r.Body.Bytes(), &p))
		assert.Equal(t, reconciliation.PairConfirmed, p.Status)
		assert.Equal(t, "ana@finance", p.ReviewedBy)
		assert.Empty(t, p.ReviewedByKey, "no named key in this router: the credential column stays empty")
		assert.NotEmpty(t, p.ReviewedAt)
	})

	t.Run("second decision is refused", func(t *testing.T) {
		r := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+pairID+"/review",
			[]byte(`{"decision":"rejected","reviewer":"bia@finance"}`), "application/json")
		assert.Equal(t, http.StatusConflict, r.Code, r.Body.String())
		assert.Equal(t, string(apierror.ErrReconAlreadyReviewed), reconErrorCodeOf(t, r))
	})

	t.Run("the decision survives a re-read", func(t *testing.T) {
		r := reconDo(t, router, http.MethodGet, "/reconciliation/pairs/"+pairID, nil, "")
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())
		var p struct {
			Status     string `json:"status"`
			ReviewedBy string `json:"reviewed_by"`
		}
		require.NoError(t, json.Unmarshal(r.Body.Bytes(), &p))
		assert.Equal(t, reconciliation.PairConfirmed, p.Status)
		assert.Equal(t, "ana@finance", p.ReviewedBy)
	})
}

// pairReviewRouter mounts the routes with a named key already in the context.
// The middleware goes in before the routes: gin snapshots the handler chain at
// registration, so a Use afterwards never runs.
func pairReviewRouter(t *testing.T, keyName string) (*gin.Engine, *reconciliation.MemoryStore, string) {
	t.Helper()
	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC},
	}}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("apiKey", &model.APIKey{APIKeyID: "key_1", Name: keyName})
		c.Next()
	})
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: ledger}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationMatchRoutes(router)

	id := createReconSource(t, router, fileSourceBody)
	body, ct := reconUpload(t, "extrato.csv", "data;valor;id\n05/01/2026;100,00;TX-1\n")
	require.Equal(t, http.StatusCreated,
		reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct).Code)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))

	pairs := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs", nil, "")
	require.Equal(t, http.StatusOK, pairs.Code, pairs.Body.String())
	var list []struct {
		PairID string `json:"pair_id"`
	}
	require.NoError(t, json.Unmarshal(pairs.Body.Bytes(), &list))
	require.Len(t, list, 1)
	return router, store, list[0].PairID
}

// TestReviewPairRecordsTheCredential is the pair half of the record kept for
// exceptions and closes: the declaration and the proof, side by side.
func TestReviewPairRecordsTheCredential(t *testing.T) {
	router, _, pairID := pairReviewRouter(t, "ana-notebook")

	r := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+pairID+"/review",
		[]byte(`{"decision":"confirmed","reviewer":"Ana Silva"}`), "application/json")
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())

	var p struct {
		ReviewedBy    string `json:"reviewed_by"`
		ReviewedByKey string `json:"reviewed_by_key"`
	}
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &p))
	assert.Equal(t, "Ana Silva", p.ReviewedBy, "the declaration is kept as typed")
	assert.Equal(t, "ana-notebook", p.ReviewedByKey, "and the credential that authenticated is kept beside it")
}

// TestReviewPairFallsBackToTheKeyName mirrors the exception behaviour: a key
// per person already identifies the person, so retyping the name buys nothing.
func TestReviewPairFallsBackToTheKeyName(t *testing.T) {
	router, store, pairID := pairReviewRouter(t, "ana-notebook")

	r := reconDo(t, router, http.MethodPost, "/reconciliation/pairs/"+pairID+"/review",
		[]byte(`{"decision":"confirmed"}`), "application/json")
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())

	stored, err := store.Pair(context.Background(), pairID)
	require.NoError(t, err)
	assert.Equal(t, "ana-notebook", stored.ReviewedBy)
	assert.Equal(t, "ana-notebook", stored.ReviewedByKey)
}

// TestPairNotFound covers the missing-pair path.
func TestPairNotFound(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})
	rec := reconDo(t, router, http.MethodGet, "/reconciliation/pairs/missing", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCodeOf(t, rec))
}

// TestPairsFilterRejectsUnknownStatus checks the pair filter is validated.
func TestPairsFilterRejectsUnknownStatus(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})
	id := seedMatchSource(t, router)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
	require.Equal(t, http.StatusCreated, rec.Code)
	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))

	bad := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs?status=nope", nil, "")
	assert.Equal(t, http.StatusBadRequest, bad.Code, bad.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, bad))

	review := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs?status=review", nil, "")
	assert.Equal(t, http.StatusOK, review.Code, review.Body.String())
}

// TestExceptionPanelOverHTTP covers the finding list end to end: a statement line
// with no ledger side must arrive with an explanation that names the numbers.
func TestExceptionPanelOverHTTP(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ledger := stubCandidates{list: []*reconciliation.Candidate{
		{ID: "t1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-1"},
	}}
	router := reconMatchRouter(store, ledger)
	id := createReconSource(t, router, fileSourceBody)

	body, ct := reconUpload(t, "extrato.csv",
		"data;valor;documento;id\n"+
			"05/01/2026;100,00;DOC-1;TX-1\n"+
			"05/01/2026;999,00;;TX-2\n")
	require.Equal(t, http.StatusCreated,
		reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct).Code)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var run struct {
		RunID string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))

	list := reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/exceptions", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())

	var findings []struct {
		ExceptionID string `json:"exception_id"`
		Kind        string `json:"kind"`
		Severity    string `json:"severity"`
		ExternalID  string `json:"external_id"`
		Amount      string `json:"amount"`
		Explanation string `json:"explanation"`
		Suggestion  string `json:"suggestion"`
		Status      string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &findings))
	require.Len(t, findings, 1, "the unmatched line must be the one finding: %s", list.Body.String())

	f := findings[0]
	assert.Equal(t, reconciliation.ExcMissingInLedger, f.Kind)
	assert.Equal(t, reconciliation.SeverityHigh, f.Severity)
	assert.Equal(t, "TX-2", f.ExternalID)
	assert.Equal(t, "999.00", f.Amount)
	assert.Equal(t, reconciliation.ExcOpen, f.Status)
	assert.Contains(t, f.Explanation, "999.00")
	assert.NotEmpty(t, f.Suggestion)

	t.Run("filter by kind", func(t *testing.T) {
		got := reconDo(t, router, http.MethodGet,
			"/reconciliation/runs/"+run.RunID+"/exceptions?kind=amount_mismatch", nil, "")
		require.Equal(t, http.StatusOK, got.Code)
		var empty []json.RawMessage
		require.NoError(t, json.Unmarshal(got.Body.Bytes(), &empty))
		assert.Empty(t, empty)
	})

	t.Run("reject unknown kind", func(t *testing.T) {
		bad := reconDo(t, router, http.MethodGet,
			"/reconciliation/runs/"+run.RunID+"/exceptions?kind=weird", nil, "")
		assert.Equal(t, http.StatusBadRequest, bad.Code, bad.Body.String())
		assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, bad))
	})

	t.Run("summary counts only open findings", func(t *testing.T) {
		sum := reconDo(t, router, http.MethodGet,
			"/reconciliation/runs/"+run.RunID+"/exceptions/summary", nil, "")
		require.Equal(t, http.StatusOK, sum.Code, sum.Body.String())

		var got struct {
			Open       int `json:"open"`
			BySeverity struct {
				High   int `json:"high"`
				Medium int `json:"medium"`
				Low    int `json:"low"`
			} `json:"by_severity"`
		}
		require.NoError(t, json.Unmarshal(sum.Body.Bytes(), &got))
		assert.Equal(t, 1, got.Open)
		assert.Equal(t, 1, got.BySeverity.High)
	})

	t.Run("resolve requires a reason and a name", func(t *testing.T) {
		for name, payload := range map[string]string{
			"no reason":    `{"status":"resolved","reviewer":"ana"}`,
			"blank reason": `{"status":"resolved","resolution":"   ","reviewer":"ana"}`,
			"no reviewer":  `{"status":"resolved","resolution":"posted it"}`,
			"bad status":   `{"status":"maybe","resolution":"x","reviewer":"ana"}`,
		} {
			r := reconDo(t, router, http.MethodPost,
				"/reconciliation/exceptions/"+f.ExceptionID+"/resolve", []byte(payload), "application/json")
			assert.Equal(t, http.StatusBadRequest, r.Code, "%s: %s", name, r.Body.String())
		}
	})

	t.Run("resolve", func(t *testing.T) {
		r := reconDo(t, router, http.MethodPost,
			"/reconciliation/exceptions/"+f.ExceptionID+"/resolve",
			[]byte(`{"status":"resolved","resolution":"posted the missing entry as TX-99","reviewer":"ana@finance"}`),
			"application/json")
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())

		var got struct {
			Status     string `json:"status"`
			Resolution string `json:"resolution"`
			ResolvedBy string `json:"resolved_by"`
			ResolvedAt string `json:"resolved_at"`
		}
		require.NoError(t, json.Unmarshal(r.Body.Bytes(), &got))
		assert.Equal(t, reconciliation.ExcResolved, got.Status)
		assert.Equal(t, "posted the missing entry as TX-99", got.Resolution)
		assert.Equal(t, "ana@finance", got.ResolvedBy)
		assert.NotEmpty(t, got.ResolvedAt)
	})

	t.Run("a closed finding cannot be re-decided", func(t *testing.T) {
		r := reconDo(t, router, http.MethodPost,
			"/reconciliation/exceptions/"+f.ExceptionID+"/resolve",
			[]byte(`{"status":"ignored","resolution":"changed my mind","reviewer":"bia"}`),
			"application/json")
		assert.Equal(t, http.StatusConflict, r.Code, r.Body.String())
		assert.Equal(t, string(apierror.ErrReconAlreadyReviewed), reconErrorCodeOf(t, r))
	})

	t.Run("a closed finding leaves the open summary", func(t *testing.T) {
		sum := reconDo(t, router, http.MethodGet,
			"/reconciliation/runs/"+run.RunID+"/exceptions/summary", nil, "")
		require.Equal(t, http.StatusOK, sum.Code)
		var got struct {
			Open int `json:"open"`
		}
		require.NoError(t, json.Unmarshal(sum.Body.Bytes(), &got))
		assert.Equal(t, 0, got.Open)
	})
}

// TestExceptionNotFound covers the missing-finding path.
func TestExceptionNotFound(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})
	rec := reconDo(t, router, http.MethodGet, "/reconciliation/exceptions/missing", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCodeOf(t, rec))
}
