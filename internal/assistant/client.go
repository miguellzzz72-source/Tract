package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/sirupsen/logrus"
)

// A program that asks for access names itself with an address, and what is published there
// says what it is called and where it may be answered (OAuth Client ID Metadata Documents).
// Anybody can publish one, so only the ones of known hosts are read: on the page where
// somebody decides, "Claude" has to be Claude.

// DefaultHosts publish the assistants that are accepted when a deployment names none.
var DefaultHosts = []string{"claude.ai", "chatgpt.com"}

const (
	documentTimeout = 5 * time.Second
	documentSize    = 64 << 10
	documentFresh   = time.Hour
	nameLimit       = 60
)

var (
	// ErrUnknownClient is a program that is not accepted here.
	ErrUnknownClient = errors.New("this assistant is not accepted by this deployment")
	// ErrClientUnreachable is an accepted one whose description could not be read now.
	ErrClientUnreachable = errors.New("the description the assistant publishes could not be read; try again")
)

// Client is a program that may ask for access.
type Client struct {
	ID, Name, Host string
	redirects      []*url.URL
}

// Clients finds who is asking.
type Clients struct {
	hosts []string
	http  *http.Client
	now   func() time.Time
	mu    sync.Mutex
	known map[string]fetched
}

type fetched struct {
	client *Client
	at     time.Time
}

// NewClients accepts the programs published by hosts. A transport is for tests.
func NewClients(hosts []string, transport http.RoundTripper) *Clients {
	if len(hosts) == 0 {
		hosts = DefaultHosts
	}
	client := netguard.NewClient(netguard.Options{Timeout: documentTimeout, AllowedHosts: hosts, Transport: transport})
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Clients{hosts: hosts, http: client, now: time.Now, known: map[string]fetched{}}
}

// Find reads who an address belongs to.
func (c *Clients) Find(ctx context.Context, id string) (*Client, error) {
	at, err := url.Parse(id)
	if err != nil || at.Scheme != "https" || !slices.Contains(c.hosts, at.Host) || at.User != nil || at.RawQuery != "" ||
		at.Fragment != "" || len(id) > 500 || at.Path == "" || at.Path == "/" || at.JoinPath().String() != id {
		return nil, ErrUnknownClient
	}
	c.mu.Lock()
	kept, ok := c.known[id]
	c.mu.Unlock()
	if ok && c.now().Sub(kept.at) < documentFresh {
		return kept.client, nil
	}
	client, err := c.fetch(ctx, id, at.Host)
	if err != nil {
		if ok { // What it said an hour ago is better than nothing.
			return kept.client, nil
		}
		if published, known := published[id]; known {
			logrus.WithError(err).WithField("client_id", id).Warn("assistant: its description could not be read; using the one that came with Tract")
			return parse([]byte(published), id, at.Host)
		}
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.known) >= 100 {
		clear(c.known)
	}
	c.known[id] = fetched{client, c.now()}
	return client, nil
}

func (c *Clients) fetch(ctx context.Context, id, host string) (*Client, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, id, nil)
	if err != nil {
		return nil, ErrUnknownClient
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrClientUnreachable, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrClientUnreachable, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, documentSize+1))
	if err != nil || len(body) > documentSize {
		return nil, fmt.Errorf("%w: too long or cut", ErrClientUnreachable)
	}
	return parse(body, id, host)
}

func parse(body []byte, id, host string) (*Client, error) {
	var document struct {
		ID        string   `json:"client_id"`
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
		Method    string   `json:"token_endpoint_auth_method"`
		Methods   []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrClientUnreachable, err)
	}
	name := strings.TrimSpace(document.Name)
	if document.ID != id || name == "" || len(name) > nameLimit || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) ||
		(document.Method != "none" && !slices.Contains(document.Methods, "none")) {
		return nil, ErrUnknownClient
	}
	client := &Client{ID: id, Name: name, Host: host}
	for _, raw := range document.Redirects {
		at, err := url.Parse(raw)
		if err == nil && at.User == nil && at.Fragment == "" && (at.Scheme == "https" && at.Host != "" || at.Scheme == "http" && IsLocal(at)) {
			client.redirects = append(client.redirects, at)
		}
	}
	if len(client.redirects) == 0 {
		return nil, ErrUnknownClient
	}
	return client, nil
}

// IsLocal reports whether an address is a program on the person's own computer.
func IsLocal(at *url.URL) bool {
	ip := net.ParseIP(at.Hostname())
	return at.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

// Accepts reports whether the program may be answered at an address, which it has to have
// published. On the person's own computer the port is whichever was free (RFC 8252).
func (c *Client) Accepts(raw string) bool {
	at, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(c.redirects, func(known *url.URL) bool {
		if known.String() == raw {
			return true
		}
		return known.Scheme == "http" && at.Scheme == "http" && at.User == nil && at.Fragment == "" &&
			at.Hostname() == known.Hostname() && at.Path == known.Path && at.RawQuery == known.RawQuery
	})
}

// published are the descriptions as they were on 1 January 2027, for when a host answers a
// server with a page meant for browsers.
var published = map[string]string{
	"https://claude.ai/oauth/mcp-oauth-client-metadata": `{"client_id":"https://claude.ai/oauth/mcp-oauth-client-metadata","client_name":"Claude",
		"redirect_uris":["https://claude.ai/api/mcp/auth_callback"],"token_endpoint_auth_method":"none"}`,
	"https://claude.ai/oauth/claude-code-client-metadata": `{"client_id":"https://claude.ai/oauth/claude-code-client-metadata","client_name":"Claude Code",
		"redirect_uris":["http://localhost/callback","http://127.0.0.1/callback"],"token_endpoint_auth_method":"none"}`,
	"https://chatgpt.com/oauth/client.json": `{"client_id":"https://chatgpt.com/oauth/client.json","client_name":"ChatGPT",
		"redirect_uris":["https://chatgpt.com/connector_platform_oauth_redirect"],"token_endpoint_auth_methods_supported":["none"]}`,
}
