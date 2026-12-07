

package tract

import (
	"context"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCreateBulkTransactions_SemaphoreSaturated asserts that when the async-bulk
// semaphore is fully held, an async request fails fast with a typed rate-limited
// error and a nil result, so the API layer reports 429 instead of dereferencing
// the nil result and panicking.
func TestCreateBulkTransactions_SemaphoreSaturated(t *testing.T) {
	// Hold every slot so the next TryAcquire fails.
	require.NoError(t, asyncBulkSemaphore.Acquire(context.Background(), 100))
	defer asyncBulkSemaphore.Release(100)

	l := &Tract{}
	result, err := l.CreateBulkTransactions(context.Background(), &model.BulkTransactionRequest{
		RunAsync:     true,
		Transactions: []*model.Transaction{{Reference: "ref_saturated"}},
	})

	require.Error(t, err)
	assert.Nil(t, result, "a saturated semaphore must return a nil result")

	var apiErr apierror.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, apierror.ErrRateLimited, apiErr.Code)
}
