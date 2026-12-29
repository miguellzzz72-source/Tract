package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/extrame/xls"
	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests exercise the reconciliation module over HTTP only. They attach a
// memory store to a bare router instead of a full Tract instance on purpose:
// the ledger is not involved in ingestion at all, and dragging Postgres into
// these assertions would make a parser test fail for a database reason.

// reconTestRouter mounts the module on a bare router.
func reconTestRouter(store reconciliation.Store) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store)}
	apiInstance.registerReconciliationV2Routes(router)
	return router
}

// reconDo performs one request and returns the recorder.
func reconDo(t *testing.T, router *gin.Engine, method, path string, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// reconErrorCode reads error_detail.code from an error response.
func reconErrorCodeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Detail struct {
			Code string `json:"code"`
		} `json:"error_detail"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload),
		"response is not JSON: %s", rec.Body.String())
	return payload.Detail.Code
}

// reconUpload builds a multipart body holding one file.
func reconUpload(t *testing.T, filename, content string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return buf.Bytes(), writer.FormDataContentType()
}

// createReconSource posts a source and returns its id.
func createReconSource(t *testing.T, router *gin.Engine, body string) string {
	t.Helper()
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources", []byte(body), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, "create source failed: %s", rec.Body.String())

	var out struct {
		SourceID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.NotEmpty(t, out.SourceID)
	return out.SourceID
}

const fileSourceBody = `{
	"name": "Banco do Brasil - conta corrente",
	"kind": "file",
	"currency": "BRL",
	"precision": 100,
	"config": {"amount_format": "br"}
}`

// TestReconciliationRoutesAreRegistered pins the exact route table. A typo in a
// path is invisible until a client calls it, and this list is the contract.
func TestReconRoutesAreRegistered(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())

	got := map[string]bool{}
	for _, route := range router.Routes() {
		got[route.Method+" "+route.Path] = true
	}

	want := []string{
		"POST /reconciliation/sources",
		"GET /reconciliation/sources",
		"GET /reconciliation/sources/:id",
		"PUT /reconciliation/sources/:id",
		"POST /reconciliation/sources/:id/upload",
		"POST /reconciliation/sources/:id/pull",
		"POST /reconciliation/sources/:id/records",
		"GET /reconciliation/ingests",
		"GET /reconciliation/ingests/:id",
		"GET /reconciliation/ingests/:id/records",
	}
	for _, route := range want {
		assert.True(t, got[route], "route %q is not registered", route)
	}
}

// TestReconciliationAnswers503WithoutStore covers the deployment where the API
// came up without a database. Every module route must answer 503 and say so,
// never panic on a nil store.
func TestReconAnswers503WithoutStore(t *testing.T) {
	router := reconTestRouter(nil)

	cases := []struct{ method, path string }{
		{http.MethodPost, "/reconciliation/sources"},
		{http.MethodGet, "/reconciliation/sources"},
		{http.MethodGet, "/reconciliation/sources/abc"},
		{http.MethodPut, "/reconciliation/sources/abc"},
		{http.MethodPost, "/reconciliation/sources/abc/upload"},
		{http.MethodPost, "/reconciliation/sources/abc/pull"},
		{http.MethodPost, "/reconciliation/sources/abc/records"},
		{http.MethodGet, "/reconciliation/ingests"},
		{http.MethodGet, "/reconciliation/ingests/abc"},
		{http.MethodGet, "/reconciliation/ingests/abc/records"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := reconDo(t, router, tc.method, tc.path, nil, "")
			assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
			assert.Equal(t, string(apierror.ErrReconUnavailable), reconErrorCodeOf(t, rec))
		})
	}
}

// TestCreateSourceValidationRejects covers the four things Validate guards, and
// checks each one reports a validation code rather than an upload failure.
func TestReconCreateSourceValidationRejects(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())

	cases := map[string]string{
		"missing name":        `{"kind":"file","currency":"BRL","precision":100}`,
		"unknown kind":        `{"name":"x","kind":"carrier-pigeon","currency":"BRL","precision":100}`,
		"missing currency":    `{"name":"x","kind":"file","precision":100}`,
		"precision not pow10": `{"name":"x","kind":"file","currency":"BRL","precision":7}`,
		"bad amount format":   `{"name":"x","kind":"file","currency":"BRL","precision":100,"config":{"amount_format":"pt-br"}}`,
		"http without url":    `{"name":"x","kind":"http","currency":"BRL","precision":100}`,
		"http without hosts":  `{"name":"x","kind":"http","currency":"BRL","precision":100,"config":{"url":"https://api.example.com/tx"}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources", []byte(body), "application/json")
			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, rec))
		})
	}
}

