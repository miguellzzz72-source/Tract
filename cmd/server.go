package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/api"
	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/assistant"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/idle"
	"github.com/miguellzzz72-source/tract/internal/paymentevents"
	"github.com/miguellzzz72-source/tract/internal/search"
	"github.com/miguellzzz72-source/tract/internal/takeout"
	trace "github.com/miguellzzz72-source/tract/internal/traces"
	"github.com/miguellzzz72-source/tract/internal/workflowactivities"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/miguellzzz72-source/tract/workflow"
	"github.com/posthog/posthog-go"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// resolveCertStoragePath returns the configured certificate storage path,
// falling back to the default location when unset.
func resolveCertStoragePath(conf config.ServerConfig) string {
	if conf.CertStoragePath == "" {
		return "/var/lib/tract/certs"
	}
	return conf.CertStoragePath
}

// resolveTLSDomains returns the certificate domains, defaulting to localhost
// when no domain is configured.
func resolveTLSDomains(conf config.ServerConfig) []string {
	if conf.Domain == "" {
		return []string{"localhost"}
	}
	return []string{conf.Domain}
}

// newTLSServer builds the HTTPS server with CertMagic-managed certificates.
//
// It returns the server rather than serving it, so the HTTPS listener runs
// through the same start-and-graceful-shutdown path as the plaintext one.
func newTLSServer(r *gin.Engine, conf config.ServerConfig) (*http.Server, error) {
	// Configure CertMagic's ACME (Automatic Certificate Management Environment) for automatic TLS
	certmagic.DefaultACME.Agreed = true      // Agree to ACME TOS
	certmagic.DefaultACME.Email = conf.Email // Set email for certificate recovery/notifications
	cfg := certmagic.NewDefault()

	cfg.Storage = &certmagic.FileStorage{Path: resolveCertStoragePath(conf)}

	// Define domain(s) for the certificate
	if conf.Domain == "" {
		logrus.Warn("server.ssl is enabled but no domain is configured; defaulting to localhost")
	}
	domains := resolveTLSDomains(conf)

	// Manage TLS certificates for the specified domains.
	//
	// Issuance is an ACME challenge, not a local operation: CertMagic solves
	// HTTP-01 on port 80 and TLS-ALPN-01 on port 443, independently of
	// server.port, and the CA must reach both from the internet to validate
	// the domain. The shipped docker-compose publishes only 5004, so a failure
	// here is usually a missing port mapping rather than anything wrong with
	// the certificate. Say so, because the raw ACME error does not.
	if err := cfg.ManageSync(context.Background(), domains); err != nil {
		return nil, fmt.Errorf(
			"failed to obtain a TLS certificate for %v: %w; "+
				"ACME validation needs ports %d (HTTP-01) and %d (TLS-ALPN-01) reachable from the internet, "+
				"separately from server.port=%s -- publish them (add \"80:80\" and \"443:443\" to the server "+
				"service) or terminate TLS at a proxy and leave server.ssl false",
			domains, err, certmagic.HTTPPort, certmagic.HTTPSPort, conf.Port)
	}

	server := newHTTPServer(r, listenAddr(conf))
	server.TLSConfig = cfg.TLSConfig() // TLS configuration from CertMagic
	return server, nil
}

// listenAddr returns the address the API listens on.
//
// With authentication disabled the default is loopback: an unauthenticated
// ledger reachable from the network is one forgotten configuration away from an
// incident, so exposing it has to be asked for with server.bind_address. With
// authentication enabled the default stays every interface, which is what a
// deployment behind a proxy expects.
func listenAddr(conf config.ServerConfig) string {
	host := conf.BindAddress
	if host == "" && !conf.Secure {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, conf.Port)
}

/*
migrateTypeSenseSchema ensures that the necessary TypeSense schema is migrated for all required collections.
It takes a TypesenseClient and a context as parameters.
This function loops through the predefined collections and migrates their schema in TypeSense.
*/
func migrateTypeSenseSchema(ctx context.Context, t *search.TypesenseClient) error {
	// Define the collections to migrate schema for
	collections := []string{"ledgers", "balances", "transactions", "identities", "reconciliations"}

	// Migrate schema for each collection
	for _, c := range collections {
		err := t.MigrateTypeSenseSchema(ctx, c)
		if err != nil {
			return err // Return if an error occurs during migration
		}
	}
	return nil
}

func getOrCreateHeartbeatID() string {
	return getOrCreateHeartbeatIDAt("./heartbeat.db")
}

