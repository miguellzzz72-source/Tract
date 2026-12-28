package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func asaasTestSource() *Source {
	return &Source{
		ID:        "src_asaas",
		Name:      "Asaas",
		Kind:      KindAsaas,
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
		Config: SourceConfig{
			Headers: map[string]string{"access_token": "tok_asaas"},
		},
	}
}

func TestAsaasStatementURLAtUsesBrazilCalendarDays(t *testing.T) {
	from := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC) // 2026-12-14 22:00 BRT
	to := time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)   // 2026-12-15 23:00 BRT
	target := AsaasStatementURLAt("https://sandbox.example/", from, to, 100)
	u, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.Path != asaasTransactionsPath {
		t.Fatalf("path = %q, want %q", u.Path, asaasTransactionsPath)
	}
	q := u.Query()
	want := map[string]string{
		"limit":      "100",
		"offset":     "100",
		"order":      "asc",
		"startDate":  "2026-12-14",
		"finishDate": "2026-12-15",
	}
	for key, value := range want {
		if got := q.Get(key); got != value {
			t.Fatalf("query %s = %q, want %q (%s)", key, got, value, target)
		}
	}
	if !strings.HasPrefix(AsaasStatementURL(from, to, 0), asaasDefaultBase+asaasTransactionsPath+"?") {
		t.Fatalf("default URL = %s, want production base", AsaasStatementURL(from, to, 0))
	}
}

func TestParseAsaasTransactionsMapsSignedEntries(t *testing.T) {
	body := `{
		"object":"list","hasMore":true,"totalCount":7,"limit":100,"offset":0,
		"data":[
			{"object":"financialTransaction","id":"ftn_1","value":100.00,"type":"PAYMENT_RECEIVED","date":"2026-12-15","description":"Cobrança recebida","paymentId":"pay_1"},
			{"object":"financialTransaction","id":"ftn_2","value":-3.99,"type":"PAYMENT_FEE","date":"2026-12-15","description":"Taxa de cobrança","paymentId":"pay_1"},
			{"object":"financialTransaction","id":"ftn_3","value":-10,"type":"TRANSFER_FEE","date":"2026-12-14","description":"","transferId":"tr_1"},
			{"object":"financialTransaction","id":"ftn_4","value":"50.5","type":"CREDIT","date":"2026-12-14","description":null},
			{"object":"financialTransaction","id":"ftn_bad_value","value":"abc","type":"CREDIT","date":"2026-12-14"},
			{"object":"financialTransaction","id":"","value":10,"type":"CREDIT","date":"2026-12-14"},
			{"object":"financialTransaction","id":"ftn_bad_date","value":5,"type":"CREDIT","date":"15/12/2026-invalid"}
		]
	}`
	page, err := ParseAsaasTransactions(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100,
	})
	if err != nil {
		t.Fatalf("ParseAsaasTransactions: %v", err)
	}
	if page.PageSize != 7 || !page.HasMore {
		t.Fatalf("page meta = %+v, want 7 items and hasMore", page)
	}
	if len(page.RowErrs) != 3 {
		t.Fatalf("row errors = %v, want 3", page.RowErrs)
	}
	if len(page.Records) != 4 {
		t.Fatalf("records = %d, want 4", len(page.Records))
	}
	wantAmounts := []string{"100.00", "-3.99", "-10.00", "50.50"}
	wantRefs := []string{"pay_1", "pay_1", "tr_1", "ftn_4"}
	wantDesc := []string{
		"Cobrança recebida · PAYMENT_RECEIVED",
		"Taxa de cobrança · PAYMENT_FEE",
		"TRANSFER_FEE",
		"CREDIT",
	}
	wantDay := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	for i, rec := range page.Records {
		if got := FormatAmount(rec.Amount, 100); got != wantAmounts[i] {
			t.Fatalf("record %d amount = %s, want %s", i, got, wantAmounts[i])
		}
		if rec.Reference != wantRefs[i] {
			t.Fatalf("record %d reference = %q, want %q", i, rec.Reference, wantRefs[i])
		}
		if rec.Description != wantDesc[i] {
			t.Fatalf("record %d description = %q, want %q", i, rec.Description, wantDesc[i])
		}
		if rec.ExternalID == "" || rec.IngestID != "i" || rec.SourceID != "s" || rec.Currency != "BRL" || rec.Precision != 100 {
			t.Fatalf("record %d fields = %+v", i, rec)
		}
		if !rec.OccurredAt.Equal(wantDay) && !rec.OccurredAt.Equal(wantDay.AddDate(0, 0, -1)) {
			t.Fatalf("record %d date = %s, want 14 or 15 Dec UTC", i, rec.OccurredAt)
		}
	}
	if !page.Records[0].OccurredAt.Equal(wantDay) {
		t.Fatalf("date = %s, want 2026-12-15 UTC", page.Records[0].OccurredAt)
	}
	if page.Records[1].Amount.Cmp(big.NewInt(-399)) != 0 {
		t.Fatalf("fee amount = %s, want -399 cents", page.Records[1].Amount)
	}
}