// TestCreateSourceRejectsMalformedJSON checks a syntax error is a 400 and not a
// 500, since a malformed body is the caller's fault.
func TestReconCreateSourceRejectsMalformedJSON(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources", []byte(`{"name":`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// TestSourceCRUDRoundTrip walks create → read → list → update → read.
func TestReconSourceCRUDRoundTrip(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	t.Run("read", func(t *testing.T) {
		rec := reconDo(t, router, http.MethodGet, "/reconciliation/sources/"+id, nil, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var src struct {
			SourceID  string `json:"source_id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Currency  string `json:"currency"`
			Precision int    `json:"precision"`
			Active    bool   `json:"active"`
			Config    struct {
				AmountFormat string `json:"amount_format"`
			} `json:"config"`
			CreatedAt string `json:"created_at"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &src))
		assert.Equal(t, id, src.SourceID)
		assert.Equal(t, "Banco do Brasil - conta corrente", src.Name)
		assert.Equal(t, "file", src.Kind)
		assert.Equal(t, "BRL", src.Currency)
		assert.Equal(t, 100, src.Precision)
		assert.True(t, src.Active, "active must default to true when omitted")
		assert.Equal(t, "br", src.Config.AmountFormat)
		assert.NotEmpty(t, src.CreatedAt)
	})

	t.Run("list", func(t *testing.T) {
		rec := reconDo(t, router, http.MethodGet, "/reconciliation/sources", nil, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var sources []struct {
			SourceID string `json:"source_id"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sources))
		require.Len(t, sources, 1)
		assert.Equal(t, id, sources[0].SourceID)
	})

	t.Run("update", func(t *testing.T) {
		body := `{"name":"BB - conta corrente (renomeada)","kind":"file","currency":"BRL","precision":100}`
		rec := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+id, []byte(body), "application/json")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		read := reconDo(t, router, http.MethodGet, "/reconciliation/sources/"+id, nil, "")
		require.Equal(t, http.StatusOK, read.Code)

		var src struct {
			Name   string `json:"name"`
			Active bool   `json:"active"`
		}
		require.NoError(t, json.Unmarshal(read.Body.Bytes(), &src))
		assert.Equal(t, "BB - conta corrente (renomeada)", src.Name)
		assert.True(t, src.Active)
	})
}

// TestUpdateSourceCanDeactivate covers the pointer field: an explicit false has
// to switch the source off, which a plain bool could not express.
func TestReconUpdateSourceCanDeactivate(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	body := `{"name":"off","kind":"file","currency":"BRL","precision":100,"active":false}`
	rec := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+id, []byte(body), "application/json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	read := reconDo(t, router, http.MethodGet, "/reconciliation/sources/"+id, nil, "")
	var src struct {
		Active bool `json:"active"`
	}
	require.NoError(t, json.Unmarshal(read.Body.Bytes(), &src))
	assert.False(t, src.Active, "explicit active:false must be honoured")
}

// TestGetSourceNotFound checks a missing id is 404 and not an empty object.
func TestReconGetSourceNotFound(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	rec := reconDo(t, router, http.MethodGet, "/reconciliation/sources/nope", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCodeOf(t, rec))
}

// TestSourcesActiveFilterAndValidation covers the ?active= switch.
func TestReconSourcesActiveFilterAndValidation(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	createReconSource(t, router, fileSourceBody)
	createReconSource(t, router, `{"name":"off","kind":"file","currency":"BRL","precision":100,"active":false}`)

	rec := reconDo(t, router, http.MethodGet, "/reconciliation/sources?active=true", nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var active []struct {
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &active))
	require.Len(t, active, 1)
	assert.Equal(t, "Banco do Brasil - conta corrente", active[0].Name)

	rec = reconDo(t, router, http.MethodGet, "/reconciliation/sources?active=maybe", nil, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, rec))
}

// TestUploadBrazilianCSVKeepsMoneyExact is the heart of the module: a semicolon
// separated, comma-decimal file with a thousands separator has to land as exact
// minor units, and the API has to hand money back as a string.
func TestReconUploadBrazilianCSVKeepsMoneyExact(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconTestRouter(store)
	id := createReconSource(t, router, fileSourceBody)

	// Semicolons, "1.234,56" thousands, "-0,10" sub-unit value, day-first date.
	csvBody := "data;descricao;valor;documento;id\n" +
		"02/01/2026;PIX recebido;1.234,56;DOC-1;TX-1\n" +
		"03/01/2026;Tarifa;−0,10;DOC-2;TX-2\n"

	body, contentType := reconUpload(t, "extrato.csv", csvBody)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		IngestID     string `json:"ingest_id"`
		SourceID     string `json:"source_id"`
		Status       string `json:"status"`
		RecordCount  int    `json:"record_count"`
		SkippedCount int    `json:"skipped_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, reconciliation.IngestCompleted, ing.Status)
	assert.Equal(t, id, ing.SourceID)
	assert.Equal(t, 2, ing.RecordCount)
	assert.Equal(t, 0, ing.SkippedCount)

	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	require.Equal(t, http.StatusOK, records.Code, records.Body.String())

	var out []struct {
		ExternalID  string `json:"external_id"`
		Reference   string `json:"reference"`
		Amount      string `json:"amount"`
		AmountMinor string `json:"amount_minor"`
		Precision   int    `json:"precision"`
		Currency    string `json:"currency"`
		Description string `json:"description"`
		OccurredAt  string `json:"occurred_at"`
	}
	require.NoError(t, json.Unmarshal(records.Body.Bytes(), &out))
	require.Len(t, out, 2)

	byExternal := map[string]int{}
	for i, r := range out {
		byExternal[r.ExternalID] = i
	}
	require.Contains(t, byExternal, "TX-1")
	require.Contains(t, byExternal, "TX-2")

	first := out[byExternal["TX-1"]]
	assert.Equal(t, "1234.56", first.Amount)
	assert.Equal(t, "123456", first.AmountMinor)
	assert.Equal(t, 100, first.Precision)
	assert.Equal(t, "BRL", first.Currency)
	assert.Equal(t, "DOC-1", first.Reference)
	assert.Equal(t, "PIX recebido", first.Description)
	assert.Contains(t, first.OccurredAt, "2026-01-02")

	second := out[byExternal["TX-2"]]
	assert.Equal(t, "-0.10", second.Amount)
	assert.Equal(t, "-10", second.AmountMinor)

	// Money must arrive quoted. A JSON number would be parsed as a float by
	// most clients, and that is the one place where rounding changes an answer.
	assert.Contains(t, records.Body.String(), `"amount":"1234.56"`)
	assert.NotContains(t, records.Body.String(), `"amount":1234.56`)
}

// TestUploadMissingFilePart checks a request with no file is a 400 that names
// the part, not a generic failure.
func TestReconUploadMissingFilePart(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", nil, "multipart/form-data")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "file")
}

// TestUploadRejectsUnsupportedExtension covers the format gate.
func TestReconUploadRejectsUnsupportedExtension(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	body, contentType := reconUpload(t, "extrato.docx", "not a statement")
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), ".csv, .json, .ofx, .pdf, .xlsx or .xls")
}

// TestUploadToInactiveSourceIsRefused covers the 409. It is a distinct code
// because the caller's next action is "activate the source", not "fix the file".
func TestReconUploadToInactiveSourceIsRefused(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, `{"name":"off","kind":"file","currency":"BRL","precision":100,"active":false}`)

	body, contentType := reconUpload(t, "extrato.csv", "date;amount;id\n2026-01-02;10,00;X\n")
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconSourceInactive), reconErrorCodeOf(t, rec))
}

