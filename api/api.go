package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/typesense/typesense-go/typesense/api"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/paymentevents"
	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/miguellzzz72-source/tract/workflow"
	"github.com/sirupsen/logrus"
)

// Api represents the API structure for handling requests.
type Api struct {
	tract  *tract.Tract
	router *gin.Engine
	auth   *middleware.AuthMiddleware
	// workflows is nil when the process could not reach the database at start
	// up; the workflow routes then answer 503 instead of panicking.
	workflows  workflow.Store
	activities map[string]workflow.Activity
	// reconStores is nil when the process could not reach the database; the
	// reconciliation module then answers 503 instead of panicking. Handlers go
	// through recon(c), which picks the caller's account.
	reconStores reconciliation.Stores
	// reconLedger supplies the ledger side of the operator's matches. It is
	// separate from the stores because ingestion works without a ledger and
	// matching does not. Handlers go through reconCandidates(c).
	reconLedger reconciliation.CandidateSource
	// reconHTTP is the pull connector. Nil means the default client; it is a
	// field so a test can point the connector at a stub without touching the
	// provider's own URL building.
	reconHTTP *reconciliation.HTTPProvider
	// reconPullQueue enqueues a pull for one source. It is a function rather than
	// an Asynq client so this package does not depend on the queue: the API needs
	// to ask for a pull, not to know how one is delivered.
	reconPullQueue func(ctx context.Context, sourceID string) error
	// reconWebhookPull overrides the fallback used when no queue is configured.
	// It is a field so a test can watch the trigger without reaching the network.
	reconWebhookPull func(src *reconciliation.Source)
	// reconWebhookSecret resolves the shared secret. Nil means read it from the
	// deployment configuration.
	reconWebhookSecret func() string
	// paymentProviders resolves the provider a payment webhook names. Nil means
	// the deployment has no payment stack; the receiver answers 503.
	paymentProviders *providers.Registry
	// paymentEvents is the durable handoff for payment webhook deliveries. Nil is
	// the same 503.
	paymentEvents paymentevents.Store
	// billing is the commercial layer: plans, quotas, checkout and licenses.
	// Nil means the deployment does not meter or restrict reconciliation.
	billing *billing.Service
	// billingOwner is the account master-key traffic bills to.
	billingOwner string
	// trustsProxies is set when server.trusted_proxies names the proxies whose
	// X-Forwarded-For can be believed; see clientIP.
	trustsProxies  bool
	clientIPHeader string
	// proxyWarning says once that a proxy seems to be missing from that list.
	proxyWarning *sync.Once
	// signupKeyCreate overrides API key creation for signup. Nil uses the
	// tract service; tests inject a recorder so no database is needed.
	signupKeyCreate signupKeyCreator
	// console signs people in with an email and a password. Nil means the process has
	// no database for them: its routes answer 503 and its cookie means nothing.
	console *consoleauth.Service
	// consoleMail sends the links that confirm an address or recover a password. Nil
	// means the deployment sends no email.
	consoleMail *consoleMail
	// audit keeps who did what in each account. Nil records nothing.
	audit audit.Store
}

// WithConsole attaches the console's users and sessions, and lets a session
// authenticate the requests that carry no API key.
func (a *Api) WithConsole(service *consoleauth.Service) *Api {
	a.console = service
	a.auth.UseSessions(service)
	return a
}

// WithBilling attaches the commercial layer (plans, monthly usage quota,
// checkout and license issuance) to the API.
//
// Like WithWorkflow and WithReconciliation this is a separate step: a
// deployment that never enables billing keeps every route unchanged and
// unlimited, and the billing routes answer 503.
func (a *Api) WithBilling(service *billing.Service) *Api {
	a.billing = service
	if service != nil {
		a.billingOwner = service.DefaultOwner()
	}
	return a
}

// WithWorkflow attaches the durable workflow engine.
//
// It is a separate step rather than a constructor argument so the dozens of
// existing tests that build an API around a ledger keep compiling unchanged:
// an API without a workflow store simply does not serve workflow routes.
func (a *Api) WithWorkflow(store workflow.Store, activities map[string]workflow.Activity) *Api {
	a.workflows = store
	a.activities = activities
	return a
}

