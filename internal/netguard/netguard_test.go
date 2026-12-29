package netguard

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// roundTripFunc stands in for the kind of RoundTripper a library installs on
// http.DefaultTransport to intercept requests.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The destination check only sees the address the dialer connects to. Behind a
// proxy that address is the proxy, so inheriting HTTP_PROXY from the environment
// would quietly move the destination decision somewhere this package cannot see.
func TestNewClientDoesNotInheritAnEnvironmentProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.internal:3128")
	t.Setenv("HTTPS_PROXY", "http://proxy.internal:3128")
	t.Setenv("ALL_PROXY", "http://proxy.internal:3128")

	transport, ok := NewClient(Options{}).Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, transport.Proxy, "the guard must dial the destination itself")
}

// A proxy is allowed, but as a decision the caller made, not one it inherited.
func TestNewClientHonoursAnExplicitProxy(t *testing.T) {
	proxyURL, err := url.Parse("http://proxy.internal:3128")
	require.NoError(t, err)

	transport, ok := NewClient(Options{Proxy: http.ProxyURL(proxyURL)}).Transport.(*http.Transport)
	require.True(t, ok)

	req, err := http.NewRequest(http.MethodGet, "https://api.provedor.com/x", nil)
	require.NoError(t, err)
	got, err := transport.Proxy(req)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, proxyURL.String(), got.String())
}