// TestUploadWithNoUsableRowsIsUnprocessable checks the partial/failed split at
// the HTTP layer: an ingest that stored nothing is reported as failed, and the
// response still carries the ingest row so the reason is inspectable later.
func TestReconUploadWithNoUsableRowsIsUnprocessable(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	csvBody := "data;valor\n02/01/2026;abc\n03/01/2026;def\n"
	body, contentType := reconUpload(t, "extrato.csv", csvBody)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())

	var payload struct {
		Error  string `json:"error"`
		Ingest struct {
			IngestID    string `json:"ingest_id"`
			Status      string `json:"status"`
			RecordCount int    `json:"record_count"`
		} `json:"ingest"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	assert.NotEmpty(t, payload.Error)
	assert.Equal(t, reconciliation.IngestFailed, payload.Ingest.Status)
	assert.Equal(t, 0, payload.Ingest.RecordCount)
	assert.NotEmpty(t, payload.Ingest.IngestID, "a failed ingest must still be addressable")

	// The failed ingest is readable afterwards, which is what makes the failure
	// diagnosable instead of a lost request.
	read := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+payload.Ingest.IngestID, nil, "")
	assert.Equal(t, http.StatusOK, read.Code, read.Body.String())
}

// TestUploadPartialRowsSucceeds covers the normal month: most rows parse, a few
// do not, and the caller gets both the records and the complaint.
func TestReconUploadPartialRowsSucceeds(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	csvBody := "data;valor;id\n02/01/2026;10,00;A\n03/01/2026;oops;B\n04/01/2026;20,00;C\n"
	body, contentType := reconUpload(t, "extrato.csv", csvBody)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		Status      string `json:"status"`
		RecordCount int    `json:"record_count"`
		Error       string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, reconciliation.IngestCompleted, ing.Status)
	assert.Equal(t, 2, ing.RecordCount)
	assert.NotEmpty(t, ing.Error, "the unparseable row must be reported, not swallowed")
}

// TestUploadIsIdempotent checks that uploading the same file twice does not
// double the books. This is the property every downstream total depends on.
func TestReconUploadIsIdempotent(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	csvBody := "data;valor;id\n02/01/2026;10,00;A\n03/01/2026;20,00;B\n"

	first, ct := reconUpload(t, "extrato.csv", csvBody)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", first, ct)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	second, ct2 := reconUpload(t, "extrato.csv", csvBody)
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", second, ct2)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		IngestID     string `json:"ingest_id"`
		RecordCount  int    `json:"record_count"`
		SkippedCount int    `json:"skipped_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 0, ing.RecordCount, "no new records on the second upload")
	assert.Equal(t, 2, ing.SkippedCount, "the duplicates must be counted, not hidden")

	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	var out []json.RawMessage
	require.NoError(t, json.Unmarshal(records.Body.Bytes(), &out))
	assert.Empty(t, out, "the second ingest owns no records")
}

