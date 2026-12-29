package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	coremodel "github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oneAccount serves store as the operator's account, for the tests that predate
// accounts and look inside the store they passed in. A nil store stays nil, which
// is what a deployment without a database has.
func oneAccount(store reconciliation.Store) reconciliation.Stores {
	if store == nil {
		return nil
	}
	return oneAccountStores{store}
}

type oneAccountStores struct{ store reconciliation.Store }

func (s oneAccountStores) For(owner string) reconciliation.Store {
	if owner != reconciliation.DefaultOwner {
		panic("oneAccount serves the default account, not " + owner)
	}
	return s.store
}

func (s oneAccountStores) Owners(context.Context) ([]string, error) {
	return []string{reconciliation.DefaultOwner}, nil
}

func (s oneAccountStores) SourceOwner(ctx context.Context, sourceID string) (string, error) {
	if _, err := s.store.Source(ctx, sourceID); err != nil {
		return "", err
	}
	return reconciliation.DefaultOwner, nil
}

// callerRouter mounts every route as seen by one key owner. An empty owner is the
// master key.
func callerRouter(a Api, owner string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if owner == "" {
			c.Set("isMasterKey", true)
		} else {
			c.Set("apiKey", &coremodel.APIKey{APIKeyID: "key_" + owner, OwnerID: owner, Scopes: signupKeyScopes})
		}
		c.Next()
	})
	a.registerCoreReconciliationRoutes(router)
	a.registerReconciliationV2Routes(router)
	a.registerReconciliationMatchRoutes(router)
	a.registerReconciliationConnectRoutes(router)
	a.registerReconciliationWebhookRoutes(router)
	a.registerReconciliationLedgerRoutes(router)
	return router
}

// spyLedger is the operator's ledger. It counts how often anybody reads it.
type spyLedger struct {
	list  []*reconciliation.Candidate
	calls int
}

func (s *spyLedger) Candidates(context.Context, string, int, time.Time, time.Time) ([]*reconciliation.Candidate, error) {
	s.calls++
	return s.list, nil
}

func (s *spyLedger) CandidatesForLedger(ctx context.Context, _, currency string, precision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	return s.Candidates(ctx, currency, precision, from, to)
}

func TestAccountOwner(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(*gin.Context)
		want string
	}{
		"insecure mode":        {func(*gin.Context) {}, "default"},
		"master key":           {func(c *gin.Context) { c.Set("isMasterKey", true) }, "default"},
		"operator's own key":   {func(c *gin.Context) { c.Set("apiKey", &coremodel.APIKey{OwnerID: "ana@finance"}) }, "default"},
		"key without owner":    {func(c *gin.Context) { c.Set("apiKey", &coremodel.APIKey{}) }, "default"},
		"prefix in the middle": {func(c *gin.Context) { c.Set("apiKey", &coremodel.APIKey{OwnerID: "my_acct_x"}) }, "default"},
		"account":              {func(c *gin.Context) { c.Set("apiKey", &coremodel.APIKey{OwnerID: "acct_x"}) }, "acct_x"},
		// Billing trims the owner, so an account key typed with a space is still that
		// account's. Reading it as the operator's would hand over everything.
		"account with spaces": {func(c *gin.Context) { c.Set("apiKey", &coremodel.APIKey{OwnerID: " acct_x "}) }, "acct_x"},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			tc.set(c)
			assert.Equal(t, tc.want, Api{}.accountOwner(c))
		})
	}
}

func TestAccountRejectsLedgerID(t *testing.T) {
	const withLedger = `{"name":"x","kind":"file","currency":"BRL","precision":100,
		"config":{"amount_format":"br","ledger_id":"ldg_operator"}}`
	a := Api{reconStores: reconciliation.NewMemoryStores()}
	account := callerRouter(a, "acct_x")

	rec := reconDo(t, account, http.MethodPost, "/reconciliation/sources", []byte(withLedger), "application/json")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, rec))

	id := createReconSource(t, account, fileSourceBody)
	rec = reconDo(t, account, http.MethodPut, "/reconciliation/sources/"+id, []byte(withLedger), "application/json")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	src, err := a.reconStores.For("acct_x").Source(t.Context(), id)
	require.NoError(t, err)
	assert.Empty(t, src.Config.LedgerID)

	// The operator scopes sources to a ledger as before.
	createReconSource(t, callerRouter(a, ""), withLedger)
}

