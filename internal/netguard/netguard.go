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

// ErrRedirectRefused reports a redirect refused because the chain is too long,
// the origin changes, or the next hop is not allowed. It lets callers distinguish
// a deterministic policy decision from a retryable transport failure.
var ErrRedirectRefused = errors.New("redirect refused")

// DefaultMaxRedirects bounds a redirect chain. A server that redirects forever
// is a request that never ends.
const DefaultMaxRedirects = 3

// alwaysBlocked are ranges the net package calls public and that lead inside: no
// receiver lives there, not even in development.
var alwaysBlocked = []*net.IPNet{
	// Shared carrier-grade NAT.
	{IP: net.ParseIP("100.64.0.0").To4(), Mask: net.CIDRMask(10, 32)},
	// Azure's platform address: DNS, DHCP and the agent of every virtual machine.
	{IP: net.ParseIP("168.63.129.16").To4(), Mask: net.CIDRMask(32, 32)},
	// NAT64. The last four bytes are an IPv4 address, which may be any of the others.
	{IP: net.ParseIP("64:ff9b::"), Mask: net.CIDRMask(96, 128)},
}

// blockedIP reports whether an address must not be a target of a
// server-initiated request. alwaysBlocked holds even when the explicit
// private-address development opt-in is set.
func blockedIP(ip net.IP, allowPrivate bool) bool {
	for _, blocked := range alwaysBlocked {
		if blocked.Contains(ip) {
			return true
		}
	}
	if allowPrivate {
		return false
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() ||
		ip.IsMulticast()
}

// ValidateURL parses raw and refuses non-public http(s) targets and embedded userinfo.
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
	if target.User != nil {
		return nil, fmt.Errorf("userinfo is not allowed in URL")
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
	if ip := net.ParseIP(host); ip != nil && blockedIP(ip, allowPrivate) {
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
		if blockedIP(ip, allowPrivate) {
			return fmt.Errorf("%w: %s", ErrBlockedAddress, host)
		}
		return nil
	}
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil || !strings.EqualFold(a.Scheme, b.Scheme) || !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	return originPort(a) == originPort(b)
}

func originPort(target *url.URL) string {
	if port := target.Port(); port != "" {
		return port
	}
	switch strings.ToLower(target.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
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
	// MaxIdleConnsPerHost controls the idle connection pool per host. Zero
	// uses the net/http default.
	MaxIdleConnsPerHost int
	// Proxy routes every request through an explicit proxy. Nil means direct
	// dialing, and that is the only mode where DialControl sees the
	// destination: behind a proxy the dialer connects to the proxy, and the
	// address the proxy then uses is out of this package's reach. Callers that
	// set it take responsibility for the destination check.
	Proxy func(*http.Request) (*url.URL, error)
	// Transport replaces the guarded transport entirely. It exists for tests
	// that need to answer without a network; a caller that sets it takes over
	// the dial guard, because DialControl is installed on the transport this
	// package builds. Production code never sets it.
	Transport http.RoundTripper
}

// NewClient returns an HTTP client that refuses non-public targets at the URL
// and again at dial time, and refuses cross-origin redirects before following them.
func NewClient(opts Options) *http.Client {
	// Build an independent transport: HTTP mocking libraries can replace
	// http.DefaultTransport with a different RoundTripper. Do not assume its
	// type or inherit connection functions that bypass the guarded dialer.
	// Proxy is deliberately not http.ProxyFromEnvironment. The dial-time check
	// validates the address the connection is made to, which behind a proxy is
	// the proxy itself — so inheriting HTTP_PROXY from the environment would
	// hand the destination decision to a third party without anyone asking for
	// it. A proxy is opt-in through Options.Proxy.
	var transport http.RoundTripper
	if opts.Transport != nil {
		transport = opts.Transport
	} else {
		transport = &http.Transport{
			Proxy: opts.Proxy,
			DialContext: (&net.Dialer{
				Timeout: 30 * time.Second,
				Control: DialControl(opts.AllowPrivate),
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   opts.MaxIdleConnsPerHost,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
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
				return fmt.Errorf("%w: stopped after %d redirects", ErrRedirectRefused, len(via))
			}
			if len(via) > 0 && via[0] != nil && via[0].URL != nil && !sameOrigin(via[0].URL, req.URL) {
				return fmt.Errorf("%w: cross-origin redirect refused", ErrRedirectRefused)
			}
			if _, err := ValidateURL(req.URL.String(), opts.AllowedHosts, opts.AllowPrivate); err != nil {
				return fmt.Errorf("%w: redirect to %s refused: %v", ErrRedirectRefused, req.URL.Hostname(), err)
			}
			return nil
		},
	}
}