// TestReconUploadOFX covers the bank-statement format over the upload route:
// extension detection maps .ofx (and .qfx) to the OFX parser.
func TestReconUploadOFX(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	ofxBody := `OFXHEADER:100
DATA:OFXSGML
VERSION:102

<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL<BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<FITID>A<MEMO>PIX recebido</STMTTRN>
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260103<TRNAMT>-4.50<FITID>B<MEMO>Tarifa</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`
	body, contentType := reconUpload(t, "extrato.ofx", ofxBody)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		IngestID    string `json:"ingest_id"`
		RecordCount int    `json:"record_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 2, ing.RecordCount)

	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	require.Equal(t, http.StatusOK, records.Code, records.Body.String())
	assert.Contains(t, records.Body.String(), `"amount":"10.00"`)
	assert.Contains(t, records.Body.String(), `"amount":"-4.50"`)
}

// TestReconUploadXLSX covers the spreadsheet shape over the upload route:
// extension detection maps .xlsx to the workbook parser.
func TestReconUploadXLSX(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	body, contentType := reconUpload(t, "extrato.xlsx", reconXLSXFixture(t))
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		IngestID    string `json:"ingest_id"`
		RecordCount int    `json:"record_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 2, ing.RecordCount)

	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	require.Equal(t, http.StatusOK, records.Code, records.Body.String())
	assert.Contains(t, records.Body.String(), `"amount":"10.00"`)
	assert.Contains(t, records.Body.String(), `"amount":"-4.50"`)
}

