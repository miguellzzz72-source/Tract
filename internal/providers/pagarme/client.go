// Package pagarme implements the payment-provider contract for Pagar.me v5.
//
// Everything here is taken from the official Node SDK (pagarme/pagarme-nodejs-sdk),
// including the literal request paths, because the prose documentation omits
// them: POST /orders, GET /orders/{id}, DELETE /charges/{id} for cancel/refund,
// POST /charges/{id}/capture.
//
// Two properties of Pagar.me shape this adapter:
//
//   - Amounts are integer cents. There is no decimal conversion here, so no
//     amount ever passes through a float or a rounding step.
//   - A charge belongs to an order, so InitiatePayment creates an order with
//     closed=true and reads the charge out of the response.
package pagarme

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/miguellzzz72-source/tract/internal/providers"
)

const (
	defaultBaseURL   = "https://api.pagar.me/core/v5"
	defaultTimeout   = 30 * time.Second
	maxResponseBytes = 2 << 20

	defaultWebhookHeader = "X-Hub-Signature"
	webhookModeHMAC      = "hmac-sha256"
	webhookModeToken     = "token"
)

// Config holds the merchant credentials and isolated HTTP settings.
type Config struct {
	// SecretKey is the Pagar.me secret key, used as the HTTP Basic username with
	// an empty password — that is how v5 authenticates every request.
	SecretKey string
	// CustomerID is the customer every order is attached to. The provider
	// contract carries no payer, so it is deployment configuration.
	CustomerID string
	// CustomerName, CustomerDocument and CustomerEmail are sent inline as a
	// customer object when set. The generated SDK schema marks `customer` as
	// required and `customer_id` as optional, while the prose docs show
	// customer_id alone — so both are sent when the data is available, and only
	// customer_id when it is not.
	CustomerName     string
	CustomerDocument string
	CustomerEmail    string
	BaseURL          string
	WebhookSecret    string
	// WebhookHeader carries the signature. Defaults to X-Hub-Signature.
	WebhookHeader string
	// WebhookMode is "hmac-sha256" (default) or "token". Use "token" if the
	// account is configured to send a shared secret instead of a signature.
	WebhookMode string
	Timeout     time.Duration
	Transport   http.RoundTripper
}

// Client implements the payment-provider contract for Pagar.me.
type Client struct {
	secretKey     string
	customerID    string
	customerName  string
	customerDoc   string
	customerEmail string
	baseURL       *url.URL
	webhookSecret string
	webhookHeader string
	webhookMode   string
	httpClient    *http.Client
}

var _ providers.Provider = (*Client)(nil)

// New builds a client through netguard, with conservative timeout defaults.
func New(config Config) (*Client, error) {
	base := config.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	parsed, err := netguard.ValidateURL(base, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid Pagar.me base URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("Pagar.me base URL must use HTTPS")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""

	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	httpClient := netguard.NewClient(netguard.Options{Timeout: timeout, MaxRedirects: 1, Transport: config.Transport})

	header := strings.TrimSpace(config.WebhookHeader)
	if header == "" {
		header = defaultWebhookHeader
	}
	mode := strings.ToLower(strings.TrimSpace(config.WebhookMode))
	if mode == "" {
		mode = webhookModeHMAC
	}
	if mode != webhookModeHMAC && mode != webhookModeToken {
		return nil, fmt.Errorf("Pagar.me WebhookMode must be %q or %q, got %q", webhookModeHMAC, webhookModeToken, config.WebhookMode)
	}

	return &Client{
		secretKey:     strings.TrimSpace(config.SecretKey),
		customerID:    strings.TrimSpace(config.CustomerID),
		customerName:  strings.TrimSpace(config.CustomerName),
		customerDoc:   strings.TrimSpace(config.CustomerDocument),
		customerEmail: strings.TrimSpace(config.CustomerEmail),
		baseURL:       parsed,
		webhookSecret: config.WebhookSecret,
		webhookHeader: header,
		webhookMode:   mode,
		httpClient:    httpClient,
	}, nil
}

// apiError is a refusal Pagar.me sent on purpose.
type apiError struct {
	StatusCode int
	Message    string
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("pagarme %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("pagarme %d", e.StatusCode)
}

// Classify maps a failure to the retry decision the workflow engine acts on.
func (c *Client) Classify(err error) providers.ErrorClass {
	if err == nil {
		return ""
	}
	var api *apiError
	if errors.As(err, &api) {
		if api.StatusCode == http.StatusTooManyRequests || api.StatusCode >= 500 {
			return providers.ErrorClassRetryable
		}
		return providers.ErrorClassTerminal
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		// A timeout on a create is ambiguous: the order may exist. Reporting it
		// as retryable would risk a second charge.
		return providers.ErrorClassUnknown
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return providers.ErrorClassUnknown
	}
	// Input the adapter rejected before or instead of calling Pagar.me will be
	// rejected again on every retry; classifying it retryable would burn the
	// workflow's attempts and bury the real cause.
	var invalidRequest *providers.InvalidRequestError
	var unsupported *providers.UnsupportedOperationError
	if errors.As(err, &invalidRequest) || errors.As(err, &unsupported) || errors.Is(err, providers.ErrInvalidMoney) {
		return providers.ErrorClassTerminal
	}
	// Anything unclassified is not safe to retry blindly (e.g. a response that
	// arrived but could not be decoded after the request may have been applied).
	return providers.ErrorClassUnknown
}

// do sends one request. idempotencyKey, when non-empty, becomes the
// idempotency-key header — Pagar.me honours it, which is what makes a retried
// create safe.
func (c *Client) do(ctx context.Context, method, path, idempotencyKey string, body any) ([]byte, error) {
	if c == nil {
		return nil, errors.New("pagarme client is nil")
	}
	if c.secretKey == "" {
		return nil, &providers.InvalidRequestError{Field: "secret_key", Reason: "Pagar.me secret key is not configured"}
	}

	endpoint := *c.baseURL
	endpoint.Path = c.baseURL.Path + path
	endpoint.RawQuery = ""

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode Pagar.me request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), payload)
	if err != nil {
		return nil, fmt.Errorf("build Pagar.me request: %w", err)
	}
	// v5 authenticates with the secret key as the Basic username, empty password.
	request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.secretKey+":")))
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "tract")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(idempotencyKey) != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call Pagar.me: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	data, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if readErr != nil {
		return nil, fmt.Errorf("read Pagar.me response: %w", readErr)
	}

	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return data, nil
	}

	api := &apiError{StatusCode: response.StatusCode, Message: strings.TrimSpace(string(data))}
	var envelope struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &envelope) == nil && strings.TrimSpace(envelope.Message) != "" {
		api.Message = strings.TrimSpace(envelope.Message)
	}
	return nil, api
}
