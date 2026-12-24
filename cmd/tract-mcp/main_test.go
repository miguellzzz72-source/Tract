package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// newTestClient starts a stub Tract API and returns a client pointed at it.
func newTestClient(t *testing.T, handler http.HandlerFunc) *apiClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := newAPIClient(server.URL, "segredo")
	if err != nil {
		t.Fatalf("newAPIClient: %v", err)
	}
	return client
}

func TestGetSendsTheKeyAndDecodesTheBody(t *testing.T) {
	var gotKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get(keyHeader)
		if r.URL.Path != "/balances/bal_1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("include") != "identity" {
			t.Errorf("include = %q", r.URL.Query().Get("include"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"balance_id":"bal_1","credit_balance":"15000"}`))
	}))
	defer server.Close()

	client, err := newAPIClient(server.URL, "segredo")
	if err != nil {
		t.Fatalf("newAPIClient: %v", err)
	}
	query := url.Values{}
	query.Add("include", "identity")

	value, err := client.get(context.Background(), "/balances/bal_1", query)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if gotKey != "segredo" {
		t.Errorf("%s = %q, want segredo", keyHeader, gotKey)
	}
	decoded, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value is %T, want an object", value)
	}
	if decoded["balance_id"] != "bal_1" {
		t.Errorf("balance_id = %v", decoded["balance_id"])
	}
}

func TestGetSurfacesTheAPIErrorInsteadOfAnEmptyResult(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	})

	_, err := client.get(context.Background(), "/balances/bal_1", nil)
	if err == nil {
		t.Fatal("expected an error for 401")
	}
	// The message must carry the API's own text: a bare "401" invites the model
	// to guess what went wrong.
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "unauthorized") {
		t.Errorf("error = %q, want status and body", err)
	}
}

func TestGetBoundsTheErrorBody(t *testing.T) {
	// A misconfigured proxy can answer with a megabyte of HTML; echoing all of
	// it into a tool error would burn the model's context for nothing.
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(strings.Repeat("x", 1<<20)))
	})

	_, err := client.get(context.Background(), "/balances", nil)
	if err == nil {
		t.Fatal("expected an error for 502")
	}
	if len(err.Error()) > maxErrorBody+64 {
		t.Fatalf("error is %d bytes, want it bounded near %d", len(err.Error()), maxErrorBody)
	}
	if !strings.Contains(err.Error(), "…") {
		t.Error("a truncated body should be marked as truncated")
	}
}

func TestGetPreservesLargeAmountsExactly(t *testing.T) {
	// Balances are *big.Int on the wire. Decoding into float64 would round
	// anything past 2^53 and report a wrong balance.
	const body = `{"balance":18014398509481985,"credit_balance":123456789012345678901234567890}`
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	})

	value, err := client.get(context.Background(), "/balances/bal_1", nil)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	decoded, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value is %T, want an object", value)
	}
	if _, ok := decoded["balance"].(json.Number); !ok {
		t.Errorf("balance is %T, want json.Number so precision survives", decoded["balance"])
	}

	result, _, err := textResult(value)
	if err != nil {
		t.Fatalf("textResult: %v", err)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	for _, want := range []string{"18014398509481985", "123456789012345678901234567890"} {
		if !strings.Contains(text, want) {
			t.Errorf("result lost precision: %q does not contain %q", text, want)
		}
	}
}

func TestGetRejectsAnOversizedResponse(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat(" ", maxBodySize+1)))
	})

	_, err := client.get(context.Background(), "/balances", nil)
	if err == nil {
		t.Fatal("expected an error for an oversized response")
	}
	if !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("error = %q, want it to name the size limit", err)
	}
}

func TestGetRejectsAMalformedBody(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	if _, err := client.get(context.Background(), "/balances", nil); err == nil {
		t.Fatal("a body that is not JSON must be an error, not an empty result")
	}
}

func TestGetRejectsTrailingGarbage(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}{"extra":1}`))
	})
	if _, err := client.get(context.Background(), "/balances", nil); err == nil {
		t.Fatal("trailing data after the JSON value must be an error")
	}
}