// TestReconUploadPDF covers a statement in PDF: whole when the balances prove it, and a
// failed ingest with the reason when it cannot be read.
func TestReconUploadPDF(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)
	pdf := reconPDFFixture(t)

	body, contentType := reconUpload(t, "extrato.pdf", pdf)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var ing struct {
		IngestID    string `json:"ingest_id"`
		RecordCount int    `json:"record_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 2, ing.RecordCount)
	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	assert.Contains(t, records.Body.String(), `"amount":"1234.56"`)
	assert.Contains(t, records.Body.String(), `"amount":"-4.50"`)

	for name, tc := range map[string]struct{ content, reason string }{
		"misread amount": {strings.Replace(pdf, "(1.234,56)", "(1.234,65)", 1), "a difference of -0.09"},
		"not a pdf":      {"not really a pdf", "damaged"},
	} {
		body, contentType := reconUpload(t, "extrato.pdf", tc.content)
		rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s: %s", name, rec.Body.String())
		var refused struct {
			Ingest struct {
				Status      string                        `json:"status"`
				RecordCount int                           `json:"record_count"`
				Rejected    []reconciliation.RejectedLine `json:"rejected"`
			} `json:"ingest"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &refused))
		assert.Equal(t, "failed", refused.Ingest.Status, name)
		assert.Zero(t, refused.Ingest.RecordCount, name)
		require.Len(t, refused.Ingest.Rejected, 1, name)
		assert.Contains(t, refused.Ingest.Rejected[0].Reason, tc.reason, name)
	}
}

// TestReconUploadPDFTooLarge: a PDF has a limit of its own, below that of other files.
func TestReconUploadPDFTooLarge(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)
	body, contentType := reconUpload(t, "extrato.pdf", "%PDF-1.7\n"+strings.Repeat("x", reconciliation.MaxPDFBytes))
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "at most 15 MB")
}

// TestReconBusyIsNotAFailedUpload: a file nobody looked at is to be sent again.
func TestReconBusyIsNotAFailedUpload(t *testing.T) {
	code, ok := reconErrorCode(fmt.Errorf("upload: %w", reconciliation.ErrPDFBusy))
	assert.True(t, ok)
	assert.Equal(t, apierror.ErrReconBusy, code)
	assert.Equal(t, http.StatusServiceUnavailable, apierror.StatusForCode(code))
}

func reconPDFFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../reconciliation/testdata/extrato.pdf")
	require.NoError(t, err)
	return string(data)
}

