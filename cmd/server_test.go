package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Genuinely untestable in-process and deliberately not faked here: main(),
// executeCLI's os.Exit path, ACME certificate issuance in newTLSServer, and
// delivery of real SIGTERM signals (gracefulShutdown is tested by sending on
// its quit channel instead).

// startServer must consult conf.SSL. The regression this guards against was
// silent: the SSL branch was dropped during a graceful-shutdown refactor, so
// an operator following the "Enable HTTPs" guide got a plaintext listener and
// no indication anything was wrong.
//
// Certificate issuance needs ACME, so this drives the failure path instead:
// an unwritable certificate directory makes CertMagic fail before any network
// call. Reaching that error at all proves the TLS path was entered. Were the
// SSL flag ignored again, startServer would bind a plaintext listener and
// block in gracefulShutdown rather than returning.
func TestStartServerHonoursSSLFlag(t *testing.T) {
	conf := config.ServerConfig{
		SSL:             true,
		Port:            "0",
		Domain:          "ledger.invalid",
		Email:           "ops@example.com",
		CertStoragePath: filepath.Join(t.TempDir(), "unwritable", "certs"),
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(conf.CertStoragePath), 0o500))

	done := make(chan error, 1)
	go func() { done <- startServer(gin.New(), conf) }()

	select {
	case err := <-done:
		require.Error(t, err, "SSL enabled must not fall through to a plaintext listener")
	case <-time.After(30 * time.Second):
		t.Fatal("startServer did not return: the SSL flag was ignored and a plaintext listener started")
	}
}

func TestRetryWithBackoff(t *testing.T) {
	t.Run("succeeds after transient failures", func(t *testing.T) {
		calls := 0
		err := retryWithBackoff(context.Background(), 5, time.Millisecond, func() error {
			calls++
			if calls < 3 {
				return errors.New("transient")
			}
			return nil
		})
		require.NoError(t, err)
		assert.Equal(t, 3, calls, "must stop retrying after the first success")
	})

	t.Run("returns last error when all attempts fail", func(t *testing.T) {
		calls := 0
		err := retryWithBackoff(context.Background(), 3, time.Millisecond, func() error {
			calls++
			return errors.New("permanent failure")
		})
		require.Error(t, err)
		assert.Equal(t, 3, calls)
		assert.Contains(t, err.Error(), "after 3 attempts")
		assert.Contains(t, err.Error(), "permanent failure")
	})

	t.Run("stops when context is canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		calls := 0
		err := retryWithBackoff(ctx, 5, time.Hour, func() error {
			calls++
			return errors.New("fails")
		})
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 1, calls, "a canceled context must short-circuit the backoff sleep")
	})
}

func TestResolveTLSDomains(t *testing.T) {
	assert.Equal(t, []string{"localhost"}, resolveTLSDomains(config.ServerConfig{}))
	assert.Equal(t, []string{"ledger.example.com"}, resolveTLSDomains(config.ServerConfig{Domain: "ledger.example.com"}))
}

func TestResolveCertStoragePath(t *testing.T) {
	assert.Equal(t, "/var/lib/tract/certs", resolveCertStoragePath(config.ServerConfig{}))
	assert.Equal(t, "/tmp/certs", resolveCertStoragePath(config.ServerConfig{CertStoragePath: "/tmp/certs"}))
}

func TestGetOrCreateHeartbeatIDAt(t *testing.T) {
	t.Run("persists a stable ID", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "heartbeat.db")

		first := getOrCreateHeartbeatIDAt(path)
		require.NotEmpty(t, first)

		second := getOrCreateHeartbeatIDAt(path)
		assert.Equal(t, first, second, "the heartbeat ID must survive restarts via SQLite")

		_, err := os.Stat(path)
		require.NoError(t, err, "the SQLite file must have been created")
	})

	t.Run("falls back to a fresh ID when storage is unwritable", func(t *testing.T) {
		// A directory path is not a valid SQLite file: storage fails, but the
		// function must still return a usable (non-persistent) UUID.
		id := getOrCreateHeartbeatIDAt(t.TempDir())
		assert.NotEmpty(t, id)
	})
}

func TestNewHTTPServerAndGracefulShutdown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	server := newHTTPServer(router, "127.0.0.1:0")
	assert.Equal(t, "127.0.0.1:0", server.Addr)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()

	go func() { _ = server.Serve(ln) }()

	// The server must actually serve requests before shutdown.
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://" + addr + "/ping")
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusOK
	}, 3*time.Second, 50*time.Millisecond)

	quit := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() { done <- gracefulShutdown(server, quit, 5*time.Second) }()

	quit <- os.Interrupt

	select {
	case err := <-done:
		require.NoError(t, err, "graceful shutdown must complete cleanly")
	case <-time.After(10 * time.Second):
		t.Fatal("gracefulShutdown did not return after the quit signal")
	}

	// After shutdown the server must refuse new connections.
	_, err = http.Get("http://" + addr + "/ping")
	require.Error(t, err, "server must not accept requests after shutdown")
}

