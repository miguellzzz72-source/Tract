package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const megabyte = 1 << 20

// countedBody counts how much of a request was read.
type countedBody struct {
	io.Reader
	read int
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

// TestOversizedBodiesAreNotRead sends 8 MB to a deployment that takes uploads of 2 MB
// and other requests of 1 MB.
func TestOversizedBodiesAreNotRead(t *testing.T) {
	w := newIsolationWorld(t, nil, true, func(conf *config.Configuration) {
		conf.Server.MaxUploadSizeMB, conf.Server.MaxRequestBodySizeMB = 2, 1
	})
	key := w.issueKey(t, "acct_x")
	source := w.createSource(t, key, "extrato")

	padding := strings.Repeat("x", 8*megabyte)
	file, fileType := form("x.csv", "id,amount,date\nTX-1,1.00,2026-01-05\n"+padding, map[string]string{"currency": "BRL", "precision": "100"})
	for name, tc := range map[string]struct {
		path, key, body, contentType string
		most                         int
	}{
		"ledger import":    {"/reconciliation/ledger/import", key, file, fileType, 2 * megabyte},
		"statement upload": {"/reconciliation/sources/" + source + "/upload", key, file, fileType, 2 * megabyte},
		"operator upload":  {"/reconciliation/upload", isolationMasterKey, file, fileType, 2 * megabyte},
		// These read JSON whatever the header says, so the header must not lift the limit.
		"signup as a form":  {"/signup", "", `{"email":"` + padding + `"}`, "multipart/form-data; boundary=x", megabyte},
		"entries as a form": {"/reconciliation/ledger/entries", key, `{"currency":"` + padding + `"}`, "multipart/form-data; boundary=x", megabyte},
	} {
		t.Run(name, func(t *testing.T) {
			body := &countedBody{Reader: strings.NewReader(tc.body)}
			req := httptest.NewRequest(http.MethodPost, tc.path, body)
			req.Header.Set("Content-Type", tc.contentType)
			req.Header.Set(middleware.KeyHeader, tc.key)
			rec := httptest.NewRecorder()
			w.router.ServeHTTP(rec, req)
			assert.LessOrEqual(t, body.read, tc.most+megabyte/2)
			if tc.contentType == fileType {
				require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
				assert.Equal(t, string(apierror.ErrGenPayloadTooLarge), reconErrorCodeOf(t, rec))
			} else {
				assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			}
		})
	}

	// A file within the limit is above the limit of other requests, and still goes in.
	file, fileType = form("x.csv", "id,amount,date,description\nTX-1,1.00,2026-01-05,"+padding[:megabyte*3/2]+"\n", map[string]string{"currency": "BRL", "precision": "100"})
	for _, path := range []string{"/reconciliation/ledger/import", "/reconciliation/sources/" + source + "/upload"} {
		rec := w.do(http.MethodPost, path, key, file, fileType, nil)
		assert.Equal(t, http.StatusCreated, rec.Code, "%s: %s", path, rec.Body.String())
	}
}
