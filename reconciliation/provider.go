package reconciliation

// Shared plumbing for the provider connectors.
//
// A connector talks to an endpoint the operator configured (production by
// default), using the source's credentials and the source's timeout. The three
// rules those requests share are the ones worth writing once:
//
//   - The base URL must be HTTPS: the request carries a bearer token or API key,
//     and an http:// endpoint would put it on the wire in cleartext.
//   - Redirects are refused: the provider answers its own endpoint directly, and
//     following a redirect would carry the credential wherever the response said.
//   - An auth failure (401/403) is ErrProviderRejected, distinct from a 5xx or a
//     timeout, because one sends the client to their dashboard and the other to
//     their network.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// maxProviderBodyBytes bounds one answer of a provider, counted after decompression:
// a compressed body of a few kilobytes can expand to gigabytes.
const maxProviderBodyBytes = 16 << 20

// providerBaseURL resolves and validates an operator-owned connector endpoint.
// HTTPS is required because the request carries a credential; plain HTTP is
// accepted only for loopback hosts, where the request never leaves the machine
// and a local stub (like the e2e provider) can answer without a certificate.
func providerBaseURL(name, configured, fallback string) (string, error) {
	base := strings.TrimSpace(configured)
	if base == "" {
		base = fallback
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" ||
		(parsed.Scheme != "https" && (parsed.Scheme != "http" || !isLoopbackHost(parsed.Hostname()))) {
		return "", fmt.Errorf("%s base URL must use HTTPS", name)
	}
	return strings.TrimRight(base, "/"), nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// providerClient returns the source's HTTP client with a bounded timeout and
// redirect refusal. A test may inject its own client.
func (p *HTTPProvider) providerClient(src *Source) *http.Client {
	if p.Client != nil {
		return p.Client
	}
	timeout := time.Duration(src.Config.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return fmt.Errorf("%w: the provider redirected the statement request", ErrProviderUnreachable)
		},
	}
}

// applyProviderHeaders sets the JSON accept header and copies the source's
// configured headers (including its credential) onto the request.
func applyProviderHeaders(req *http.Request, src *Source) {
	req.Header.Set("Accept", "application/json")
	for k, v := range src.Config.Headers {
		req.Header.Set(k, v)
	}
}

// checkProviderStatus converts a non-2xx answer into the sentinel callers branch
// on, and closes the body of a refused response.
func checkProviderStatus(resp *http.Response) error {
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		drainProviderBody(resp)
		return fmt.Errorf("%w (status %d)", ErrProviderRejected, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		drainProviderBody(resp)
		return fmt.Errorf("%w: unexpected status %d", ErrProviderUnreachable, resp.StatusCode)
	}
	return nil
}

func drainProviderBody(resp *http.Response) {
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	_ = resp.Body.Close()
}

// readProviderBody reads a whole answer, or refuses one that is too large.
func readProviderBody(host string, body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxProviderBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read %s response: %w", ErrProviderUnreachable, host, err)
	}
	if len(data) > maxProviderBodyBytes {
		return nil, fmt.Errorf("%w: the response from %s exceeds %d bytes",
			ErrTooManyRecords, host, maxProviderBodyBytes)
	}
	return data, nil
}

// providerScalar decodes a JSON field that providers send sometimes as a string
// and sometimes as a number (ids, decimal amounts, timestamps). Objects and
// arrays become empty rather than leaking raw JSON into a display string.
type providerScalar string

func (s *providerScalar) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = ""
		return nil
	}
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return err
		}
		*s = providerScalar(value)
		return nil
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		*s = ""
		return nil
	}
	*s = providerScalar(string(trimmed))
	return nil
}

func (s providerScalar) String() string { return strings.TrimSpace(string(s)) }

// parseProviderScalarInt reads a non-negative integer field, treating an absent
// value as zero (some provider envelopes omit paging fields rather than send 0).
func parseProviderScalarInt(raw providerScalar, field string) (int, error) {
	text := raw.String()
	if text == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%w: invalid %s %q", ErrNotANumber, field, text)
	}
	return value, nil
}

// providerIntegerMinorAmount reads a signed integer already expressed in the
// provider's minor units (e.g. a Stripe balance transaction or a Pagar.me
// balance operation) and rescales it exactly to the source precision.
func providerIntegerMinorAmount(raw string, fromPrecision, toPrecision int) (*big.Int, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, ErrEmptyValue
	}
	value, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return nil, fmt.Errorf("%w: %q is not an integer minor-unit amount", ErrNotANumber, text)
	}
	normalized, ok := NormalizeMinor(value, fromPrecision, toPrecision)
	if !ok {
		return nil, fmt.Errorf("%w: %q at precision %d cannot be expressed at precision %d",
			ErrAmountPrecision, text, fromPrecision, toPrecision)
	}
	if new(big.Int).Abs(normalized).Cmp(MaxMinorAmount) > 0 {
		return nil, fmt.Errorf("%w: %q", ErrAmountRange, text)
	}
	return normalized, nil
}