func reconXLSXFixture(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	add("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Extrato" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	add("xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>Data</t></is></c><c r="B1" t="inlineStr"><is><t>Valor</t></is></c><c r="C1" t="inlineStr"><is><t>Descrição</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>02/01/2026</t></is></c><c r="B2"><v>10.00</v></c><c r="C2" t="inlineStr"><is><t>PIX recebido</t></is></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>03/01/2026</t></is></c><c r="B3"><v>-4.50</v></c><c r="C3" t="inlineStr"><is><t>Tarifa</t></is></c></row>
</sheetData></worksheet>`)
	require.NoError(t, zw.Close())
	return buf.String()
}

// TestReconUploadXLS covers the legacy Excel 97-2004 shape over the upload
// route: extension detection maps .xls to the BIFF parser.
func TestReconUploadXLS(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	body, contentType := reconUpload(t, "extrato.xls", reconXLSFixture(t))
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		IngestID    string `json:"ingest_id"`
		RecordCount int    `json:"record_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 2, ing.RecordCount)

	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	require.Equal(t, http.StatusOK, records.Code, records.Body.String())
	assert.Contains(t, records.Body.String(), `"amount":"10.00"`)
	assert.Contains(t, records.Body.String(), `"amount":"-4.50"`)
}

func reconXLSFixture(t *testing.T) string {
	t.Helper()
	wb := xls.NewWorkBook()
	sheet, err := wb.AddSheet("Extrato")
	require.NoError(t, err)
	for col, h := range []string{"Data", "Valor", "Descrição"} {
		require.NoError(t, sheet.SetString(0, col, h))
	}
	rows := []struct {
		day, desc string
		amount    float64
	}{
		{"02/01/2026", "PIX recebido", 10.00},
		{"03/01/2026", "Tarifa", -4.50},
	}
	for i, row := range rows {
		require.NoError(t, sheet.SetString(i+1, 0, row.day))
		require.NoError(t, sheet.SetNumber(i+1, 1, row.amount))
		require.NoError(t, sheet.SetString(i+1, 2, row.desc))
	}
	var buf bytes.Buffer
	_, err = wb.WriteTo(&buf)
	require.NoError(t, err)
	return buf.String()
}

// TestUploadJSONWithNestedRecordsPath covers the provider shape: an array buried
// under data.items, with decimal money as a JSON number.
func TestReconUploadJSONWithNestedRecordsPath(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, `{
		"name": "PSP webhook export",
		"kind": "file",
		"currency": "BRL",
		"precision": 100,
		"config": {"records_path": "data.items"}
	}`)

	payload := `{"data":{"items":[
		{"id":"p-1","reference":"R1","amount":"150.75","date":"2026-01-05T10:00:00Z","description":"venda"},
		{"id":"p-2","reference":"R2","amount":"-25.25","date":"2026-01-05T11:00:00Z","description":"estorno"}
	]}}`
	body, contentType := reconUpload(t, "export.json", payload)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		IngestID    string `json:"ingest_id"`
		RecordCount int    `json:"record_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 2, ing.RecordCount)

	records := reconDo(t, router, http.MethodGet, "/reconciliation/ingests/"+ing.IngestID+"/records", nil, "")
	require.Equal(t, http.StatusOK, records.Code, records.Body.String())
	assert.Contains(t, records.Body.String(), `"amount":"150.75"`)
	assert.Contains(t, records.Body.String(), `"amount":"-25.25"`)
}

// TestPullRefusesNonHTTPSource covers the kind gate before any network call.
func TestReconPullRefusesNonHTTPSource(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/pull", nil, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconSourceKindMismatch), reconErrorCodeOf(t, rec))
}

// TestPullRefusesLoopbackHost is the SSRF guard seen from the outside: even with
// the host explicitly allowed, a fetch that resolves to loopback must not
// happen. A reconciliation source that can read localhost is a data breach
// wearing a connector's clothes.
func TestReconPullRefusesLoopbackHost(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())

	// A real server, so a request that is wrongly allowed would visibly succeed.
	hit := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hit = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"leak","amount":"1.00","date":"2026-01-02"}]`))
	}))
	defer server.Close()

	host := strings.TrimPrefix(server.URL, "http://")
	body := fmt.Sprintf(`{
		"name": "internal",
		"kind": "http",
		"currency": "BRL",
		"precision": 100,
		"config": {"url": %q, "allowed_hosts": [%q]}
	}`, server.URL+"/tx", host)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources", []byte(body), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var created struct {
		SourceID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	pull := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+created.SourceID+"/pull", nil, "")
	assert.NotEqual(t, http.StatusCreated, pull.Code, "a loopback fetch must never succeed: %s", pull.Body.String())
	assert.False(t, hit, "the guarded fetch reached the server; SSRF defence is not working")
}

