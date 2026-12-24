package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// abacatePayFixture is the response shape published in AbacatePay's own
// documentation for GET /v2/bank-statement/list, including the two things that
// make a field map impossible: the amount is integer centavos and the direction
// lives in balanceEffect.
const abacatePayFixture = `{
  "data": [
    {
      "id": "tran_abc123xyz",
      "movements": [
        {"amount": 10000, "kind": "DEPOSIT", "method": "PIX",
         "description": "Pagamento PIX", "category": "transaction",
         "balanceEffect": "credit"},
        {"amount": 199, "kind": "FEE", "method": "PIX",
         "description": "Taxa da plataforma", "category": "fee",
         "balanceEffect": "debit"}
      ],
      "currency": "BRL",
      "createdAt": "2026-09-29T14:32:10.000Z",
      "checkoutId": "bill_abc123xyz",
      "paymentIntentId": "char_abc123xyz",
      "referenceId": null,
      "customer": {"publicId": "cust_abc123xyz", "name": "Maria Silva"}
    }
  ],
  "success": true,
  "error": null,
  "pagination": {"hasMore": true, "next": "tran_proximo", "before": ""}
}`

// abacatePaySource is a connector source with a credential.
func abacatePaySource() *Source {
	return &Source{
		ID:        "src_abacate",
		Name:      "AbacatePay",
		Kind:      KindAbacatePay,
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
		Config: SourceConfig{
			Headers: map[string]string{"Authorization": "Bearer abc_dev_123"},
		},
	}
}

// TestParseAbacatePaySplitsMovements is the property that makes the connector
// worth having. The statement lists the payment and the fee as two lines moving
// the balance in opposite directions; collapsing them into a net 98.01 would make
// every transaction with a fee an amount mismatch against a correct ledger.
func TestParseAbacatePaySplitsMovements(t *testing.T) {
	records, rowErrs, next, err := ParseAbacatePayStatement(
		strings.NewReader(abacatePayFixture),
		ParseOptions{SourceID: "src_abacate", IngestID: "ing_1", Precision: 100},
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want one per movement", len(records))
	}

	// The deposit is a credit of 100.00.
	if got := FormatAmount(records[0].Amount, 100); got != "100.00" {
		t.Fatalf("deposit = %s, want 100.00 (the API counts centavos)", got)
	}
	// The fee is a debit of 1.99, not a credit.
	if got := FormatAmount(records[1].Amount, 100); got != "-1.99" {
		t.Fatalf("fee = %s, want -1.99 (balanceEffect debit)", got)
	}

	// Identity is stable and unique per movement, so a re-ingest is a no-op.
	if records[0].ExternalID == records[1].ExternalID {
		t.Fatalf("two movements share external id %q", records[0].ExternalID)
	}
	if records[0].ExternalID != "tran_abc123xyz#0" {
		t.Fatalf("external id = %q, want the transaction id plus the movement index",
			records[0].ExternalID)
	}

	// The reference is what a ledger entry would carry, so checkoutId is the
	// fallback when referenceId is null.
	if records[0].Reference != "bill_abc123xyz" {
		t.Fatalf("reference = %q, want the checkout id", records[0].Reference)
	}
	if !records[0].OccurredAt.Equal(time.Date(2026, 9, 29, 14, 32, 10, 0, time.UTC)) {
		t.Fatalf("occurred at = %s", records[0].OccurredAt)
	}
	if !strings.Contains(records[0].Description, "Pagamento PIX") {
		t.Fatalf("description = %q, want the provider's own words", records[0].Description)
	}

	// The cursor is handed back so the caller can ask for the next page.
	if next != "tran_proximo" {
		t.Fatalf("next = %q, want the pagination cursor", next)
	}
}

