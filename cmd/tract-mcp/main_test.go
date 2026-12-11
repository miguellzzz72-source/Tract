package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}))
	defer server.Close()

	client, err := newAPIClient(server.URL, "errada")
	if err != nil {
		t.Fatalf("newAPIClient: %v", err)
	}

	_, err = client.get(context.Background(), "/balances/bal_1", nil)
	if err == nil {
		t.Fatal("expected an error for 401")
	}
	// The message must carry the API's own text: a bare "401" invites the model
	// to guess what went wrong.
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "unauthorized") {
		t.Errorf("error = %q, want status and body", err)
	}
}

func TestNewAPIClientRefusesCleartextToARemoteHost(t *testing.T) {
	if _, err := newAPIClient("http://api.example.com:5004", "k"); err == nil {
		t.Fatal("http to a remote host must be refused: the key would travel in cleartext")
	}
	if _, err := newAPIClient("http://127.0.0.1:5004", "k"); err != nil {
		t.Fatalf("loopback http must be allowed: %v", err)
	}
	if _, err := newAPIClient("https://api.example.com", "k"); err != nil {
		t.Fatalf("https must be allowed: %v", err)
	}
}

func TestGetRejectsAMalformedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	}))
	defer server.Close()

	client, err := newAPIClient(server.URL, "k")
	if err != nil {
		t.Fatalf("newAPIClient: %v", err)
	}
	if _, err := client.get(context.Background(), "/balances", nil); err == nil {
		t.Fatal("a body that is not JSON must be an error, not an empty result")
	}
}
