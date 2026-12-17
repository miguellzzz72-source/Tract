package reconciliation

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func pagarMeTestSource() *Source {
	return &Source{
		ID:        "src_pagarme",
		Name:      "Pagar.me",
		Kind:      KindPagarMe,
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Basic c2tfdGVzdF90b2tlbjo="},
			WindowDays: 1,
		},
	}
}

func TestPagarMeOperationsURL(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	target := PagarMeOperationsURLAt("https://api.pagar.me/", "available", from, to, 2)
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Path != pagarMeOperationsPath {
		t.Fatalf("path = %s", parsed.Path)
	}
	q := parsed.Query()
	want := map[string]string{
		"size":          "1000",
		"page":          "2",
		"status":        "available",
		"created_since": "2026-12-01T00:00:00Z",
		"created_until": "2026-12-02T00:00:00Z",
	}
	for key, value := range want {
		if q.Get(key) != value {
			t.Errorf("query[%s] = %q, want %q", key, q.Get(key), value)
		}
	}
}

func TestParsePagarMeOperations(t *testing.T) {
	body := `{
	  "data": [
	    {
	      "id": 2155314409,
	      "status": "available",
	      "balance_amount": 0,
	      "type": "payable",
	      "amount": -8990,
	      "fee": 0,
	      "created_at": "2023-06-27T20:59:20Z",
	      "movement_object": {
	        "id": "4304143066",
	        "type": "refund",
	        "originator_model": "refund",
	        "originator_model_id": "rf_1",
	        "payment_method": "pix"
	      }
	    },
	    {
	      "id": 2155314405,
	      "status": "available",
	      "type": "payable",
	      "amount": 8990,
	      "fee": 107,
	      "created_at": "2023-06-27T20:57:26Z",
	      "movement_object": {
	        "id": "4304143062",
	        "type": "credit",
	        "payment_method": "pix"
	      }
	    }
	  ],
	  "paging": {}
	}`

	page, err := ParsePagarMeOperations(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	if page.PageSize != 2 || len(page.OperationIDs) != 2 {
		t.Fatalf("page size/op ids = %d/%v", page.PageSize, page.OperationIDs)
	}
	if len(page.Records) != 3 {
		t.Fatalf("records = %d, want refund, credit and fee", len(page.Records))
	}

	refund := page.Records[0]
	if refund.ExternalID != "2155314409#gross" || refund.Amount.String() != "-8990" {
		t.Errorf("refund = %s %s, want 2155314409#gross -8990", refund.ExternalID, refund.Amount)
	}
	if refund.Reference != "rf_1" || refund.Currency != "BRL" {
		t.Errorf("refund reference/currency = %q/%q", refund.Reference, refund.Currency)
	}
	if refund.Description != "payable · refund · pix" {
		t.Errorf("refund description = %q", refund.Description)
	}
	if got := refund.OccurredAt.UTC().Format(time.RFC3339); got != "2023-06-27T20:59:20Z" {
		t.Errorf("refund at = %s", got)
	}

	gross := page.Records[1]
	if gross.ExternalID != "2155314405#gross" || gross.Amount.String() != "8990" {
		t.Errorf("gross = %s %s, want 2155314405#gross 8990", gross.ExternalID, gross.Amount)
	}
	if gross.Reference != "4304143062" {
		t.Errorf("gross reference = %q, want movement object id", gross.Reference)
	}
	if gross.Description != "payable · credit · pix" {
		t.Errorf("gross description = %q", gross.Description)
	}

	fee := page.Records[2]
	if fee.ExternalID != "2155314405#fee" || fee.Amount.String() != "-107" {
		t.Errorf("fee = %s %s, want 2155314405#fee -107", fee.ExternalID, fee.Amount)
	}
	if !strings.Contains(fee.Description, "fee") {
		t.Errorf("fee description = %q", fee.Description)
	}
	if fee.Reference != gross.Reference {
		t.Errorf("fee reference = %q, want %q", fee.Reference, gross.Reference)
	}
}

func TestParsePagarMeToleratesBareArrayAndDateCreatedFallback(t *testing.T) {
	body := `[
	  {
	    "id": 1,
	    "status": "available",
	    "type": "payable",
	    "amount": 1000,
	    "fee": 50,
	    "date_created": "2026-12-01T10:00:00Z"
	  }
	]`

	page, err := ParsePagarMeOperations(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Currency:  "brl",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want gross and fee", len(page.Records))
	}
	gross, fee := page.Records[0], page.Records[1]
	if gross.ExternalID != "1#gross" || gross.Amount.String() != "1000" {
		t.Errorf("gross = %s %s", gross.ExternalID, gross.Amount)
	}
	if gross.Reference != "1" || gross.Currency != "BRL" {
		t.Errorf("gross reference/currency = %q/%q", gross.Reference, gross.Currency)
	}
	if gross.Description != "payable" {
		t.Errorf("gross description = %q", gross.Description)
	}
	if fee.ExternalID != "1#fee" || fee.Amount.String() != "-50" {
		t.Errorf("fee = %s %s", fee.ExternalID, fee.Amount)
	}
}

func TestParsePagarMeSkipsWaitingFundsAndReportsRowErrors(t *testing.T) {
	body := `{
	  "data": [
	    {"id": "w", "status": "waiting_funds", "amount": 1000, "fee": 0, "created_at": "2026-12-01T10:00:00Z"},
	    {"status": "available", "amount": 1000, "fee": 0, "created_at": "2026-12-01T10:00:00Z"},
	    {"id": "bad_amount", "status": "available", "amount": "abc", "fee": 0, "created_at": "2026-12-01T10:00:00Z"},
	    {"id": "bad_fee", "status": "available", "amount": 1000, "fee": "abc", "created_at": "2026-12-01T10:00:00Z"},
	    {"id": "no_date", "status": "available", "amount": 1000, "fee": 0}
	  ],
	  "paging": {}
	}`

	page, err := ParsePagarMeOperations(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 4 {
		t.Fatalf("row errors = %d (%v), want missing id, amount, fee and date", len(page.RowErrs), page.RowErrs)
	}
	if page.PageSize != 5 {
		t.Fatalf("page size = %d, want 5", page.PageSize)
	}
	if len(page.Records) != 1 {
		t.Fatalf("records = %d, want only the gross of bad_fee", len(page.Records))
	}
	if page.Records[0].ExternalID != "bad_fee#gross" || page.Records[0].Amount.String() != "1000" {
		t.Fatalf("record = %s %s", page.Records[0].ExternalID, page.Records[0].Amount)
	}
	wantOps := map[string]bool{"w": true, "bad_amount": true, "bad_fee": true, "no_date": true}
	for _, id := range page.OperationIDs {
		delete(wantOps, id)
	}
	if len(wantOps) != 0 {
		t.Fatalf("missing operation ids in page: %v", wantOps)
	}
}

func TestParsePagarMeRescalesPrecision(t *testing.T) {
	body := `{"data":[{"id":1,"status":"available","amount":8990,"fee":107,"created_at":"2026-12-01T10:00:00Z"}],"paging":{}}`
	page, err := ParsePagarMeOperations(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Precision: 1000,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(page.Records))
	}
	if page.Records[0].Amount.String() != "89900" || page.Records[1].Amount.String() != "-1070" {
		t.Fatalf("amounts = %s/%s, want 89900/-1070 at precision 1000",
			page.Records[0].Amount, page.Records[1].Amount)
	}
}

func TestParsePagarMeDecodeErrors(t *testing.T) {
	for _, body := range []string{`{"data":`, ``, `null`} {
		_, err := ParsePagarMeOperations(strings.NewReader(body), ParseOptions{Precision: 100})
		if body == `null` {
			// null decodes to an empty envelope, no error.
			if err != nil {
				t.Fatalf("body %q: unexpected error %v", body, err)
			}
			continue
		}
		if !errors.Is(err, ErrNotANumber) {
			t.Fatalf("body %q: error = %v, want ErrNotANumber wrapper", body, err)
		}
	}
}

func pagarMePageBody(ids []string, status string) string {
	var b strings.Builder
	b.WriteString(`{"data":[`)
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%q,"status":%q,"type":"payable","amount":100,"fee":0,"created_at":"2026-12-01T10:00:00Z"}`,
			id, status)
	}
	b.WriteString(`],"paging":{}}`)
	return b.String()
}

func TestFetchPagarMePaginatesBothStatusesAndDedupes(t *testing.T) {
	var (
		requests []string
		auth     []string
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pagarMeOperationsPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("size") != "1000" {
			t.Errorf("size = %q", q.Get("size"))
		}
		if q.Get("created_since") != "2026-12-01T00:00:00Z" ||
			q.Get("created_until") != "2026-12-02T00:00:00Z" {
			t.Errorf("window missing in %s", r.URL.RawQuery)
		}
		status, page := q.Get("status"), q.Get("page")
		requests = append(requests, status+":"+page)
		auth = append(auth, r.Header.Get("Authorization"))

		switch {
		case status == "available" && page == "1":
			ids := make([]string, 0, pagarMePageSize)
			for i := 1; i <= pagarMePageSize; i++ {
				ids = append(ids, fmt.Sprintf("%d", i))
			}
			_, _ = w.Write([]byte(pagarMePageBody(ids, "available")))
		case status == "available" && page == "2":
			_, _ = w.Write([]byte(pagarMePageBody([]string{"1001"}, "available")))
		case status == "transferred" && page == "1":
			_, _ = w.Write([]byte(pagarMePageBody([]string{"500", "2000"}, "transferred")))
		default:
			t.Errorf("unexpected request %s page %s", status, page)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	provider := &HTTPProvider{PagarMeBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	records, rowErrs, err := provider.Fetch(context.Background(), pagarMeTestSource(), from, from.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 1002 {
		t.Fatalf("records = %d, want 1002 after deduping op 500", len(records))
	}
	count500 := 0
	foundNew := false
	for _, rec := range records {
		if rec.ExternalID == "500#gross" {
			count500++
		}
		if rec.ExternalID == "2000#gross" {
			foundNew = true
		}
	}
	if count500 != 1 {
		t.Fatalf("operation 500 appears %d time(s), want exactly once across statuses", count500)
	}
	if !foundNew {
		t.Fatalf("transferred operation 2000 missing")
	}
	wantRequests := []string{"available:1", "available:2", "transferred:1"}
	if strings.Join(requests, ",") != strings.Join(wantRequests, ",") {
		t.Fatalf("requests = %v, want %v", requests, wantRequests)
	}
	for i, got := range auth {
		if got != "Basic c2tfdGVzdF90b2tlbjo=" {
			t.Fatalf("request %d authorization = %q", i, got)
		}
	}
}

func TestFetchPagarMeRejectsCredentialsAndPlainHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	provider := &HTTPProvider{PagarMeBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, _, err := provider.Fetch(context.Background(), pagarMeTestSource(), from, from.Add(24*time.Hour))
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("error = %v, want ErrProviderRejected", err)
	}

	serverErr := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer serverErr.Close()
	unreachable := &HTTPProvider{PagarMeBaseURL: serverErr.URL, Client: serverErr.Client()}
	if _, _, err := unreachable.Fetch(context.Background(), pagarMeTestSource(), from, from.Add(24*time.Hour)); !errors.Is(err, ErrProviderUnreachable) {
		t.Fatalf("error = %v, want ErrProviderUnreachable on 5xx", err)
	}

	plain := &HTTPProvider{PagarMeBaseURL: "http://api.pagar.me", Client: srv.Client()}
	if _, _, err := plain.Fetch(context.Background(), pagarMeTestSource(), from, from.Add(24*time.Hour)); err == nil ||
		!strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("error = %v, want an HTTPS refusal", err)
	}
}

func TestConnectPagarMeUsesBasicAuthAndProbes(t *testing.T) {
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("sk_test_123:"))
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != pagarMeOperationsPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != expected {
			t.Errorf("authorization = %q, want %q", got, expected)
		}
		_, _ = w.Write([]byte(`{"data":[],"paging":{}}`))
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{PagarMeBaseURL: srv.URL, Client: srv.Client()}}

	src, notice, err := svc.ConnectPagarMe(context.Background(), "  sk_test_123\n", "", nil)
	if err != nil {
		t.Fatalf("ConnectPagarMe: %v", err)
	}
	if src.Kind != KindPagarMe || src.Currency != "BRL" || src.Precision != 100 {
		t.Fatalf("source = %+v, want pagarme BRL/100", src)
	}
	if src.Name != "Pagar.me" || !src.Active {
		t.Fatalf("name/active = %q/%v", src.Name, src.Active)
	}
	if got := src.Config.Headers["Authorization"]; got != expected {
		t.Fatalf("authorization = %q, want %q", got, expected)
	}
	if src.Config.URL != "" || src.Config.RecordsPath != "" || len(src.Config.FieldMap) != 0 {
		t.Fatalf("onboarding must not set connector-owned fields: %+v", src.Config)
	}
	if notice == nil {
		t.Fatal("onboarding did not return a first-pull notice")
	}
	if requests < 2 {
		t.Fatalf("requests = %d, want probe plus ingest", requests)
	}

	// A pasted Basic header is accepted without double encoding.
	encoded := base64.StdEncoding.EncodeToString([]byte("sk_test_123:"))
	store2 := NewMemoryStore()
	svc2 := &Service{Store: store2, HTTP: &HTTPProvider{PagarMeBaseURL: srv.URL, Client: srv.Client()}}
	for _, pasted := range []string{
		"Basic " + encoded,
		"basic " + encoded,
		"  Basic   " + encoded + " \n",
	} {
		src2, _, err := svc2.ConnectPagarMe(context.Background(), pasted, "", nil)
		if err != nil {
			t.Fatalf("pasted %q: %v", pasted, err)
		}
		if got := src2.Config.Headers["Authorization"]; got != expected {
			t.Fatalf("pasted %q stored %q, want %q", pasted, got, expected)
		}
	}
}

func TestConnectPagarMeRejectsBadKeyBeforeSaving(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{PagarMeBaseURL: srv.URL, Client: srv.Client()}}

	_, _, err := svc.ConnectPagarMe(context.Background(), "sk_bad", "", nil)
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("error = %v, want ErrProviderRejected", err)
	}
	sources, lerr := store.Sources(context.Background(), false, 0, 0)
	if lerr != nil {
		t.Fatalf("list: %v", lerr)
	}
	if len(sources) != 0 {
		t.Fatalf("a failed probe persisted %d source(s)", len(sources))
	}
}

func TestConnectPagarMeRejectsEmptyKey(t *testing.T) {
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"data":[],"paging":{}}`))
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{PagarMeBaseURL: srv.URL, Client: srv.Client()}}

	for _, key := range []string{"", "   ", "Basic", "Basic   "} {
		if _, _, err := svc.ConnectPagarMe(context.Background(), key, "", nil); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("key %q: error = %v, want ErrInvalidSource", key, err)
		}
	}
	if requests != 0 {
		t.Fatalf("an empty key reached the network (%d requests)", requests)
	}
}

func TestPagarMeSourceValidation(t *testing.T) {
	valid := pagarMeTestSource()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid source rejected: %v", err)
	}

	noAuth := pagarMeTestSource()
	noAuth.Config.Headers = map[string]string{}
	if err := noAuth.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for missing credential", err)
	}

	withURL := pagarMeTestSource()
	withURL.Config.URL = "https://example.test"
	if err := withURL.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for url", err)
	}

	withFieldMap := pagarMeTestSource()
	withFieldMap.Config.FieldMap = map[string]string{"amount": "amount"}
	if err := withFieldMap.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for field map", err)
	}
}
