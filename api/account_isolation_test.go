package api

// The proof that one account cannot reach another.
//
// It runs the real router behind the real auth middleware, signs two accounts up,
// fills them and the operator's own account, and then uses account B's key on every
// route that key may call, naming the others' identifiers. The routes come from the
// router: a new one without a case in account_isolation_cases_test.go fails here.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	coremodel "github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

const isolationMasterKey = "isolation-master-key"

// keyDatasource is the API-key part of the database, in memory. The rest is the ledger it
// was given: a memoryLedger, where a call it does not know panics, or PostgreSQL.
type keyDatasource struct {
	database.IDataSource
	mu   sync.Mutex
	keys []*coremodel.APIKey
	// created runs after a key is stored, for what may happen in between.
	created func()
}

func (d *keyDatasource) CreateAPIKey(_ context.Context, name, owner string, scopes []string, expiresAt time.Time) (*coremodel.APIKey, error) {
	key, err := coremodel.NewAPIKey(name, owner, scopes, expiresAt)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.keys = append(d.keys, key)
	d.mu.Unlock()
	if d.created != nil {
		d.created()
	}
	return key, nil
}

func (d *keyDatasource) GetAPIKey(_ context.Context, plain string) (*coremodel.APIKey, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, k := range d.keys {
		if k.Key == plain {
			return k, nil
		}
	}
	return nil, database.ErrAPIKeyNotFound
}

func (d *keyDatasource) ListAPIKeys(_ context.Context, owner string) ([]*coremodel.APIKey, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []*coremodel.APIKey{}
	for _, k := range d.keys {
		if k.OwnerID == owner {
			out = append(out, k)
		}
	}
	return out, nil
}

func (d *keyDatasource) RevokeAPIKey(_ context.Context, id, owner string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, k := range d.keys {
		if k.APIKeyID == id && k.OwnerID == owner {
			revoked := *k
			revoked.IsRevoked = true
			d.keys[i] = &revoked
			return nil
		}
	}
	return database.ErrAPIKeyNotFound
}
func (d *keyDatasource) UpdateLastUsed(context.Context, string) error { return nil }

// countedLedger is the operator's side of the match, counting who reads it.
type countedLedger struct {
	reconciliation.CandidateSource
	calls int
}

func (l *countedLedger) Candidates(ctx context.Context, currency string, precision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	l.calls++
	return l.CandidateSource.Candidates(ctx, currency, precision, from, to)
}

// LedgerEntries counts too: an account's own import names everything it can see.
func (l *countedLedger) LedgerEntries(context.Context, []string) ([]*reconciliation.LedgerEntry, error) {
	l.calls++
	return nil, nil
}

// isolationCheckout records what a checkout was created for.
type isolationCheckout struct{ owners []string }

func (p *isolationCheckout) Name() string { return "paddle" }
func (p *isolationCheckout) CreateCheckout(_ context.Context, req billing.CheckoutRequest) (billing.Checkout, error) {
	p.owners = append(p.owners, req.OwnerID)
	return billing.Checkout{Provider: "paddle", URL: "https://pay.example/x"}, nil
}
func (p *isolationCheckout) ParseWebhook(http.Header, []byte) (billing.ProviderEvent, error) {
	return billing.ProviderEvent{}, billing.ErrInvalidSignature
}

// toldQueue keeps what was to be sent, and sends nothing.
type toldQueue struct {
	mu   sync.Mutex
	jobs [][2]string // the webhook and the delivery
}

func (q *toldQueue) add(_ context.Context, webhookID, deliveryID string, _ int, _ time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = append(q.jobs, [2]string{webhookID, deliveryID})
	return nil
}

// isolationWorld is one deployment with three accounts in it.
type isolationWorld struct {
	router   *gin.Engine
	stores   reconciliation.Stores
	ledger   *countedLedger
	checkout *isolationCheckout
	keys     *keyDatasource
	core     *tract.Tract
	console  *consoleauth.Service
	// sessions lets a test act as somebody signed in to the console: do sends the
	// cookie of the browser registered under the key it was given.
	sessions map[string]*browser
	browsers int
	tag      string
	redis    *miniredis.Miniredis
	database bool
	tenants  []*tenant
	// webhooks is who tells the accounts, and told what it asked of the queue.
	webhooks *webhooks.Service
	told     *toldQueue
	// dnsRecord is the one TXT record of a world with corporate sign-in.
	dnsRecord *string
}

