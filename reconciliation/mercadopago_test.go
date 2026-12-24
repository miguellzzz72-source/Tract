package reconciliation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func mercadoPagoTestSource() *Source {
	return &Source{
		ID:        "src_mp",
		Name:      "Mercado Pago",
		Kind:      KindMercadoPago,
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Bearer tok_mp"},
			WindowDays: 1,
		},
	}
}

func TestMercadoPagoPaymentsURL(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	target := MercadoPagoPaymentsURLAt("https://api.mercadopago.com/", from, to, 50)
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Path != mercadoPagoPaymentsPath {
		t.Fatalf("path = %s", parsed.Path)
	}
	q := parsed.Query()
	want := map[string]string{
		"sort":       "date_created",
		"criteria":   "desc",
		"range":      "date_created",
		"limit":      "50",
		"offset":     "50",
		"begin_date": "2026-12-01T00:00:00.000Z",
		"end_date":   "2026-12-02T00:00:00.000Z",
	}
	for key, value := range want {
		if q.Get(key) != value {
			t.Errorf("query[%s] = %q, want %q", key, q.Get(key), value)
		}
	}
}

func TestParseMercadoPagoPayments(t *testing.T) {
	body := `{
	  "paging": {"total": 2},
	  "results": [
	    {
	      "id": 123,
	      "status": "approved",
	      "external_reference": "ORD-1",
	      "transaction_amount": 100.00,
	      "transaction_amount_refunded": 0,
	      "currency_id": "BRL",
	      "date_created": "2026-12-01T10:00:00.000-03:00",
	      "description": "Pedido",
	      "payment_type_id": "credit_card",
	      "payment_method_id": "visa",
	      "fee_details": [
	        {"type": "mercadopago_fee", "amount": 4.99, "fee_payer": "collector"},
	        {"type": "financing_fee", "amount": 7.00, "fee_payer": "payer"},
	        {"type": "extra_fee", "amount": 1.00}
	      ]
	    },
	    {
	      "id": "456",
	      "status": "pending",
	      "transaction_amount": 50,
	      "date_created": "2026-12-01T10:00:00Z"
	    }
	  ]
	}`

	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	if page.Total != 2 || page.PageSize != 2 {
		t.Fatalf("total/page size = %d/%d, want 2/2", page.Total, page.PageSize)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want gross and fee", len(page.Records))
	}
	gross, fee := page.Records[0], page.Records[1]
	if gross.ExternalID != "123#gross" || gross.Amount.String() != "10000" {
		t.Errorf("gross = %s %s, want 123#gross 10000", gross.ExternalID, gross.Amount)
	}
	if gross.Reference != "ORD-1" || gross.Currency != "BRL" {
		t.Errorf("gross reference/currency = %q/%q", gross.Reference, gross.Currency)
	}
	if got := gross.OccurredAt.UTC().Format(time.RFC3339); got != "2026-12-01T13:00:00Z" {
		t.Errorf("occurred at = %s", got)
	}
	if !strings.Contains(gross.Description, "Pedido") || !strings.Contains(gross.Description, "visa") {
		t.Errorf("description = %q", gross.Description)
	}
	// 4.99 + 1.00 (collector and unlabelled) are booked; the payer fee is not.
	if fee.ExternalID != "123#fee" || fee.Amount.String() != "-599" {
		t.Errorf("fee = %s %s, want 123#fee -599", fee.ExternalID, fee.Amount)
	}
}

func TestParseMercadoPagoSkipsNonSettledStatuses(t *testing.T) {
	statuses := []string{"pending", "in_process", "authorized", "rejected", "cancelled", "canceled", "in_mediation"}
	var rows []string
	for i, status := range statuses {
		rows = append(rows, `{"id":`+string(rune('1'+i))+`,"status":"`+status+
			`","transaction_amount":10,"date_created":"2026-12-01T10:00:00Z"}`)
	}
	rows = append(rows,
		`{"id":"empty","status":"","transaction_amount":10,"date_created":"2026-12-01T10:00:00Z"}`,
		`{"id":"unknown","status":"approved_weird","transaction_amount":20,"date_created":"2026-12-01T10:00:00Z"}`,
	)
	body := `{"paging":{"total":9},"results":[` + strings.Join(rows, ",") + `]}`

	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want only empty and unknown statuses", len(page.Records))
	}
	if page.Records[0].ExternalID != "empty#gross" || page.Records[1].ExternalID != "unknown#gross" {
		t.Fatalf("records = %s, %s", page.Records[0].ExternalID, page.Records[1].ExternalID)
	}
}