// TestParseAbacatePayRejectsUnknownBalanceEffect covers the refusal that matters:
// no default direction. Reading a fee as a deposit is wrong in both directions at
// once.
func TestParseAbacatePayRejectsUnknownBalanceEffect(t *testing.T) {
	body := `{"data":[{"id":"tran_x","currency":"BRL","createdAt":"2026-09-29T14:32:10Z",
		"movements":[{"amount":100,"balanceEffect":"talvez"}]}],"success":true}`

	records, rowErrs, _, err := ParseAbacatePayStatement(strings.NewReader(body),
		ParseOptions{Precision: 100})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("records = %d, want the movement rejected", len(records))
	}
	if len(rowErrs) != 1 || !errors.Is(rowErrs[0], ErrAmountSign) {
		t.Fatalf("row errors = %v, want one ErrAmountSign", rowErrs)
	}
}

// TestParseAbacatePayConvertsPrecision checks the conversion path: the API counts
// centavos, and a source configured at another precision must be converted rather
// than multiplied twice.
func TestParseAbacatePayConvertsPrecision(t *testing.T) {
	body := `{"data":[{"id":"tran_x","currency":"BRL","createdAt":"2026-09-29T14:32:10Z",
		"movements":[{"amount":10000,"balanceEffect":"credit"}]}],"success":true}`

	records, rowErrs, _, err := ParseAbacatePayStatement(strings.NewReader(body),
		ParseOptions{Precision: 1000})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	// 10000 centavos is 100.00, which at precision 1000 is 100000.
	if got := FormatAmount(records[0].Amount, 1000); got != "100.000" {
		t.Fatalf("amount = %s, want 100.000 at precision 1000", got)
	}
	if records[0].Precision != 1000 {
		t.Fatalf("precision = %d, want the source's", records[0].Precision)
	}
}

// TestParseAbacatePayRefusesUnrepresentablePrecision checks the other side: a
// precision that cannot hold centavos gets a row error, not a rounded number.
func TestParseAbacatePayRefusesUnrepresentablePrecision(t *testing.T) {
	body := `{"data":[{"id":"tran_x","currency":"BRL","createdAt":"2026-09-29T14:32:10Z",
		"movements":[{"amount":199,"balanceEffect":"credit"}]}],"success":true}`

	// 199 centavos is 1.99, which precision 10 cannot express.
	_, rowErrs, _, err := ParseAbacatePayStatement(strings.NewReader(body),
		ParseOptions{Precision: 10})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rowErrs) != 1 || !errors.Is(rowErrs[0], ErrAmountPrecision) {
		t.Fatalf("row errors = %v, want one ErrAmountPrecision", rowErrs)
	}
}

// TestParseAbacatePayReportsProviderError checks the envelope: a 200 with
// success:false is a failure, and treating it as an empty statement would report
// "no movement today" for an expired token.
func TestParseAbacatePayReportsProviderError(t *testing.T) {
	body := `{"data":[],"success":false,"error":"Token de autenticação inválido ou ausente."}`

	_, _, _, err := ParseAbacatePayStatement(strings.NewReader(body), ParseOptions{Precision: 100})
	if err == nil {
		t.Fatalf("a provider error was read as an empty statement")
	}
	if !strings.Contains(err.Error(), "Token") {
		t.Fatalf("err = %v, want the provider's own message", err)
	}
}

// TestAbacatePayStatementURLUsesTheProvidersZone is the timezone trap. The API
// interprets startDate and endDate in America/Sao_Paulo, so a window built in UTC
// asks for a different set of transactions than the operator meant.
func TestAbacatePayStatementURLUsesTheProvidersZone(t *testing.T) {
	// 01:00 UTC on the 30th is 22:00 on the 29th in São Paulo.
	from := time.Date(2026, 9, 30, 1, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 1, 1, 0, 0, 0, time.UTC)

	got := AbacatePayStatementURL(from, to, "")

	if !strings.Contains(got, "startDate=2026-09-29") {
		t.Fatalf("url = %s, want startDate in the provider's zone", got)
	}
	if !strings.Contains(got, "endDate=2026-09-30") {
		t.Fatalf("url = %s, want endDate in the provider's zone", got)
	}
	if !strings.HasPrefix(got, "https://api.abacatepay.com/v2/bank-statement/list?") {
		t.Fatalf("url = %s, want the documented endpoint", got)
	}
	if !strings.Contains(got, "limit=100") {
		t.Fatalf("url = %s, want the documented page limit", got)
	}
}

