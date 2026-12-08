// Package netguard refuses server-initiated requests to addresses that are not
// public.
//
// The same two checks appear in more than one feature: the URL the operator
// configured (scheme, host and allowlist) and the address the connection is
// actually made to, after DNS resolution. Validating only the first is the
// classic SSRF hole: a public-looking name that resolves to 127.0.0.1 passes a
// string check and reaches the loopback interface anyway.
//
// The dial-time check runs in net.Dialer.Control, which the net package calls
// with the resolved address immediately before connecting. That closes the
// window a name-based check leaves open, including DNS rebinding between the
// check and the connect.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ErrBlockedAddress reports a resolved address that is not public.
var ErrBlockedAddress = errors.New("address is not public")

// DefaultMaxRedirects bounds a redirect chain. A server that redirects forever
// is a request that never ends.
const DefaultMaxRedirects = 3

// blockedIP reports whether an address must never be the target of a
// server-initiated request. Private, loopback, link-local, multicast and
// unspecified addresses all describe the machine or its local network, not a
// third party the operator meant to call.
func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() ||
		ip.IsMulticast()
}

// ValidateURL parses raw and refuses a target that is not a public http(s) URL.
//
// allowedHosts, when non-empty, restricts the host to that list. An empty list
// means "any public host": used where the operator legitimately points at an
// endpoint the server cannot know in advance (a customer's webhook receiver),
// but never where the URL itself could be chosen by a less trusted caller.
//
// allowPrivate opens loopback and private addresses. It exists for a local
// receiver in development, and callers must take it from an explicit
// configuration flag; it is never the default.
//
// The returned URL is the parsed form, so a caller does not parse it twice.
func ValidateURL(raw string, allowedHosts []string, allowPrivate bool) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q", target.Scheme)
	}

	host := strings.ToLower(target.Hostname())
	if host == "" {
		return nil, fmt.Errorf("url has no host")
	}

	// An IP literal can be checked now. A name cannot: it is checked at dial
	// time, against the address it resolves to.
	if ip := net.ParseIP(host); ip != nil && !allowPrivate && blockedIP(ip) {
		return nil, fmt.Errorf("host %s is not a public address", host)
	}

	if len(allowedHosts) == 0 {
		return target, nil
	}
	for _, candidate := range allowedHosts {
		if strings.EqualFold(strings.TrimSpace(candidate), host) {
			return target, nil
		}
	}
	return nil, fmt.Errorf("host %s is not in allowed_hosts", host)
}

// DialControl returns a net.Dialer.Control function that refuses a connection
// whose resolved address is not public. The net package calls it after DNS
// resolution and before connecting, so a public name that resolves to a private
// address is refused at the last moment it can be.
//
// allowPrivate is the same explicit development escape hatch as ValidateURL.
func DialControl(allowPrivate bool) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("parse dial address %q: %w", address, err)
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return fmt.Errorf("%w: %s", ErrBlockedAddress, host)
		}
		if !allowPrivate && blockedIP(ip) {
			return fmt.Errorf("%w: %s", ErrBlockedAddress, host)
		}
		return nil
	}
}

// Options configures NewClient.
type Options struct {
	// Timeout bounds the whole request, including redirects. Zero means no
	// client-level timeout; callers that need one should also use a context.
	Timeout time.Duration
	// AllowedHosts restricts every hop to these hosts. Empty means any public
	// host.
	AllowedHosts []string
	// MaxRedirects bounds the chain. Zero means DefaultMaxRedirects.
	MaxRedirects int
	// AllowPrivate opens loopback and private addresses for a local receiver.
	// It comes from an explicit configuration flag, never from a default.
	AllowPrivate bool
}

// NewClient returns an HTTP client that refuses private, loopback, link-local,
// multicast and unspecified addresses, at the URL and again at dial time, and
// re-validates every redirect hop.
func NewClient(opts Options) *http.Client {
	// The transport is built here instead of cloned from http.DefaultTransport.
	//
	// DefaultTransport is a package-level variable, and any imported package may
	// replace it — testify's httpmock does exactly that, to intercept every
	// request in a test binary. Asserting it is a *http.Transport turns that
	// substitution into a panic, in tests that have nothing to do with this
	// package.
	//
	// Building our own also keeps the guard honest: a transport inherited from
	// the variable could carry a dialer that never calls DialControl, and the
	// SSRF check would be gone without a single line of this package changing.
	// The settings below mirror http.DefaultTransport.
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: 30 * time.Second,
			Control: DialControl(opts.AllowPrivate),
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	maxRedirects := opts.MaxRedirects
	if maxRedirects <= 0 {
		maxRedirects = DefaultMaxRedirects
	}

	return &http.Client{
		Timeout:   opts.Timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", len(via))
			}
			if _, err := ValidateURL(req.URL.String(), opts.AllowedHosts, opts.AllowPrivate); err != nil {
				return fmt.Errorf("redirect to %s refused: %w", req.URL.Hostname(), err)
			}
			return nil
		},
	}
}