func TestParseMercadoPagoFeesAndRowErrors(t *testing.T) {
	body := `{
	  "paging": {"total": 4},
	  "results": [
	    {
	      "id": 1,
	      "status": "approved",
	      "transaction_amount": "10.00",
	      "date_created": "2026-12-01T10:00:00Z",
	      "fee_details": [{"amount": "abc", "fee_payer": "collector"}]
	    },
	    {
	      "id": 2,
	      "status": "approved",
	      "transaction_amount": "10.00",
	      "date_created": "2026-12-01T10:00:00Z",
	      "fee_details": [{"amount": 0, "fee_payer": "collector"}]
	    },
	    {
	      "id": 3,
	      "status": "approved",
	      "transaction_amount": "abc",
	      "date_created": "2026-12-01T10:00:00Z"
	    },
	    {
	      "id": 4,
	      "status": "approved",
	      "transaction_amount": "10.00"
	    }
	  ]
	}`

	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 3 {
		t.Fatalf("row errors = %d (%v), want fee, amount and date errors", len(page.RowErrs), page.RowErrs)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want gross for 1 and 2 only", len(page.Records))
	}
	if page.Records[0].ExternalID != "1#gross" || page.Records[1].ExternalID != "2#gross" {
		t.Fatalf("records = %s, %s", page.Records[0].ExternalID, page.Records[1].ExternalID)
	}
}

func TestParseMercadoPagoRefunds(t *testing.T) {
	body := `{
	  "paging": {"total": 1},
	  "results": [{
	    "id": 123,
	    "status": "approved",
	    "transaction_amount": 100.00,
	    "transaction_amount_refunded": 30.00,
	    "currency_id": "BRL",
	    "date_created": "2026-12-01T10:00:00Z",
	    "refunds": [
	      {"id": "rf_1", "amount": 10.00, "date_created": "2026-12-02T09:00:00Z", "status": "approved"},
	      {"id": "rf_2", "amount": 5.00, "date_created": "2026-12-02T10:00:00Z", "status": "rejected"},
	      {"amount": 2.50, "status": "approved"}
	    ]
	  }]
	}`

	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	// gross + rf_1 + index fallback + residual.
	if len(page.Records) != 4 {
		t.Fatalf("records = %d, want 4", len(page.Records))
	}
	want := []struct {
		id     string
		amount string
		at     string
	}{
		{"123#gross", "10000", "2026-12-01T10:00:00Z"},
		{"123#refund_rf_1", "-1000", "2026-12-02T09:00:00Z"},
		{"123#refund_2", "-250", "2026-12-01T10:00:00Z"},
		{"123#refund", "-1750", "2026-12-01T10:00:00Z"},
	}
	for i, w := range want {
		rec := page.Records[i]
		if rec.ExternalID != w.id || rec.Amount.String() != w.amount {
			t.Errorf("record[%d] = %s %s, want %s %s", i, rec.ExternalID, rec.Amount, w.id, w.amount)
		}
		if got := rec.OccurredAt.UTC().Format(time.RFC3339); got != w.at {
			t.Errorf("record[%d] at = %s, want %s", i, got, w.at)
		}
	}
}

func TestParseMercadoPagoRefundAggregateNotDuplicated(t *testing.T) {
	body := `{
	  "paging": {"total": 1},
	  "results": [{
	    "id": 9,
	    "status": "approved",
	    "transaction_amount": 100.00,
	    "transaction_amount_refunded": 10.00,
	    "date_created": "2026-12-01T10:00:00Z",
	    "refunds": [
	      {"id": "rf_9", "amount": 10.00, "status": "approved"},
	      {"id": "rf_10", "amount": 5.00, "status": "rejected"},
	      {"id": "rf_11", "amount": 5.00, "status": "in_process"},
	      {"id": "rf_12", "amount": 5.00, "status": "cancelled"}
	    ]
	  }]
	}`

	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("row errors: %v", page.RowErrs)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want gross and one refund without residual", len(page.Records))
	}
	if page.Records[1].ExternalID != "9#refund_rf_9" || page.Records[1].Amount.String() != "-1000" {
		t.Fatalf("refund = %s %s", page.Records[1].ExternalID, page.Records[1].Amount)
	}
}