// Both listeners must carry the connection timeouts. ReadHeaderTimeout is the
// slowloris guard; WriteTimeout is what bounds an inline workflow run. The TLS
// constructor builds through newHTTPServer too, so testing the shared builder
// covers both paths.
// listenAddr decides what the process is exposed to. The insecure default is
// loopback on purpose: an unauthenticated ledger must not be reachable from the
// network because nobody set a bind address.
func TestListenAddr(t *testing.T) {
	tests := []struct {
		name string
		conf config.ServerConfig
		want string
	}{
		{"authenticated binds every interface", config.ServerConfig{Secure: true, Port: "5001"}, ":5001"},
		{"insecure defaults to loopback", config.ServerConfig{Secure: false, Port: "5001"}, "127.0.0.1:5001"},
		{"insecure with explicit wildcard", config.ServerConfig{Secure: false, BindAddress: "0.0.0.0", Port: "5001"}, "0.0.0.0:5001"},
		{"explicit loopback wins", config.ServerConfig{Secure: true, BindAddress: "127.0.0.1", Port: "5001"}, "127.0.0.1:5001"},
		{"ipv6 is bracketed", config.ServerConfig{Secure: false, BindAddress: "::1", Port: "5001"}, "[::1]:5001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, listenAddr(tt.conf))
		})
	}
}

// Accounts are told apart by their API key. With authentication off every request is
// the operator's, so a public signup page in front of it would hand each visitor the
// operator's data. The command has to stop before it listens or connects to anything.
func TestSignupRequiresSecureMode(t *testing.T) {
	previous, _ := config.Fetch()
	logger := logrus.StandardLogger()
	exit, output := logger.ExitFunc, logger.Out
	var log bytes.Buffer
	t.Cleanup(func() {
		logger.ExitFunc = exit
		logger.SetOutput(output)
		if previous != nil {
			config.ConfigStore.Store(previous)
		}
	})
	logger.SetOutput(&log)
	logger.ExitFunc = func(code int) { panic(code) }

	conf := &config.Configuration{Billing: config.BillingConfig{SignupEnabled: true}}
	config.ConfigStore.Store(conf)
	assert.PanicsWithValue(t, 1, func() { serverCommands(&tractInstance{}).Run(nil, nil) })
	assert.Contains(t, log.String(), "billing.signup_enabled")
	assert.Contains(t, log.String(), "server.secure")

	conf.Server.Secure = true
	assert.NoError(t, checkSignupIsSecure(conf))
	log.Reset()
	assert.PanicsWithValue(t, 1, func() { serverCommands(&tractInstance{}).Run(nil, nil) })
	assert.Contains(t, log.String(), "TRACT_RECON_SECRET_KEY", "signup without a sealing key must not start either")
	assert.NoError(t, checkSignupIsSecure(&config.Configuration{}), "an insecure deployment without signup still starts")
}

func TestHTTPServerCarriesConnectionTimeouts(t *testing.T) {
	server := newHTTPServer(gin.New(), "127.0.0.1:5001")

	assert.Equal(t, "127.0.0.1:5001", server.Addr)
	assert.Equal(t, httpReadHeaderTimeout, server.ReadHeaderTimeout)
	assert.Equal(t, httpReadTimeout, server.ReadTimeout)
	assert.Equal(t, httpWriteTimeout, server.WriteTimeout)
	assert.Equal(t, httpIdleTimeout, server.IdleTimeout)
	assert.Positive(t, server.ReadHeaderTimeout)
	assert.Positive(t, server.ReadTimeout)
	assert.Positive(t, server.WriteTimeout)
	assert.Positive(t, server.IdleTimeout)
}

func TestHealthCheckHandler(t *testing.T) {
	cfg := realInfraConfig(t)
	_ = cfg

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/health", nil)

	healthCheckHandler(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"UP"`)
}

func TestInitializeTypeSense(t *testing.T) {
	t.Run("disabled when DNS not configured", func(t *testing.T) {
		client, err := initializeTypeSense(context.Background(), &config.Configuration{})
		require.NoError(t, err)
		assert.Nil(t, client, "search must be disabled, not an error, without a TypeSense DNS")
	})

	t.Run("real typesense initializes collections", func(t *testing.T) {
		cfg := &config.Configuration{
			TypeSenseKey: "tract-api-key",
			TypeSense:    config.TypeSenseConfig{Dns: "http://localhost:8108"},
		}
		client, err := initializeTypeSense(context.Background(), cfg)
		require.NoError(t, err)
		require.NotNil(t, client)
	})

	t.Run("dead server fails once the context expires", func(t *testing.T) {
		cfg := &config.Configuration{
			TypeSenseKey: "any",
			TypeSense:    config.TypeSenseConfig{Dns: "http://localhost:1"},
		}
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		start := time.Now()
		client, err := initializeTypeSense(ctx, cfg)
		require.Error(t, err)
		assert.Nil(t, client)
		assert.Less(t, time.Since(start), 10*time.Second, "context expiry must cut the retry loop short")
	})
}

func TestInitializeRouter(t *testing.T) {
	b := newCmdTestInstance(t)
	router := initializeRouter(b)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"UP"`)
}

func TestSetupTract(t *testing.T) {
	cfg := realInfraConfig(t)

	instance, err := setupTract(cfg)
	require.NoError(t, err)
	require.NotNil(t, instance)
	require.NotNil(t, instance.GetDataSource(), "a real config must produce a wired Tract instance")
}