func TestParseAsaasTransactionsErrorEnvelope(t *testing.T) {
	body := `{"errors":[{"code":"invalid_access_token","description":"A chave de API fornecida é inválida"}]}`
	_, err := ParseAsaasTransactions(strings.NewReader(body), ParseOptions{Currency: "BRL", Precision: 100})
	if !errors.Is(err, ErrProviderRejected) || !strings.Contains(err.Error(), "inválida") {
		t.Fatalf("err = %v, want ErrProviderRejected with the provider description", err)
	}
}

func TestFetchAsaasPaginatesAndSendsAccessToken(t *testing.T) {
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("access_token"); got != "tok_asaas" {
			t.Errorf("access_token = %q, want tok_asaas", got)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		if r.URL.Path != asaasTransactionsPath {
			t.Errorf("path = %q", r.URL.Path)
		}
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		switch offset {
		case "0":
			_, _ = fmt.Fprint(w, `{"object":"list","hasMore":true,"totalCount":2,"limit":100,"offset":0,"data":[
				{"id":"ftn_1","value":100.00,"type":"PAYMENT_RECEIVED","date":"2026-12-15","paymentId":"pay_1"}]}`)
		case "1":
			_, _ = fmt.Fprint(w, `{"object":"list","hasMore":false,"totalCount":2,"limit":100,"offset":1,"data":[
				{"id":"ftn_2","value":-3.99,"type":"PAYMENT_FEE","date":"2026-12-15","paymentId":"pay_1"}]}`)
		default:
			t.Errorf("unexpected offset %q", offset)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	provider := &HTTPProvider{AsaasBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	records, rowErrs, err := provider.fetchAsaas(context.Background(), asaasTestSource(), from, from.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("fetchAsaas: %v", err)
	}
	if len(rowErrs) != 0 || len(records) != 2 {
		t.Fatalf("records=%d rowErrs=%v, want 2 records", len(records), rowErrs)
	}
	if len(offsets) != 2 || offsets[0] != "0" || offsets[1] != "1" {
		t.Fatalf("offsets = %v, want [0 1]", offsets)
	}
	if records[0].Reference != "pay_1" || records[1].Reference != "pay_1" {
		t.Fatalf("references = %q/%q, want pay_1", records[0].Reference, records[1].Reference)
	}
}

func TestFetchAsaasErrors(t *testing.T) {
	from := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{"unauthorized", http.StatusUnauthorized, `{"errors":[{"code":"invalid_access_token"}]}`, ErrProviderRejected},
		{"forbidden", http.StatusForbidden, `{}`, ErrProviderRejected},
		{"server error", http.StatusInternalServerError, `{}`, ErrProviderUnreachable},
		{"hasMore without data", http.StatusOK, `{"hasMore":true,"data":[]}`, ErrTooManyRecords},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			provider := &HTTPProvider{AsaasBaseURL: srv.URL, Client: srv.Client()}
			_, _, err := provider.fetchAsaas(context.Background(), asaasTestSource(), from, from.Add(24*time.Hour))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}

	t.Run("plain HTTP external base URL", func(t *testing.T) {
		provider := &HTTPProvider{AsaasBaseURL: "http://api.asaas.com"}
		_, _, err := provider.fetchAsaas(context.Background(), asaasTestSource(), from, from.Add(24*time.Hour))
		if err == nil || !strings.Contains(err.Error(), "HTTPS") {
			t.Fatalf("err = %v, want HTTPS refusal", err)
		}
	})
	t.Run("network error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
		base := srv.URL
		srv.Close()
		provider := &HTTPProvider{AsaasBaseURL: base, Client: srv.Client()}
		_, _, err := provider.fetchAsaas(context.Background(), asaasTestSource(), from, from.Add(24*time.Hour))
		if !errors.Is(err, ErrProviderUnreachable) {
			t.Fatalf("err = %v, want ErrProviderUnreachable", err)
		}
	})
}

func TestConnectAsaasProbesBeforeSaving(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if got := r.Header.Get("access_token"); got != "tok_good" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"errors":[{"code":"invalid_access_token","description":"chave inválida"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"object":"list","hasMore":false,"totalCount":1,"limit":100,"offset":0,"data":[
			{"id":"ftn_1","value":100.00,"type":"PAYMENT_RECEIVED","date":"2026-12-15","paymentId":"pay_1"}]}`)
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{AsaasBaseURL: srv.URL, Client: srv.Client()}}
	src, notice, err := svc.ConnectAsaas(context.Background(), "  tok_good\n", "", nil)
	if err != nil {
		t.Fatalf("ConnectAsaas: %v", err)
	}
	if src.Kind != KindAsaas || src.Currency != "BRL" || src.Precision != 100 || src.Name != "Asaas" || !src.Active {
		t.Fatalf("source = %+v, want Asaas BRL/100 active", src)
	}
	if got := src.Config.Headers["access_token"]; got != "tok_good" {
		t.Fatalf("access_token = %q, want tok_good", got)
	}
	if _, hasAuth := src.Config.Headers["Authorization"]; hasAuth {
		t.Fatal("Asaas must not store an Authorization header")
	}
	if src.Config.URL != "" || src.Config.RecordsPath != "" || len(src.Config.FieldMap) != 0 {
		t.Fatalf("onboarding set connector-owned fields: %+v", src.Config)
	}
	if notice == nil {
		t.Fatal("onboarding did not return a first-pull notice")
	}
	if requests < 2 {
		t.Fatalf("requests = %d, want probe plus ingest", requests)
	}

	badStore := NewMemoryStore()
	badSvc := &Service{Store: badStore, HTTP: &HTTPProvider{AsaasBaseURL: srv.URL, Client: srv.Client()}}
	_, _, err = badSvc.ConnectAsaas(context.Background(), "tok_bad", "", nil)
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("bad key error = %v, want ErrProviderRejected", err)
	}
	sources, lerr := badStore.Sources(context.Background(), false, 0, 0)
	if lerr != nil {
		t.Fatalf("list sources: %v", lerr)
	}
	if len(sources) != 0 {
		t.Fatalf("failed probe persisted %d source(s)", len(sources))
	}
}

func TestAsaasSourceValidationAndEmptyKey(t *testing.T) {
	src := asaasTestSource()
	if err := src.Validate(); err != nil {
		t.Fatalf("valid Asaas source rejected: %v", err)
	}
	src.Config.Headers = map[string]string{"Authorization": "Bearer tok"}
	if err := src.Validate(); err == nil || !strings.Contains(err.Error(), "access_token") {
		t.Fatalf("Authorization-only Asaas source error = %v, want access_token requirement", err)
	}
	if !IsPullable(KindAsaas) {
		t.Fatal("Asaas source must be pullable")
	}

	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = fmt.Fprint(w, `{"hasMore":false,"data":[]}`)
	}))
	defer srv.Close()
	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{AsaasBaseURL: srv.URL, Client: srv.Client()}}
	for _, key := range []string{"", "   ", "\n\t"} {
		if _, _, err := svc.ConnectAsaas(context.Background(), key, "", nil); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("key %q: err = %v, want ErrInvalidSource", key, err)
		}
	}
	if requests != 0 {
		t.Fatalf("empty key reached the network (%d requests)", requests)
	}
}