func TestParseMercadoPagoUnknownRefundStatusIsARowError(t *testing.T) {
	body := `{"paging":{"total":1},"results":[{
	  "id": 5, "status": "approved", "transaction_amount": 10,
	  "date_created": "2026-12-01T10:00:00Z",
	  "refunds": [{"id": "rf_x", "amount": 1, "status": "weird"}]
	}]}`
	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "BRL",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 1 {
		t.Fatalf("row errors = %d, want 1", len(page.RowErrs))
	}
	if len(page.Records) != 1 || page.Records[0].ExternalID != "5#gross" {
		t.Fatalf("records = %d, want only gross", len(page.Records))
	}
}

func TestParseMercadoPagoDefaultsAndPrecision(t *testing.T) {
	body := `{"paging":{},"results":[{
	  "id": 7, "status": "approved", "transaction_amount": 10000,
	  "date_created": "2026-12-01T10:00:00Z"
	}]}`
	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID:  "src_mp",
		Currency:  "clp",
		Precision: 1,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if page.Total != 0 {
		t.Fatalf("total = %d, want 0 for absent paging total", page.Total)
	}
	if len(page.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(page.Records))
	}
	rec := page.Records[0]
	if rec.Amount.String() != "10000" {
		t.Fatalf("amount = %s, want 10000 pesos", rec.Amount)
	}
	if rec.Currency != "CLP" {
		t.Fatalf("currency = %q, want CLP fallback", rec.Currency)
	}
	if rec.Reference != "7" {
		t.Fatalf("reference = %q, want payment id fallback", rec.Reference)
	}
	if rec.Description != "Mercado Pago" {
		t.Fatalf("description = %q", rec.Description)
	}
}

func TestParseMercadoPagoDecodeError(t *testing.T) {
	_, err := ParseMercadoPagoPayments(strings.NewReader(`{"paging":`), ParseOptions{Precision: 100})
	if !errors.Is(err, ErrNotANumber) {
		t.Fatalf("error = %v, want ErrNotANumber wrapper", err)
	}
}

func TestFetchMercadoPagoPaginates(t *testing.T) {
	var offsets []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != mercadoPagoPaymentsPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok_mp" {
			t.Errorf("authorization = %q", got)
		}
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, r.URL.Query().Get("range")+":"+offset)
		if offset == "0" {
			_, _ = w.Write([]byte(`{"paging":{"total":2},"results":[
			  {"id":1,"status":"approved","transaction_amount":10,"date_created":"2026-12-01T10:00:00Z"}
			]}`))
			return
		}
		_, _ = w.Write([]byte(`{"paging":{"total":2},"results":[
		  {"id":2,"status":"approved","transaction_amount":20,"date_created":"2026-12-01T11:00:00Z"}
		]}`))
	}))
	defer srv.Close()

	provider := &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	records, rowErrs, err := provider.Fetch(context.Background(), mercadoPagoTestSource(), from, from.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if len(offsets) != 4 || offsets[0] != "date_created:0" || offsets[1] != "date_created:1" ||
		offsets[2] != "date_last_updated:0" || offsets[3] != "date_last_updated:1" {
		t.Fatalf("requests = %v, want both ranges paginated", offsets)
	}
}