// TestPushAcceptsProviderWebhook covers the third ingest path.
func TestReconPushAcceptsProviderWebhook(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, `{
		"name": "Pix",
		"kind": "push",
		"currency": "BRL",
		"precision": 100
	}`)

	payload := `[{"end_to_end_id":"E123","amount":"99.90","date":"2026-01-06","description":"pix in"}]`
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/records", []byte(payload), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var ing struct {
		RecordCount int `json:"record_count"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ing))
	assert.Equal(t, 1, ing.RecordCount)
}

// TestPushRejectsEmptyBody checks a webhook that fires with nothing is a 400.
func TestReconPushRejectsEmptyBody(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, `{"name":"Pix","kind":"push","currency":"BRL","precision":100}`)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/records", nil, "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// TestPushRejectsOversizedPayload covers the 8MB ceiling. A webhook endpoint
// that reads an unbounded body is a memory exhaustion bug on a bad day.
func TestReconPushRejectsOversizedPayload(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, `{"name":"Pix","kind":"push","currency":"BRL","precision":100}`)

	oversized := bytes.Repeat([]byte("x"), (8<<20)+64)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/records", oversized, "application/json")
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
}

// TestIngestListingAndFilters covers the ingest index, its status filter and the
// rejection of an unknown status.
func TestReconIngestListingAndFilters(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)

	body, ct := reconUpload(t, "extrato.csv", "data;valor;id\n02/01/2026;10,00;A\n")
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, ct)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	list := reconDo(t, router, http.MethodGet, "/reconciliation/ingests", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	var ingests []struct {
		IngestID string `json:"ingest_id"`
		SourceID string `json:"source_id"`
		Status   string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &ingests))
	require.Len(t, ingests, 1)
	assert.Equal(t, id, ingests[0].SourceID)
	assert.Equal(t, reconciliation.IngestCompleted, ingests[0].Status)

	filtered := reconDo(t, router, http.MethodGet, "/reconciliation/ingests?source_id="+id+"&status=completed", nil, "")
	assert.Equal(t, http.StatusOK, filtered.Code, filtered.Body.String())

	bogus := reconDo(t, router, http.MethodGet, "/reconciliation/ingests?status=half-done", nil, "")
	assert.Equal(t, http.StatusBadRequest, bogus.Code, bogus.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, bogus))
}

// TestIngestNotFound covers the missing-ingest path for both endpoints.
func TestReconIngestNotFound(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())

	for _, path := range []string{
		"/reconciliation/ingests/missing",
		"/reconciliation/ingests/missing/records",
	} {
		rec := reconDo(t, router, http.MethodGet, path, nil, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "%s: %s", path, rec.Body.String())
		assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCodeOf(t, rec))
	}
}

// TestPaginationIsValidated checks the shared paging guard is wired in.
func TestReconPaginationIsValidated(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())

	for _, path := range []string{
		"/reconciliation/sources?limit=0",
		"/reconciliation/sources?limit=501",
		"/reconciliation/sources?offset=-1",
		"/reconciliation/ingests?limit=abc",
	} {
		rec := reconDo(t, router, http.MethodGet, path, nil, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code, "%s: %s", path, rec.Body.String())
		assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, rec))
	}
}

// TestUploadToMissingSourceIsNotFound checks the source is resolved before the
// body is parsed, so a typo in the id does not produce a confusing parse error.
func TestReconUploadToMissingSourceIsNotFound(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())

	body, ct := reconUpload(t, "extrato.csv", "data;valor\n02/01/2026;10,00\n")
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/ghost/upload", body, ct)
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrReconNotFound), reconErrorCodeOf(t, rec))
}
