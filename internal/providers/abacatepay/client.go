package abacatepay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/miguellzzz72-source/tract/internal/providers"
)

const (
	defaultBaseURL    = "https://api.abacatepay.com"
	defaultTimeout    = 30 * time.Second
	maxSafeJSONNumber = "9007199254740991"
	maxResponseBytes  = 2 << 20
)

// Config contains the merchant credentials and isolated HTTP settings.
type Config struct {
	APIKey        string
	BaseURL       string
	WebhookSecret string
	Timeout       time.Duration
	Transport     http.RoundTripper
}

// Client implements the payment-provider contract for AbacatePay.
type Client struct {
	apiKey        string
	baseURL       *url.URL
	webhookSecret string
	httpClient    *http.Client
}

var _ providers.Provider = (*Client)(nil)

// New constructs a client through netguard, with conservative timeout defaults.
func New(config Config) (*Client, error) {
	base := config.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	parsed, err := netguard.ValidateURL(base, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid AbacatePay base URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("AbacatePay base URL must use HTTPS")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""

	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	// A payment endpoint has no legitimate reason to redirect. One hop is
	// enough: the guard refuses the first one and the client treats that as a
	// terminal policy decision, not a transport failure.
	httpClient := netguard.NewClient(netguard.Options{Timeout: timeout, MaxRedirects: 1, Transport: config.Transport})
	return &Client{apiKey: config.APIKey, baseURL: parsed, webhookSecret: config.WebhookSecret, httpClient: httpClient}, nil
}

// APIError retains structured provider error details without exposing configured credentials.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e == nil {
		return "AbacatePay API error"
	}
	if e.Message == "" {
		return fmt.Sprintf("AbacatePay API returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("AbacatePay API returned HTTP %d: %s", e.StatusCode, e.Message)
}

// RequestError identifies deterministic invalid input or unsupported request
// semantics. Retry decisions remain centralized in Client.Classify.
type RequestError struct {
	Err error
}

func (e *RequestError) Error() string {
	if e == nil || e.Err == nil {
		return "invalid provider request"
	}
	return e.Err.Error()
}

func (e *RequestError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type redirectRefusedError struct {
	cause error
}

func (e *redirectRefusedError) Error() string {
	return "AbacatePay redirect was refused"
}

func (e *redirectRefusedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func isRedirectRefusal(response *http.Response, err error) bool {
	if response == nil || response.StatusCode < http.StatusMultipleChoices || response.StatusCode >= 400 || response.Header.Get("Location") == "" {
		return false
	}
	var requestErr *url.Error
	return errors.As(err, &requestErr)
}

func asRequestError(err error) error {
	if err == nil {
		return nil
	}
	var requestErr *RequestError
	if errors.As(err, &requestErr) {
		return err
	}
	return &RequestError{Err: err}
}

type apiEnvelope struct {
	Data    json.RawMessage `json:"data"`
	Success json.RawMessage `json:"success"`
	Error   json.RawMessage `json:"error"`
}

// endpoint joins an API path to the configured origin and validates the final URL.
func (c *Client) endpoint(path string, query url.Values) (string, error) {
	u := *c.baseURL
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawPath = ""
	u.Fragment = ""
	u.RawQuery = ""
	if query != nil {
		u.RawQuery = query.Encode()
	}
	result := u.String()
	if _, err := netguard.ValidateURL(result, nil, false); err != nil {
		return "", err
	}
	return result, nil
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, payload any) ([]byte, error) {
	if c == nil || c.httpClient == nil {
		return nil, errors.New("AbacatePay client is not initialized")
	}
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, asRequestError(errors.New("AbacatePay API key is required"))
	}
	if ctx == nil {
		return nil, errors.New("request context is required")
	}
	target, err := c.endpoint(path, query)
	if err != nil {
		return nil, fmt.Errorf("invalid AbacatePay request URL: %w", err)
	}
	var body io.Reader
	if payload != nil {
		encoded, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			return nil, fmt.Errorf("encode AbacatePay request: %w", marshalErr)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("create AbacatePay request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if isRedirectRefusal(response, err) || errors.Is(err, netguard.ErrRedirectRefused) {
			return nil, &redirectRefusedError{cause: err}
		}
		return nil, fmt.Errorf("AbacatePay request failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read AbacatePay response: %w", err)
	}
	if len(data) > maxResponseBytes {
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return nil, c.makeAPIError(response.StatusCode, data[:maxResponseBytes])
		}
		return nil, errors.New("AbacatePay response exceeds size limit")
	}

	var envelope apiEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return nil, c.makeAPIError(response.StatusCode, data)
		}
		return nil, errors.New("decode AbacatePay response: invalid JSON")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, c.makeAPIError(response.StatusCode, data)
	}
	positive, negative := successIndicator(envelope.Success)
	if positive && hasNonNullError(envelope.Error) {
		return nil, errors.New("AbacatePay response has conflicting success and error fields")
	}
	if negative || hasNonNullError(envelope.Error) {
		return nil, c.makeAPIError(response.StatusCode, data)
	}
	if !positive {
		return nil, errors.New("AbacatePay response has no valid positive success indicator")
	}
	return data, nil
}