// TestAbacatePayStatementURLCarriesCursor checks the pagination parameter name.
func TestAbacatePayStatementURLCarriesCursor(t *testing.T) {
	got := AbacatePayStatementURL(time.Time{}, time.Time{}, "tran_proximo")
	if !strings.Contains(got, "after=tran_proximo") {
		t.Fatalf("url = %s, want the cursor as after=", got)
	}
	// An empty window is not sent as an empty string, which the provider would
	// reject; the filter is simply omitted.
	if strings.Contains(got, "startDate=") || strings.Contains(got, "endDate=") {
		t.Fatalf("url = %s, an absent window must not be sent", got)
	}
}

// TestAbacatePaySourceValidation pins what the connector requires and what it
// refuses, because both are about fields that would silently do nothing.
func TestAbacatePaySourceValidation(t *testing.T) {
	base := abacatePaySource()
	if err := base.Validate(); err != nil {
		t.Fatalf("a source with a token must validate: %v", err)
	}

	t.Run("sem credencial", func(t *testing.T) {
		s := abacatePaySource()
		s.Config.Headers = nil
		if err := s.Validate(); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("err = %v, want ErrInvalidSource", err)
		}
	})

	t.Run("credencial vazia", func(t *testing.T) {
		s := abacatePaySource()
		s.Config.Headers = map[string]string{"Authorization": "   "}
		if err := s.Validate(); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("err = %v, want ErrInvalidSource", err)
		}
	})

	t.Run("url manual", func(t *testing.T) {
		s := abacatePaySource()
		s.Config.URL = "https://outro.lugar/x"
		err := s.Validate()
		if !errors.Is(err, ErrInvalidSource) || !strings.Contains(err.Error(), "url") {
			t.Fatalf("err = %v, want a refusal that names the field", err)
		}
	})

	t.Run("field map manual", func(t *testing.T) {
		s := abacatePaySource()
		s.Config.FieldMap = map[string]string{"amount": "valor"}
		if err := s.Validate(); !errors.Is(err, ErrInvalidSource) {
			t.Fatalf("err = %v, want ErrInvalidSource", err)
		}
	})
}

// TestWindowDays covers the pull window, including the bound that keeps one
// request from becoming an unbounded crawl.
func TestWindowDays(t *testing.T) {
	for _, tc := range []struct{ configured, want int }{
		{0, 1}, {-5, 1}, {1, 1}, {7, 7}, {90, 90}, {365, 90},
	} {
		if got := windowDays(tc.configured); got != tc.want {
			t.Fatalf("windowDays(%d) = %d, want %d", tc.configured, got, tc.want)
		}
	}
}

// TestFetchAbacatePayFollowsPagination is the defect this guards against: the API
// returns at most 100 transactions per page, so a connector that reads one page
// silently drops the rest of a busy day — and "40 lines" is indistinguishable from
// "100 lines and 60 lost".
func TestFetchAbacatePayFollowsPagination(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.RawQuery)
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"sem token"}`))
			return
		}
		if r.URL.Query().Get("after") == "" {
			_, _ = fmt.Fprint(w, `{"data":[{"id":"tran_1","currency":"BRL",
				"createdAt":"2026-09-29T14:32:10Z","movements":[
				{"amount":10000,"balanceEffect":"credit"}]}],"success":true,
				"pagination":{"hasMore":true,"next":"cursor_2"}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":[{"id":"tran_2","currency":"BRL",
			"createdAt":"2026-09-29T15:00:00Z","movements":[
			{"amount":500,"balanceEffect":"credit"}]}],"success":true,
			"pagination":{"hasMore":false,"next":null}}`)
	}))
	defer srv.Close()

	provider := &HTTPProvider{
		Client: &http.Client{
			// The connector builds its own URL from the documented host, so the
			// test redirects the request to the stub server without touching the
			// connector's own logic.
			Transport: rewriteHost{srv.URL},
		},
	}

	src := abacatePaySource()
	records, rowErrs, err := provider.fetchAbacatePay(context.Background(), src,
		time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 29, 23, 59, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want both pages", len(records))
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want two pages: %v", len(calls), calls)
	}
	if !strings.Contains(calls[1], "after=cursor_2") {
		t.Fatalf("second call = %q, want the cursor", calls[1])
	}

	// Both amounts are in the same unit: 100.00 and 5.00.
	if got := FormatAmount(records[0].Amount, 100); got != "100.00" {
		t.Fatalf("first = %s", got)
	}
	if got := FormatAmount(records[1].Amount, 100); got != "5.00" {
		t.Fatalf("second = %s", got)
	}
}

// TestFetchAbacatePayReportsRejectedCredential checks that a 401 is reported as a
// credential problem. "unexpected status 401" sends an operator looking at the
// network instead of at the token.
func TestFetchAbacatePayReportsRejectedCredential(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Token de autenticação inválido ou ausente."}`))
	}))
	defer srv.Close()

	provider := &HTTPProvider{Client: &http.Client{Transport: rewriteHost{srv.URL}}}
	_, _, err := provider.fetchAbacatePay(context.Background(), abacatePaySource(),
		time.Now().AddDate(0, 0, -1), time.Now())

	if !errors.Is(err, ErrProviderRejected) {
		t.Fatalf("err = %v, want ErrProviderRejected", err)
	}
}