func TestFetchMercadoPagoSplitsWindowAndDedupesBoundary(t *testing.T) {
	var windows []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("range") == mercadoPagoRangeUpdated {
			_, _ = w.Write([]byte(`{"paging":{"total":0},"results":[]}`))
			return
		}
		begin, end := q.Get("begin_date"), q.Get("end_date")
		windows = append(windows, begin+"|"+end+"|"+q.Get("offset"))
		payment1 := `{"id":1,"status":"approved","transaction_amount":10,"date_created":"2026-12-01T10:00:00Z"}`
		payment2 := `{"id":2,"status":"approved","transaction_amount":20,"date_created":"2026-12-02T10:00:00Z"}`
		switch {
		case begin == "2026-12-01T00:00:00.000Z" && end == "2026-12-03T00:00:00.000Z":
			_, _ = w.Write([]byte(`{"paging":{"total":10001},"results":[]}`))
		case begin == "2026-12-01T00:00:00.000Z":
			_, _ = w.Write([]byte(`{"paging":{"total":1},"results":[` + payment1 + `]}`))
		case begin == "2026-12-02T00:00:00.000Z":
			_, _ = w.Write([]byte(`{"paging":{"total":2},"results":[` + payment1 + `,` + payment2 + `]}`))
		default:
			t.Errorf("unexpected window %s..%s", begin, end)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	provider := &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(48 * time.Hour)
	records, rowErrs, err := provider.Fetch(context.Background(), mercadoPagoTestSource(), from, to)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2 deduped payments", len(records))
	}
	if records[0].ExternalID != "1#gross" || records[1].ExternalID != "2#gross" {
		t.Fatalf("records = %s, %s", records[0].ExternalID, records[1].ExternalID)
	}
	if len(windows) != 3 {
		t.Fatalf("requests = %d (%v), want split probe plus two halves", len(windows), windows)
	}
}

func TestFetchMercadoPagoRefusesUnsplittableWindow(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"paging":{"total":10001},"results":[]}`))
	}))
	defer srv.Close()

	provider := &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, _, err := provider.Fetch(context.Background(), mercadoPagoTestSource(), at, at)
	if !errors.Is(err, ErrTooManyRecords) {
		t.Fatalf("error = %v, want ErrTooManyRecords", err)
	}
}

func TestFetchMercadoPagoRejectsCredentialsAndPlainHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	provider := &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, _, err := provider.Fetch(context.Background(), mercadoPagoTestSource(), from, from.Add(24*time.Hour))
	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("error = %v, want ErrProviderRejected", err)
	}

	plain := &HTTPProvider{MercadoPagoBaseURL: "http://api.mercadopago.com", Client: srv.Client()}
	if _, _, err := plain.Fetch(context.Background(), mercadoPagoTestSource(), from, from.Add(24*time.Hour)); err == nil ||
		!strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("error = %v, want an HTTPS refusal", err)
	}
}

func TestConnectMercadoPagoProbesAndUsesCurrencyPrecision(t *testing.T) {
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != mercadoPagoPaymentsPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok_test" {
			t.Errorf("authorization = %q", got)
		}
		_, _ = w.Write([]byte(`{"paging":{"total":0},"results":[]}`))
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}}

	src, notice, err := svc.ConnectMercadoPago(context.Background(), "  Bearer tok_test\n", "", "CLP", nil)
	if err != nil {
		t.Fatalf("ConnectMercadoPago: %v", err)
	}
	if src.Kind != KindMercadoPago || src.Currency != "CLP" || src.Precision != 1 {
		t.Fatalf("source = %+v, want mercadopago CLP at precision 1", src)
	}
	if src.Name != "Mercado Pago" || !src.Active {
		t.Fatalf("name/active = %q/%v", src.Name, src.Active)
	}
	if got := src.Config.Headers["Authorization"]; got != "Bearer tok_test" {
		t.Fatalf("authorization = %q", got)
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
}

func TestConnectMercadoPagoDefaultsToBRL(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"paging":{"total":0},"results":[]}`))
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}}

	src, _, err := svc.ConnectMercadoPago(context.Background(), "tok_test", "", "", nil)
	if err != nil {
		t.Fatalf("ConnectMercadoPago: %v", err)
	}
	if src.Currency != "BRL" || src.Precision != 100 {
		t.Fatalf("currency/precision = %s/%d, want BRL/100", src.Currency, src.Precision)
	}
	if src.Name != "Mercado Pago" {
		t.Fatalf("name = %q", src.Name)
	}
}

func TestConnectMercadoPagoRejectsBadTokenBeforeSaving(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}}

	_, _, err := svc.ConnectMercadoPago(context.Background(), "tok_bad", "", "BRL", nil)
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