func isJSONValue(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) > 0
}

func successIndicator(raw json.RawMessage) (positive, negative bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false, false
	}
	var boolean bool
	if json.Unmarshal(trimmed, &boolean) == nil {
		return boolean, !boolean
	}
	if trimmed[0] == '{' {
		var result struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(trimmed, &result) == nil && strings.TrimSpace(result.Message) != "" {
			return true, false
		}
	}
	return false, false
}

func hasNonNullError(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func (c *Client) makeAPIError(status int, body []byte) *APIError {
	apiErr := &APIError{StatusCode: status}
	var envelope apiEnvelope
	if json.Unmarshal(body, &envelope) == nil && isJSONValue(envelope.Error) {
		var message string
		if json.Unmarshal(envelope.Error, &message) == nil {
			apiErr.Message = message
		} else {
			var detail struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if json.Unmarshal(envelope.Error, &detail) == nil {
				apiErr.Code = detail.Code
				apiErr.Message = detail.Message
			}
		}
	}
	if apiErr.Code == "" && apiErr.Message == "" {
		var detail struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &detail) == nil {
			apiErr.Code, apiErr.Message = detail.Code, detail.Message
		}
	}
	if apiErr.Message == "" {
		apiErr.Message = "provider returned an unstructured error"
	}
	apiErr.Code = c.redact(apiErr.Code)
	apiErr.Message = c.redact(apiErr.Message)
	return apiErr
}

func (c *Client) redact(value string) string {
	for _, credential := range []string{c.apiKey, c.webhookSecret} {
		if credential != "" {
			value = strings.ReplaceAll(value, credential, "[REDACTED]")
		}
	}
	return value
}

// Classify is the sole authority for assigning error retry semantics.
func (c *Client) Classify(err error) providers.ErrorClass {
	if err == nil {
		return providers.ErrorClassUnknown
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusUnprocessableEntity:
			return providers.ErrorClassTerminal
		case apiErr.StatusCode == http.StatusRequestTimeout || apiErr.StatusCode == http.StatusTooManyRequests || apiErr.StatusCode >= 500 && apiErr.StatusCode <= 599:
			return providers.ErrorClassRetryable
		case terminalProviderCode(apiErr.Code):
			return providers.ErrorClassTerminal
		default:
			return providers.ErrorClassUnknown
		}
	}
	var ambiguous *providers.AmbiguousResultError
	if errors.As(err, &ambiguous) {
		return providers.ErrorClassTerminal
	}
	var unknownState *providers.UnknownStateError
	if errors.As(err, &unknownState) {
		return providers.ErrorClassUnknown
	}
	var redirectErr *redirectRefusedError
	if errors.As(err, &redirectErr) {
		return providers.ErrorClassTerminal
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return providers.ErrorClassRetryable
	}
	var networkErr net.Error
	if errors.As(err, &networkErr) {
		return providers.ErrorClassRetryable
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return providers.ErrorClassRetryable
	}
	var invalidRequest *providers.InvalidRequestError
	var unsupported *providers.UnsupportedOperationError
	if errors.As(err, &invalidRequest) || errors.As(err, &unsupported) || errors.Is(err, providers.ErrInvalidMoney) {
		return providers.ErrorClassTerminal
	}
	var requestErr *RequestError
	if errors.As(err, &requestErr) {
		return providers.ErrorClassTerminal
	}
	return providers.ErrorClassUnknown
}

func terminalProviderCode(code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	return code == "INVALID_REQUEST" || code == "VALIDATION_ERROR" || code == "UNAUTHORIZED" || code == "FORBIDDEN" || code == "NOT_FOUND" || code == "LIMIT_EXCEEDED" || strings.HasPrefix(code, "INVALID_")
}

func parseSafeInteger(raw json.Number) (*big.Int, error) {
	value, ok := new(big.Int).SetString(raw.String(), 10)
	if !ok || value.Sign() < 0 {
		return nil, errors.New("invalid non-negative integer amount")
	}
	limit, _ := new(big.Int).SetString(maxSafeJSONNumber, 10)
	if value.Cmp(limit) > 0 {
		return nil, errors.New("amount exceeds safe JSON integer ceiling")
	}
	return value, nil
}
