// Package asaas implements the payment-provider contract for Asaas.
//
// The API surface here is taken from the working TypeScript SDK
// (github.com/eduardobernardo/asaas), not from prose documentation: base URL
// https://api.asaas.com/v3, header access_token, POST /payments with customer,
// billingType, dueDate and value.
//
// Two properties of Asaas shape this adapter:
//
//   - Every charge belongs to a customer, so the deployment carries one
//     CustomerID. There is no payer in providers.InitiatePaymentRequest, and
//     inventing one here would put customer data in the wrong layer.
//   - value is a decimal number, not minor units. It is serialized from
//     big.Int directly (see money.go) so no float ever touches an amount.
package asaas

import (
	"bytes"
	"context"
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
	defaultBaseURL   = "https://api.asaas.com/v3"
	defaultTimeout   = 30 * time.Second
	maxResponseBytes = 2 << 20
)

// Config holds the merchant credentials and isolated HTTP settings.
type Config struct {
	APIKey string
	// CustomerID is the Asaas customer every charge is attached to. Asaas
	// requires it on POST /payments and the provider contract has no payer, so
	// it is deployment configuration rather than request data.
	CustomerID    string
	BaseURL       string
	WebhookSecret string
	Timeout       time.Duration
	Transport     http.RoundTripper
}

// Client implements the payment-provider contract for Asaas.
type Client struct {
	apiKey        string
	customerID    string
	baseURL       *url.URL
	webhookSecret string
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
		return nil, fmt.Errorf("invalid Asaas base URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("Asaas base URL must use HTTPS")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""

	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	// A payment endpoint has no legitimate reason to redirect: one hop is
	// enough for the guard to refuse it and be reported as a policy decision.
	httpClient := netguard.NewClient(netguard.Options{Timeout: timeout, MaxRedirects: 1, Transport: config.Transport})

	return &Client{
		apiKey:        strings.TrimSpace(config.APIKey),
		customerID:    strings.TrimSpace(config.CustomerID),
		baseURL:       parsed,
		webhookSecret: config.WebhookSecret,
		httpClient:    httpClient,
	}, nil
}

// apiError is a refusal Asaas sent on purpose, with the HTTP status that tells
// us whether retrying can help.
type apiError struct {
	StatusCode  int
	Code        string
	Description string
}

func (e *apiError) Error() string {
	switch {
	case e.Code != "" && e.Description != "":
		return fmt.Sprintf("asaas %d %s: %s", e.StatusCode, e.Code, e.Description)
	case e.Description != "":
		return fmt.Sprintf("asaas %d: %s", e.StatusCode, e.Description)
	default:
		return fmt.Sprintf("asaas %d", e.StatusCode)
	}
}

// errorEnvelope is the shape Asaas uses for every 4xx: a list of errors.
type errorEnvelope struct {
	Errors []struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"errors"`
}

// Classify maps a failure to the retry decision the workflow engine acts on.
func (c *Client) Classify(err error) providers.ErrorClass {
	if err == nil {
		return ""
	}
	var api *apiError
	if errors.As(err, &api) {
		// 429 is a rate limit and 5xx is theirs to fix; both deserve a retry.
		if api.StatusCode == http.StatusTooManyRequests || api.StatusCode >= 500 {
			return providers.ErrorClassRetryable
		}
		return providers.ErrorClassTerminal
	}
	// A timeout on a mutating call is genuinely ambiguous: the charge may exist.
	// Reporting it as retryable would risk a second charge, so it is unknown.
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return providers.ErrorClassUnknown
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return providers.ErrorClassUnknown
	}
	return providers.ErrorClassRetryable
}

// do sends one request and returns the raw body. A non-2xx response becomes an
// *apiError carrying Asaas' own code and message.
func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	if c == nil {
		return nil, errors.New("asaas client is nil")
	}
	if c.apiKey == "" {
		return nil, &providers.InvalidRequestError{Field: "api_key", Reason: "Asaas API key is not configured"}
	}

	endpoint := *c.baseURL
	endpoint.Path = c.baseURL.Path + path
	endpoint.RawQuery = ""

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode Asaas request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), payload)
	if err != nil {
		return nil, fmt.Errorf("build Asaas request: %w", err)
	}
	request.Header.Set("access_token", c.apiKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "tract")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call Asaas: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	data, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if readErr != nil {
		return nil, fmt.Errorf("read Asaas response: %w", readErr)
	}

	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return data, nil
	}

	api := &apiError{StatusCode: response.StatusCode}
	var envelope errorEnvelope
	if json.Unmarshal(data, &envelope) == nil && len(envelope.Errors) > 0 {
		api.Code = strings.TrimSpace(envelope.Errors[0].Code)
		api.Description = strings.TrimSpace(envelope.Errors[0].Description)
	}
	if api.Description == "" {
		api.Description = strings.TrimSpace(string(data))
	}
	return nil, api
}
