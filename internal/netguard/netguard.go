package netguard

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Options configures an isolated HTTP client. Transport is intended for tests;
// production transports are created here and never consult environment proxies.
type Options struct {
	Timeout   time.Duration
	Proxy     string
	Transport http.RoundTripper
}

// NewClient returns a client that refuses redirects and does not inherit
// process-wide proxy settings.
func NewClient(options Options) (*http.Client, error) {
	transport := options.Transport
	if transport == nil {
		transport = &http.Transport{}
		if options.Proxy != "" {
			proxyURL, err := url.Parse(options.Proxy)
			if err != nil || proxyURL.Host == "" || (proxyURL.Scheme != "http" && proxyURL.Scheme != "https") || proxyURL.User != nil || proxyURL.Fragment != "" {
				return nil, fmt.Errorf("invalid explicit proxy URL")
			}
			transport.(*http.Transport).Proxy = func(*http.Request) (*url.URL, error) {
				copy := *proxyURL
				return &copy, nil
			}
		}
	}

	return &http.Client{
		Timeout:   options.Timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not permitted")
		},
	}, nil
}

// ValidateURL rejects destinations that could downgrade transport security or
// hide credentials in userinfo or fragments.
func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
		return fmt.Errorf("URL must be an absolute HTTPS URL with a host")
	}
	if u.User != nil {
		return fmt.Errorf("URL must not contain userinfo")
	}
	if u.Fragment != "" || u.RawFragment != "" {
		return fmt.Errorf("URL must not contain a fragment")
	}
	return nil
}