// WithReconciliation attaches the automatic reconciliation module.
//
// Same reasoning as WithWorkflow: attaching it is a separate step so an API
// built without a database keeps serving every other route unchanged.
func (a *Api) WithReconciliation(stores reconciliation.Stores) *Api {
	a.reconStores = stores
	return a
}

// WithPayments attaches the payment provider registry and the durable webhook
// event store.
//
// Same reasoning as WithWorkflow: attaching them is a separate step so an API
// built without a database keeps serving every other route, and the payment
// webhook route answers 503 instead of panicking.
func (a *Api) WithPayments(registry *providers.Registry, store paymentevents.Store) *Api {
	a.paymentProviders = registry
	a.paymentEvents = store
	return a
}

// WithReconciliationPullQueue attaches the queue that carries per-source pulls.
//
// Without it the receiver falls back to pulling in-process, which is correct for a
// single event and wrong for a burst: every delivery would open its own pull. With
// it, the queue decides how many run at once and a burst collapses.
func (a *Api) WithReconciliationPullQueue(enqueue func(ctx context.Context, sourceID string) error) *Api {
	a.reconPullQueue = enqueue
	return a
}

// WithReconciliationLedger attaches the ledger view used by matching.
//
// Without it the ingestion routes keep working and the matching routes answer
// 503, which is the honest state for a deployment whose ledger is unreachable.
func (a *Api) WithReconciliationLedger(src reconciliation.CandidateSource) *Api {
	a.reconLedger = src
	return a
}

