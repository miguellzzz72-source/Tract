package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/require"
)

// tenant is one account with one of everything in it.
type tenant struct {
	name, owner, key string
	keyID            string

	source, ingest, record  string
	run, pair               string
	exception, exceptionTwo string // the first has a draft, the second does not
	rule, draft             string
	closedRun, close        string
	ledger, balance         string
	identity, transaction   string
	reference, named        string
	webhook, delivery       string
	secret                  string // the description of everything fill wrote

	// markers must never appear in an answer to anybody else.
	markers []string
}

// issueKey mints a key with the signup scopes for an owner, as the operator would.
func (w *isolationWorld) issueKey(t *testing.T, owner string) string {
	t.Helper()
	scopes, _ := json.Marshal(signupKeyScopes)
	rec := w.do(http.MethodPost, "/api-keys", isolationMasterKey,
		fmt.Sprintf(`{"name":"k","owner":%q,"scopes":%s,"expires_at":"2099-01-01T00:00:00Z"}`, owner, scopes), "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return stringField(t, rec.Body.Bytes(), "key")
}

func (w *isolationWorld) createSource(t *testing.T, key, name string) string {
	t.Helper()
	rec := w.do(http.MethodPost, "/reconciliation/sources", key, sourceBody(name), "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return stringField(t, rec.Body.Bytes(), "source_id")
}

func sourceBody(name string) string {
	return fmt.Sprintf(`{"name":%q,"kind":"file","currency":"BRL","precision":100}`, name)
}

func stringField(t *testing.T, raw []byte, name string) string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m), string(raw))
	s, _ := m[name].(string)
	require.NotEmpty(t, s, "%s in %s", name, raw)
	return s
}

// signUp creates an account the way a customer does and fills it.
func (w *isolationWorld) signUp(t *testing.T, name, amount string) *tenant {
	t.Helper()
	email := name + "-" + w.tag + "@cliente.com"
	rec := w.do(http.MethodPost, "/signup", "", fmt.Sprintf(`{"email":%q,"name":"x","company":"y"}`, email), "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	v := &tenant{
		name:  "account " + name,
		owner: stringField(t, rec.Body.Bytes(), "account_id"),
		key:   stringField(t, rec.Body.Bytes(), "api_key"),
		keyID: stringField(t, rec.Body.Bytes(), "api_key_id"),
	}
	v.markers = []string{v.owner, v.key, v.keyID}
	w.fill(t, v, name, amount)
	return v
}

// operator fills the default account with the master key.
func (w *isolationWorld) operator(t *testing.T, amount string) *tenant {
	t.Helper()
	v := &tenant{name: "the operator", owner: reconciliation.DefaultOwner, key: isolationMasterKey}
	w.issueKey(t, "ana@finance")
	v.keyID = w.keys.keys[len(w.keys.keys)-1].APIKeyID
	v.markers = []string{isolationMasterKey}
	w.fill(t, v, "op", amount)
	return v
}

