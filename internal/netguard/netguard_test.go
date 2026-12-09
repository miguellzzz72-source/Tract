package netguard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestValidateURLRequiresAbsoluteHTTPSWithoutCredentialsOrFragment(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "valid https", raw: "https://api.example.test/v2/payments"},
		{name: "reject http", raw: "http://api.example.test/v2/payments", want: true},
		{name: "reject relative", raw: "/v2/payments", want: true},
		{name: "reject missing host", raw: "https:///v2/payments", want: true},
		{name: "reject malformed", raw: "://bad", want: true},
		{name: "reject userinfo", raw: "https://user:password@api.example.test/path", want: true},
		{name: "reject fragment", raw: "https://api.example.test/path#fragment", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateURL(tt.raw)
			if tt.want && err == nil {
				t.Fatalf("ValidateURL(%q) succeeded, want error", tt.raw)
			}
			if !tt.want && err != nil {
				t.Fatalf("ValidateURL(%q) error = %v", tt.raw, err)
			}
		})
	}
}

func TestNewClientIgnoresEnvironmentProxyWithoutExplicitProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.invalid:3128")
	t.Setenv("HTTPS_PROXY", "http://proxy.invalid:3128")
	t.Setenv("ALL_PROXY", "http://proxy.invalid:3128")

	client, err := NewClient(Options{})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("client transport type = %T, want *http.Transport", client.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("transport uses an environment proxy without explicit configuration")
	}
}

func TestNewClientUsesOnlyExplicitProxy(t *testing.T) {
	proxyURL := "http://proxy.example.test:8080"
	client, err := NewClient(Options{Proxy: proxyURL})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("client transport type = %T, want *http.Transport", client.Transport)
	}
	if transport.Proxy == nil {
		t.Fatal("explicit proxy was not configured")
	}
	requestURL, _ := url.Parse("https://payments.example.test/charge")
	got, err := transport.Proxy(&http.Request{URL: requestURL})
	if err != nil {
		t.Fatalf("configured Proxy() error = %v", err)
	}
	if got == nil || got.String() != proxyURL {
		t.Fatalf("configured proxy = %v, want %s", got, proxyURL)
	}
}

func TestNewClientAppliesTimeout(t *testing.T) {
	const timeout = 7 * time.Second
	client, err := NewClient(Options{Timeout: timeout, Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unexpected request")
	})})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if client.Timeout != timeout {
		t.Fatalf("client timeout = %s, want %s", client.Timeout, timeout)
	}
}

func TestNewClientUsesInjectedRoundTripper(t *testing.T) {
	called := false
	fake := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: http.StatusNoContent, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	})
	client, err := NewClient(Options{Transport: fake})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.example.test/health", nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("client.Do() error = %v", err)
	}
	_ = response.Body.Close()
	if !called {
		t.Fatal("injected RoundTripper was not called")
	}
}

func TestNewClientRefusesRedirects(t *testing.T) {
	calls := 0
	fake := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"https://redirect.example.test/next"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	})
	client, err := NewClient(Options{Transport: fake})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	request, _ := http.NewRequest(http.MethodGet, "https://api.example.test/start", nil)
	response, err := client.Do(request)
	if err == nil {
		if response != nil {
			_ = response.Body.Close()
		}
		t.Fatal("client.Do() followed a redirect, want refusal")
	}
	if calls != 1 {
		t.Fatalf("RoundTripper calls = %d, want exactly 1", calls)
	}
}