// Router sets up the routes for the API and returns the router instance.
//
// Responses:
// - 200 OK: When the router is successfully set up.
func (a Api) Router() *gin.Engine {
	router := a.router

	// Apply auth middleware to all routes
	router.Use(a.auth.Authenticate())
	router.Use(a.recordActions)

	// Ledger routes
	router.POST("/ledgers", a.CreateLedger)
	router.GET("/ledgers/:id", a.GetLedger)
	router.GET("/ledgers", a.GetAllLedgers)
	router.POST("/ledgers/filter", a.FilterLedgers)
	router.PUT("/ledgers/:id", a.UpdateLedger)

	// Balance routes
	router.POST("/balances", a.CreateBalance)
	router.GET("/balances", a.GetBalances)
	router.POST("/balances/filter", a.FilterBalances)
	router.GET("/balances/:id", a.GetBalance)
	router.GET("/balances/indicator/:indicator/currency/:currency", a.GetBalanceByIndicator)
	router.GET("/balances/:id/at", a.GetBalanceAtTime)
	router.POST("/balances-snapshots", a.TakeBalanceSnapshots)
	router.PUT("/balances/:id/identity", a.UpdateBalanceIdentity)
	router.GET("/balances/:id/lineage", a.GetBalanceLineage)

	// Balance Monitor routes
	router.POST("/balance-monitors", a.CreateBalanceMonitor)
	router.GET("/balance-monitors/:id", a.GetBalanceMonitor)
	router.GET("/balance-monitors", a.GetAllBalanceMonitors)
	router.GET("/balance-monitors/balances/:balance_id", a.GetBalanceMonitorsByBalanceID)
	router.PUT("/balance-monitors/:id", a.UpdateBalanceMonitor)
	router.DELETE("/balance-monitors/:id", a.DeleteBalanceMonitor)

	// Transaction routes
	router.POST("/transactions", a.QueueTransaction)
	router.POST("/transactions/bulk", a.CreateBulkTransactions)
	router.POST("/transactions/filter", a.FilterTransactions)
	router.POST("/refund-transaction/:id", a.RefundTransaction)
	router.GET("/transactions", a.GetAllTransactions)
	router.GET("/transactions/:id", a.GetTransaction)
	router.GET("/transactions/reference/:reference", a.GetTransactionByRef)
	router.PUT("/transactions/inflight/:txID", a.UpdateInflightStatus)
	router.POST("/transactions/inflight/bulk/void", a.BulkVoidInflight)
	router.POST("/transactions/inflight/bulk/commit", a.BulkCommitInflight)
	router.GET("/transactions/:id/lineage", a.GetTransactionLineage)

	// Recovery routes
	router.POST("/transactions/recover", a.RecoverQueuedTransactions)

	// Identity routes
	router.POST("/identities", a.CreateIdentity)
	router.GET("/identities/:id", a.GetIdentity)
	router.PUT("/identities/:id", a.UpdateIdentity)
	router.GET("/identities", a.GetAllIdentities)
	router.DELETE("/identities/:id", a.DeleteIdentity)
	router.POST("/identities/filter", a.FilterIdentities)
	router.GET("/identities/:id/tokenized-fields", a.GetTokenizedFields)
	router.POST("/identities/:id/tokenize/:field", a.TokenizeIdentityField)
	router.GET("/identities/:id/detokenize/:field", a.DetokenizeIdentityField)
	router.POST("/identities/:id/tokenize", a.TokenizeIdentity)
	router.POST("/identities/:id/detokenize", a.DetokenizeIdentity)

	// Account routes
	router.POST("/accounts", a.CreateAccount)
	router.GET("/accounts/:id", a.GetAccount)
	router.GET("/accounts", a.GetAllAccounts)
	router.POST("/accounts/filter", a.FilterAccounts)

	// Mocked Account route
	router.GET("/mocked-account", a.generateMockAccount)

	// Backup routes
	router.GET("/backup", a.BackupDB)
	router.GET("/backup-s3", a.BackupDBS3)

	// Search routes
	router.POST("/search/:collection", a.Search)
	router.POST("/multi-search", a.MultiSearch)
	// Reindex routes
	router.POST("/search/reindex", a.StartReindex)
	router.GET("/search/reindex", a.GetReindexProgress)

	// Reconciliation routes
	a.registerCoreReconciliationRoutes(router)

	// Workflow routes
	a.registerWorkflowRoutes(router)
	a.registerReconciliationV2Routes(router)
	a.registerReconciliationMatchRoutes(router)
	a.registerReconciliationExceptionRoutes(router)
	a.registerReconciliationAdjustmentRoutes(router)
	a.registerReconciliationCloseRoutes(router)
	a.registerReconciliationPilotReportRoutes(router)
	a.registerReconciliationConnectRoutes(router)
	a.registerReconciliationWebhookRoutes(router)
	a.registerPaymentWebhookRoutes(router)
	a.registerReconciliationLedgerRoutes(router)
	a.registerReconciliationUIRoutes(router)
	a.registerBillingRoutes(router)
	a.registerSignupRoutes(router)
	a.registerConsoleRoutes(router)
	// Metadata routes
	router.POST("/:entity-id/metadata", a.UpdateMetadata)

	// Hook management routes
	router.POST("/hooks", a.RegisterHook)
	router.PUT("/hooks/:id", a.UpdateHook)
	router.GET("/hooks/:id", a.GetHook)
	router.GET("/hooks", a.ListHooks)
	router.DELETE("/hooks/:id", a.DeleteHook)

	// API Key routes
	router.POST("/api-keys", a.CreateAPIKey)
	router.GET("/api-keys", a.ListAPIKeys)
	router.DELETE("/api-keys/:id", a.RevokeAPIKey)

	return a.router
}

// registerCoreReconciliationRoutes mounts the reconciler that works on the ledger.
// It reads every transaction in it, so it is the operator's alone.
func (a Api) registerCoreReconciliationRoutes(router *gin.Engine) {
	router.POST("/reconciliation/upload", a.operatorOnly, a.UploadExternalData)
	router.POST("/reconciliation/matching-rules", a.operatorOnly, a.CreateMatchingRule)
	router.PUT("/reconciliation/matching-rules/:id", a.operatorOnly, a.UpdateMatchingRule)
	router.DELETE("/reconciliation/matching-rules/:id", a.operatorOnly, a.DeleteMatchingRule)
	router.POST("/reconciliation/start", a.operatorOnly, a.StartReconciliation)
	router.POST("/reconciliation/start-instant", a.operatorOnly, a.InstantReconciliation)
	router.GET("/reconciliation/:id", a.operatorOnly, a.GetReconciliation)
}