// getOrCreateHeartbeatIDAt persists a stable heartbeat UUID in a SQLite file
// at the given path, creating it on first use. Any storage failure falls
// back to a fresh (non-persistent) UUID.
func getOrCreateHeartbeatIDAt(path string) string {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		logrus.Errorf("Failed to open SQLite DB: %v", err)
		return uuid.New().String() // fallback to temp UUID
	}
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS config (key TEXT PRIMARY KEY, value TEXT)`)
	if err != nil {
		logrus.Errorf("Failed to create config table: %v", err)
		return uuid.New().String()
	}

	var heartbeatID string
	err = db.QueryRow(`SELECT value FROM config WHERE key = 'heartbeat_id'`).Scan(&heartbeatID)
	if err == sql.ErrNoRows {
		heartbeatID = uuid.New().String()
		_, err = db.Exec(`INSERT INTO config (key, value) VALUES (?, ?)`, "heartbeat_id", heartbeatID)
		if err != nil {
			logrus.Errorf("Failed to insert heartbeat_id: %v", err)
		}
	} else if err != nil {
		logrus.Errorf("Failed to read heartbeat_id: %v", err)
		return uuid.New().String()
	}

	return heartbeatID
}

// sendHeartbeat initializes and maintains a periodic heartbeat to PostHog
func sendHeartbeat(ctx context.Context, client posthog.Client, heartbeatID string) {
	ticker := time.NewTicker(5 * time.Minute)
	go func() {
		// The ticker was never stopped and the loop never ended: every call to this
		// left a ticker and a goroutine behind for the life of the process. The ctx
		// is the server's, so shutdown ends it.
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			if err := client.Enqueue(posthog.Capture{
				DistinctId: heartbeatID,
				Event:      "server_heartbeat",
				Timestamp:  time.Now().UTC(),
				Properties: map[string]interface{}{
					"timestamp": time.Now().UTC(),
				},
			}); err != nil {
				logrus.Errorf("Failed to send heartbeat: %v", err)
			}
		}
	}()
}

// healthUnlessIdle answers without the database while nobody uses Tract. Platforms and
// monitors ask all day, and each question would keep the database awake.
func healthUnlessIdle(watch *idle.Watch) gin.HandlerFunc {
	return func(c *gin.Context) {
		if watch.Asleep(c.Request.Context()) {
			c.JSON(http.StatusOK, gin.H{"status": "UP", "database": "idle"})
			return
		}
		healthCheckHandler(c)
	}
}

func healthCheckHandler(c *gin.Context) {
	cfg, err := config.Fetch()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "DOWN", "reason": "config unavailable"})
		return
	}

	ds, err := database.GetDBConnection(cfg)
	if err != nil || ds == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "DOWN", "reason": "database unreachable"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	if err := ds.Conn.PingContext(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "DOWN", "reason": "database ping failed"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "UP"})
}

func initializeRouter(b *tractInstance) *gin.Engine {
	apiInstance := api.NewAPI(b.tract)

	// The workflow engine shares the ledger's connection pool: durability lives
	// in the same PostgreSQL the books live in, so there is no second store to
	// back up or keep consistent.
	if cfg, err := config.Fetch(); err == nil {
		if ds, derr := database.GetDBConnection(cfg); derr == nil && ds != nil {
			paymentProviders, perr := paymentProvidersFromConfig(cfg)
			if perr != nil {
				panic(fmt.Errorf("configure workflow payments: %w", perr))
			}
			apiInstance = apiInstance.WithWorkflow(
				workflow.NewPostgresStore(ds.Conn),
				workflowactivities.New(b.tract, paymentProviders),
			)
			// The payment webhook receiver hands its deliveries to the same
			// database: an accepted event must survive a crash before the projection
			// consumer runs.
			apiInstance = apiInstance.WithPayments(
				paymentProviders,
				paymentevents.NewPostgresStore(ds.Conn),
			)
			// Reconciliation reads and writes the same database for the same
			// reason: an external record and the journal entry it is matched
			// against must never drift apart across two stores.
			//
			// The sealing key is installed before the store is used.
			configureReconSecrets(cfg)

			// The pull triggered by a webhook goes through the queue rather than a
			// goroutine per event: a burst of payments would otherwise open one
			// fetch per event against the provider. If the queue cannot be built
			// the receiver falls back to pulling in-process and says so.
			pullQueue, qerr := newReconPullEnqueuer(cfg)
			if qerr != nil {
				logrus.WithError(qerr).
					Warn("reconciliation: pull queue unavailable; webhook pulls will run in-process")
			}

			// One set of stores, shared. The API picks the caller's account from it on
			// every request.
			reconStores := reconciliation.NewPostgresStores(ds.Conn)

			apiInstance = apiInstance.WithReconciliation(
				reconStores,
			).WithReconciliationLedger(
				// The operator's side only: the API gives every other account its own
				// imported entries, whatever this deployment is configured with.
				//
				// Explicit: "ledger" reads Tract's own transactions, "erp" reads
				// entries imported from the client's ERP. A fallback would match
				// against the wrong side on the day a partial file was imported.
				reconCandidateSource(cfg, b.tract, reconStores.For(reconciliation.DefaultOwner)),
			)
			if pullQueue != nil {
				apiInstance = apiInstance.WithReconciliationPullQueue(pullQueue)
			}
			// Whoever installs Tract signs in to the console with an email and a
			// password. Until the first user exists nothing changes: the master key and
			// the API keys work as they always did.
			sso, serr := consoleSSOFromConfig(cfg)
			if serr != nil {
				panic(serr)
			}
			consoleSvc, cerr := consoleauth.NewService(consoleauth.NewPostgresStore(ds.Conn), consoleauth.Config{SSO: sso})
			if cerr != nil {
				logrus.WithError(cerr).Error("console: sign-in is unavailable")
			} else {
				apiInstance = apiInstance.WithConsole(consoleSvc).WithAudit(audit.NewPostgresStore(ds.Conn)).
					WithTakeout(takeout.New(ds.Conn))
				if service, nerr := notices(cfg); nerr != nil {
					logrus.WithError(nerr).Error("nobody will get the notice of the day")
				} else {
					apiInstance = apiInstance.WithNotices(service)
				}
				if sso.ConsoleURL != "" {
					apiInstance = apiInstance.WithAssistants(sso.ConsoleURL, version, assistant.NewClients(assistantHosts(cfg), nil))
				}
				if mail, url, merr := consoleMailFromConfig(cfg); merr != nil {
					panic(merr)
				} else if mail != nil {
					apiInstance = apiInstance.WithConsoleMail(mail, url)
				}
			}
			if hooks, werr := accountWebhooks(cfg); werr != nil {
				logrus.WithError(werr).Error("the systems of the accounts will not be told what happens")
			} else {
				apiInstance = apiInstance.WithWebhooks(hooks)
			}
			// Billing is opt-in: disabled deployments behave exactly as before,
			// while an enabled one enforces the plan quota on ingest and match.
			if billingSvc := billingServiceFromConfig(cfg, ds.Conn); billingSvc != nil {
				giveLicenseKey(context.Background(), billingSvc, ds.Conn, cfg)
				apiInstance = apiInstance.WithBilling(billingSvc)
				logrus.WithFields(logrus.Fields{
					"providers": billingSvc.ProviderNames(),
					"signing":   billingSvc.HasSigningKey(),
				}).Info("billing: enabled")
			}
		} else if derr != nil {
			logrus.WithError(derr).Warn("workflow routes disabled: database unavailable")
		}
	}

	if cfg, err := config.Fetch(); err == nil {
		phone := pagerFromConfig(cfg)
		apiInstance = apiInstance.WithPager(phone)
		// It is also how the operator sees that the address they configured is right.
		phone.Send("Tract no ar", "Os avisos estão ligados. Você vai saber aqui quando alguém criar conta ou disser que pagou.", "")
	}

	router := apiInstance.Router()
	router.GET("/health", healthUnlessIdle(b.tract.Idle()))

	mountStaticApp(router, studioApp)
	mountStaticApp(router, consoleApp)
	if h := trace.MetricsHandler(); h != nil {
		cfg, _ := config.Fetch()
		var secure bool
		var token string
		if cfg != nil {
			secure = cfg.Server.Secure
			token = cfg.Server.MetricsBearerToken
		}
		router.GET("/metrics", middleware.MetricsAuth(secure, token), gin.WrapH(h))
	}
	return router
}

func initializeOpenTelemetry(ctx context.Context, monitoringDSN string) (func(context.Context) error, error) {
	shutdown, err := trace.SetupOTelSDK(ctx, "TRACT", monitoringDSN)
	if err != nil {
		return nil, fmt.Errorf("error setting up OTel SDK: %w", err)
	}
	return shutdown, nil
}

func initializeTypeSense(ctx context.Context, cfg *config.Configuration) (*search.TypesenseClient, error) {
	if cfg.TypeSense.Dns == "" {
		logrus.Warn("TypeSense DNS not configured. Search functionality will be disabled.")
		return nil, nil
	}

	newSearch := search.NewTypesenseClient(cfg.TypeSenseKey, []string{cfg.TypeSense.Dns}, search.DefaultTimeout)

	err := retryWithBackoff(ctx, 5, 2*time.Second, func() error {
		if err := newSearch.EnsureCollectionsExist(ctx); err != nil {
			return err
		}
		return migrateTypeSenseSchema(ctx, newSearch)
	})
	if err != nil {
		return nil, err
	}
	return newSearch, nil
}

// retryWithBackoff runs fn up to attempts times with exponential backoff
// starting at baseDelay. It stops early when the context is canceled and
// returns the last error when all attempts fail.
func retryWithBackoff(ctx context.Context, attempts int, baseDelay time.Duration, fn func() error) error {
	retryDelay := baseDelay
	var err error
	for i := 0; i < attempts; i++ {
		if err = fn(); err == nil {
			return nil
		}

		logrus.Errorf("TypeSense initialization failed (attempt %d/%d): %v. Retrying in %v...", i+1, attempts, err, retryDelay)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryDelay):
			retryDelay *= 2
		}
	}
	return fmt.Errorf("failed to initialize TypeSense after %d attempts: %v", attempts, err)
}

func initializePostHog(ctx context.Context) (posthog.Client, string) {
	client, _ := posthog.NewWithConfig("phc_XbsHF5iBSnPiTA96gl7xygazrwBa0r2Ut4vEHoBHNiG",
		posthog.Config{Endpoint: "https://us.i.posthog.com"})
	heartbeatID := getOrCreateHeartbeatID()
	sendHeartbeat(ctx, client, heartbeatID)
	return client, heartbeatID
}

func startServer(router *gin.Engine, conf config.ServerConfig) error {
	var (
		server *http.Server
		serve  func() error
		scheme string
	)

	if conf.SSL {
		tlsServer, err := newTLSServer(router, conf)
		if err != nil {
			return err
		}
		server, scheme = tlsServer, "https"
		serve = func() error { return server.ListenAndServeTLS("", "") }
	} else {
		server, scheme = newHTTPServer(router, listenAddr(conf)), "http"
		serve = server.ListenAndServe
	}

	if !conf.Secure {
		logrus.Warnf(
			"SECURITY: server.secure is false — authentication is disabled; listening on %s",
			server.Addr,
		)
	}

	// Start server in goroutine
	go func() {
		logrus.Infof("Server started on %s port %s", scheme, conf.Port)
		if err := serve(); err != nil && err != http.ErrServerClosed {
			logrus.Fatalf("Server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	return gracefulShutdown(server, quit, 30*time.Second)
}

// Connection timeouts for the API listeners.
//
// ReadHeaderTimeout is the one that matters for exposure: without it a client
// can hold a connection open one byte at a time, and enough of them exhaust the
// process without ever sending a request. It is short because a header is small
// and every legitimate client sends one immediately.
//
// ReadTimeout covers the body, including the multipart uploads the
// request-size limit accepts. WriteTimeout starts once the headers are read, so
// it also bounds the handler: five minutes is long enough for an inline
// workflow run and for a reconciliation over a large statement — the two slow
// paths that are legitimate — while still refusing a client that reads the
// response one byte at a time. IdleTimeout closes keep-alive connections that
// stop being used.
const (
	httpReadHeaderTimeout = 10 * time.Second
	httpReadTimeout       = 60 * time.Second
	httpWriteTimeout      = 5 * time.Minute
	httpIdleTimeout       = 2 * time.Minute
)

// newHTTPServer builds the API HTTP server for the given router and listen
// address.
//
// Both listeners (plaintext and TLS) go through here so the timeouts cannot be
// applied to one and forgotten on the other.
func newHTTPServer(router *gin.Engine, addr string) *http.Server {
	return &http.Server{
		Addr:              addr,   // Server address and port
		Handler:           router, // Handler for HTTP requests (gin router)
		ReadHeaderTimeout: httpReadHeaderTimeout,
		ReadTimeout:       httpReadTimeout,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       httpIdleTimeout,
	}
}

// gracefulShutdown blocks until a signal arrives on quit, then shuts the
// server down, giving outstanding requests up to timeout to complete.
func gracefulShutdown(server *http.Server, quit <-chan os.Signal, timeout time.Duration) error {
	<-quit

	logrus.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logrus.Errorf("Server forced to shutdown: %v", err)
		return err
	}

	logrus.Info("Server exited gracefully")
	return nil
}

// Renamed from initializeObservability to better reflect its purpose
func initializeTelemetryAndObservability(ctx context.Context, cfg *config.Configuration) (posthog.Client, func(context.Context) error, error) {
	var phClient posthog.Client
	tracingShutdown := func(context.Context) error { return nil }
	var err error

	// Initialize tracing if observability is enabled
	if cfg.EnableObservability {
		tracingShutdown, err = initializeOpenTelemetry(ctx, cfg.RemoteMonitoringDSN())
		if err != nil {
			return nil, nil, fmt.Errorf("failed to initialize tracing: %w", err)
		}
	}

	// Initialize PostHog if telemetry is enabled
	if cfg.EnableTelemetry {
		phClient, _ = initializePostHog(ctx)
	}

	return phClient, tracingShutdown, nil
}

// checkSignupIsSecure refuses to serve a public signup without authentication.
//
// The API key is what tells accounts apart. With server.secure off every request acts
// as the operator, so whoever signed up would see the operator's data and everybody
// else would see theirs.
func checkSignupIsSecure(cfg *config.Configuration) error {
	if cfg.Billing.SignupEnabled && !cfg.Server.Secure {
		return errors.New("billing.signup_enabled requires server.secure: " +
			"without authentication every account would share the operator's data; " +
			"set server.secure to true or billing.signup_enabled to false")
	}
	return nil
}

/*
serverCommands returns the Cobra command responsible for starting the Tract server.
It sets up the API routes, traces, and TypeSense client before launching the server.
*/
func serverCommands(b *tractInstance) *cobra.Command {
	// Define the `start` command for starting the server
	cmd := &cobra.Command{
		Use:   "start",
		Short: "start tract server", // Short description of the command
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			// Load configuration. A nil cfg here used to reach
			// initializeTelemetryAndObservability and be dereferenced; the error is
			// fatal because a server without configuration cannot serve anything.
			cfg, err := config.Fetch()
			if err != nil || cfg == nil {
				logrus.Fatalf("cannot start without configuration: %v", err)
			}
			if err := checkSignupIsSecure(cfg); err != nil {
				logrus.Fatal(err)
			}
			if err := checkSignupHasSealingKey(cfg); err != nil {
				logrus.Fatal(err)
			}

			// The instance holds Redis and Asynq connections. Nothing closed them on
			// the way out, so a graceful stop left the pools to the OS.
			defer func() {
				if err := b.tract.Close(); err != nil {
					logrus.WithError(err).Warn("error closing the tract instance")
				}
			}()

			// Initialize telemetry and observability before the router,
			// so MetricsHandler() is available when routes are registered.
			phClient, shutdown, err := initializeTelemetryAndObservability(ctx, cfg)
			if err != nil {
				logrus.Fatal(err)
			}
			if shutdown != nil {
				defer func() {
					if err := shutdown(ctx); err != nil {
						logrus.Errorf("Error during shutdown: %v", err)
					}
				}()
			}
			if phClient != nil {
				defer func() {
					if err := phClient.Close(); err != nil {
						logrus.Warnf("failed to close PostHog client: %v", err)
					}
				}()
			}

			// Initialize router (after OTel so /metrics handler is available)
			router := initializeRouter(b)

			// Initialize TypeSense
			tsClient, err := initializeTypeSense(ctx, cfg)
			if err != nil {
				logrus.Errorf("TypeSense initialization error: %v", err)
			} else if tsClient != nil {
				search.TryReindexIfNeeded(ctx, tsClient, b.tract.GetDataSource())
			}

			// Close database connection pool on shutdown
			defer func() {
				ds, err := database.GetDBConnection(cfg)
				if err == nil && ds != nil {
					logrus.Info("Closing database connection pool...")
					if err := ds.Close(); err != nil {
						logrus.Errorf("Error closing database connection: %v", err)
					}
				}
			}()

			// Start lineage outbox processor
			// This worker processes pending lineage entries that were captured atomically with transactions
			lineageProcessor := tract.NewLineageOutboxProcessor(b.tract)
			lineageProcessor.Start(ctx)
			defer lineageProcessor.Stop()

			// Start the hash-chain processor when enabled. It seals transactions
			// into a tamper-evident chain off the hot path.
			if cfg.Transaction.HashChain.Enabled {
				chainProcessor := tract.NewChainProcessor(b.tract)
				chainProcessor.Start(ctx)
				defer chainProcessor.Stop()
			}

			// Start server
			if err := startServer(router, cfg.Server); err != nil {
				logrus.Fatal(err)
			}
		},
	}

	return cmd
}
