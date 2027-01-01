package tract

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type asked struct {
	what, body string
	header     http.Header
}

type answer struct {
	status int
	body   string
}

var drop = answer{}

// serve answers each request with the next of the answers, and keeps what was asked.
func serve(t *testing.T, answers ...answer) (*Client, *[]asked) {
	t.Helper()
	var got []asked
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, asked{r.Method + " " + r.URL.RequestURI(), string(body), r.Header})
		next := answers[0]
		if len(answers) > 1 {
			answers = answers[1:]
		}
		if next == drop {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(next.status)
		_, _ = io.WriteString(w, next.body)
	}))
	t.Cleanup(srv.Close)
	c, err := New(Config{APIKey: "segredo", URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c, &got
}

var (
	taken = answer{409, `{"error":"no","error_detail":{"code":"TXN_DUPLICATE_REFERENCE","message":"no"}}`}
	sale  = RecordTransaction{PreciseAmount: Cents(15000), Precision: 100, Currency: "BRL", Source: "@a", Destination: "@b", Reference: "r1"}
)

func whatOf(all []asked) (out []string) {
	for _, a := range all {
		out = append(out, a.what)
	}
	return out
}

func TestALostAnswerIsNotMadeTwice(t *testing.T) {
	c, got := serve(t, drop, taken, answer{200, `{"transaction_id":"txn_1"}`})
	made, err := c.Transactions.Create(t.Context(), sale)
	if err != nil || made.TransactionID != "txn_1" {
		t.Fatalf("%+v, %v", made, err)
	}
	if want := []string{"POST /transactions", "POST /transactions", "GET /transactions/reference/r1"}; !slices.Equal(whatOf(*got), want) {
		t.Fatalf("asked %v", whatOf(*got))
	}
	if (*got)[0].header.Get("X-Tract-Key") != "segredo" {
		t.Fatal("no key")
	}

	c, got = serve(t, taken)
	if _, err := c.Transactions.Create(t.Context(), sale); !IsCode(err, "TXN_DUPLICATE_REFERENCE") || len(*got) != 1 {
		t.Fatalf("a reference used before: %v after %d", err, len(*got))
	}
}

func TestOnlyWhatIsSafeIsTriedAgain(t *testing.T) {
	c, got := serve(t, drop)
	if _, err := c.Transactions.Refund(t.Context(), "txn_1", nil); !IsCode(err, "NETWORK") || len(*got) != 1 {
		t.Fatalf("a refund may have gone through: %v after %d", err, len(*got))
	}
	c, _ = serve(t, answer{503, "down"}, answer{201, `{"transaction_id":"txn_2"}`})
	if out, err := c.Transactions.Refund(t.Context(), "txn_1", nil); err != nil || out.TransactionID != "txn_2" {
		t.Fatalf("%+v, %v", out, err)
	}
	c, _ = serve(t, answer{502, "<html>"}, answer{200, `{"ledger_id":"ldg_1"}`})
	if out, err := c.Ledgers.Get(t.Context(), "ldg_1"); err != nil || out.LedgerID != "ldg_1" {
		t.Fatalf("%+v, %v", out, err)
	}
}

func TestListsGoOnUntilAPageComesShort(t *testing.T) {
	c, got := serve(t, answer{200, `[{"transaction_id":"1"},{"transaction_id":"2"}]`}, answer{200, `[{"transaction_id":"3"}]`})
	var ids []string
	for one, err := range c.Transactions.ListAll(t.Context(), TransactionsListQuery{Limit: 2, Filters: map[string]string{"status_eq": "APPLIED"}}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, one.TransactionID)
	}
	if !slices.Equal(ids, []string{"1", "2", "3"}) || (*got)[1].what != "GET /transactions?limit=2&offset=2&status_eq=APPLIED" {
		t.Fatalf("%v, %v", ids, whatOf(*got))
	}
}

func TestMoneyKeepsEveryDigit(t *testing.T) {
	for text, want := range map[string]string{"1234.5": "123450", "90071992547409931.23": "9007199254740993123", "10.00": "1000", "0.05": "5"} {
		if got, err := Money(text, 100); err != nil || got.String() != want {
			t.Errorf("%s: %v, %v", text, got, err)
		}
	}
	for _, bad := range []string{"1,50", "-1", "1.", "", "abc", "1.234", ".5"} {
		if got, err := Money(bad, 100); err == nil {
			t.Errorf("%q became %v", bad, got)
		}
	}
	big := sale
	big.PreciseAmount, _ = Money("90071992547409931.23", 100)
	c, got := serve(t, answer{201, `{"precise_amount":9007199254740993123}`})
	made, err := c.Transactions.Create(t.Context(), big)
	if err != nil || made.PreciseAmount.String() != "9007199254740993123" || !strings.Contains((*got)[0].body, `"precise_amount":9007199254740993123`) {
		t.Fatalf("%+v, %v, %s", made, err, (*got)[0].body)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte((*got)[0].body), &sent); err != nil || sent["effective_date"] != nil {
		t.Fatalf("an empty date was sent: %v", sent)
	}
}