// TestFetchAbacatePayStopsOnRepeatingCursor guards against a provider bug turning
// one ingest into an infinite loop.
func TestFetchAbacatePayStopsOnRepeatingCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"data":[],"success":true,
			"pagination":{"hasMore":true,"next":"mesmo_cursor"}}`)
	}))
	defer srv.Close()

	provider := &HTTPProvider{Client: &http.Client{Transport: rewriteHost{srv.URL}}}
	_, _, err := provider.fetchAbacatePay(context.Background(), abacatePaySource(),
		time.Now().AddDate(0, 0, -1), time.Now())

	if err != nil {
		t.Fatalf("a repeating cursor must end the loop, not fail: %v", err)
	}
}

// rewriteHost sends every request to the stub server, leaving the connector's URL
// building untouched: the host is swapped, the path and query are not.
type rewriteHost struct{ base string }

func (r rewriteHost) RoundTrip(req *http.Request) (*http.Response, error) {
	base, err := url.Parse(r.base)
	if err != nil {
		return nil, err
	}
	target := *req
	u := *req.URL
	u.Scheme = base.Scheme
	u.Host = base.Host
	target.URL = &u
	target.Host = base.Host
	return http.DefaultTransport.RoundTrip(&target)
}

// TestAbacatePayAmountsAreNeverFloats is a last guard on the unit: the whole point
// of the connector is that 10000 cents becomes 100.00 exactly, and a float would
// make that true only by luck.
func TestAbacatePayAmountsAreNeverFloats(t *testing.T) {
	amount, err := abacatePaySignedAmount("123456789", "credit", 100)
	if err != nil {
		t.Fatalf("amount: %v", err)
	}
	if got := FormatAmount(amount, 100); got != "1234567.89" {
		t.Fatalf("amount = %s, want 1234567.89", got)
	}
	// A value beyond what the BIGINT column holds is refused next to the row that
	// caused it, not left to overflow at insert time.
	if _, err := abacatePaySignedAmount("92233720368547758070", "debit", 100); !errors.Is(err, ErrAmountRange) {
		t.Fatalf("err = %v, want ErrAmountRange", err)
	}
}

// TestFetchAbacatePayAgainstABaseURL drives the connector through a real HTTP
// round trip to a stub, with the endpoint overridden instead of the transport.
//
// This is the shape a sandbox uses, and it is stronger than rewriting the transport:
// the request is built, sent and parsed exactly as in production, so a wrong query
// parameter or a missing header fails here too.
func TestFetchAbacatePayAgainstABaseURL(t *testing.T) {
	var calls int
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer tok_stub" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"success":false,"error":"sem token"}`)
			return
		}
		if r.URL.Path != "/v2/bank-statement/list" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("after") == "" {
			_, _ = fmt.Fprint(w, `{"data":[{"id":"tran_a","currency":"BRL",
				"createdAt":"2026-01-05T12:00:00Z","checkoutId":"bill_a","movements":[
				{"amount":10000,"kind":"DEPOSIT","description":"Pagamento PIX","balanceEffect":"credit"},
				{"amount":199,"kind":"FEE","description":"Taxa","balanceEffect":"debit"}]}],
				"success":true,"pagination":{"hasMore":true,"next":"c2"}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":[{"id":"tran_b","currency":"BRL",
			"createdAt":"2026-01-05T13:30:00Z","checkoutId":"bill_b","movements":[
			{"amount":25000,"kind":"DEPOSIT","description":"Transferência","balanceEffect":"credit"}]}],
			"success":true,"pagination":{"hasMore":false,"next":null}}`)
	}))
	defer srv.Close()

	src := abacatePaySource()
	src.Config.Headers = map[string]string{"Authorization": "Bearer tok_stub"}

	provider := &HTTPProvider{AbacatePayBaseURL: srv.URL, Client: srv.Client()}
	records, rowErrs, err := provider.fetchAbacatePay(context.Background(), src,
		time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 5, 23, 59, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors: %v", rowErrs)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d, want three movements across two pages", len(records))
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want both pages", calls)
	}

	if got := FormatAmount(records[0].Amount, 100); got != "100.00" {
		t.Fatalf("credit = %s, want 100.00", got)
	}
	if got := FormatAmount(records[1].Amount, 100); got != "-1.99" {
		t.Fatalf("fee = %s, want -1.99", got)
	}
	if got := FormatAmount(records[2].Amount, 100); got != "250.00" {
		t.Fatalf("second page = %s, want 250.00", got)
	}
}