func TestGetRefusesRedirectsAndDoesNotLeakTheKey(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetHits.Add(1)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer target.Close()

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/stolen", http.StatusTemporaryRedirect)
	})

	_, err := client.get(context.Background(), "/balances/bal_1", nil)
	if err == nil {
		t.Fatal("a redirect must be refused, not followed")
	}
	if !strings.Contains(err.Error(), "refusing to follow redirect") {
		t.Errorf("error = %q, want the redirect refusal", err)
	}
	if hits := targetHits.Load(); hits != 0 {
		t.Fatalf("the redirect target was called %d times; the key would have leaked", hits)
	}
	if strings.Contains(err.Error(), "segredo") {
		t.Fatal("the error message must not contain the API key")
	}
}

func TestGetHonorsContextCancellation(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := client.get(ctx, "/balances", nil)
	if err == nil {
		t.Fatal("expected the cancelled request to fail")
	}
	if !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("error = %q, want the context cause", err)
	}
}

func TestReadBody(t *testing.T) {
	got, err := readBody(strings.NewReader("hello"), 5)
	if err != nil {
		t.Fatalf("readBody at the limit: %v", err)
	}
	if string(got) != "hello" {
		t.Errorf("body = %q", got)
	}
	if _, err := readBody(strings.NewReader("hello!"), 5); err == nil {
		t.Error("a body one byte over the limit must be an error")
	}
	if _, err := readBody(errorReader{}, 5); err == nil {
		t.Error("a read failure must be returned")
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestNewAPIClientValidatesTheBaseURL(t *testing.T) {
	rejected := []string{
		"http://api.example.com:5004", // the key would travel in cleartext
		"ftp://127.0.0.1:5004",
		"http://user:pass@127.0.0.1:5004",
		"http://127.0.0.1:5004?x=1",
		"http://127.0.0.1:5004#frag",
		"http:///nohost",
		"://not-a-url",
	}
	for _, raw := range rejected {
		if _, err := newAPIClient(raw, "k"); err == nil {
			t.Errorf("newAPIClient(%q) was accepted, want an error", raw)
		}
	}

	accepted := map[string]string{
		"http://127.0.0.1:5004":     "http://127.0.0.1:5004",
		"http://127.0.0.2:5004/":    "http://127.0.0.2:5004", // any loopback address
		"http://[::1]:5004":         "http://[::1]:5004",
		"http://localhost:5004":     "http://localhost:5004",
		"https://api.example.com/":  "https://api.example.com", // trailing slash normalized
		"  https://api.example.com": "https://api.example.com", // surrounding space trimmed
	}
	for raw, want := range accepted {
		client, err := newAPIClient(raw, "k")
		if err != nil {
			t.Errorf("newAPIClient(%q): %v", raw, err)
			continue
		}
		if client.baseURL != want {
			t.Errorf("newAPIClient(%q).baseURL = %q, want %q", raw, client.baseURL, want)
		}
	}
}

func TestSegment(t *testing.T) {
	valid := map[string]string{
		"bal_1":   "bal_1",
		"tx-2":    "tx-2",
		"a.b":     "a.b",
		"order 7": "order%207",
	}
	for raw, want := range valid {
		got, err := segment("id", raw)
		if err != nil {
			t.Errorf("segment(%q): %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("segment(%q) = %q, want %q", raw, got, want)
		}
	}

	invalid := []string{
		"",
		"   ",
		".",
		"..",
		"a/b",
		`a\b`,
		"a?b",
		"a#b",
		"a%2Fb",
		"a\nb",
		"a\x7fb",
		strings.Repeat("a", maxIDLength+1),
	}
	for _, raw := range invalid {
		if _, err := segment("id", raw); err == nil {
			t.Errorf("segment(%q) was accepted, want an error", raw)
		}
	}
}

func TestInstantaneous(t *testing.T) {
	if _, err := instantaneous("timestamp", "2026-12-01T00:00:00Z"); err != nil {
		t.Errorf("valid RFC3339 rejected: %v", err)
	}
	for _, raw := range []string{"", "  ", "2026-12-01", "not-a-time"} {
		if _, err := instantaneous("timestamp", raw); err == nil {
			t.Errorf("instantaneous(%q) was accepted, want an error", raw)
		}
	}
}

func TestPage(t *testing.T) {
	query, err := page(0, 0, 10)
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if query.Get("limit") != "10" || query.Get("offset") != "0" {
		t.Errorf("defaults = %v, want limit=10 offset=0", query)
	}
	if query, err = page(50, 5, 10); err != nil {
		t.Fatalf("page: %v", err)
	}
	if query.Get("limit") != "50" || query.Get("offset") != "5" {
		t.Errorf("explicit page = %v, want limit=50 offset=5", query)
	}
	if query, err = page(100000, 0, 20); err != nil {
		t.Fatalf("page: %v", err)
	}
	if query.Get("limit") != "100" {
		t.Errorf("oversized limit = %s, want it clamped to 100", query.Get("limit"))
	}
	if _, err := page(-1, 0, 10); err == nil {
		t.Error("a negative limit must be rejected")
	}
	if _, err := page(0, -1, 10); err == nil {
		t.Error("a negative offset must be rejected")
	}
}

func TestServerExposesOnlyReadOnlyTools(t *testing.T) {
	client, err := newAPIClient("http://127.0.0.1:1", "k")
	if err != nil {
		t.Fatalf("newAPIClient: %v", err)
	}
	server := newServer(client)

	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(ctx, serverTransport) }()

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).
		Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(result.Tools) < 10 {
		t.Fatalf("tools = %d, want the full read-only surface", len(result.Tools))
	}

	seen := make(map[string]bool, len(result.Tools))
	for _, tool := range result.Tools {
		if seen[tool.Name] {
			t.Errorf("duplicate tool name %q", tool.Name)
		}
		seen[tool.Name] = true

		if tool.Description == "" {
			t.Errorf("%s has no description; a model picks tools by description", tool.Name)
		}
		if tool.Title == "" {
			t.Errorf("%s has no title", tool.Name)
		}
		if tool.Annotations == nil {
			t.Errorf("%s has no annotations", tool.Name)
			continue
		}
		// The whole point of this server: nothing here can move money. A tool that
		// forgets the hint makes a client prompt for confirmation it does not need,
		// or worse, trust a write it should not.
		if !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
		if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Errorf("%s should declare a closed world: it reads one ledger", tool.Name)
		}
	}
}

