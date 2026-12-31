package reconciliation

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

var openNow = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

// openStub answers by path and status. What it was not told about does not exist there.
func openStub(t *testing.T, answers map[string]string) *HTTPProvider {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		key := strings.TrimSpace(r.URL.Path + " " + q.Get("status"))
		for _, cursor := range []string{"page", "offset", "after", "starting_after", "forward_cursor"} {
			if v := q.Get(cursor); v != "" && v != "0" && v != "1" {
				key += " " + v
			}
		}
		body, ok := answers[key]
		if !ok {
			body = `{"data":[],"results":[]}`
		}
		if body == "403" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &HTTPProvider{Client: srv.Client(), AsaasBaseURL: srv.URL, MercadoPagoBaseURL: srv.URL, PagarMeBaseURL: srv.URL,
		StripeBaseURL: srv.URL, AbacatePayBaseURL: srv.URL}
}

func openLines(t *testing.T, provider *HTTPProvider, kind string) []string {
	t.Helper()
	src := &Source{ID: "src", Name: "x", Kind: kind, Currency: "BRL", Precision: 100, Config: SourceConfig{Headers: map[string]string{"Authorization": "k"}}}
	list, err := provider.FetchOpenPayments(t.Context(), src, openNow)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range tidyOpenPayments(list) {
		due := "-"
		if !o.DueAt.IsZero() {
			due = o.DueAt.Format("2006-01-02")
		}
		out = append(out, fmt.Sprintf("%s %s %s ref=%s %q due=%s", o.PaymentID, o.Status, FormatAmount(o.Amount, o.Precision), o.Reference, o.Method, due))
	}
	return out
}

func TestOpenPaymentsOfEachProvider(t *testing.T) {
	t.Run("asaas", func(t *testing.T) {
		p := openStub(t, map[string]string{
			"/v3/payments PENDING": `{"hasMore":true,"data":[
				{"id":"pay_1","status":"PENDING","value":129.9,"billingType":"BOLETO","externalReference":"PED-1","dateCreated":"2026-12-20","dueDate":"2027-01-05"}]}`,
			"/v3/payments PENDING 100": `{"hasMore":false,"data":[
				{"id":"pay_2","status":"PENDING","value":50,"billingType":"UNDEFINED","dateCreated":"2026-12-21","dueDate":"2027-01-06"},
				{"id":"pay_x","status":"RECEIVED","value":50,"billingType":"PIX","dateCreated":"2026-12-21"}]}`,
			"/v3/payments OVERDUE":   `{"data":[{"id":"pay_3","status":"OVERDUE","value":10,"billingType":"PIX","dateCreated":"2026-11-01","dueDate":"2026-11-10"}]}`,
			"/v3/payments CONFIRMED": `{"data":[{"id":"pay_4","status":"CONFIRMED","value":300,"billingType":"CREDIT_CARD","dateCreated":"2026-12-30","dueDate":"2026-12-30","estimatedCreditDate":"2027-01-29"}]}`,
		})
		wantLines(t, openLines(t, p, KindAsaas),
			`pay_3 overdue 10.00 ref=pay_3 "pix" due=2026-11-10`, `pay_1 pending 129.90 ref=PED-1 "boleto" due=2027-01-05`,
			`pay_2 pending 50.00 ref=pay_2 "" due=2027-01-06`, `pay_4 receivable 300.00 ref=pay_4 "credit_card" due=2027-01-29`)
	})
	t.Run("mercado pago", func(t *testing.T) {
		p := openStub(t, map[string]string{
			"/v1/payments/search pending": `{"results":[
				{"id":1,"status":"pending","external_reference":"PED-1","transaction_amount":80.5,"currency_id":"BRL","date_created":"2026-12-29T10:00:00.000-04:00",
				 "date_of_expiration":"2026-12-31T23:59:59.000-04:00","payment_method_id":"bolbradesco","payment_type_id":"ticket"},
				{"id":2,"status":"approved","transaction_amount":10,"currency_id":"BRL","date_created":"2026-12-29T10:00:00.000-04:00"}]}`,
			"/v1/payments/search rejected": `{"results":[{"id":3,"status":"rejected","transaction_amount":"99.90","currency_id":"BRL","date_created":"2026-12-30T10:00:00.000-04:00","payment_type_id":"credit_card"}]}`,
		})
		// The day is the one written there, not the next one in UTC.
		wantLines(t, openLines(t, p, KindMercadoPago),
			`1 pending 80.50 ref=PED-1 "boleto" due=2026-12-31`, `3 failed 99.90 ref=3 "credit_card" due=-`)
	})
	t.Run("pagar.me", func(t *testing.T) {
		p := openStub(t, map[string]string{
			"/core/v5/charges pending": `{"data":[{"id":"ch_1","code":"PED-1","status":"pending","amount":12990,"payment_method":"boleto","created_at":"2026-12-28T10:00:00Z"}]}`,
			"/core/v5/charges failed":  `{"data":[{"id":"ch_2","code":"PED-2","status":"failed","amount":5000,"payment_method":"credit_card","created_at":"2026-12-30T10:00:00Z"}]}`,
			"/core/v5/payables waiting_funds": `{"data":[
				{"id":11,"status":"waiting_funds","amount":10000,"type":"credit","charge_id":"ch_3","payment_method":"credit_card","payment_date":"2027-02-28","created_at":"2026-12-30T10:00:00Z"}],"paging":{"forward_cursor":"c2"}}`,
			"/core/v5/payables waiting_funds c2": `{"data":[
				{"id":12,"status":"waiting_funds","amount":10000,"type":"credit","charge_id":"ch_3","payment_method":"credit_card","payment_date":"2027-01-29","created_at":"2026-12-30T10:00:00Z"}]}`,
		})
		// Two instalments to come are one amount, with the day of the first.
		wantLines(t, openLines(t, p, KindPagarMe),
			`ch_1 pending 129.90 ref=PED-1 "boleto" due=-`, `ch_2 failed 50.00 ref=PED-2 "credit_card" due=-`,
			`ch_3 receivable 200.00 ref=ch_3 "credit_card" due=2027-01-29`)
	})
	t.Run("stripe", func(t *testing.T) {
		at := func(days int) int64 { return openNow.AddDate(0, 0, -days).Unix() }
		p := openStub(t, map[string]string{
			"/v1/payment_intents": fmt.Sprintf(`{"has_more":true,"data":[
				{"id":"pi_1","status":"processing","amount":1000,"currency":"brl","created":%d,"description":"PED-1","payment_method_types":["boleto"]},
				{"id":"pi_2","status":"requires_payment_method","amount":2000,"currency":"brl","created":%d,"last_payment_error":null},
				{"id":"pi_3","status":"succeeded","amount":2000,"currency":"brl","created":%d}]}`, at(1), at(1), at(1)),
			"/v1/payment_intents pi_3": fmt.Sprintf(`{"has_more":false,"data":[
				{"id":"pi_4","status":"requires_payment_method","amount":3000,"currency":"brl","created":%d,"last_payment_error":{"code":"card_declined"}},
				{"id":"pi_5","status":"requires_payment_method","amount":3000,"currency":"brl","created":%d,"last_payment_error":{"code":"card_declined"}},
				{"id":"pi_6","status":"processing","amount":3000,"currency":"usd","created":%d}]}`, at(2), at(20), at(2)),
		})
		// A checkout nobody finished, an old refusal and another currency are left out.
		wantLines(t, openLines(t, p, KindStripe), `pi_1 pending 10.00 ref=PED-1 "boleto" due=-`, `pi_4 failed 30.00 ref=pi_4 "" due=-`)
	})
	t.Run("abacatepay", func(t *testing.T) {
		answers := map[string]string{
			"/v2/checkouts/list PENDING": `{"success":true,"error":null,"pagination":{"next":null},"data":[
				{"id":"bill_1","externalId":"PED-1","status":"PENDING","amount":10000,"createdAt":"2026-12-30T18:38:28.573Z","dueDate":"2027-01-10"}]}`,
			"/v2/transparents/list PENDING": `{"success":true,"data":[
				{"id":"pix_1","status":"PENDING","amount":100,"brCode":"0002","createdAt":"2026-12-31T10:00:00.000Z","expiresAt":"2027-01-01T10:00:00.000Z"}]}`,
		}
		want := []string{`bill_1 pending 100.00 ref=PED-1 "" due=2027-01-10`, `pix_1 pending 1.00 ref=pix_1 "pix" due=2027-01-01`}
		wantLines(t, openLines(t, openStub(t, answers), KindAbacatePay), want...)
		answers["/v2/checkouts/list PENDING"] = "403"
		wantLines(t, openLines(t, openStub(t, answers), KindAbacatePay), want[1])
	})
}

