package reconciliation

import (
	"context"
	"encoding/base64"
	"errors"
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

func TestPagarMeURLs(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)

	parsed, err := url.Parse(PagarMePayablesURLAt("https://api.pagar.me/", "paid", from, to, ""))
	if err != nil {
		t.Fatalf("parse payables: %v", err)
	}
	if parsed.Path != pagarMePayablesPath {
		t.Fatalf("payables path = %s", parsed.Path)
	}
	q := parsed.Query()
	for key, want := range map[string]string{
		"size":               "1000",
		"status":             "paid",
		"payment_date_since": "2026-12-01",
		"payment_date_until": "2026-12-01",
	} {
		if q.Get(key) != want {
			t.Errorf("payables query[%s] = %q, want %q", key, q.Get(key), want)
		}
	}
	if q.Get("forward_cursor") != "" {
		t.Errorf("first payables page must not send forward_cursor: %s", parsed.RawQuery)
	}
	withCursor, _ := url.Parse(PagarMePayablesURLAt("https://api.pagar.me", "paid", from, to.Add(24*time.Hour), "pc2"))
	if got := withCursor.Query(); got.Get("forward_cursor") != "pc2" || got.Get("payment_date_until") != "2026-12-02" {
		t.Errorf("payables cursor window query = %s", withCursor.RawQuery)
	}

	transfers, err := url.Parse(PagarMeTransfersURLAt("https://api.pagar.me/", "transferred", "tc2"))
	if err != nil {
		t.Fatalf("parse transfers: %v", err)
	}
	if transfers.Path != pagarMeTransfersPath {
		t.Fatalf("transfers path = %s", transfers.Path)
	}
	tq := transfers.Query()
	if tq.Get("count") != "1000" || tq.Get("status") != "transferred" || tq.Get("cursor") != "tc2" {
		t.Errorf("transfers query = %s", transfers.RawQuery)
	}
}