func TestSegmentRejectsPathInjection(t *testing.T) {
	for _, bad := range []string{"", "   ", "../etc", "a/b", "a\\b", "a?b", "a#b", "a%2fb"} {
		if _, err := segment("id", bad); err == nil {
			t.Errorf("segment(%q) should be refused", bad)
		}
	}
	if got, err := segment("id", "bal_123"); err != nil || got != "bal_123" {
		t.Errorf("segment(bal_123) = (%q, %v)", got, err)
	}
}

func TestClampLimit(t *testing.T) {
	if got := clampLimit(0, 20); got != 20 {
		t.Errorf("clampLimit(0,20) = %d, want the fallback", got)
	}
	if got := clampLimit(100000, 20); got != 100 {
		t.Errorf("clampLimit(100000,20) = %d, want 100", got)
	}
	if got := clampLimit(30, 20); got != 30 {
		t.Errorf("clampLimit(30,20) = %d, want 30", got)
	}
}

func TestNewAPIClientConfiguresTheRateLimiter(t *testing.T) {
	client, err := newAPIClient("http://127.0.0.1:5004", "k")
	if err != nil {
		t.Fatalf("newAPIClient: %v", err)
	}
	if client.limiter == nil {
		t.Fatal("limiter is nil: the documented 10/s burst 20 rate limit is not enforced")
	}
	if got := float64(client.limiter.Limit()); got != float64(callLimit) {
		t.Errorf("limit = %v, want %d", got, callLimit)
	}
	if got := client.limiter.Burst(); got != callBurst {
		t.Errorf("burst = %d, want %d", got, callBurst)
	}
}

func TestGetRateLimitsACallStorm(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	for i := 0; i < callBurst; i++ {
		if _, err := client.get(context.Background(), "/ledgers", nil); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.get(ctx, "/ledgers", nil); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("call after burst = %v, want a rate limited error", err)
	}
}

func TestTextResultTruncatesOnAValidUTF8Boundary(t *testing.T) {
	// A single long line has no newline in the second half to cut at; the raw
	// byte cut must still not split a multi-byte rune.
	value := map[string]any{"note": strings.Repeat("é", maxResultBytes)}
	result, _, err := textResult(value)
	if err != nil {
		t.Fatalf("textResult: %v", err)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !utf8.ValidString(text) {
		t.Fatal("truncated result is not valid UTF-8")
	}
	if !strings.Contains(text, "[truncated at") {
		t.Fatal("truncated result is missing the truncation note")
	}
	if len(text) > maxResultBytes+256 {
		t.Fatalf("truncated result is %d bytes, want about %d", len(text), maxResultBytes)
	}
}