// A key that cannot read charges must not cost the statement, nor the last picture.
func TestPullKeepsTheStatementWithoutThePicture(t *testing.T) {
	const statement = `{"hasMore":false,"data":[{"id":"f1","value":100.00,"type":"PAYMENT_RECEIVED","date":"2026-12-31","paymentId":"pay_1"}]}`
	s := NewMemoryStores().For("acct")
	src := &Source{ID: newID("src_"), Name: "asaas", Kind: KindAsaas, Currency: "BRL", Precision: 100, Active: true,
		Config: SourceConfig{Headers: map[string]string{"access_token": "k"}}}
	wantErr(t, "source", s.SaveSource(t.Context(), src), nil)
	pull := func(answers map[string]string) {
		t.Helper()
		answers["/v3/financialTransactions"] = statement
		svc := &Service{Store: s, HTTP: openStub(t, answers), Now: func() time.Time { return openNow }}
		if ing, err := svc.IngestHTTP(t.Context(), src); err != nil || ing.Status != IngestCompleted {
			t.Fatalf("pull = %+v, %v", ing, err)
		}
	}
	listed := func() []string {
		t.Helper()
		list, err := s.Payments(t.Context(), PaymentFilter{})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range list {
			out = append(out, p.PaymentID+" "+p.Status)
		}
		slices.Sort(out)
		return out
	}
	due := `{"data":[{"id":"pay_2","status":"PENDING","value":5,"dateCreated":"2026-12-30","dueDate":"2027-01-05"},{"id":"pay_1","status":"PENDING","value":100,"dateCreated":"2026-12-30"}]}`
	pull(map[string]string{"/v3/payments PENDING": due})
	// The statement says pay_1 was paid, whatever the picture says.
	wantLines(t, listed(), "pay_1 paid", "pay_2 pending")
	pull(map[string]string{"/v3/payments PENDING": "403", "/v3/payments OVERDUE": "403"})
	wantLines(t, listed(), "pay_1 paid", "pay_2 pending")
	pull(map[string]string{})
	wantLines(t, listed(), "pay_1 paid")
}