func TestConnectMercadoPagoRejectsEmptyToken(t *testing.T) {
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"paging":{"total":0},"results":[]}`))
	}))
	defer srv.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}}

	if _, _, err := svc.ConnectMercadoPago(context.Background(), "   ", "", "BRL", nil); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource", err)
	}
	if requests != 0 {
		t.Fatalf("an empty token reached the network (%d requests)", requests)
	}
}

func TestMercadoPagoSourceValidation(t *testing.T) {
	valid := mercadoPagoTestSource()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid source rejected: %v", err)
	}

	noAuth := mercadoPagoTestSource()
	noAuth.Config.Headers = map[string]string{}
	if err := noAuth.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for missing credential", err)
	}

	withURL := mercadoPagoTestSource()
	withURL.Config.URL = "https://example.test"
	if err := withURL.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for url", err)
	}

	withFieldMap := mercadoPagoTestSource()
	withFieldMap.Config.FieldMap = map[string]string{"amount": "amount"}
	if err := withFieldMap.Validate(); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("error = %v, want ErrInvalidSource for field map", err)
	}
}

func TestFetchMercadoPagoFindsRefundOfPaymentCreatedBeforeTheWindow(t *testing.T) {
	var ranges []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ranges = append(ranges, q.Get("range"))
		if q.Get("range") == mercadoPagoRangeUpdated {
			if q.Get("sort") != mercadoPagoRangeUpdated {
				t.Errorf("sort = %q, want %q", q.Get("sort"), mercadoPagoRangeUpdated)
			}
			_, _ = w.Write([]byte(`{"paging":{"total":1},"results":[{
			  "id": 77, "status": "approved", "transaction_amount": 100.00,
			  "transaction_amount_refunded": 40.00, "currency_id": "BRL",
			  "date_created": "2026-11-01T10:00:00Z", "date_last_updated": "2026-12-10T12:00:00Z",
			  "refunds": [{"id": "rf_77", "amount": 40.00, "date_created": "2026-12-10T12:00:00Z", "status": "approved"}]
			}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"paging":{"total":0},"results":[]}`))
	}))
	defer srv.Close()

	provider := &HTTPProvider{MercadoPagoBaseURL: srv.URL, Client: srv.Client()}
	from := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	records, rowErrs, err := provider.Fetch(context.Background(), mercadoPagoTestSource(), from, from.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(ranges) != 2 || ranges[0] != mercadoPagoRangeCreated || ranges[1] != mercadoPagoRangeUpdated {
		t.Fatalf("ranges = %v, want [date_created date_last_updated]", ranges)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want gross and refund", len(records))
	}
	refund := records[1]
	if refund.ExternalID != "77#refund_rf_77" || refund.Amount.String() != "-4000" {
		t.Fatalf("refund = %s %s", refund.ExternalID, refund.Amount)
	}
	if got := refund.OccurredAt.UTC().Format(time.RFC3339); got != "2026-12-10T12:00:00Z" {
		t.Fatalf("refund occurred_at = %s, want the refund date", got)
	}
}

func TestParseMercadoPagoSkipsAuthorizedRefundAndDatesResidualByLastUpdate(t *testing.T) {
	body := `{"paging":{"total":1},"results":[{
	  "id": 55, "status": "approved", "transaction_amount": 100.00,
	  "transaction_amount_refunded": 25.00,
	  "date_created": "2026-12-01T10:00:00Z", "date_last_updated": "2026-12-09T18:30:00Z",
	  "refunds": [{"id": "rf_auth", "amount": 25.00, "status": "authorized"}]
	}]}`
	page, err := ParseMercadoPagoPayments(strings.NewReader(body), ParseOptions{
		SourceID: "src_mp", Currency: "BRL", Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 0 {
		t.Fatalf("authorized refund must be skipped silently, got row errors: %v", page.RowErrs)
	}
	if len(page.Records) != 2 || page.Records[1].ExternalID != "55#refund" {
		t.Fatalf("records = %+v, want gross and residual refund", page.Records)
	}
	if got := page.Records[1].OccurredAt.UTC().Format(time.RFC3339); got != "2026-12-09T18:30:00Z" {
		t.Fatalf("residual occurred_at = %s, want date_last_updated", got)
	}
}