// fill runs one reconciliation from statement to close. amount is the integer part
// of every value, so a number of this account is recognizable anywhere. External ids
// are the same for every account: order numbers do repeat between customers.
func (w *isolationWorld) fill(t *testing.T, v *tenant, name, amount string) {
	t.Helper()
	post := func(path, body string) []byte {
		t.Helper()
		rec := w.do(http.MethodPost, path, v.key, body, "", nil)
		require.Equal(t, http.StatusCreated, rec.Code, "%s: POST %s: %s", v.name, path, rec.Body.String())
		return rec.Body.Bytes()
	}
	list := func(path string) []map[string]any {
		t.Helper()
		rec := w.do(http.MethodGet, path, v.key, "", "", nil)
		require.Equal(t, http.StatusOK, rec.Code, "%s: GET %s: %s", v.name, path, rec.Body.String())
		var out []map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out
	}
	w.tenants = append(w.tenants, v)
	secret := "segredo-" + name + "-" + w.tag
	v.secret = secret
	hook := post("/webhooks", `{"url":"https://`+name+w.tag+`.example.com/x","description":"`+secret+`","events":["reconciliation.closed"]}`)
	v.webhook = stringField(t, hook, "webhook_id")
	w.fillLedger(t, v, secret)

	v.source = w.createSource(t, v.key, secret)
	entry := func(id, cents, date, ref string) string {
		return fmt.Sprintf(`{"external_id":"%s-%s","amount":"%s.%s","date":%q,"occurred_at":"%sT00:00:00Z","reference":%q,"description":%q}`,
			id, w.tag, amount, cents, date, date, ref, secret)
	}
	post("/reconciliation/ledger/entries", `{"currency":"BRL","precision":100,"entries":[`+
		entry("PED-1", "01", "2026-01-05", "DOC-1")+","+
		entry("PED-4", "04", "2026-03-10", "DOC-4")+`]}`)
	paid := strings.Replace(entry("TX-1", "01", "2026-01-05", "DOC-1"), "{", `{"payment_id":"pay-1","movement":"payment",`, 1)
	v.ingest = stringField(t, post("/reconciliation/sources/"+v.source+"/records", "["+
		paid+","+
		entry("TX-2", "02", "2026-01-05", "DOC-2")+","+
		entry("TX-3", "03", "2026-01-05", "DOC-3")+"]"), "ingest_id")
	v.record = list("/reconciliation/ingests/" + v.ingest + "/records")[0]["record_id"].(string)

	v.run = stringField(t, post("/reconciliation/sources/"+v.source+"/match", `{"ingest_id":"`+v.ingest+`"}`), "run_id")
	pairs := list("/reconciliation/runs/" + v.run + "/pairs?status=matched")
	require.Len(t, pairs, 1)
	v.pair = pairs[0]["pair_id"].(string)
	missing := list("/reconciliation/runs/" + v.run + "/exceptions?kind=missing_in_ledger")
	require.Len(t, missing, 2)
	v.exception, v.exceptionTwo = missing[0]["exception_id"].(string), missing[1]["exception_id"].(string)

	v.rule = stringField(t, post("/reconciliation/adjustment-rules", tenantRuleBody(secret, v.source)), "rule_id")
	v.draft = stringField(t, post("/reconciliation/exceptions/"+v.exception+"/adjustment", `{}`), "adjustment_id")

	march := stringField(t, post("/reconciliation/sources/"+v.source+"/records",
		"["+entry("TX-4", "04", "2026-03-10", "DOC-4")+"]"), "ingest_id")
	v.closedRun = stringField(t, post("/reconciliation/sources/"+v.source+"/match", `{"ingest_id":"`+march+`"}`), "run_id")
	v.close = stringField(t, post("/reconciliation/runs/"+v.closedRun+"/close", `{"closed_by":"maria"}`), "close_id")
	sent, err := w.webhooks.Deliveries(t.Context(), v.owner, v.webhook, "", "", 10)
	require.NoError(t, err)
	require.Len(t, sent, 1, "the close was announced")
	v.delivery = sent[0].ID

	v.markers = append(v.markers, secret, amount+".", v.source, v.ingest, v.record, v.run, v.pair,
		v.exception, v.exceptionTwo, v.rule, v.draft, v.closedRun, v.close, v.webhook, v.delivery)
}

func tenantRuleBody(name, source string) string {
	return fmt.Sprintf(`{"name":%q,"source_id":%q,"kind":"missing_in_ledger","ledger_account":"1.1 Banco",
		"offset_account":"4.1 Taxas","max_amount":"100000.00","approvers":["maria"]}`, name, source)
}

// attempt is one request made by account B.
type attempt struct {
	path, body, contentType string
	header                  map[string]string
	want                    int
	// foreign is the victim's identifier in the request. A 404 is compared with the
	// answer for an identifier that does not exist.
	foreign  string
	contains []string
}

type routeCase func(w *isolationWorld, v, b *tenant) []attempt

// byID covers a route with one identifier in its path.
func byID(pattern, body string, id func(*tenant) string) routeCase {
	return func(_ *isolationWorld, v, _ *tenant) []attempt {
		return []attempt{{path: strings.Replace(pattern, ":id", id(v), 1), body: body, want: http.StatusNotFound, foreign: id(v)}}
	}
}

// listing covers a route that lists: B sees its own row, nobody else's, and nothing
// when it filters by the victim's source.
func listing(path string, own func(*tenant) string) routeCase {
	return func(_ *isolationWorld, v, b *tenant) []attempt {
		return []attempt{
			{path: path, want: http.StatusOK, contains: []string{own(b)}},
			{path: path + "?source_id=" + v.source, want: http.StatusOK, contains: []string{"[]"}},
		}
	}
}

