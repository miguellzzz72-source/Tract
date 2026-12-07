
package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// sourceBodyWithPrecision builds a file source at a given precision.
func sourceBodyWithPrecision(precision string) string {
	return `{
		"name": "Banco do Brasil - conta corrente",
		"kind": "file",
		"currency": "BRL",
		"precision": ` + precision + `,
		"config": {"amount_format": "br"}
	}`
}

// TestReconSourcePrecisionIsLockedAfterIngest is the guard against the quietest
// error this module can produce.
//
// A record stores its amount in minor units at its own precision, captured when
// it was parsed. Changing the source's precision afterwards re-scales nothing:
// the stored rows keep their units, and the next sum adds cents to thousandths.
// The total still looks like a total, which is exactly why the change has to be
// refused rather than accepted and discovered later in a close.
func TestReconSourcePrecisionIsLockedAfterIngest(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})
	sourceID := createReconSource(t, router, sourceBodyWithPrecision("100"))

	body, ct := reconUpload(t, "extrato.csv",
		"data;valor;documento;id\n"+
			"05/01/2026;100,00;DOC-1;TX-1\n")
	up := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+sourceID+"/upload", body, ct)
	require.Equal(t, http.StatusCreated, up.Code, up.Body.String())

	locked := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+sourceID,
		[]byte(sourceBodyWithPrecision("1000")), "application/json")
	assert.Equal(t, http.StatusConflict, locked.Code, locked.Body.String())
	assert.Contains(t, locked.Body.String(), "RECON_SOURCE_PRECISION_LOCKED")
	// The message has to say what the stored rows are in, or the operator cannot
	// tell which side is wrong.
	assert.Contains(t, locked.Body.String(), "100")

	// Everything else about the source stays editable.
	renamed := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+sourceID,
		[]byte(`{
			"name": "Banco do Brasil - conta pagamento",
			"kind": "file",
			"currency": "BRL",
			"precision": 100,
			"config": {"amount_format": "br"}
		}`), "application/json")
	assert.Equal(t, http.StatusOK, renamed.Code, renamed.Body.String())
	assert.Contains(t, renamed.Body.String(), "conta pagamento")
}

// TestReconSourcePrecisionIsEditableBeforeIngest keeps the guard from being
// absolute. A source created with the wrong precision and no data yet is a typo,
// and a typo must be fixable.
func TestReconSourcePrecisionIsEditableBeforeIngest(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})
	sourceID := createReconSource(t, router, sourceBodyWithPrecision("100"))

	rec := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+sourceID,
		[]byte(sourceBodyWithPrecision("1000")), "application/json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"precision":1000`)
}

// TestReconMatchRefusesMixedPrecisionOverHTTP proves the guard reaches the
// matcher: a record stored at another precision fails the pass with a code that
// says the data is inconsistent, not that the request was wrong.
func TestReconMatchRefusesMixedPrecisionOverHTTP(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})
	sourceID := createReconSource(t, router, sourceBodyWithPrecision("100"))

	// A record written at another precision, which is what a source re-scaled
	// mid-history would leave behind.
	rec := &reconciliation.Record{
		ID:          "rec_fine",
		IngestID:    "ing_1",
		SourceID:    sourceID,
		ExternalID:  "DOC-1",
		Amount:      matchMoney(t, "100.00"),
		Precision:   1000,
		Currency:    "BRL",
		OccurredAt:  midnightUTC,
		Description: "escrita em outra escala",
	}
	ctx := t.Context()
	require.NoError(t, store.CreateIngest(ctx, &reconciliation.Ingest{
		ID: "ing_1", SourceID: sourceID, Status: reconciliation.IngestCompleted,
	}))
	_, _, err := store.AppendRecords(ctx, []*reconciliation.Record{rec})
	require.NoError(t, err)

	out := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+sourceID+"/match",
		nil, "application/json")
	assert.Equal(t, http.StatusUnprocessableEntity, out.Code, out.Body.String())
	assert.True(t,
		strings.Contains(out.Body.String(), "RECON_PRECISION_MISMATCH"),
		"expected RECON_PRECISION_MISMATCH, got %s", out.Body.String())
}