// TestAbacatePayStatementURLAtDefaultsToProduction keeps the override from becoming
// a way to lose the real endpoint by accident.
func TestAbacatePayStatementURLAtDefaultsToProduction(t *testing.T) {
	for _, base := range []string{"", "   "} {
		got := AbacatePayStatementURLAt(base, time.Time{}, time.Time{}, "")
		if !strings.HasPrefix(got, "https://api.abacatepay.com/v2/bank-statement/list") {
			t.Fatalf("base %q produced %s, want production", base, got)
		}
	}

	// A trailing slash must not produce a double slash: the stub and the real API
	// both treat //v2 as a different path.
	got := AbacatePayStatementURLAt("https://exemplo.test/", time.Time{}, time.Time{}, "")
	if !strings.HasPrefix(got, "https://exemplo.test/v2/bank-statement/list") {
		t.Fatalf("url = %s", got)
	}
}

// TestAbacatePaySignedAmountRefusesANegativeMagnitude pins the sign convention:
// the magnitude comes from the API and the direction from balanceEffect.
//
// "-100" with balanceEffect "debit" used to come out as +100 — the negation applied
// to a value that already carried a sign turned money out into money in, and the
// reconciliation would have balanced against a ledger that says the opposite.
func TestAbacatePaySignedAmountRefusesANegativeMagnitude(t *testing.T) {
	for _, effect := range []string{"credit", "debit"} {
		if _, err := abacatePaySignedAmount("-100", effect, 100); !errors.Is(err, ErrAmountSign) {
			t.Fatalf("balanceEffect %q: err = %v, want ErrAmountSign", effect, err)
		}
	}

	// The documented shape still works.
	got, err := abacatePaySignedAmount("100", "debit", 100)
	if err != nil {
		t.Fatalf("debit: %v", err)
	}
	if FormatAmount(got, 100) != "-1.00" {
		t.Fatalf("debit = %s, want -1.00", FormatAmount(got, 100))
	}
}

func TestFetchAbacatePayRefusesPlainHTTPBaseURL(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	provider := &HTTPProvider{AbacatePayBaseURL: "http://api.abacatepay.com", Client: srv.Client()}
	from := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	_, _, err := provider.fetchAbacatePay(context.Background(), abacatePaySource(), from, from.Add(24*time.Hour))
	if err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("error = %v, want an HTTPS refusal: the bearer token would travel in cleartext", err)
	}
}
