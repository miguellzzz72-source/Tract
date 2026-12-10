package hooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteHookSignature(t *testing.T) {
	execute := func(t *testing.T, secret string) (http.Header, []byte) {
		t.Helper()

		var headers http.Header
		var body []byte
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			headers = r.Header.Clone()
			body, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(server.Close)

		redisServer := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
		t.Cleanup(func() { _ = client.Close() })

		cfg := &config.Configuration{}
		cfg.Server.SecretKey = secret
		// The URL uses a public-looking name so the guard runs exactly as it does
		// in production; the injected transport is what points it at the httptest
		// receiver. Using the receiver's loopback URL directly would (correctly)
		// be refused before the signature is ever computed.
		transport := &http.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			},
		}
		manager := &redisHookManager{
			client:     client,
			config:     cfg,
			httpClient: &http.Client{Transport: transport},
		}

		hook := &Hook{ID: "hook-1", Name: "Hook", URL: "http://hook.test/webhook", Type: PostTransaction, Timeout: 5}
		payload := HookPayload{TransactionID: "txn-1", HookType: PostTransaction, Timestamp: time.Now()}
		require.NoError(t, manager.ExecuteHook(context.Background(), hook, payload))

		return headers, body
	}

	t.Run("signs with the configured secret", func(t *testing.T) {
		headers, body := execute(t, "test-secret")

		timestamp := headers.Get("X-Tract-Timestamp")
		require.NotEmpty(t, timestamp)
		mac := hmac.New(sha256.New, []byte("test-secret"))
		mac.Write([]byte(timestamp + "." + string(body)))
		assert.Equal(t, hex.EncodeToString(mac.Sum(nil)), headers.Get("X-Tract-Signature"))
	})

	t.Run("sends no signature without a secret", func(t *testing.T) {
		headers, _ := execute(t, "")

		assert.Empty(t, headers.Get("X-Tract-Signature"), "an HMAC with an empty key is forgeable")
		assert.Empty(t, headers.Get("X-Tract-Timestamp"))
		assert.Equal(t, "hook-1", headers.Get("X-Hook-ID"))
	})
}

// A private target is refused before any connection is made, at execution time
// too — not only when the hook was registered. A row stored before the guard
// existed must not become a live request to loopback.
func TestExecuteHookRefusesPrivateTarget(t *testing.T) {
	manager := &redisHookManager{config: &config.Configuration{}}
	hook := &Hook{
		ID: "hook-private", Name: "Private", URL: "http://127.0.0.1:8080/hook",
		Type: PostTransaction, Timeout: 1,
	}
	payload := HookPayload{TransactionID: "txn-1", HookType: PostTransaction, Timestamp: time.Now()}

	err := manager.ExecuteHook(context.Background(), hook, payload)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a public address")
}