// The regression this guards: testify's httpmock replaces http.DefaultTransport
// with its own transport, and NewClient used to assert the type and panic —
// taking down every test in whatever package happened to import the guard. The
// fix must not weaken anything, so the test also proves the dial-time check is
// still there afterwards.
func TestNewClientSurvivesAReplacedDefaultTransport(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })

	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("the substituted transport must never be used")
	})

	var client *http.Client
	require.NotPanics(t, func() { client = NewClient(Options{}) })
	require.NotNil(t, client)

	// A client that inherited the substituted transport would have a dialer
	// with no control function, and the SSRF check would silently be gone.
	transport, ok := client.Transport.(*http.Transport)
	require.True(t, ok, "the client must carry its own transport, got %T", client.Transport)
	require.NotNil(t, transport.DialContext)

	// The guard survives the substitution: loopback is still refused at dial
	// time, which is the check that a URL string cannot do.
	_, err := transport.DialContext(context.Background(), "tcp", "127.0.0.1:80")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBlockedAddress)
}

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		allowed      []string
		allowPrivate bool
		wantErr      string
	}{
		{name: "public https", raw: "https://api.provedor.com/statement"},
		{name: "allowlist is case-insensitive", raw: "https://api.provedor.com/statement", allowed: []string{"API.Provedor.com"}},
		{name: "scheme must be http or https", raw: "ftp://api.provedor.com", wantErr: "unsupported scheme"},
		{name: "host is required", raw: "https:///statement", wantErr: "url has no host"},
		{name: "userinfo is refused", raw: "https://user:secret@api.provedor.com/x", wantErr: "userinfo"},
		{name: "shared carrier range literal", raw: "https://100.100.100.200/x", wantErr: "not a public address"},
		{name: "shared carrier range stays blocked with private opt-in", raw: "http://100.100.100.200/x", allowPrivate: true, wantErr: "not a public address"},
		{name: "loopback literal", raw: "http://127.0.0.1:8080/x", wantErr: "not a public address"},
		{name: "private literal", raw: "http://10.0.0.5/x", wantErr: "not a public address"},
		{name: "cloud metadata literal", raw: "http://169.254.169.254/latest/meta-data", wantErr: "not a public address"},
		{name: "ipv6 loopback literal", raw: "http://[::1]:8080/x", wantErr: "not a public address"},
		{name: "azure platform literal", raw: "http://168.63.129.16/x", wantErr: "not a public address"},
		{name: "azure platform stays blocked with private opt-in", raw: "http://168.63.129.16/x", allowPrivate: true, wantErr: "not a public address"},
		{name: "nat64 of the metadata address", raw: "http://[64:ff9b::a9fe:a9fe]/x", wantErr: "not a public address"},
		{name: "public ipv6 literal", raw: "http://[2606:2800:220:1::1]/x"},
		{name: "host outside the allowlist", raw: "https://evil.example/x", allowed: []string{"api.provedor.com"}, wantErr: "not in allowed_hosts"},
		{name: "local receiver with the explicit opt-in", raw: "http://127.0.0.1:8080/x", allowPrivate: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := ValidateURL(tt.raw, tt.allowed, tt.allowPrivate)
			if tt.wantErr == "" {
				require.NoError(t, err)
				assert.NotNil(t, u)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// The dial check runs after DNS resolution, which is what makes it different
// from the URL check: a public name that resolves to a private address reaches
// this point and is refused there.
func TestDialControlRefusesNonPublicAddresses(t *testing.T) {
	control := DialControl(false)

	require.NoError(t, control("tcp", "93.184.216.34:443", nil))

	for _, address := range []string{
		"127.0.0.1:80",
		"10.1.2.3:80",
		"172.16.0.1:80",
		"192.168.1.1:80",
		"169.254.169.254:80",
		"100.100.100.200:80",
		"0.0.0.0:80",
		"[::1]:80",
		"[fe80::1]:80",
		"168.63.129.16:80",
		"[::ffff:168.63.129.16]:80",
		"[64:ff9b::a00:1]:80",
		"[64:ff9b::ffff:ffff]:80",
	} {
		err := control("tcp", address, nil)
		require.Error(t, err, address)
		assert.ErrorIs(t, err, ErrBlockedAddress, address)
	}

	// The explicit opt-in is what lets a local receiver work; it is a separate
	// control function, never a global switch.
	permissive := DialControl(true)
	require.NoError(t, permissive("tcp", "127.0.0.1:8080", nil))
	require.NoError(t, permissive("tcp", "10.0.0.5:8080", nil))
	require.ErrorIs(t, permissive("tcp", "100.100.100.200:80", nil), ErrBlockedAddress)
	require.ErrorIs(t, permissive("tcp", "168.63.129.16:80", nil), ErrBlockedAddress)
	require.ErrorIs(t, permissive("tcp", "[64:ff9b::a9fe:a9fe]:80", nil), ErrBlockedAddress)
	require.NoError(t, control("tcp", "168.63.129.17:80", nil), "a neighbour is an ordinary public address")
}

func TestClientRevalidatesEveryRedirect(t *testing.T) {
	client := NewClient(Options{AllowedHosts: []string{"api.provedor.com"}})

	// A redirect to a loopback address is refused even though the original URL
	// passed, because the guard is applied to every hop.
	private, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/admin", nil)
	require.NoError(t, err)
	err = client.CheckRedirect(private, []*http.Request{{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refused")

	// A public host outside the allowlist is refused on the redirect too.
	foreign, err := http.NewRequest(http.MethodGet, "https://evil.example/x", nil)
	require.NoError(t, err)
	err = client.CheckRedirect(foreign, []*http.Request{{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "allowed_hosts")

	// The configured host is allowed until the chain is too long.
	allowed, err := http.NewRequest(http.MethodGet, "https://api.provedor.com/x", nil)
	require.NoError(t, err)
	require.NoError(t, client.CheckRedirect(allowed, []*http.Request{{}}))
	err = client.CheckRedirect(allowed, []*http.Request{{}, {}, {}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped after")
}

func TestClientRefusesCrossOriginRedirectBeforeForwardingCustomHeaders(t *testing.T) {
	calls := 0
	forwarded := false
	client := NewClient(Options{
		AllowedHosts: []string{"origin.example.test", "attacker.example.test"},
		MaxRedirects: 2,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				forwarded = req.Header.Get("X-Partner-Token") == "sensitive-token"
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: http.NoBody, Request: req}, nil
			}
			if req.Header.Get("X-Partner-Token") != "sensitive-token" {
				t.Errorf("initial webhook request lost custom header")
			}
			response := &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: make(http.Header), Body: http.NoBody, Request: req}
			response.Header.Set("Location", "https://attacker.example.test/collect")
			return response, nil
		}),
	})
	request, err := http.NewRequest(http.MethodPost, "https://origin.example.test/webhook", strings.NewReader("payload"))
	require.NoError(t, err)
	request.Header.Set("X-Partner-Token", "sensitive-token")

	response, err := client.Do(request)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	require.ErrorIs(t, err, ErrRedirectRefused)
	assert.Equal(t, 1, calls, "cross-origin target must never reach the transport")
	assert.False(t, forwarded, "custom webhook credentials must not reach the redirect target")
}