func TestParsePagarMePayables(t *testing.T) {
	body := `{
	  "data": [
	    {
	      "id": "2155314409",
	      "status": "paid",
	      "amount": -8990,
	      "fee": 0,
	      "type": "refund",
	      "originator_model": "refund",
	      "originator_model_id": "rf_1",
	      "payment_method": "pix",
	      "payment_date": "2026-06-27T20:59:20Z"
	    },
	    {
	      "id": "2155314405",
	      "status": "paid",
	      "amount": 8990,
	      "fee": 107,
	      "anticipation_fee": 10,
	      "fraud_coverage_fee": 5,
	      "installment": 1,
	      "charge_id": "ch_1",
	      "settlement_id": "sett_1",
	      "type": "credit",
	      "payment_method": "pix",
	      "payment_date": "2026-06-27T20:57:26Z"
	    },
	    {"id": "waiting", "status": "waiting_funds", "amount": 1000, "fee": 10, "payment_date": "2026-06-27T20:57:26Z"},
	    {"id": "prepaid", "status": "prepaid", "amount": 1000, "fee": 10, "payment_date": "2026-06-27T20:57:26Z"}
	  ],
	  "paging": {"forward_cursor": "next-page"}
	}`

	page, err := ParsePagarMePayables(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	if page.PageSize != 4 || page.Cursor != "next-page" {
		t.Fatalf("page size/cursor = %d/%q", page.PageSize, page.Cursor)
	}
	if len(page.Records) != 3 {
		t.Fatalf("records = %d, want refund, credit and summed fee", len(page.Records))
	}

	refund := page.Records[0]
	if refund.ExternalID != "payable:2155314409#gross" || refund.Amount.String() != "-8990" {
		t.Errorf("refund = %s %s, want payable:2155314409#gross -8990", refund.ExternalID, refund.Amount)
	}
	if refund.Reference != "rf_1" || refund.Currency != "BRL" {
		t.Errorf("refund reference/currency = %q/%q", refund.Reference, refund.Currency)
	}
	if refund.Description != "payable · refund · pix" {
		t.Errorf("refund description = %q", refund.Description)
	}
	if got := refund.OccurredAt.UTC().Format(time.RFC3339); got != "2026-06-27T20:59:20Z" {
		t.Errorf("refund at = %s", got)
	}

	gross := page.Records[1]
	if gross.ExternalID != "payable:2155314405#gross" || gross.Amount.String() != "8990" {
		t.Errorf("gross = %s %s, want payable:2155314405#gross 8990", gross.ExternalID, gross.Amount)
	}
	if gross.Reference != "ch_1" {
		t.Errorf("gross reference = %q, want charge id", gross.Reference)
	}
	if gross.Description != "payable · credit · pix" {
		t.Errorf("gross description = %q", gross.Description)
	}

	fee := page.Records[2]
	if fee.ExternalID != "payable:2155314405#fee" || fee.Amount.String() != "-122" {
		t.Errorf("fee = %s %s, want -122 (107 + 10 + 5 negated)", fee.ExternalID, fee.Amount)
	}
	if !strings.Contains(fee.Description, "fee") || fee.Reference != gross.Reference {
		t.Errorf("fee description/reference = %q/%q", fee.Description, fee.Reference)
	}
}

func TestParsePagarMePayablesBareArrayAndFallbacks(t *testing.T) {
	body := `[
	  {
	    "id": 1,
	    "status": "paid",
	    "amount": 1000,
	    "fee": 50,
	    "date_created": "2026-12-01T10:00:00Z"
	  },
	  {
	    "id": 2,
	    "status": "paid",
	    "amount": 2000,
	    "transaction_id": "tx_2",
	    "created_at": "2026-12-01T11:00:00Z"
	  }
	]`

	page, err := ParsePagarMePayables(strings.NewReader(body), ParseOptions{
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
	if page.Cursor != "" || page.PageSize != 2 {
		t.Fatalf("cursor/page size = %q/%d", page.Cursor, page.PageSize)
	}
	if len(page.Records) != 3 {
		t.Fatalf("records = %d, want gross+fee and gross", len(page.Records))
	}
	gross, fee, second := page.Records[0], page.Records[1], page.Records[2]
	if gross.ExternalID != "payable:1#gross" || gross.Amount.String() != "1000" {
		t.Errorf("gross = %s %s", gross.ExternalID, gross.Amount)
	}
	if gross.Reference != "1" || gross.Currency != "BRL" {
		t.Errorf("gross reference/currency = %q/%q", gross.Reference, gross.Currency)
	}
	if gross.Description != "payable" {
		t.Errorf("gross description = %q", gross.Description)
	}
	if fee.ExternalID != "payable:1#fee" || fee.Amount.String() != "-50" {
		t.Errorf("fee = %s %s", fee.ExternalID, fee.Amount)
	}
	if second.Reference != "tx_2" || second.Amount.String() != "2000" {
		t.Errorf("second reference/amount = %q/%s", second.Reference, second.Amount)
	}
}

func TestParsePagarMePayablesSkipsUnsettledAndReportsRowErrors(t *testing.T) {
	body := `{
	  "data": [
	    {"id": "w", "status": "waiting_funds", "amount": 1000, "fee": 0, "payment_date": "2026-12-01T10:00:00Z"},
	    {"status": "paid", "amount": 1000, "fee": 0, "payment_date": "2026-12-01T10:00:00Z"},
	    {"id": "bad_amount", "status": "paid", "amount": "abc", "fee": 0, "payment_date": "2026-12-01T10:00:00Z"},
	    {"id": "bad_fee", "status": "paid", "amount": 1000, "fee": "abc", "payment_date": "2026-12-01T10:00:00Z"},
	    {"id": "no_date", "status": "paid", "amount": 1000, "fee": 0},
	    {"id": "ok", "status": "paid", "amount": 1500, "payment_date": "2026-12-01T10:00:00Z"}
	  ],
	  "paging": {}
	}`

	page, err := ParsePagarMePayables(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 4 {
		t.Fatalf("row errors = %d (%v), want missing id, amount, fee and date", len(page.RowErrs), page.RowErrs)
	}
	if page.PageSize != 6 {
		t.Fatalf("page size = %d, want 6", page.PageSize)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want gross of bad_fee and ok", len(page.Records))
	}
	if page.Records[0].ExternalID != "payable:bad_fee#gross" || page.Records[0].Amount.String() != "1000" {
		t.Fatalf("record = %s %s", page.Records[0].ExternalID, page.Records[0].Amount)
	}
	if page.Records[1].ExternalID != "payable:ok#gross" {
		t.Fatalf("second record = %s", page.Records[1].ExternalID)
	}
}

func TestParsePagarMePayablesRescalesPrecision(t *testing.T) {
	body := `{"data":[{"id":1,"status":"paid","amount":8990,"fee":107,"payment_date":"2026-12-01T10:00:00Z"}],"paging":{}}`
	page, err := ParsePagarMePayables(strings.NewReader(body), ParseOptions{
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
		_, err := ParsePagarMePayables(strings.NewReader(body), ParseOptions{Precision: 100})
		if body == `null` {
			if err != nil {
				t.Fatalf("payables body %q: unexpected error %v", body, err)
			}
			continue
		}
		if !errors.Is(err, ErrNotANumber) {
			t.Fatalf("payables body %q: error = %v, want ErrNotANumber wrapper", body, err)
		}
	}
	for _, body := range []string{`[{"id":`, ``, `null`} {
		_, err := ParsePagarMeTransfers(strings.NewReader(body), ParseOptions{Precision: 100})
		if body == `null` {
			if err != nil {
				t.Fatalf("transfers body %q: unexpected error %v", body, err)
			}
			continue
		}
		if !errors.Is(err, ErrNotANumber) {
			t.Fatalf("transfers body %q: error = %v, want ErrNotANumber wrapper", body, err)
		}
	}
}

func TestConnectPagarMeUsesBasicAuthAndProbes(t *testing.T) {
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("sk_test_123:"))
	seenPaths := map[string]int{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// What is still open is asked for too, and is not the statement.
		if r.URL.Query().Get("status") != "waiting_funds" {
			seenPaths[r.URL.Path]++
		}
		if got := r.Header.Get("Authorization"); got != expected {
			t.Errorf("authorization = %q, want %q", got, expected)
		}
		switch r.URL.Path {
		case pagarMePayablesPath:
			_, _ = w.Write([]byte(`{"data":[],"paging":{}}`))
		case pagarMeTransfersPath:
			_, _ = w.Write([]byte(`[]`))
		case pagarMeChargesPath:
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			t.Errorf("path = %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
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
	// Probe and ingest each read both endpoints.
	if seenPaths[pagarMePayablesPath] != 2 || seenPaths[pagarMeTransfersPath] != 2 {
		t.Fatalf("requests = %v, want two payables and two transfers (probe + ingest)", seenPaths)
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
