package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func stripeTestSource() *Source {
	return &Source{
		ID:        "src_stripe",
		Name:      "Stripe",
		Kind:      KindStripe,
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Bearer sk_test_123"},
			WindowDays: 1,
		},
	}
}

func TestStripeBalanceURL(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	target := StripeBalanceURLAt("https://api.stripe.com/", "BRL", from, to, "txn_9")
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Path != stripeBalancePath {
		t.Fatalf("path = %s", parsed.Path)
	}
	q := parsed.Query()
	want := map[string]string{
		"limit":          "100",
		"currency":       "brl",
		"created[gte]":   strconv.FormatInt(from.Unix(), 10),
		"created[lt]":    strconv.FormatInt(to.Unix(), 10),
		"starting_after": "txn_9",
	}
	for key, value := range want {
		if q.Get(key) != value {
			t.Errorf("query[%s] = %q, want %q", key, q.Get(key), value)
		}
	}
}

func TestParseStripeBalanceTransactions(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		precision   int
		wantRecords []struct {
			id     string
			amount string
		}
		wantRowErrs int
		wantNext    string
	}{
		{
			name:      "signed gross without fee",
			body:      `{"data":[{"id":"txn_1","amount":-400,"fee":0,"currency":"usd","created":1678043844,"type":"transfer","source":"tr_1"}],"has_more":false}`,
			precision: 100,
			wantRecords: []struct {
				id     string
				amount string
			}{{id: "txn_1#gross", amount: "-400"}},
		},
		{
			name:      "fee becomes a second negative record and source falls back to txn id",
			body:      `{"data":[{"id":"txn_2","amount":10000,"fee":150,"currency":"brl","created":1678043844,"type":"charge","source":null}],"has_more":false}`,
			precision: 100,
			wantRecords: []struct {
				id     string
				amount string
			}{{id: "txn_2#gross", amount: "10000"}, {id: "txn_2#fee", amount: "-150"}},
		},
		{
			name:      "negative fee is a credit",
			body:      `{"data":[{"id":"txn_3","amount":10000,"fee":-50,"currency":"brl","created":1678043844,"type":"charge","source":"ch_3"}],"has_more":false}`,
			precision: 100,
			wantRecords: []struct {
				id     string
				amount string
			}{{id: "txn_3#gross", amount: "10000"}, {id: "txn_3#fee", amount: "50"}},
		},
		{
			name:      "JPY has no decimals",
			body:      `{"data":[{"id":"txn_4","amount":1500,"fee":0,"currency":"jpy","created":1678043844,"type":"payment","source":"ch_4"}],"has_more":false}`,
			precision: 100,
			wantRecords: []struct {
				id     string
				amount string
			}{{id: "txn_4#gross", amount: "150000"}},
		},
		{
			name:      "KWD has three decimals",
			body:      `{"data":[{"id":"txn_5","amount":1500,"fee":0,"currency":"kwd","created":1678043844,"type":"payment","source":"ch_5"}],"has_more":false}`,
			precision: 100,
			wantRecords: []struct {
				id     string
				amount string
			}{{id: "txn_5#gross", amount: "150"}},
		},
		{
			name:        "inexact conversion is a row error",
			body:        `{"data":[{"id":"txn_6","amount":1501,"fee":0,"currency":"kwd","created":1678043844,"type":"payment","source":"ch_6"}],"has_more":false}`,
			precision:   100,
			wantRowErrs: 1,
		},
		{
			name:        "created beyond int64 is a row error",
			body:        `{"data":[{"id":"txn_7","amount":100,"fee":0,"currency":"brl","created":99999999999999999999,"type":"payment","source":"ch_7"}],"has_more":false}`,
			precision:   100,
			wantRowErrs: 1,
		},
		{
			name:        "overflow is a row error",
			body:        `{"data":[{"id":"txn_8","amount":10000000000000000000,"fee":0,"currency":"brl","created":1678043844,"type":"payment","source":"ch_8"}],"has_more":false}`,
			precision:   100,
			wantRowErrs: 1,
		},
		{
			name:      "has_more exposes the cursor",
			body:      `{"data":[{"id":"txn_9","amount":100,"fee":0,"currency":"brl","created":1678043844,"type":"payment","source":"ch_9"}],"has_more":true}`,
			precision: 100,
			wantRecords: []struct {
				id     string
				amount string
			}{{id: "txn_9#gross", amount: "100"}},
			wantNext: "txn_9",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, rowErrs, next, err := ParseStripeBalanceTransactions(strings.NewReader(tt.body), ParseOptions{
				SourceID:  "src_stripe",
				Currency:  "BRL",
				Precision: tt.precision,
			})
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(rowErrs) != tt.wantRowErrs {
				t.Fatalf("row errors = %v, want %d", rowErrs, tt.wantRowErrs)
			}
			if next != tt.wantNext {
				t.Fatalf("next = %q, want %q", next, tt.wantNext)
			}
			if len(records) != len(tt.wantRecords) {
				t.Fatalf("records = %d, want %d", len(records), len(tt.wantRecords))
			}
			for i, want := range tt.wantRecords {
				if records[i].ExternalID != want.id || records[i].Amount.String() != want.amount {
					t.Errorf("record[%d] = %s %s, want %s %s",
						i, records[i].ExternalID, records[i].Amount, want.id, want.amount)
				}
			}
		})
	}
}