// newIsolationWorld builds the deployment. A nil db keeps everything in memory; API
// keys always are, their SQL has its own tests.
func newIsolationWorld(t *testing.T, db *sql.DB, withBilling bool, adjust ...func(*config.Configuration)) *isolationWorld {
	t.Helper()
	previous, _ := config.Fetch()
	t.Cleanup(func() {
		if previous != nil {
			config.ConfigStore.Store(previous)
		}
	})
	redis, dsn := miniredis.RunT(t), "postgres://unused"
	if db != nil {
		dsn = os.Getenv("TRACT_TEST_POSTGRES_DSN")
	}
	conf := &config.Configuration{
		Server:     config.ServerConfig{Secure: true, SecretKey: isolationMasterKey},
		Redis:      config.RedisConfig{Dns: redis.Addr()},
		DataSource: config.DataSourceConfig{Dns: dsn},
	}
	for _, f := range adjust {
		f(conf)
	}
	config.MockConfig(conf)

	w := &isolationWorld{keys: &keyDatasource{IDataSource: newMemoryLedger()}, checkout: &isolationCheckout{}, redis: redis, database: db != nil}
	w.tag = strings.ToLower(strings.TrimPrefix(coremodel.GenerateUUIDWithSuffix("t"), "t_"))
	if db != nil {
		w.keys.IDataSource = &database.Datasource{Conn: db}
	}
	core, err := tract.NewTract(w.keys)
	require.NoError(t, err)
	t.Cleanup(func() { _ = core.Close() })
	w.core = core
	w.console, err = consoleauth.NewService(consoleauth.NewMemoryStore(), consoleauth.Config{HashCost: bcrypt.MinCost})
	require.NoError(t, err)

	w.stores = reconciliation.NewMemoryStores()
	var accounts billing.Store = billing.NewMemoryStore()
	if db != nil {
		w.stores, accounts = reconciliation.NewPostgresStores(db), billing.NewPostgresStore(db)
	}
	w.ledger = &countedLedger{CandidateSource: reconciliation.ERPCandidates{Store: w.stores.For(reconciliation.DefaultOwner)}}

	var hookStore webhooks.Store = &webhooks.MemoryStore{}
	if db != nil {
		hookStore = webhooks.NewPostgresStore(db)
	}
	w.told = &toldQueue{}
	w.webhooks = webhooks.NewService(hookStore, webhooks.Config{Enqueue: w.told.add})

	a := NewAPI(core).WithReconciliation(w.stores).WithReconciliationLedger(w.ledger).WithConsole(w.console).WithWebhooks(w.webhooks)
	a.reconWebhookSecret = func() string { return testWebhookSecret }
	a.reconHTTP = &reconciliation.HTTPProvider{Client: &http.Client{Transport: refuseAll{}}}
	if withBilling {
		_, signing, err := billing.GenerateKeyPair()
		require.NoError(t, err)
		a = a.WithBilling(billing.NewService(accounts, billing.Config{
			// Its own billing account, so running this twice on one database does not
			// spend the default account's free quota.
			DefaultOwner:  "operator_" + w.tag,
			SignupEnabled: true, SigningKey: signing,
			Providers: map[string]billing.Provider{"paddle": w.checkout},
		}))
	}
	w.router = a.Router()
	return w
}

// refuseAll is a payment provider that accepts nobody's token.
type refuseAll struct{}

func (refuseAll) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
}

func (w *isolationWorld) do(method, path, key, body, contentType string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
	if contentType == "" {
		contentType = "application/json"
	}
	req.Header.Set("Content-Type", contentType)
	if session := w.sessions[key]; session != nil {
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: session.cookie})
		req.Header.Set(middleware.CSRFHeader, session.csrf)
	} else if key != "" {
		req.Header.Set(middleware.KeyHeader, key)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	w.router.ServeHTTP(rec, req)
	return rec
}

