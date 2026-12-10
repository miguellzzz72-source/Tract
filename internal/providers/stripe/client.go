// Package stripe implements the payment-provider contract over Stripe's HTTP
// API. It speaks form encoding directly instead of pulling in an SDK: the
// adapter needs eight operations, and the wire shape is part of what the tests
// pin.
package stripe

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
	defaultBaseURL    = "https://api.stripe.com"
	defaultAPIVersion = "2026-11-18.endive"
	defaultTimeout    = 30 * time.Second
	maxResponseBytes  = 2 << 20
)

// Config contains the merchant credentials and isolated HTTP settings.
type Config struct {
	APIKey        string
	BaseURL       string
	WebhookSecret string
	// APIVersion pins the response shape. Empty means defaultAPIVersion;
	// relying on the account default would let a dashboard change break the
	// adapter silently.
	APIVersion string
	// SuccessURL and CancelURL are where hosted Checkout returns the customer.
	// Initiate and card authorization refuse to run without them.
	SuccessURL string
	CancelURL  string
	Timeout    time.Duration
	Transport  http.RoundTripper
}

// Client implements the payment-provider contract for Stripe.
type Client struct {
	apiKey        string
	webhookSecret string
	apiVersion    string
	successURL    string
	cancelURL     string
	baseURL       *url.URL
	httpClient    *http.Client
}

