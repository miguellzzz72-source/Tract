package reconciliation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParsePagarMeTransfers(t *testing.T) {
	body := `[
	  {
	    "object": "transfer",
	    "id": 65485,
	    "amount": 10000,
	    "type": "ted",
	    "status": "transferred",
	    "fee": 367,
	    "funding_date": "2026-12-01T10:00:00Z",
	    "transaction_id": null,
	    "date_created": "2026-12-01T09:00:00Z"
	  },
	  {
	    "object": "transfer",
	    "id": 65486,
	    "amount": 5000,
	    "type": "pix",
	    "status": "pending_transfer",
	    "fee": 0,
	    "date_created": "2026-12-01T09:05:00Z"
	  },
	  {
	    "object": "transfer",
	    "id": 65487,
	    "amount": 7000,
	    "type": "ted",
	    "status": "transferred",
	    "fee": 0,
	    "date_created": "2026-12-01T09:10:00Z"
	  },
	  {"amount": 100, "status": "transferred", "date_created": "2026-12-01T09:10:00Z"},
	  {"id": "bad_amount", "amount": "abc", "status": "transferred", "date_created": "2026-12-01T09:10:00Z"},
	  {"id": "no_date", "amount": 100, "status": "transferred"}
	]`

	page, err := ParsePagarMeTransfers(strings.NewReader(body), ParseOptions{
		SourceID:  "src_pagarme",
		Precision: 100,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(page.RowErrs) != 3 {
		t.Fatalf("row errors = %d (%v), want missing id, amount and date", len(page.RowErrs), page.RowErrs)
	}
	if page.PageSize != 6 {
		t.Fatalf("page size = %d, want 6", page.PageSize)
	}
	if len(page.Records) != 3 {
		t.Fatalf("records = %d, want transfer 65485 gross+fee and 65487 gross", len(page.Records))
	}
	gross, fee, fallback := page.Records[0], page.Records[1], page.Records[2]
	if gross.ExternalID != "transfer:65485#gross" || gross.Amount.String() != "-10000" {
		t.Errorf("gross = %s %s, want transfer:65485#gross -10000", gross.ExternalID, gross.Amount)
	}
	if gross.Reference != "65485" || gross.Description != "transfer · ted" {
		t.Errorf("gross reference/description = %q/%q", gross.Reference, gross.Description)
	}
	if got := gross.OccurredAt.UTC().Format(time.RFC3339); got != "2026-12-01T10:00:00Z" {
		t.Errorf("gross at = %s, want funding_date", got)
	}
	if fee.ExternalID != "transfer:65485#fee" || fee.Amount.String() != "-367" || !strings.Contains(fee.Description, "fee") {
		t.Errorf("fee = %s %s %q", fee.ExternalID, fee.Amount, fee.Description)
	}
	if fallback.ExternalID != "transfer:65487#gross" || fallback.Amount.String() != "-7000" || fallback.Description != "transfer · ted" {
		t.Errorf("fallback = %s %s %q", fallback.ExternalID, fallback.Amount, fallback.Description)
	}
	if got := fallback.OccurredAt.UTC().Format(time.RFC3339); got != "2026-12-01T09:10:00Z" {
		t.Errorf("fallback at = %s, want date_created", got)
	}
}

func TestFetchPagarMePaginatesPayablesAndTransfers(t *testing.T) {
	var requests []string
	var auth []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		q := r.URL.Query()
		switch r.URL.Path {
		case pagarMePayablesPath:
			if q.Get("size") != "1000" || q.Get("status") != "paid" {
				t.Errorf("payables query = %s", r.URL.RawQuery)
			}
			if q.Get("payment_date_since") != "2026-12-01" || q.Get("payment_date_until") != "2026-12-01" {
				t.Errorf("payables window = %s", r.URL.RawQuery)
			}
			cursor := q.Get("forward_cursor")
			requests = append(requests, "payables:"+cursor)
			switch cursor {
			case "":
				_, _ = w.Write([]byte(`{"data":[
				  {"id":"p1","status":"paid","amount":1000,"fee":0,"charge_id":"ch1","payment_date":"2026-12-01T10:00:00Z"},
				  {"id":"p2","status":"paid","amount":2000,"fee":0,"charge_id":"ch2","payment_date":"2026-12-02T03:00:00Z"}
				],"paging":{"forward_cursor":"pc2"}}`))
			case "pc2":
				_, _ = w.Write([]byte(`{"data":[
				  {"id":"p1","status":"paid","amount":1000,"fee":0,"charge_id":"ch1","payment_date":"2026-12-01T10:00:00Z"},
				  {"id":"p3","status":"paid","amount":3000,"fee":100,"charge_id":"ch3","payment_date":"2026-12-01T12:00:00Z"}
				],"paging":{}}`))
			default:
				t.Errorf("unexpected payables cursor %q", cursor)
				w.WriteHeader(http.StatusBadRequest)
			}
		case pagarMeTransfersPath:
			if q.Get("count") != "1000" || q.Get("status") != "transferred" {
				t.Errorf("transfers query = %s", r.URL.RawQuery)
			}
			cursor := q.Get("cursor")
			requests = append(requests, "transfers:"+cursor)
			switch cursor {
			case "":
				w.Header().Set("x-cursor-nextpage", "tc2")
				_, _ = w.Write([]byte(`[
				  {"id":65585,"amount":5000,"type":"pix","status":"transferred","fee":0,"funding_date":"2026-12-01T09:00:00Z","date_created":"2026-12-01T08:00:00Z"},
				  {"id":65586,"amount":7000,"type":"ted","status":"transferred","fee":0,"funding_date":"2026-11-30T09:00:00Z","date_created":"2026-11-30T08:00:00Z"}
				]`))
			case "tc2":
				_, _ = w.Write([]byte(`[
				  {"id":65587,"amount":3000,"type":"ted","status":"transferred","fee":200,"funding_date":"2026-12-01T13:00:00Z","date_created":"2026-12-01T12:00:00Z"},
				  {"id":65585,"amount":5000,"type":"pix","status":"transferred","fee":0,"funding_date":"2026-12-01T09:00:00Z","date_created":"2026-12-01T08:00:00Z"}
				]`))
			default:
				t.Errorf("unexpected transfers cursor %q", cursor)
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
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
	// payables: p1 gross, p3 gross + fee (p2 outside window, p1 duplicate)
	// transfers: 65585 gross, 65587 gross + fee (65586 outside window, 65585 duplicate)
	if len(records) != 6 {
		t.Fatalf("records = %d, want 6", len(records))
	}
	gotIDs := map[string]int{}
	for _, rec := range records {
		gotIDs[rec.ExternalID]++
	}
	for _, id := range []string{
		"payable:p1#gross", "payable:p3#gross", "payable:p3#fee",
		"transfer:65585#gross", "transfer:65587#gross", "transfer:65587#fee",
	} {
		if gotIDs[id] != 1 {
			t.Errorf("%s appears %d time(s), want once", id, gotIDs[id])
		}
	}
	wantRequests := []string{"payables:", "payables:pc2", "transfers:", "transfers:tc2"}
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
