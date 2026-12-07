

package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
)

func queuedTransferBody(reference, source, destination string) map[string]interface{} {
	return map[string]interface{}{
		"amount":      1,
		"precision":   100,
		"currency":    "USD",
		"reference":   reference,
		"description": "queued durability",
		"source":      source,
		"destination": destination,
	}
}

// A 201 QUEUED answer must have a saved row behind it.
func TestQueuedTransactionIsSavedBeforeAnswer(t *testing.T) {
	router, b, err := setupRouter()
	require.NoError(t, err)
	src, dst := newDryRunFixture(t, b)

	reference := model.GenerateUUIDWithSuffix("durable")
	w := doJSON(router, http.MethodPost, "/transactions", queuedTransferBody(reference, src, dst))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var answered model.Transaction
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &answered))
	assert.Equal(t, "QUEUED", answered.Status)

	saved, err := b.GetDataSource().GetTransactionByRef(t.Context(), reference)
	require.NoError(t, err, "the transaction must be saved by the time the API answers")
	assert.Equal(t, answered.TransactionID, saved.TransactionID)
	assert.Equal(t, "QUEUED", saved.Status)
}

func TestQueuedTransactionDuplicateReferenceConflicts(t *testing.T) {
	router, b, err := setupRouter()
	require.NoError(t, err)
	src, dst := newDryRunFixture(t, b)

	reference := model.GenerateUUIDWithSuffix("dupqueued")
	first := doJSON(router, http.MethodPost, "/transactions", queuedTransferBody(reference, src, dst))
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())

	second := doJSON(router, http.MethodPost, "/transactions", queuedTransferBody(reference, src, dst))
	assertErrorCode(t, second, http.StatusConflict, apierror.ErrTxnDuplicateReference)
}

func TestQueuedTransactionWithUnknownBalanceIsNotAccepted(t *testing.T) {
	router, b, err := setupRouter()
	require.NoError(t, err)
	_, dst := newDryRunFixture(t, b)

	reference := model.GenerateUUIDWithSuffix("missingbal")
	w := doJSON(router, http.MethodPost, "/transactions", queuedTransferBody(reference, model.GenerateUUIDWithSuffix("bln"), dst))
	assertErrorCode(t, w, http.StatusNotFound, apierror.ErrBalNotFound)

	_, err = b.GetDataSource().GetTransactionByRef(t.Context(), reference)
	assert.Error(t, err, "a transaction that was not accepted must not be saved")
}