func TestFilesGoAsAForm(t *testing.T) {
	c, got := serve(t, answer{201, `{"imported":1}`})
	out, err := c.Book.Upload(t.Context(), File{Name: "vendas.csv", Data: []byte("data;valor")}, BookUploadForm{Currency: "BRL", Precision: 100})
	if err != nil || out.Imported != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	for _, part := range []string{`name="currency"`, `filename="vendas.csv"`, "data;valor"} {
		if !strings.Contains((*got)[0].body, part) {
			t.Errorf("no %s", part)
		}
	}
}

func TestTheKeyOnlyTravelsSafely(t *testing.T) {
	if _, err := New(Config{APIKey: "k", URL: "http://example.com"}); err == nil {
		t.Error("the key would travel in the open")
	}
	c, got := serve(t, answer{200, `{}`})
	if _, err := c.Ledgers.Get(t.Context(), "../api-keys?x=1"); err != nil || (*got)[0].what != "GET /ledgers/..%2Fapi-keys%3Fx=1" {
		t.Errorf("%v, %v", err, whatOf(*got))
	}
	for _, bad := range []string{"", ".."} {
		if _, err := c.Ledgers.Get(t.Context(), bad); err == nil {
			t.Errorf("%q was taken for an id", bad)
		}
	}
	var elsewhere bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere = true }))
	defer other.Close()
	away := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer away.Close()
	c, _ = New(Config{APIKey: "k", URL: away.URL})
	if _, err := c.Ledgers.List(t.Context(), LedgersListQuery{}); !IsCode(err, "HTTP_302") || elsewhere {
		t.Errorf("the key was sent somewhere else: %v", err)
	}
}

func TestANoticeIsBelievedOnlyWhenSignedAndRecent(t *testing.T) {
	sign := func(payload, at string) string {
		mac := hmac.New(sha256.New, []byte("chave"))
		mac.Write([]byte(at + "." + payload))
		return hex.EncodeToString(mac.Sum(nil))
	}
	now, old := strconv.FormatInt(time.Now().Unix(), 10), strconv.FormatInt(time.Now().Unix()-600, 10)
	if !VerifyWebhook([]byte("{}"), sign("{}", now), now, "chave", 0) {
		t.Error("a good one was refused")
	}
	for name, got := range map[string]bool{
		"changed": VerifyWebhook([]byte("[]"), sign("{}", now), now, "chave", 0), "another key": VerifyWebhook([]byte("{}"), sign("{}", now), now, "outra", 0),
		"old": VerifyWebhook([]byte("{}"), sign("{}", old), old, "chave", 0), "no key": VerifyWebhook([]byte("{}"), sign("{}", now), now, "", 0),
		"no signature": VerifyWebhook([]byte("{}"), "", now, "chave", 0),
	} {
		if got {
			t.Errorf("believed: %s", name)
		}
	}
}

// The example of standardwebhooks.com, which is old on purpose.
func TestAnEventIsBelievedOnlyWhenSignedAndRecent(t *testing.T) {
	const body, id, at, good, secret = `{"test": 2432232314}`, "msg_p5jXN8AQM9LWM0D4loKWxJek", "1614265330", "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=", "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
	ever := time.Duration(math.MaxInt64)
	if !VerifyEvent([]byte(body), id, at, good, secret, ever) || !VerifyEvent([]byte(body), id, at, "v1,AAAA "+good, secret, ever) {
		t.Error("a good one was refused")
	}
	for name, got := range map[string]bool{
		"old": VerifyEvent([]byte(body), id, at, good, secret, 0), "changed": VerifyEvent([]byte("{}"), id, at, good, secret, ever),
		"another id": VerifyEvent([]byte(body), "msg_x", at, good, secret, ever), "another secret": VerifyEvent([]byte(body), id, at, good, "whsec_AAAA", ever),
		"no signature": VerifyEvent([]byte(body), id, at, "", secret, ever), "no secret": VerifyEvent([]byte(body), id, at, good, "", ever),
	} {
		if got {
			t.Errorf("believed: %s", name)
		}
	}
}