func refused(path, body string) routeCase {
	return func(*isolationWorld, *tenant, *tenant) []attempt {
		return []attempt{{path: path, body: body, want: http.StatusForbidden}}
	}
}

func fixed(want int, path, body string, contains ...string) routeCase {
	return func(*isolationWorld, *tenant, *tenant) []attempt {
		return []attempt{{path: path, body: body, want: want, contains: contains}}
	}
}

func form(filename, content string, fields map[string]string) (string, string) {
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = m.WriteField(k, v)
	}
	part, _ := m.CreateFormFile("file", filename)
	_, _ = part.Write([]byte(content))
	_ = m.Close()
	return buf.String(), m.FormDataContentType()
}

func reconciliationRouteCases() map[string]routeCase {
	source := func(v *tenant) string { return v.source }
	ingest := func(v *tenant) string { return v.ingest }
	run := func(v *tenant) string { return v.run }
	pair := func(v *tenant) string { return v.pair }
	exception := func(v *tenant) string { return v.exception }
	exceptionTwo := func(v *tenant) string { return v.exceptionTwo }
	rule := func(v *tenant) string { return v.rule }
	draft := func(v *tenant) string { return v.draft }
	closedRun := func(v *tenant) string { return v.closedRun }
	closeID := func(v *tenant) string { return v.close }
	const r = "/reconciliation"
	connect := func(provider string) routeCase {
		return fixed(http.StatusUnprocessableEntity, r+"/connect/"+provider, `{"token":"tok"}`)
	}

	return map[string]routeCase{
		// Sources and ingestion.
		"POST /reconciliation/sources": func(_ *isolationWorld, v, _ *tenant) []attempt {
			// An id in the body is not an upsert.
			return []attempt{{path: r + "/sources", want: http.StatusCreated,
				body: `{"source_id":"` + v.source + `","id":"` + v.source + `",` + sourceBody("x")[1:]}}
		},
		"POST /reconciliation/sources/preview": func(_ *isolationWorld, v, _ *tenant) []attempt {
			// Somebody else's source would lend its credential to the address in the request.
			return []attempt{{path: r + "/sources/preview", want: http.StatusNotFound, foreign: v.source,
				body: `{"source_id":"` + v.source + `","config":{"url":"https://api.example.com/x","headers":{"Authorization":"********"}}}`}}
		},
		"GET /reconciliation/sources": func(_ *isolationWorld, _, b *tenant) []attempt {
			return []attempt{{path: r + "/sources", want: http.StatusOK, contains: []string{b.source}}}
		},
		"GET /reconciliation/sources/:id":      byID(r+"/sources/:id", "", source),
		"PUT /reconciliation/sources/:id":      byID(r+"/sources/:id", sourceBody("x"), source),
		"PUT /reconciliation/sources/:id/fees": byID(r+"/sources/:id/fees", `{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"1"}]}`, source),
		"GET /reconciliation/runs/:id/fees":    byID(r+"/runs/:id/fees", "", run),
		"POST /reconciliation/sources/:id/upload": func(_ *isolationWorld, v, _ *tenant) []attempt {
			body, contentType := form("x.csv", "id,amount,date\nTX-9,1.00,2026-01-05\n", nil)
			return []attempt{{path: r + "/sources/" + v.source + "/upload", body: body, contentType: contentType,
				want: http.StatusNotFound, foreign: v.source}}
		},
		"PUT /reconciliation/sources/:id/open-payments": byID(r+"/sources/:id/open-payments", `[]`, source),
		"POST /reconciliation/sources/:id/pull":         byID(r+"/sources/:id/pull", "", source),
		"POST /reconciliation/sources/:id/records":      byID(r+"/sources/:id/records", `[{"external_id":"TX-9","amount":"1.00","date":"2026-01-05"}]`, source),
		"GET /reconciliation/ingests":                   listing(r+"/ingests", ingest),
		"GET /reconciliation/ingests/:id":               byID(r+"/ingests/:id", "", ingest),
		"GET /reconciliation/ingests/:id/records":       byID(r+"/ingests/:id/records", "", ingest),

		// Matching and findings.
		"POST /reconciliation/sources/:id/match": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: r + "/sources/" + v.source + "/match", body: `{}`, want: http.StatusNotFound, foreign: v.source},
				{path: r + "/sources/" + b.source + "/match", body: `{"ingest_id":"` + v.ingest + `"}`, want: http.StatusNotFound, foreign: v.ingest},
				// Three lines, and only B's own two imported entries to match them with.
				{path: r + "/sources/" + b.source + "/match", body: `{"ingest_id":"` + b.ingest + `","window_sec":31536000}`,
					want: http.StatusCreated, contains: []string{`"candidate_count":2`}},
			}
		},
		"GET /reconciliation/runs":     listing(r+"/runs", run),
		"GET /reconciliation/payments": listing(r+"/payments", source),
		"GET /reconciliation/payments/summary": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{
				{path: r + "/payments/summary", want: http.StatusOK, contains: []string{`"count":1`}},
				{path: r + "/payments/summary?source_id=" + v.source, want: http.StatusOK, contains: []string{"[]"}},
			}
		},
		"GET /reconciliation/runs/:id":                    byID(r+"/runs/:id", "", run),
		"GET /reconciliation/runs/:id/pairs":              byID(r+"/runs/:id/pairs", "", run),
		"GET /reconciliation/runs/:id/exceptions":         byID(r+"/runs/:id/exceptions", "", run),
		"GET /reconciliation/runs/:id/exceptions/summary": byID(r+"/runs/:id/exceptions/summary", "", run),
		"GET /reconciliation/runs/:id/cases":              byID(r+"/runs/:id/cases", "", run),
		"GET /reconciliation/runs/:id/cases/summary":      byID(r+"/runs/:id/cases/summary", "", run),
		"POST /reconciliation/runs/:id/exceptions/resolve": func(_ *isolationWorld, v, b *tenant) []attempt {
			body := `{"status":"ignored","resolution":"x","reviewer":"maria","exception_ids":["` + v.exceptionTwo + `"]}`
			return []attempt{
				{path: r + "/runs/" + v.run + "/exceptions/resolve", body: body, want: http.StatusNotFound, foreign: v.run},
				{path: r + "/runs/" + b.run + "/exceptions/resolve", body: body, want: http.StatusOK, contains: []string{`"changed":0`, `"skipped":1`}},
			}
		},
		"GET /reconciliation/pairs/:id":               byID(r+"/pairs/:id", "", pair),
		"POST /reconciliation/pairs/:id/review":       byID(r+"/pairs/:id/review", `{"decision":"confirmed","reviewer":"maria"}`, pair),
		"GET /reconciliation/exceptions/:id":          byID(r+"/exceptions/:id", "", exception),
		"POST /reconciliation/exceptions/:id/resolve": byID(r+"/exceptions/:id/resolve", `{"status":"ignored","resolution":"x","reviewer":"maria"}`, exceptionTwo),

		// Adjustments.
		"POST /reconciliation/adjustment-rules": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: r + "/adjustment-rules", body: tenantRuleBody("x", v.source), want: http.StatusNotFound, foreign: v.source}}
		},
		"GET /reconciliation/adjustment-rules":                 listing(r+"/adjustment-rules", rule),
		"GET /reconciliation/adjustment-rules/:id":             byID(r+"/adjustment-rules/:id", "", rule),
		"POST /reconciliation/adjustment-rules/:id/deactivate": byID(r+"/adjustment-rules/:id/deactivate", "", rule),
		"POST /reconciliation/exceptions/:id/adjustment": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: r + "/exceptions/" + v.exceptionTwo + "/adjustment", body: `{}`, want: http.StatusNotFound, foreign: v.exceptionTwo},
				{path: r + "/exceptions/" + b.exceptionTwo + "/adjustment", body: `{"rule_id":"` + v.rule + `"}`, want: http.StatusNotFound, foreign: v.rule},
			}
		},
		"GET /reconciliation/exceptions/:id/adjustments": byID(r+"/exceptions/:id/adjustments", "", exception),
		"GET /reconciliation/adjustments": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: r + "/adjustments?run_id=" + v.run, want: http.StatusNotFound, foreign: v.run},
				{path: r + "/adjustments?run_id=" + b.run, want: http.StatusOK, contains: []string{b.draft}},
			}
		},
		"GET /reconciliation/adjustments/:id": byID(r+"/adjustments/:id", "", draft),
		// "maria" is on the rule's approver list, so only the account stops this.
		"POST /reconciliation/adjustments/:id/approve": byID(r+"/adjustments/:id/approve", `{"approver":"maria"}`, draft),
		"POST /reconciliation/adjustments/:id/reject":  byID(r+"/adjustments/:id/reject", `{"reviewer":"maria","reason":"x"}`, draft),

		// Closes and the report over them.
		"POST /reconciliation/runs/:id/close": byID(r+"/runs/:id/close", `{"closed_by":"maria","note":"x"}`, run),
		"GET /reconciliation/runs/:id/close":  byID(r+"/runs/:id/close", "", closedRun),
		"GET /reconciliation/closes":          listing(r+"/closes", closeID),
		"GET /reconciliation/closes/:id":      byID(r+"/closes/:id", "", closeID),
		"GET /reconciliation/pilot-report": func(_ *isolationWorld, v, b *tenant) []attempt {
			const period = "from=2026-01-01&to=2026-12-31"
			return []attempt{
				{path: r + "/pilot-report?" + period, want: http.StatusOK, contains: []string{`"closes":1,`}},
				{path: r + "/pilot-report?format=md&" + period, want: http.StatusOK},
				{path: r + "/pilot-report?source_id=" + v.source + "&" + period, want: http.StatusNotFound, foreign: v.source},
			}
		},

		// Onboarding. The stub provider refuses every token.
		"POST /reconciliation/connect/abacatepay":  connect("abacatepay"),
		"POST /reconciliation/connect/stripe":      connect("stripe"),
		"POST /reconciliation/connect/mercadopago": connect("mercadopago"),
		"POST /reconciliation/connect/pagarme":     connect("pagarme"),
		"POST /reconciliation/connect/asaas":       connect("asaas"),

		// The imported book. Each attempt repeats an order number the victim has and B
		// does not: "already known" would tell B that somebody has it.
		"POST /reconciliation/ledger/import": func(w *isolationWorld, v, _ *tenant) []attempt {
			body, contentType := form("x.csv", "id,amount,date\nVISTO-"+v.owner+w.tag+",1.00,2028-01-05\n",
				map[string]string{"currency": "BRL", "precision": "100"})
			w.do(http.MethodPost, r+"/ledger/import", v.key, body, contentType, nil)
			return []attempt{{path: r + "/ledger/import", body: body, contentType: contentType,
				want: http.StatusCreated, contains: []string{`"imported":1`}}}
		},
		"POST /reconciliation/ledger/entries": func(w *isolationWorld, v, _ *tenant) []attempt {
			known := "VISTO-ENTRADA-" + v.owner + w.tag
			body := `{"currency":"BRL","precision":100,"entries":[{"external_id":"` + known + `","amount":"1.00","occurred_at":"2028-01-05T00:00:00Z"}]}`
			w.do(http.MethodPost, r+"/ledger/entries", v.key, body, "", nil)
			return []attempt{{path: r + "/ledger/entries", body: body, want: http.StatusCreated, contains: []string{`"imported":1`}}}
		},

		// A delivery with the right secret and signature. The operator's sources do take
		// them, so only the account is a victim here.
		"POST /reconciliation/webhooks/abacatepay/:source_id": func(_ *isolationWorld, v, _ *tenant) []attempt {
			if v.owner == reconciliation.DefaultOwner {
				return nil
			}
			event := webhookEvent("log_1")
			return []attempt{{path: r + "/webhooks/abacatepay/" + v.source, body: string(event), want: http.StatusNotFound, foreign: v.source,
				header: map[string]string{"X-Webhook-Secret": testWebhookSecret, "X-Webhook-Signature": signBody(event)}}}
		},
		"GET /reconciliation/ui": fixed(http.StatusOK, ReconciliationUIPath, ""),

		// The reconciler that works on the operator's ledger.
		"POST /reconciliation/upload":            refused(r+"/upload", `{}`),
		"POST /reconciliation/matching-rules":    refused(r+"/matching-rules", `{}`),
		"PUT /reconciliation/matching-rules/:id": refused(r+"/matching-rules/rule_1", `{}`),
		"POST /reconciliation/start":             refused(r+"/start", `{}`),
		"POST /reconciliation/start-instant":     refused(r+"/start-instant", `{}`),
		"GET /reconciliation/:id":                refused(r+"/recon_1", ""),

		// Billing. The account comes from the key; one in the body or query is ignored.
		"GET /billing/plans": fixed(http.StatusOK, "/billing/plans", ""),
		"GET /billing/subscription": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{{path: "/billing/subscription?owner=" + v.owner, want: http.StatusOK, contains: []string{`"account_id":"` + b.owner + `"`}}}
		},
		"GET /billing/profile": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: "/billing/profile?owner=" + v.owner, want: http.StatusOK, contains: []string{`"tax_id":""`}}}
		},
		"PUT /billing/profile": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: "/billing/profile", want: http.StatusOK, contains: []string{`"company":"Outra"`},
				body: `{"owner_id":"` + v.owner + `","company":"Outra","country":"BR","tax_id":"11.222.333/0001-81","phone":"81 99999-0000"}`}}
		},
		"GET /billing/usage": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{{path: "/billing/usage?owner=" + v.owner, want: http.StatusOK, contains: []string{`"account_id":"` + b.owner + `"`}}}
		},
		"GET /billing/invoices": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: "/billing/invoices?owner=" + v.owner, want: http.StatusOK, contains: []string{`"recurrence":null`}}}
		},
		"POST /billing/invoices/:id/claim": fixed(http.StatusNotFound, "/billing/invoices/TRACTX/claim", `{}`),
		"POST /billing/cancel": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: "/billing/cancel", body: `{"owner_id":"` + v.owner + `"}`, want: http.StatusNotFound}}
		},
		// Where payments are confirmed is the operator's only.
		"GET /billing/receipts":            fixed(http.StatusForbidden, "/billing/receipts", ""),
		"POST /billing/receipts/statement": fixed(http.StatusForbidden, "/billing/receipts/statement", `{}`),
		"POST /billing/receipts/confirm":   fixed(http.StatusForbidden, "/billing/receipts/confirm", `{"payments":[]}`),
		"PUT /billing/receipts/:id":        fixed(http.StatusForbidden, "/billing/receipts/TRACTX", `{"status":"paid"}`),
		"POST /billing/trial": func(_ *isolationWorld, v, _ *tenant) []attempt {
			// B already had its trial, at signup.
			return []attempt{{path: "/billing/trial", body: `{"owner_id":"` + v.owner + `"}`, want: http.StatusConflict}}
		},
		"POST /billing/checkout": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: "/billing/checkout", want: http.StatusCreated,
				body: `{"plan_id":"starter","interval":"monthly","owner_id":"` + v.owner + `"}`}}
		},
		"POST /billing/license": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{{path: "/billing/license", body: `{"owner_id":"` + v.owner + `"}`, want: http.StatusOK, contains: []string{b.owner}}}
		},
		"POST /billing/webhooks/:provider": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{{path: "/billing/webhooks/paddle", want: http.StatusUnauthorized,
				body: `{"event_type":"subscription.canceled","data":{"custom_data":{"owner_id":"` + v.owner + `"}}}`}}
		},

		// API keys.
		"GET /api-keys": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: "/api-keys", want: http.StatusOK, contains: []string{b.owner}},
				{path: "/api-keys?owner=" + v.owner, want: http.StatusForbidden},
			}
		},
		"DELETE /api-keys/:id": func(_ *isolationWorld, v, _ *tenant) []attempt {
			return []attempt{
				{path: "/api-keys/" + v.keyID, want: http.StatusNotFound, foreign: v.keyID},
				{path: "/api-keys/" + v.keyID + "?owner=" + v.owner, want: http.StatusForbidden},
			}
		},
		"POST /api-keys": func(w *isolationWorld, v, b *tenant) []attempt {
			expires := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
			body := func(owner, scope string) string {
				return `{"name":"k","owner":"` + owner + `","scopes":["` + scope + `"],"expires_at":"` + expires + `"}`
			}
			return []attempt{
				{path: "/api-keys", body: body(v.owner, "reconciliation:read"), want: http.StatusForbidden},
				{path: "/api-keys", body: body(b.owner, "workflows:read"), want: http.StatusForbidden},
				{path: "/api-keys", body: body(b.owner, "reconciliation:*"), want: http.StatusForbidden},
				{path: "/api-keys", body: body(b.owner, "reconciliation:read"), want: http.StatusCreated, contains: []string{`"owner_id":"` + b.owner + `"`}},
			}
		},
	}
}
