package apierror_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/lib/pq"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewAPIError(t *testing.T) {
	details := "Some internal error details"
	apiErr := apierror.NewAPIError(apierror.ErrInternalServer, "Something went wrong", details)

	assert.Equal(t, apierror.ErrInternalServer, apiErr.Code)
	assert.Equal(t, "Something went wrong", apiErr.Message)
	assert.Equal(t, details, apiErr.Details)
	assert.Equal(t, "INTERNAL_SERVER_ERROR: Something went wrong", apiErr.Error())
}

func TestMapErrorToHTTPStatus(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected int
	}{
		{
			name:     "NotFound Error",
			err:      apierror.NewAPIError(apierror.ErrNotFound, "Resource not found", nil),
			expected: http.StatusNotFound,
		},
		{
			name:     "Conflict Error",
			err:      apierror.NewAPIError(apierror.ErrConflict, "Conflict occurred", nil),
			expected: http.StatusConflict,
		},
		{
			name:     "InvalidInput Error",
			err:      apierror.NewAPIError(apierror.ErrInvalidInput, "Invalid input", nil),
			expected: http.StatusBadRequest,
		},
		{
			name:     "InternalServerError",
			err:      apierror.NewAPIError(apierror.ErrInternalServer, "Internal server error", nil),
			expected: http.StatusInternalServerError,
		},
		{
			name:     "Unknown Error",
			err:      errors.New("Unknown error"),
			expected: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statusCode := apierror.MapErrorToHTTPStatus(tt.err)
			assert.Equal(t, tt.expected, statusCode)
		})
	}
}

// The details of an APIError are often the error that caused it, which is for the log. Written
// as JSON, the one of the database driver names the schema, the table and the constraint.
func TestTheCauseOfAnErrorStaysOutOfTheAnswer(t *testing.T) {
	cause := &pq.Error{Code: "23505", Schema: "tract", Table: "transactions", Constraint: "idx_transactions_reference_unique"}
	for name, details := range map[string]any{"driver": cause, "wrapped": fmt.Errorf("insert: %w", cause)} {
		t.Run(name, func(t *testing.T) {
			e := apierror.NewAPIError(apierror.ErrTxnDuplicateReference, "reference a has already been used", details)
			assert.Equal(t, details, e.Details, "the code still has the cause")
			for _, v := range []any{e, &e, map[string]any{"error_detail": e}, apierror.NewErrorResponse(e.Code, e.Message, details)} {
				answer, err := json.Marshal(v)
				require.NoError(t, err)
				assert.NotContains(t, string(answer), "details")
				assert.NotContains(t, string(answer), "idx_")
				assert.Contains(t, string(answer), "TXN_DUPLICATE_REFERENCE")
			}
		})
	}
}

func TestDetailsMeantForTheCallerAreKept(t *testing.T) {
	answer, err := json.Marshal(apierror.APIError{Code: apierror.ErrBillPlanLimit, Message: "m", Details: map[string]int{"limit": 2}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"code":"BILL_PLAN_LIMIT","message":"m","details":{"limit":2}}`, string(answer))
}

func TestPublicMessage(t *testing.T) {
	for given, want := range map[string]string{
		"reference pedido-1 has already been used":                           "reference pedido-1 has already been used",
		"failed to save: pq: relation \"tract.x\" does not exist":            "failed to save",
		"pq: password authentication failed for user \"tract\"":              "internal server error",
		"cannot reach the queue: dial tcp 10.0.0.7:6379: connection refused": "cannot reach the queue",
		"the fpq: field is empty":                                            "the fpq: field is empty",
		"":                                                                   "",
	} {
		assert.Equal(t, want, apierror.PublicMessage(given), given)
	}
}
