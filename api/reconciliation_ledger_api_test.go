package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ledgerRouter builds a router that serves the ledger import route.
func ledgerRouter(store *reconciliation.MemoryStore) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: stubCandidates{}}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationLedgerRoutes(router)
	return router
}

// importLedger posts a ledger file with its units.
func importLedger(t *testing.T, router *gin.Engine, filename, content string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write([]byte(content))
	require.NoError(t, err)
	for k, v := range fields {
		require.NoError(t, writer.WriteField(k, v))
	}
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, "/reconciliation/ledger/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// TestLedgerImportAcceptsACsvFromAnyErp is the point of the route: an ERP that can
// export CSV needs no adapter and no deployment.
func TestLedgerImportAcceptsACsvFromAnyErp(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	const csv = `external_id,amount,date,reference,description
led-1,100.00,2026-01-05,DOC-1,Venda PIX
led-2,-42.42,2026-01-06,DOC-3,Taxa avulsa
`
	rec := importLedger(t, router, "livro.csv", csv, map[string]string{
		"currency": "BRL", "precision": "100", "label": "omie",
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		Imported  int    `json:"imported"`
		Skipped   int    `json:"skipped"`
		Currency  string `json:"currency"`
		Precision int    `json:"precision"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	assert.Equal(t, 2, out.Imported)
	assert.Equal(t, 0, out.Skipped)
	assert.Equal(t, "BRL", out.Currency)
	assert.Equal(t, 100, out.Precision)
}

// In the books a debit to the bank account is money in; the file is refused whole
// instead of being stored with the signs a bank would give it.
func TestLedgerImportRefusesDebitAndCreditColumns(t *testing.T) {
	router := ledgerRouter(reconciliation.NewMemoryStore())
	rec := importLedger(t, router, "razao.csv", "Data;Débito;Crédito\n02/01/2026;10,00;\n", map[string]string{
		"currency": "BRL", "precision": "100", "amount_format": "br",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_UPLOAD_FAILED")
	assert.Contains(t, rec.Body.String(), "the ledger file has debit and credit columns")
}

// The same words in the cells of a direction column are refused too.
func TestLedgerImportRefusesADebitCreditIndicator(t *testing.T) {
	router := ledgerRouter(reconciliation.NewMemoryStore())
	rec := importLedger(t, router, "razao.csv", "Data;Valor;D/C\n02/01/2026;10,00;D\n", map[string]string{
		"currency": "BRL", "precision": "100", "amount_format": "br",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_UPLOAD_FAILED")
	assert.Contains(t, rec.Body.String(), "the ledger file marks its amounts as debit or credit")
}

// TestLedgerImportIsIdempotentOverHttp is what makes a monthly import safe: the
// file usually covers the month and a bit of the one before.
func TestLedgerImportIsIdempotentOverHttp(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	const csv = `external_id,amount,date,reference,description
led-1,100.00,2026-01-05,DOC-1,Venda PIX
`
	fields := map[string]string{"currency": "BRL", "precision": "100"}

	first := importLedger(t, router, "livro.csv", csv, fields)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())

	second := importLedger(t, router, "livro.csv", csv, fields)
	require.Equal(t, http.StatusCreated, second.Code, second.Body.String())
	assert.Contains(t, second.Body.String(), `"imported":0`)
	assert.Contains(t, second.Body.String(), `"skipped":1`)
}

// TestLedgerImportRequiresTheUnits refuses to guess a unit: a ledger imported at
// the wrong precision is off by a hundred on every row, and the result looks like a
// systematic divergence rather than a unit mistake.
func TestLedgerImportRequiresTheUnits(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	const csv = "external_id,amount,date\nled-1,100.00,2026-01-05\n"

	for name, fields := range map[string]map[string]string{
		"sem moeda":     {"precision": "100"},
		"sem precisão":  {"currency": "BRL"},
		"precisão má":   {"currency": "BRL", "precision": "abc"},
		"precisão zero": {"currency": "BRL", "precision": "0"},
	} {
		rec := importLedger(t, router, "livro.csv", csv, fields)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "%s: %s", name, rec.Body.String())
	}
}

// TestLedgerImportAcceptsTheFilesOwnColumns covers the ERP whose export uses none
// of the known aliases.
func TestLedgerImportAcceptsTheFilesOwnColumns(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	const csv = `NSU;Valor (R$);Data da venda;Histórico
8881;1.234,56;05/01/2026;Recebimento
`
	fieldMap := `{"external_id":"NSU","amount":"Valor (R$)","date":"Data da venda","description":"Histórico"}`

	rec := importLedger(t, router, "extrato-erp.csv", csv, map[string]string{
		"currency": "BRL", "precision": "100", "amount_format": "br", "field_map": fieldMap,
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"imported":1`)
}

// TestLedgerImportAcceptsOFX covers importing the ledger side from an OFX file
// as well, through the same format gate as statement uploads.
func TestLedgerImportAcceptsOFX(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	const ofxBody = `OFXHEADER:100
DATA:OFXSGML
VERSION:102

<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL<BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260105<TRNAMT>100.00<FITID>led-1<MEMO>Venda PIX</STMTTRN>
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260106<TRNAMT>-42.42<FITID>led-2<MEMO>Taxa avulsa</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	rec := importLedger(t, router, "livro.ofx", ofxBody, map[string]string{
		"currency": "BRL", "precision": "100", "label": "omie",
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"imported":2`)

	repeat := importLedger(t, router, "livro.ofx", ofxBody, map[string]string{
		"currency": "BRL", "precision": "100", "label": "omie",
	})
	require.Equal(t, http.StatusCreated, repeat.Code, repeat.Body.String())
	assert.Contains(t, repeat.Body.String(), `"imported":0`)
	assert.Contains(t, repeat.Body.String(), `"skipped":2`)
}

// TestLedgerImportAcceptsXLSX covers importing the ledger side from an .xlsx
// workbook, through the same format gate as statement uploads.
func TestLedgerImportAcceptsXLSX(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	rec := importLedger(t, router, "livro.xlsx", reconXLSXFixture(t), map[string]string{
		"currency": "BRL", "precision": "100", "label": "excel",
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"imported":2`)

	repeat := importLedger(t, router, "livro.xlsx", reconXLSXFixture(t), map[string]string{
		"currency": "BRL", "precision": "100", "label": "excel",
	})
	require.Equal(t, http.StatusCreated, repeat.Code, repeat.Body.String())
	assert.Contains(t, repeat.Body.String(), `"imported":0`)
	assert.Contains(t, repeat.Body.String(), `"skipped":2`)
}

// TestLedgerImportRefusesPDF: nothing printed in a ledger proves how it was read.
func TestLedgerImportRefusesPDF(t *testing.T) {
	router := ledgerRouter(reconciliation.NewMemoryStore())
	rec := importLedger(t, router, "livro.pdf", reconPDFFixture(t), map[string]string{"currency": "BRL", "precision": "100"})
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "a ledger cannot be a PDF")
}

// TestLedgerImportAcceptsXLS covers importing the ledger side from a legacy
// Excel 97-2004 workbook.
func TestLedgerImportAcceptsXLS(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	rec := importLedger(t, router, "livro.xls", reconXLSFixture(t), map[string]string{
		"currency": "BRL", "precision": "100", "label": "excel-legacy",
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"imported":2`)

	repeat := importLedger(t, router, "livro.xls", reconXLSFixture(t), map[string]string{
		"currency": "BRL", "precision": "100", "label": "excel-legacy",
	})
	require.Equal(t, http.StatusCreated, repeat.Code, repeat.Body.String())
	assert.Contains(t, repeat.Body.String(), `"imported":0`)
	assert.Contains(t, repeat.Body.String(), `"skipped":2`)
}

// TestLedgerImportRejectsAMalformedFieldMap keeps a typo from becoming a silent
// "imported nothing".
func TestLedgerImportRejectsAMalformedFieldMap(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	rec := importLedger(t, router, "livro.csv", "a,b\n1,2\n", map[string]string{
		"currency": "BRL", "precision": "100", "field_map": "{nao é json",
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// TestLedgerImportRouteIsRegistered pins the path a client's integration will call.
func TestLedgerImportRouteIsRegistered(t *testing.T) {
	router := ledgerRouter(reconciliation.NewMemoryStore())

	got := map[string]bool{}
	for _, r := range router.Routes() {
		got[r.Method+" "+r.Path] = true
	}
	assert.True(t, got["POST /reconciliation/ledger/import"],
		fmt.Sprintf("route not registered; have %v", got))
}

// pushEntries posts the real-time body.
func pushEntries(t *testing.T, router *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/reconciliation/ledger/entries", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// TestLedgerPushAcceptsOneEntryAtATime is the ERP integration: an entry as it is
// booked, not a monthly file.
func TestLedgerPushAcceptsOneEntryAtATime(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	rec := pushEntries(t, router, `{
		"currency": "BRL", "precision": 100, "label": "omie",
		"entries": [{"external_id":"nf-1","amount":"100.00","occurred_at":"2026-01-05T12:00:00Z",
		             "reference":"DOC-1","description":"Venda"}]
	}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"imported":1`)
}

// TestLedgerPushIsIdempotentOnRetry is why a client can retry a timeout safely.
func TestLedgerPushIsIdempotentOnRetry(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	body := `{"currency":"BRL","precision":100,"entries":[
		{"external_id":"nf-1","amount":"100.00","occurred_at":"2026-01-05T12:00:00Z"}]}`

	first := pushEntries(t, router, body)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())

	second := pushEntries(t, router, body)
	require.Equal(t, http.StatusCreated, second.Code, second.Body.String())
	assert.Contains(t, second.Body.String(), `"imported":0`)
	assert.Contains(t, second.Body.String(), `"skipped":1`)
}

// TestLedgerPushValidatesTheContract covers the four ways a client can get it wrong.
func TestLedgerPushValidatesTheContract(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	for name, body := range map[string]string{
		"sem moeda":      `{"precision":100,"entries":[{"external_id":"a","amount":"1","occurred_at":"2026-01-05T12:00:00Z"}]}`,
		"sem precisão":   `{"currency":"BRL","entries":[{"external_id":"a","amount":"1","occurred_at":"2026-01-05T12:00:00Z"}]}`,
		"sem entries":    `{"currency":"BRL","precision":100,"entries":[]}`,
		"data inválida":  `{"currency":"BRL","precision":100,"entries":[{"external_id":"a","amount":"1","occurred_at":"05/01/2026"}]}`,
		"corpo inválido": `nao e json`,
	} {
		rec := pushEntries(t, router, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "%s: %s", name, rec.Body.String())
	}
}

// TestLedgerPushReportsRejectedEntriesWithoutFailingTheBatch keeps a single bad row
// from hiding the good ones, and keeps the count honest.
func TestLedgerPushReportsRejectedEntriesWithoutFailingTheBatch(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := ledgerRouter(store)

	rec := pushEntries(t, router, `{"currency":"BRL","precision":100,"entries":[
		{"external_id":"ok-1","amount":"100.00","occurred_at":"2026-01-05T12:00:00Z"},
		{"amount":"50.00","occurred_at":"2026-01-05T12:00:00Z"}]}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"imported":1`)
	assert.Contains(t, rec.Body.String(), "external_id")
}

// TestLedgerPushRouteIsRegistered pins the path an ERP integration will call.
func TestLedgerPushRouteIsRegistered(t *testing.T) {
	router := ledgerRouter(reconciliation.NewMemoryStore())

	got := map[string]bool{}
	for _, r := range router.Routes() {
		got[r.Method+" "+r.Path] = true
	}
	assert.True(t, got["POST /reconciliation/ledger/entries"],
		fmt.Sprintf("route not registered; have %v", got))
}

// TestReconciliationPageIsServedWithoutAKey pins the one unauthenticated path.
//
// A browser navigation cannot set X-Tract-Key, and asking for a key before showing
// a form is a chicken-and-egg the user would have to solve with curl. The page
// carries no data — every number it shows comes from the authenticated endpoints.
func TestReconciliationPageIsServedWithoutAKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(reconciliation.NewMemoryStore()), reconLedger: stubCandidates{}}
	apiInstance.registerReconciliationUIRoutes(router)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ReconciliationUIPath, nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, rec.Body.String(), "<title>Conciliação")
	// The page must not carry data: it is the same bytes for every caller.
	assert.NotContains(t, rec.Body.String(), "run_id=")
}

// TestResolveRecordsTheCredentialBehindTheName is the whole point of the two
// columns: the record keeps the declaration and the proof apart.
func TestResolveRecordsTheCredentialBehindTheName(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ctx := context.Background()

	src := &reconciliation.Source{ID: "src_x", Name: "Extrato", Kind: reconciliation.KindFile,
		Currency: "BRL", Precision: 100, Active: true}
	require.NoError(t, store.SaveSource(ctx, src))

	svc := &reconciliation.Service{Store: store}
	ing, err := svc.IngestFile(ctx, src, strings.NewReader("external_id,amount,date\nx1,10.00,2026-01-05\n"), "csv")
	require.NoError(t, err)
	run, err := svc.MatchRun(ctx, src, ing.ID, reconciliation.RunConfig{}, stubCandidates{})
	require.NoError(t, err)

	list, err := store.Exceptions(ctx, run.ID, "", "", 0, 0)
	require.NoError(t, err)
	require.NotEmpty(t, list)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: stubCandidates{}}
	// A named key, as a deployment with one key per person would have. The
	// middleware goes on before the route: gin snapshots the handler chain at
	// registration, so a Use afterwards silently does nothing.
	keyName := "ana-notebook"
	router.Use(func(c *gin.Context) {
		c.Set("apiKey", &model.APIKey{APIKeyID: "key_1", Name: keyName})
		c.Next()
	})
	apiInstance.registerReconciliationExceptionRoutes(router)

	body := `{"status":"resolved","resolution":"conferido no extrato","reviewer":"Ana Silva"}`
	req := httptest.NewRequest(http.MethodPost,
		"/reconciliation/exceptions/"+list[0].ID+"/resolve", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	stored, err := store.Exception(ctx, list[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "Ana Silva", stored.ResolvedBy, "the declaration is kept as typed")
	assert.Equal(t, keyName, stored.ResolvedByKey, "and the credential that authenticated is kept beside it")
}

// TestResolveFallsBackToTheKeyName covers the ergonomics: a per-person key already
// identifies the person, so making them retype the name is friction that buys
// nothing.
func TestResolveFallsBackToTheKeyName(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ctx := context.Background()

	src := &reconciliation.Source{ID: "src_y", Name: "Extrato", Kind: reconciliation.KindFile,
		Currency: "BRL", Precision: 100, Active: true}
	require.NoError(t, store.SaveSource(ctx, src))
	svc := &reconciliation.Service{Store: store}
	ing, err := svc.IngestFile(ctx, src, strings.NewReader("external_id,amount,date\ny1,10.00,2026-01-05\n"), "csv")
	require.NoError(t, err)
	run, err := svc.MatchRun(ctx, src, ing.ID, reconciliation.RunConfig{}, stubCandidates{})
	require.NoError(t, err)
	list, err := store.Exceptions(ctx, run.ID, "", "", 0, 0)
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: stubCandidates{}}
	router.Use(func(c *gin.Context) {
		c.Set("apiKey", &model.APIKey{APIKeyID: "key_2", Name: "ana-notebook"})
		c.Next()
	})
	apiInstance.registerReconciliationExceptionRoutes(router)

	// No reviewer in the body.
	body := `{"status":"resolved","resolution":"conferido"}`
	req := httptest.NewRequest(http.MethodPost,
		"/reconciliation/exceptions/"+list[0].ID+"/resolve", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	stored, err := store.Exception(ctx, list[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "ana-notebook", stored.ResolvedBy)
	assert.Equal(t, "ana-notebook", stored.ResolvedByKey)
}

// TestResolveStillNeedsANameWithoutANamedKey keeps the honest gap visible: the
// master key belongs to the operator and names nobody, so the declaration is
// required and stays unverified.
func TestResolveStillNeedsANameWithoutANamedKey(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	ctx := context.Background()

	src := &reconciliation.Source{ID: "src_z", Name: "Extrato", Kind: reconciliation.KindFile,
		Currency: "BRL", Precision: 100, Active: true}
	require.NoError(t, store.SaveSource(ctx, src))
	svc := &reconciliation.Service{Store: store}
	ing, err := svc.IngestFile(ctx, src, strings.NewReader("external_id,amount,date\nz1,10.00,2026-01-05\n"), "csv")
	require.NoError(t, err)
	run, err := svc.MatchRun(ctx, src, ing.ID, reconciliation.RunConfig{}, stubCandidates{})
	require.NoError(t, err)
	list, err := store.Exceptions(ctx, run.ID, "", "", 0, 0)
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: stubCandidates{}}
	apiInstance.registerReconciliationExceptionRoutes(router)
	// Master key: nothing in the context, as the middleware leaves it.

	body := `{"status":"resolved","resolution":"conferido"}`
	req := httptest.NewRequest(http.MethodPost,
		"/reconciliation/exceptions/"+list[0].ID+"/resolve", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// TestContradictingAmountRejectsTheWholeRequest: an amount written in another
// convention used to be stored a hundred times too large. Every route refuses the
// request, names the value and the format, and stores none of its good rows.
func TestContradictingAmountRejectsTheWholeRequest(t *testing.T) {
	const csv = "external_id,amount,date\nx1,\"1.500,00\",2026-01-05\nx2,150.00,2026-01-05\n"

	upload := func(t *testing.T, router *gin.Engine) *httptest.ResponseRecorder {
		id := createReconSource(t, router, fileSourceBody)
		body, contentType := reconUpload(t, "extrato.csv", csv)
		return reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	}
	push := func(t *testing.T, router *gin.Engine) *httptest.ResponseRecorder {
		id := createReconSource(t, router,
			`{"name":"push","kind":"push","currency":"BRL","precision":100,"config":{"amount_format":"br"}}`)
		return reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/records",
			[]byte(`[{"external_id":"x1","amount":"1.500,00","date":"2026-01-05"},{"external_id":"x2","amount":"150.00","date":"2026-01-05"}]`),
			"application/json")
	}
	ledgerFile := func(t *testing.T, router *gin.Engine) *httptest.ResponseRecorder {
		return importLedger(t, router, "livro.csv", csv, map[string]string{
			"currency": "BRL", "precision": "100", "amount_format": "br"})
	}
	ledgerPush := func(t *testing.T, router *gin.Engine) *httptest.ResponseRecorder {
		return pushEntries(t, router, `{"currency":"BRL","precision":100,"entries":[
			{"external_id":"x1","amount":"1500.00","occurred_at":"2026-01-05T12:00:00Z"},
			{"external_id":"x2","amount":"150,00","occurred_at":"2026-01-05T12:00:00Z"}]}`)
	}

	for _, tc := range []struct {
		name, value, format string
		status              int
		call                func(*testing.T, *gin.Engine) *httptest.ResponseRecorder
	}{
		{"statement upload", "150.00", "br", http.StatusUnprocessableEntity, upload},
		{"record push", "150.00", "br", http.StatusUnprocessableEntity, push},
		{"ledger import", "150.00", "br", http.StatusBadRequest, ledgerFile},
		{"ledger push", "150,00", "plain", http.StatusBadRequest, ledgerPush},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := reconciliation.NewMemoryStore()
			rec := tc.call(t, ledgerRouter(store))
			assert.Equal(t, tc.status, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), tc.value)
			assert.Contains(t, rec.Body.String(), "amount_format "+tc.format)

			ctx := context.Background()
			ingests, err := store.Ingests(ctx, "", "", 0, 0)
			require.NoError(t, err)
			for _, ing := range ingests {
				records, err := store.Records(ctx, ing.ID, 0, 0)
				require.NoError(t, err)
				assert.Empty(t, records)
			}
			day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
			candidates, err := store.CandidatesInWindow(ctx, "BRL", 100, day.AddDate(0, 0, -2), day.AddDate(0, 0, 2))
			require.NoError(t, err)
			assert.Empty(t, candidates)
		})
	}
}

// Entries imported while matching reads the internal ledger are stored and never
// used, and nothing else would tell the caller.
func TestLedgerImportWarnsWhenEntriesWillNotBeUsed(t *testing.T) {
	const csv = "external_id,amount,date,reference,description\nled-1,100.00,2026-01-05,DOC-1,Venda PIX\n"
	const push = `{"currency":"BRL","precision":100,"entries":[{"external_id":"p-1","amount":"1.00","occurred_at":"2026-01-05T12:00:00Z"}]}`

	for name, tc := range map[string]struct {
		ledger reconciliation.CandidateSource
		warns  bool
	}{
		"ledger source": {LedgerCandidates{}, true},
		"erp source":    {reconciliation.ERPCandidates{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			hook := logtest.NewGlobal()
			t.Cleanup(hook.Reset)
			gin.SetMode(gin.TestMode)
			router := gin.New()
			Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: tc.ledger}.registerReconciliationLedgerRoutes(router)

			req := httptest.NewRequest(http.MethodPost, "/reconciliation/ledger/entries", strings.NewReader(push))
			req.Header.Set("Content-Type", "application/json")
			pushed := httptest.NewRecorder()
			router.ServeHTTP(pushed, req)

			for _, rec := range []*httptest.ResponseRecorder{
				importLedger(t, router, "livro.csv", csv, map[string]string{"currency": "BRL", "precision": "100"}),
				pushed,
			} {
				require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
				var out map[string]any
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
				warning, _ := out["warning"].(string)
				if tc.warns {
					assert.Contains(t, warning, "TRACT_RECONCILIATION_CANDIDATE_SOURCE=erp")
				} else {
					assert.NotContains(t, out, "warning")
				}
			}

			logged := 0
			for _, entry := range hook.AllEntries() {
				if entry.Level == logrus.WarnLevel && strings.Contains(entry.Message, "TRACT_RECONCILIATION_CANDIDATE_SOURCE=erp") {
					logged++
				}
			}
			if tc.warns {
				assert.Equal(t, 2, logged)
			} else {
				assert.Zero(t, logged)
			}
		})
	}
}

// An account reconciles only against what it imports, whatever the deployment
// reads, so telling it the entries will not be used would be false.
func TestLedgerImportDoesNotWarnAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("apiKey", &model.APIKey{OwnerID: "acct_abc"}) })
	Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: LedgerCandidates{}}.registerReconciliationLedgerRoutes(router)

	rec := pushEntries(t, router, `{"currency":"BRL","precision":100,"entries":[{"external_id":"p-1","amount":"1.00","occurred_at":"2026-01-05T12:00:00Z"}]}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "warning")
}