func TestParseStripeReferenceFallsBackToTransactionID(t *testing.T) {
	body := `{"data":[{"id":"txn_ref","amount":100,"fee":0,"currency":"brl","created":1678043844,"type":"charge","source":null}],"has_more":false}`
	records, _, _, err := ParseStripeBalanceTransactions(strings.NewReader(body), ParseOptions{
		SourceID:  "src_stripe",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if records[0].Reference != "txn_ref" {
		t.Fatalf("reference = %q, want the transaction id when source is null", records[0].Reference)
	}
	if !strings.Contains(records[0].Description, "charge") {
		t.Fatalf("description = %q, want the transaction type", records[0].Description)
	}
}

func TestFetchStripePaginates(t *testing.T) {
	var starts []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != stripeBalancePath {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("currency"); got != "brl" {
			t.Errorf("currency = %q", got)
		}
		if r.URL.Query().Get("created[gte]") == "" || r.URL.Query().Get("created[lt]") == "" {
			t.Errorf("window missing: %s", r.URL.RawQuery)
		}
		starts = append(starts, r.URL.Query().Get("starting_after"))
		if len(starts) == 1 {
			_, _ = w.Write([]byte(`{"data":[{"id":"txn_1","amount":100,"fee":10,"currency":"brl","created":1678043844,"type":"charge","source":"ch_1"}],"has_more":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"txn_2","amount":200,"fee":0,"currency":"brl","created":1678043844,"type":"charge","source":"ch_2"}],"has_more":false}`))
	}))
	defer srv.Close()

	provider := &HTTPProvider{StripeBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)

	records, rowErrs, err := provider.Fetch(context.Background(), stripeTestSource(), from, to)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3 (gross+fee, gross)", len(records))
	}
	if len(starts) != 2 || starts[0] != "" || starts[1] != "txn_1" {
		t.Fatalf("cursors = %v, want ['', txn_1]", starts)
	}
}

// The charge behind each refund is asked for, and a restricted key that may not read it
// still brings the statement.
func TestFetchStripeWithARestrictedKey(t *testing.T) {
	var expanded []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expanded = append(expanded, r.URL.Query().Get("expand[]"))
		if r.URL.Query().Has("expand[]") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		more := r.URL.Query().Get("starting_after") == ""
		_, _ = fmt.Fprintf(w, `{"data":[{"id":"txn_%t","amount":100,"fee":0,"currency":"brl","created":1678043844,"type":"charge","source":"ch_1"}],"has_more":%t}`, more, more)
	}))
	defer srv.Close()
	provider := &HTTPProvider{StripeBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	records, _, err := provider.Fetch(context.Background(), stripeTestSource(), from, from.Add(24*time.Hour))
	if err != nil || len(records) != 2 || records[0].PaymentID != "ch_1" {
		t.Fatalf("records = %+v, %v", records, err)
	}
	if want := []string{"data.source", "", ""}; !slices.Equal(expanded, want) {
		t.Errorf("asked for %q, want %q", expanded, want)
	}
}

func TestFetchStripeRejectsCredentialsAndPlainHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	provider := &HTTPProvider{StripeBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, _, err := provider.Fetch(context.Background(), stripeTestSource(), from, from.Add(24*time.Hour))
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("error = %v, want ErrProviderRejected", err)
	}

	plain := &HTTPProvider{StripeBaseURL: "http://api.stripe.com", Client: srv.Client()}
	if _, _, err := plain.Fetch(context.Background(), stripeTestSource(), from, from.Add(24*time.Hour)); err == nil ||
		!strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("error = %v, want an HTTPS refusal", err)
	}
}

func TestConnectStripeProbesAndUsesCurrencyPrecision(t *testing.T) {
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == stripeIntentsPath {
			_, _ = w.Write([]byte(`{"data":[],"has_more":false}`))
			return
		}
		requests++
		if got := r.URL.Query().Get("currency"); got != "jpy" {
			t.Errorf("currency = %q, want jpy", got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"txn_1","amount":500,"fee":0,"currency":"jpy","created":1678043844,"type":"payment","source":"ch_1"}],"has_more":false}`))
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{StripeBaseURL: srv.URL, Client: srv.Client()}}

	src, notice, err := svc.ConnectStripe(context.Background(), "Bearer sk_test_123", "", "JPY", nil)
	if err != nil {
		t.Fatalf("ConnectStripe: %v", err)
	}
	if src.Kind != KindStripe || src.Currency != "JPY" || src.Precision != 1 {
		t.Fatalf("source = %+v, want stripe JPY at precision 1", src)
	}
	if got := src.Config.Headers["Authorization"]; got != "Bearer sk_test_123" {
		t.Fatalf("authorization = %q", got)
	}
	if notice == nil {
		t.Fatal("onboarding did not return a first-pull notice")
	}
	if requests < 2 {
		t.Fatalf("requests = %d, want probe plus ingest", requests)
	}
}

func TestConnectStripeRejectsBadTokenBeforeSaving(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{StripeBaseURL: srv.URL, Client: srv.Client()}}

	_, _, err := svc.ConnectStripe(context.Background(), "sk_bad", "Stripe", "BRL", nil)
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("error = %v, want ErrProviderRejected", err)
	}
	if src, _ := store.Source(context.Background(), "src_stripe"); src != nil {
		t.Fatalf("a failed probe persisted a source: %+v", src)
	}
}

func TestStripeSourceValidation(t *testing.T) {
	valid := stripeTestSource()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid source rejected: %v", err)
	}

	noAuth := stripeTestSource()
	noAuth.Config.Headers = map[string]string{}
	if err := noAuth.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for missing credential", err)
	}

	withURL := stripeTestSource()
	withURL.Config.URL = "https://example.test"
	if err := withURL.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for url", err)
	}

	withFieldMap := stripeTestSource()
	withFieldMap.Config.FieldMap = map[string]string{"amount": "amount"}
	if err := withFieldMap.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for field map", err)
	}
}
