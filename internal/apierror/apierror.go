package apierror

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/sirupsen/logrus"
)

// ErrorCode defines a string type to represent specific error codes used in the API.
type ErrorCode string

// Predefined error codes to represent different error conditions.
const (
	ErrNotFound       ErrorCode = "NOT_FOUND"             // Used when a requested resource is not found.
	ErrConflict       ErrorCode = "CONFLICT"              // Used when a request conflicts with the current state of the resource.
	ErrBadRequest     ErrorCode = "BAD_REQUEST"           // Used when a request contains invalid data or parameters.
	ErrInvalidInput   ErrorCode = "INVALID_INPUT"         // Used when the provided input does not meet the expected format or constraints.
	ErrInternalServer ErrorCode = "INTERNAL_SERVER_ERROR" // Used for general server errors that are not client-related.
	ErrRateLimited    ErrorCode = "RATE_LIMITED"          // Used when a request is rate limited.
)

// APIError represents a custom error structure for the API.
// It includes an error code, message, and optional details to provide additional context for the error.
type APIError struct {
	Code    ErrorCode   `json:"code"`              // The specific error code that identifies the type of error.
	Message string      `json:"message"`           // A human-readable message that describes the error.
	Details interface{} `json:"details,omitempty"` // Optional field for additional details or context about the error.
}

// Error implements the error interface for APIError.
// It returns a formatted string combining the error code and message.
func (e APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// MarshalJSON writes the error as a client sees it. Details are often the error that caused this
// one, kept for the log: written out, the one of the database driver names the schema, the table
// and the constraint. Details that are not an error were put there for the client.
func (e APIError) MarshalJSON() ([]byte, error) {
	type fields APIError // without this method, which would call itself
	e.Details = PublicDetails(e.Details)
	return json.Marshal(fields(e))
}

// PublicDetails returns what of the details may leave the server.
func PublicDetails(details interface{}) interface{} {
	if _, isCause := details.(error); isCause {
		return nil
	}
	return details
}

// internalText is where a message starts to repeat the database driver or the network, and
// everything after it.
var internalText = regexp.MustCompile(`(?s)[:\s]*\b(pq: |(dial|read|write) (tcp|unix)\b).*`)

// PublicMessage cuts from a message what the database driver or the network said, which names
// tables and internal addresses.
func PublicMessage(message string) string {
	public := internalText.ReplaceAllString(message, "")
	if public == "" && message != "" {
		return "internal server error"
	}
	return public
}

// NewAPIError creates a new APIError instance.
// It logs the error details and returns the error object with the provided code, message, and additional details.
func NewAPIError(code ErrorCode, message string, details interface{}) APIError {
	logrus.WithField("details", details).Error("API error") // Log the error details for monitoring and debugging.
	return APIError{
		Code:    code,
		Message: message,
		Details: details,
	}
}

// ErrorResponse is the standard envelope for structured error payloads.
type ErrorResponse struct {
	Error APIError `json:"error"`
}

// NewErrorResponse builds an ErrorResponse with the code normalized to its
// canonical form. Unlike NewAPIError it does not log; callers own logging.
func NewErrorResponse(code ErrorCode, message string, details interface{}) ErrorResponse {
	return ErrorResponse{
		Error: APIError{
			Code:    Normalize(code),
			Message: message,
			Details: details,
		},
	}
}

// MapErrorToHTTPStatus maps APIError codes to appropriate HTTP status codes.
// It unwraps the error chain to find an APIError (value or pointer) and
// resolves the status from the code catalog, normalizing legacy codes.
func MapErrorToHTTPStatus(err error) int {
	var apiErr APIError
	if errors.As(err, &apiErr) {
		return StatusForCode(Normalize(apiErr.Code))
	}
	var apiErrPtr *APIError
	if errors.As(err, &apiErrPtr) && apiErrPtr != nil {
		return StatusForCode(Normalize(apiErrPtr.Code))
	}
	return http.StatusInternalServerError // Default to 500 Internal Server Error if no specific mapping is found.
}
