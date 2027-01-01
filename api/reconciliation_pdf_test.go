package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A statement in PDF goes in through the same door as the others, and what was refused says why.
func TestUploadOfAStatementInPDF(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	key := isolationMasterKey
	send := func(path, file string) (int, string) {
		t.Helper()
		data, err := os.ReadFile("../reconciliation/testdata/pdf/" + file)
		require.NoError(t, err)
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", file)
		require.NoError(t, err)
		_, _ = part.Write(data)
		_ = form.WriteField("currency", "BRL")
		_ = form.WriteField("precision", "100")
		require.NoError(t, form.Close())
		rec := w.do(http.MethodPost, path, key, body.String(), form.FormDataContentType(), nil)
		return rec.Code, rec.Body.String()
	}
	rec := w.do(http.MethodPost, "/reconciliation/sources", key, `{"name":"banco","kind":"file","currency":"BRL","precision":100}`, "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	source := "/reconciliation/sources/" + stringField(t, rec.Body.Bytes(), "source_id") + "/upload"

	code, body := send(source, "b-itau.pdf")
	require.Equal(t, http.StatusCreated, code, body)
	assert.Contains(t, body, `"record_count":60`)
	code, body = send(source, "b-itau.pdf")
	require.Equal(t, http.StatusCreated, code, body)
	assert.Contains(t, body, `"skipped_count":60`, "the same file again changes nothing")

	code, body = send(source, "r-falta.pdf")
	assert.Equal(t, http.StatusUnprocessableEntity, code, body)
	assert.Contains(t, body, "pdf balance_mismatch: page 1, 2026-12-05: off by 1714.22")
	assert.Contains(t, body, `"record_count":0`)

	code, body = send("/reconciliation/ledger/import", "b-itau.pdf")
	assert.Equal(t, http.StatusBadRequest, code, body)
	assert.Contains(t, body, "pdf ledger:")
}