// New constructs a client through netguard, with conservative timeout defaults.
func New(config Config) (*Client, error) {
	base := config.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	parsed, err := netguard.ValidateURL(base, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid Stripe base URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("Stripe base URL must use HTTPS")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""

	version := strings.TrimSpace(config.APIVersion)
	if version == "" {
		version = defaultAPIVersion
	}
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	httpClient := netguard.NewClient(netguard.Options{Timeout: timeout, MaxRedirects: 1, Transport: config.Transport})
	return &Client{
		apiKey:        config.APIKey,
		webhookSecret: config.WebhookSecret,
		apiVersion:    version,
		successURL:    strings.TrimSpace(config.SuccessURL),
		cancelURL:     strings.TrimSpace(config.CancelURL),
		baseURL:       parsed,
		httpClient:    httpClient,
	}, nil
}

// APIError retains Stripe's structured error without exposing credentials.
type APIError struct {
	StatusCode  int
	Type        string
	Code        string
	Message     string
	DeclineCode string
}

func (e *APIError) Error() string {
	if e == nil {
		return "Stripe API error"
	}
	if e.Message == "" {
		return fmt.Sprintf("Stripe API returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("Stripe API returned HTTP %d: %s", e.StatusCode, e.Message)
}

// RequestError identifies deterministic invalid input. Retry decisions remain
// centralized in Client.Classify.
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

func (e *redirectRefusedError) Error() string { return "Stripe redirect was refused" }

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

// do performs one API request and returns the raw 2xx body.
//
// Every POST carries the caller's idempotency key when the contract supplies
// one; Capture and Refund derive their own because the contract has no key for
// them (see operations.go). The version header is pinned so the response shape
// cannot change under the adapter.
func (c *Client) do(ctx context.Context, method, path string, query, form url.Values, idempotencyKey string) ([]byte, error) {
	if c == nil || c.httpClient == nil {
		return nil, errors.New("Stripe client is not initialized")
	}
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, asRequestError(errors.New("Stripe API key is required"))
	}
	if ctx == nil {
		return nil, errors.New("request context is required")
	}
	target, err := c.endpoint(path, query)
	if err != nil {
		return nil, fmt.Errorf("invalid Stripe request URL: %w", err)
	}

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("create Stripe request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Stripe-Version", c.apiVersion)
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if key := strings.TrimSpace(idempotencyKey); key != "" {
		request.Header.Set("Idempotency-Key", key)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if isRedirectRefusal(response, err) || errors.Is(err, netguard.ErrRedirectRefused) {
			return nil, &redirectRefusedError{cause: err}
		}
		return nil, fmt.Errorf("Stripe request failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read Stripe response: %w", err)
	}
	if len(data) > maxResponseBytes {
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return nil, c.makeAPIError(response.StatusCode, data[:maxResponseBytes])
		}
		return nil, errors.New("Stripe response exceeds size limit")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, c.makeAPIError(response.StatusCode, data)
	}
	return data, nil
}

func (c *Client) makeAPIError(status int, body []byte) *APIError {
	apiErr := &APIError{StatusCode: status}
	var payload struct {
		Error struct {
			Type        string `json:"type"`
			Code        string `json:"code"`
			Message     string `json:"message"`
			DeclineCode string `json:"decline_code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) == nil {
		apiErr.Type = payload.Error.Type
		apiErr.Code = payload.Error.Code
		apiErr.Message = payload.Error.Message
		apiErr.DeclineCode = payload.Error.DeclineCode
	}
	if apiErr.Message == "" {
		apiErr.Message = "provider returned an unstructured error"
	}
	apiErr.Code = c.redact(apiErr.Code)
	apiErr.Message = c.redact(apiErr.Message)
	apiErr.DeclineCode = c.redact(apiErr.DeclineCode)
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
//
// A 409 is retryable on purpose: it is what two concurrent requests with the
// same idempotency key produce while the first is still executing. An
// insufficient-funds decline is retryable too — the balance may arrive — even
// though it arrives as a 402 card error.
func (c *Client) Classify(err error) providers.ErrorClass {
	if err == nil {
		return providers.ErrorClassUnknown
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch strings.ToLower(apiErr.Code) {
		case "insufficient_funds", "lock_timeout", "rate_limit":
			return providers.ErrorClassRetryable
		}
		// api_error can arrive on any status; it means Stripe's side failed.
		if strings.EqualFold(apiErr.Type, "api_error") {
			return providers.ErrorClassRetryable
		}
		switch apiErr.StatusCode {
		case http.StatusBadRequest, http.StatusUnauthorized, http.StatusPaymentRequired,
			http.StatusForbidden, http.StatusNotFound:
			return providers.ErrorClassTerminal
		case http.StatusRequestTimeout, http.StatusConflict, http.StatusFailedDependency,
			http.StatusTooManyRequests:
			return providers.ErrorClassRetryable
		}
		if apiErr.StatusCode >= 500 && apiErr.StatusCode <= 599 {
			return providers.ErrorClassRetryable
		}
		switch strings.ToLower(apiErr.Type) {
		case "card_error", "invalid_request_error", "idempotency_error":
			return providers.ErrorClassTerminal
		}
		return providers.ErrorClassUnknown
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

// zeroDecimalCurrencies are the ISO-4217 currencies Stripe requires in whole
// units; threeDecimalCurrencies require three decimals. Everything else uses the
// usual two.
var zeroDecimalCurrencies = map[string]bool{
	"BIF": true, "CLP": true, "DJF": true, "GNF": true, "JPY": true,
	"KMF": true, "KRW": true, "MGA": true, "PYG": true, "RWF": true,
	"UGX": true, "VND": true, "VUV": true, "XAF": true, "XOF": true, "XPF": true,
}

var threeDecimalCurrencies = map[string]bool{
	"BHD": true, "JOD": true, "KWD": true, "OMR": true, "TND": true,
}

func currencyExponent(code string) int {
	upper := strings.ToUpper(code)
	if zeroDecimalCurrencies[upper] {
		return 0
	}
	if threeDecimalCurrencies[upper] {
		return 3
	}
	return 2
}

// amountMinor converts contract money to Stripe's integer minor units.
//
// Stripe reads the amount in the currency's smallest unit; the conversion must
// be exact, because rounding here would move money that was never requested.
func amountMinor(m providers.Money) (int64, error) {
	if err := m.ValidatePositive(); err != nil {
		return 0, err
	}
	currency := strings.ToLower(strings.TrimSpace(m.Currency))
	if len(currency) != 3 || !asciiLowerLetters(currency) {
		return 0, &providers.InvalidRequestError{Field: "currency", Reason: "must be a three-letter code"}
	}

	numerator := new(big.Int).Mul(m.MinorUnits, pow10(currencyExponent(currency)))
	denominator := new(big.Int).SetUint64(uint64(m.Precision))
	quotient := new(big.Int)
	remainder := new(big.Int)
	quotient.QuoRem(numerator, denominator, remainder)
	if remainder.Sign() != 0 {
		return 0, fmt.Errorf("%w: amount is not representable in %s minor units", providers.ErrInvalidMoney, strings.ToUpper(currency))
	}
	if !quotient.IsInt64() {
		return 0, errors.New("amount exceeds Stripe's integer range")
	}
	return quotient.Int64(), nil
}

func pow10(exponent int) *big.Int {
	value := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < exponent; i++ {
		value.Mul(value, ten)
	}
	return value
}

func asciiLowerLetters(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < 'a' || value[i] > 'z' {
			return false
		}
	}
	return true
}

// decodeJSON reads a 2xx body into target, rejecting bodies that are not JSON.
func decodeJSON(body []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode Stripe response: %w", err)
	}
	return nil
}