// NewAPI creates a new Api instance with the provided Tract service and sets up the router.
//
// Parameters:
// - b: The Tract service used to interact with business logic.
//
// Returns:
// - *Api: A new instance of the Api with the configured router.
func NewAPI(b *tract.Tract) *Api {
	gin.SetMode(gin.ReleaseMode)
	conf, err := config.Fetch()
	if err != nil {
		return nil
	}
	r := gin.New()

	r.MaxMultipartMemory = 8 << 20 // 8 MiB
	r.Use(logrusAccessLogger())
	r.Use(logrusRecovery())
	r.Use(middleware.RequestSizeLimit(conf.Server.MaxRequestBodySizeMB * 1024 * 1024))
	auth := middleware.NewAuthMiddleware(b)
	r.Use(middleware.RateLimitMiddleware(conf))
	r.Use(middleware.SecurityHeaders())
	r.Use(otelgin.Middleware("TRACT",
		otelgin.WithFilter(func(r *http.Request) bool {
			// Exclude high-frequency operational endpoints from tracing
			// to avoid polluting the trace feed with noise.
			return r.URL.Path != "/metrics"
		}),
	))

	r.GET("/", func(c *gin.Context) {
		c.JSON(200, "server running...")
	})

	return &Api{tract: b, router: r, auth: auth,
		trustsProxies: trustProxies(r, conf.Server.TrustedProxies), clientIPHeader: conf.Server.ClientIPHeader,
		proxyWarning: &sync.Once{}}
}

func logrusAccessLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method
		clientIP := c.ClientIP()

		c.Next()

		logrus.WithFields(logrus.Fields{
			"method":       method,
			"path":         path,
			"status":       c.Writer.Status(),
			"latency_ms":   time.Since(start).Milliseconds(),
			"client_ip":    clientIP,
			"error_count":  len(c.Errors),
			"response_len": c.Writer.Size(),
		}).Info("http request")
	}
}

func logrusRecovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		logrus.WithFields(logrus.Fields{
			"method":    c.Request.Method,
			"path":      c.Request.URL.Path,
			"client_ip": c.ClientIP(),
			"panic":     recovered,
		}).Error("panic recovered")
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}

// Search performs a search query on a specified collection.
// It binds the incoming JSON request to a SearchCollectionParams object,
// executes the search query, and responds with the search results.
//
// Parameters:
// - c: The Gin context containing the request and response.
//
// Responses:
// - 400 Bad Request: If there's an error in binding JSON or performing the search.
// - 201 Created: If the search query is successfully executed and results are returned.
func (a Api) Search(c *gin.Context) {
	collection, passed := c.Params.Get("collection")
	if !passed {
		respondCode(c, apierror.ErrGenMissingParameter, "collection is required. pass id in the route /:collection", nil)
		return
	}

	var query api.SearchCollectionParams
	err := c.BindJSON(&query)
	if err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, err.Error(), nil)
		return
	}

	resp, err := a.tract.Search(collection, &query)
	if err != nil {
		respondError(c, err, withDefault(apierror.ErrSrchQueryInvalid))
		return
	}

	c.JSON(http.StatusCreated, resp)
}

// MultiSearch performs a multi-search query.
// It binds the incoming JSON request to a MultiSearchParameter object,
// executes the multi-search query, and responds with the search results.
//
// Parameters:
// - c: The Gin context containing the request and response.
//
// Responses:
// - 400 Bad Request: If there's an error in binding JSON or performing the search.
// - 200 OK: If the multi-search query is successfully executed and results are returned.
func (a Api) MultiSearch(c *gin.Context) {
	var searchRequests api.MultiSearchSearchesParameter
	if err := c.BindJSON(&searchRequests); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, err.Error(), nil)
		return
	}

	resp, err := a.tract.MultiSearch(&searchRequests)
	if err != nil {
		respondError(c, err, withDefault(apierror.ErrSrchQueryInvalid))
		return
	}

	c.JSON(http.StatusOK, resp)
}