func TestAccountMatchesImportedLedgerOnly(t *testing.T) {
	ledger := &spyLedger{list: []*reconciliation.Candidate{
		{ID: "txn_operator", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "DOC-1"},
	}}
	a := Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: ledger}
	account := callerRouter(a, "acct_x")
	id := seedMatchSource(t, account)

	imported := `{"currency":"BRL","precision":100,"entries":[{"external_id":"PED-2","amount":"250.00",
		"occurred_at":"2026-01-05T00:00:00Z","reference":"DOC-2"}]}`
	rec := reconDo(t, account, http.MethodPost, "/reconciliation/ledger/entries", []byte(imported), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	rec = reconDo(t, account, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var run struct {
		RunID          string `json:"run_id"`
		Matched        int    `json:"matched"`
		Unmatched      int    `json:"unmatched"`
		CandidateCount int    `json:"candidate_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &run))
	assert.Equal(t, 1, run.Matched, "DOC-2 is in the account's own book")
	assert.Equal(t, 1, run.Unmatched, "DOC-1 is only in the operator's ledger")
	assert.Equal(t, 1, run.CandidateCount)
	assert.Zero(t, ledger.calls, "an account must never read the operator's ledger")

	pairs := reconDo(t, account, http.MethodGet, "/reconciliation/runs/"+run.RunID+"/pairs", nil, "")
	assert.NotContains(t, pairs.Body.String(), "txn_operator")

	// An account needs no ledger connection at all: it never uses one.
	a.reconLedger = nil
	rec = reconDo(t, callerRouter(a, "acct_x"), http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "application/json")
	assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
}

func TestAccountConnectMatchesImportedLedgerOnly(t *testing.T) {
	srv := connectStub(t, map[string]string{
		"tok_ok": `{"data":[{"id":"tran_a","currency":"BRL",
			"createdAt":"2026-09-29T14:32:10Z","checkoutId":"bill_ref","movements":[
			{"amount":10000,"balanceEffect":"credit"}]}],"success":true,
			"pagination":{"hasMore":false,"next":null}}`,
	}, nil)
	ledger := &spyLedger{}
	a := Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: ledger,
		reconHTTP: &reconciliation.HTTPProvider{Client: &http.Client{Transport: stubTransport{srv.URL}}}}
	connect := func(owner string) {
		t.Helper()
		rec := reconDo(t, callerRouter(a, owner), http.MethodPost, "/reconciliation/connect/abacatepay",
			[]byte(`{"token":"tok_ok"}`), "application/json")
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}
	connect("acct_x")
	assert.Zero(t, ledger.calls, "onboarding an account must not read the operator's ledger")
	connect("")
	assert.Equal(t, 1, ledger.calls, "onboarding the operator still does")
}

func TestAccountCannotUseCoreReconciliation(t *testing.T) {
	// tract is nil: reaching the handler would panic, so a 403 proves it was not.
	account := callerRouter(Api{}, "acct_x")
	for _, r := range []struct{ method, path string }{
		{http.MethodPost, "/reconciliation/upload"},
		{http.MethodPost, "/reconciliation/matching-rules"},
		{http.MethodPut, "/reconciliation/matching-rules/rule_1"},
		{http.MethodDelete, "/reconciliation/matching-rules/rule_1"},
		{http.MethodPost, "/reconciliation/start"},
		{http.MethodPost, "/reconciliation/start-instant"},
		{http.MethodGet, "/reconciliation/recon_1"},
	} {
		rec := reconDo(t, account, r.method, r.path, []byte(`{}`), "application/json")
		require.Equal(t, http.StatusForbidden, rec.Code, "%s %s: %s", r.method, r.path, rec.Body.String())
		assert.Equal(t, string(apierror.ErrAuthInsufficientPermissions), reconErrorCodeOf(t, rec))
	}

	// The operator still gets in: this is the handler's own validation answering.
	rec := reconDo(t, callerRouter(Api{}, ""), http.MethodPost, "/reconciliation/matching-rules", []byte(`{`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

func TestAccountWebhookRefused(t *testing.T) {
	pulled := []string{}
	stores := reconciliation.NewMemoryStores()
	a := Api{
		reconStores:        stores,
		reconWebhookSecret: func() string { return testWebhookSecret },
		reconWebhookPull:   func(src *reconciliation.Source) { pulled = append(pulled, src.ID) },
	}
	save := func(owner, id string) {
		require.NoError(t, stores.For(owner).SaveSource(t.Context(), &reconciliation.Source{
			ID: id, Name: "AbacatePay", Kind: reconciliation.KindAbacatePay, Currency: "BRL", Precision: 100, Active: true,
			Config: reconciliation.SourceConfig{Headers: map[string]string{"Authorization": "Bearer tok"}},
		}))
	}
	save("acct_x", "src_account")
	save(reconciliation.DefaultOwner, "src_operator")
	router := callerRouter(a, "")
	const path = "/reconciliation/webhooks/abacatepay/"

	refused := webhookDo(t, router, path+"src_account", webhookEvent("log_1"), testWebhookSecret)
	missing := webhookDo(t, router, path+"src_missing", webhookEvent("log_1"), testWebhookSecret)
	require.Equal(t, http.StatusNotFound, refused.Code, refused.Body.String())
	assert.Equal(t, missing.Body.String(), refused.Body.String(), "the answer must not reveal that the source exists")
	assert.Empty(t, pulled)
	isNew, err := stores.For("acct_x").RecordWebhookEvent(t.Context(), "log_1", "src_account", "checkout.completed", time.Now())
	require.NoError(t, err)
	assert.True(t, isNew, "a refused delivery must not be recorded")

	accepted := webhookDo(t, router, path+"src_operator", webhookEvent("log_1"), testWebhookSecret)
	require.Equal(t, http.StatusAccepted, accepted.Code, accepted.Body.String())
	assert.Equal(t, []string{"src_operator"}, pulled)
}