// snapshot reads everything an account owns through its own key.
func (w *isolationWorld) snapshot(t *testing.T, v *tenant) string {
	t.Helper()
	paths := []string{
		"/reconciliation/sources", "/reconciliation/sources/" + v.source,
		"/reconciliation/ingests", "/reconciliation/ingests/" + v.ingest + "/records",
		"/reconciliation/runs", "/reconciliation/runs/" + v.run + "/pairs",
		"/reconciliation/runs/" + v.run + "/exceptions", "/reconciliation/adjustments?run_id=" + v.run,
		"/reconciliation/adjustment-rules", "/reconciliation/closes", "/reconciliation/pilot-report?from=2026-01-01&to=2026-12-31",
		"/api-keys?owner=" + v.owner, "/billing/usage", "/billing/subscription",
		"/webhooks", "/webhooks/" + v.webhook + "/deliveries/" + v.delivery,
		"/ledgers/" + v.ledger, "/balances/" + v.balance, "/identities/" + v.identity,
		"/transactions/" + v.transaction, "/transactions/reference/" + v.reference, "/balances/indicator/" + v.named + "/currency/BRL",
	}
	var out strings.Builder
	for _, path := range paths {
		rec := w.do(http.MethodGet, path, v.key, "", "", nil)
		require.Equal(t, http.StatusOK, rec.Code, "%s reading its own %s: %s", v.name, path, rec.Body.String())
		var body any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		if m, ok := body.(map[string]any); ok {
			delete(m, "generated_at")
		}
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		out.WriteString(path + " " + string(raw) + "\n")
	}
	cands, err := w.stores.For(v.owner).CandidatesInWindow(t.Context(), "BRL", 100,
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	for _, c := range cands {
		out.WriteString(c.ID + " " + c.Amount.String() + " " + c.Reference + "\n")
	}
	return out.String()
}

func testEveryRouteIsolatesAccounts(t *testing.T, w *isolationWorld, prepare ...func(b *tenant)) {
	a := w.signUp(t, "a", "7331")
	b := w.signUp(t, "b", "2112")
	for _, f := range prepare {
		f(b)
	}
	operator := w.operator(t, "9449")
	victims := []*tenant{a, operator}
	cases := isolationRouteCases()

	ledgerReads := w.ledger.calls
	before := map[string]string{}
	for _, v := range victims {
		before[v.name] = w.snapshot(t, v)
		for _, marker := range v.markers {
			// A marker that its owner cannot see either would prove nothing.
			if marker != v.key {
				assert.Contains(t, before[v.name], marker, "%s cannot see its own data", v.name)
			}
		}
	}

	routes := w.router.Routes()
	sort.Slice(routes, func(i, j int) bool { return routes[i].Path+routes[i].Method < routes[j].Path+routes[j].Method })
	covered := map[string]bool{}
	for _, r := range routes {
		route := r.Method + " " + r.Path
		if _, _, reachable := middleware.Permits(signupKeyScopes, r.Method, r.Path); !reachable {
			assertOutOfReach(t, w, b, r.Method, r.Path)
			continue
		}
		attempts, ok := cases[route]
		covered[route] = true
		if !ok {
			t.Errorf("%s is reachable with a signup key and has no isolation case", route)
			continue
		}
		t.Run(route, func(t *testing.T) {
			for _, v := range victims {
				for _, at := range attempts(w, v, b) {
					w.attack(t, r.Method, at, v, b)
				}
				for _, owner := range victims {
					assert.Equal(t, before[owner.name], w.snapshot(t, owner), "%s changed the data of %s", route, owner.name)
				}
			}
		})
	}
	for route := range cases {
		if !covered[route] {
			t.Errorf("the case for %s matches no reachable route", route)
		}
	}
	assert.Equal(t, ledgerReads, w.ledger.calls, "an account read the operator's ledger")
	for _, owner := range w.checkout.owners {
		assert.Equal(t, b.owner, owner, "a checkout was created for another account")
	}
}

// publicRoutes need no key and carry no account data.
var publicRoutes = map[string]bool{
	"GET /": true, "GET /signup": true, "POST /signup": true, "POST /payments/webhooks/:provider": true,
	"GET /console/auth/status": true, "POST /console/auth/login": true, "POST /console/auth/signup": true,
	"POST /console/auth/forgot": true, "POST /console/auth/reset": true, "POST /console/auth/verify": true,
	"POST /console/auth/sso": true, "GET /console/auth/sso/callback/:connection": true,
	// They check a token of their own; see TestAssistantTokenOpensOnlyTheTools.
	"GET /mcp": true, "POST /mcp": true, "DELETE /mcp": true, "GET /oauth/authorize": true, "POST /oauth/token": true,
	"GET /.well-known/oauth-protected-resource": true, "GET /.well-known/oauth-protected-resource/mcp": true,
	"GET /.well-known/oauth-authorization-server": true,
}

func assertOutOfReach(t *testing.T, w *isolationWorld, b *tenant, method, path string) {
	t.Helper()
	if publicRoutes[method+" "+path] {
		return
	}
	if w.sessions[b.key] != nil && strings.HasPrefix(path, "/console/") {
		return // The console's own routes are a session's to call.
	}
	concrete := strings.NewReplacer(":", "x").Replace(path)
	rec := w.do(method, concrete, b.key, `{}`, "", nil)
	assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s with a signup key: %s", method, path, rec.Body.String())
}

// attack makes one request as B and checks what it gives away.
func (w *isolationWorld) attack(t *testing.T, method string, at attempt, v, b *tenant) {
	t.Helper()
	rec := w.do(method, at.path, b.key, at.body, at.contentType, at.header)
	what := method + " " + at.path + " against " + v.name
	assert.Equal(t, at.want, rec.Code, "%s: %s", what, rec.Body.String())
	for _, marker := range v.markers {
		assert.NotContains(t, rec.Body.String(), marker, "%s leaked data", what)
	}
	for _, s := range at.contains {
		assert.Contains(t, rec.Body.String(), s, what)
	}
	if at.want != http.StatusNotFound || at.foreign == "" {
		return
	}
	// The answer for somebody else's id has to be the answer for no id at all.
	const missing = "missing_0000"
	other := w.do(method, strings.ReplaceAll(at.path, at.foreign, missing), b.key,
		strings.ReplaceAll(at.body, at.foreign, missing), at.contentType, at.header)
	assert.Equal(t, other.Code, rec.Code, what)
	assert.Equal(t, other.Body.String(), rec.Body.String(), "%s reveals that the id exists", what)
}

func TestEveryRouteIsolatesAccounts(t *testing.T) {
	testEveryRouteIsolatesAccounts(t, newIsolationWorld(t, nil, true))
}

// TestPostgresEveryRouteIsolatesAccounts needs a migrated database. The CI step that
// runs it fails when it is skipped.
func TestPostgresEveryRouteIsolatesAccounts(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	w := newIsolationWorld(t, db, true)
	t.Cleanup(func() {
		defer func() { _ = db.Close() }()
		for _, v := range w.tenants {
			// Sources cascade to ingests, records, runs, pairs, exceptions and drafts.
			for query, arg := range map[string]string{
				`DELETE FROM tract.reconciliation_closes WHERE source_id = $1`:           v.source,
				`DELETE FROM tract.reconciliation_adjustment_rules WHERE source_id = $1`: v.source,
				`DELETE FROM tract.reconciliation_candidates WHERE external_id LIKE $1`:  "%" + w.tag,
				`DELETE FROM tract.reconciliation_sources WHERE id = $1`:                 v.source,
				`DELETE FROM tract.billing_accounts WHERE account_id = $1`:               v.owner,
				`DELETE FROM tract.account_webhooks WHERE owner_id = $1`:                 v.owner,
				`DELETE FROM tract.billing_subscriptions WHERE owner_id = $1`:            v.owner,
			} {
				if _, err := db.Exec(query, arg); err != nil {
					t.Errorf("clean up: %v", err)
				}
			}
		}
	})
	testEveryRouteIsolatesAccounts(t, w)
}

// TestAccountsStayApartWithBillingOff: the account is in the key, so turning billing
// off after people signed up must not merge them into the operator's data.
func TestAccountsStayApartWithBillingOff(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	a, b := w.issueKey(t, "acct_a"), w.issueKey(t, "acct_b")
	src := w.createSource(t, a, "secreto")
	for _, key := range []string{b, isolationMasterKey} {
		assert.Equal(t, http.StatusNotFound, w.do(http.MethodGet, "/reconciliation/sources/"+src, key, "", "", nil).Code)
		assert.Equal(t, "[]", w.do(http.MethodGet, "/reconciliation/sources", key, "", "", nil).Body.String())
	}
	assert.Equal(t, http.StatusOK, w.do(http.MethodGet, "/reconciliation/sources/"+src, a, "", "", nil).Code)
}

// TestOperatorKeysShareTheDefaultAccount: a deployment that issued named keys before
// accounts existed keeps seeing the same data with all of them.
func TestOperatorKeysShareTheDefaultAccount(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	ana := w.issueKey(t, "ana@finance")
	src := w.createSource(t, isolationMasterKey, "banco")
	assert.Equal(t, http.StatusOK, w.do(http.MethodGet, "/reconciliation/sources/"+src, ana, "", "", nil).Code)
	other := w.createSource(t, ana, "caixa")
	assert.Equal(t, http.StatusOK, w.do(http.MethodGet, "/reconciliation/sources/"+other, isolationMasterKey, "", "", nil).Code)
}
