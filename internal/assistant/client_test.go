package assistant

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const claude = "https://claude.ai/oauth/mcp-oauth-client-metadata"

type answers struct {
	body   string
	status int
	err    error
	asked  int
}

func (a *answers) RoundTrip(r *http.Request) (*http.Response, error) {
	a.asked++
	if a.err != nil {
		return nil, a.err
	}
	header := http.Header{}
	if a.status == http.StatusFound {
		header.Set("Location", "https://claude.ai/elsewhere")
	}
	return &http.Response{StatusCode: a.status, Header: header, Body: io.NopCloser(strings.NewReader(a.body)), Request: r}, nil
}

func TestFindOnlyReadsKnownHosts(t *testing.T) {
	web := &answers{status: http.StatusOK, body: `{}`}
	clients := NewClients(nil, web)
	for _, id := range []string{"", "claude", "https://evil.example/client.json", "http://claude.ai/oauth/x", "https://claude.ai.evil.example/x",
		"https://claude.ai@evil.example/x", "https://claude.ai:8443/x", "https://claude.ai/", "https://claude.ai", "https://claude.ai/x?y=1",
		"https://claude.ai/x#y", "https://claude.ai/a/../b", "https://user@claude.ai/x", "https://CLAUDE.ai/x", "https://claude.ai/" + strings.Repeat("x", 600)} {
		_, err := clients.Find(t.Context(), id)
		assert.ErrorIs(t, err, ErrUnknownClient, id)
	}
	assert.Zero(t, web.asked, "nothing is asked of a host nobody named")
}

func TestFindReadsWhatIsPublished(t *testing.T) {
	web := &answers{status: http.StatusOK, body: published[claude]}
	clients := NewClients(nil, web)
	now := time.Now()
	clients.now = func() time.Time { return now }
	for range 3 {
		client, err := clients.Find(t.Context(), claude)
		require.NoError(t, err)
		assert.Equal(t, "Claude", client.Name)
		assert.Equal(t, "claude.ai", client.Host)
	}
	assert.Equal(t, 1, web.asked, "once an hour is enough")

	now = now.Add(documentFresh)
	web.status = http.StatusForbidden
	_, err := clients.Find(t.Context(), claude)
	assert.NoError(t, err, "it was there an hour ago")

	for name, web := range map[string]*answers{
		"a page for browsers": {status: http.StatusOK, body: "<html>"}, "no network": {err: errors.New("no route")},
		"sent elsewhere": {status: http.StatusFound}, "too long": {status: http.StatusOK, body: strings.Repeat(" ", documentSize+1)},
	} {
		clients := NewClients(nil, web)
		client, err := clients.Find(t.Context(), claude)
		require.NoError(t, err, name)
		assert.True(t, client.Accepts("https://claude.ai/api/mcp/auth_callback"), name)
		_, err = clients.Find(t.Context(), "https://claude.ai/oauth/another")
		assert.ErrorIs(t, err, ErrClientUnreachable, name)
		assert.Equal(t, 2, web.asked, "a redirect is not followed: "+name)
	}
}

func TestFindRefusesADescriptionThatDoesNotHold(t *testing.T) {
	const id = "https://claude.ai/oauth/x"
	for name, body := range map[string]string{
		"somebody else's":   `{"client_id":"https://claude.ai/oauth/y","client_name":"X","redirect_uris":["https://claude.ai/back"],"token_endpoint_auth_method":"none"}`,
		"no name":           `{"client_id":"` + id + `","client_name":" ","redirect_uris":["https://claude.ai/back"],"token_endpoint_auth_method":"none"}`,
		"a name in lines":   `{"client_id":"` + id + `","client_name":"Claude\nTract","redirect_uris":["https://claude.ai/back"],"token_endpoint_auth_method":"none"}`,
		"only with a key":   `{"client_id":"` + id + `","client_name":"X","redirect_uris":["https://claude.ai/back"],"token_endpoint_auth_method":"private_key_jwt"}`,
		"nowhere to answer": `{"client_id":"` + id + `","client_name":"X","redirect_uris":["http://claude.ai/back","javascript:alert(1)"],"token_endpoint_auth_method":"none"}`,
	} {
		_, err := NewClients(nil, &answers{status: http.StatusOK, body: body}).Find(t.Context(), id)
		assert.ErrorIs(t, err, ErrUnknownClient, name)
	}
}

func TestEveryDescriptionThatComesWithTractHolds(t *testing.T) {
	clients := NewClients(nil, &answers{err: errors.New("no route")})
	for id := range published {
		_, err := clients.Find(t.Context(), id)
		assert.NoError(t, err, id)
	}
}

func TestAccepts(t *testing.T) {
	clients := NewClients(nil, &answers{err: errors.New("no route")})
	find := func(id string) *Client {
		client, err := clients.Find(t.Context(), id)
		require.NoError(t, err)
		return client
	}
	web, code := find(claude), find("https://claude.ai/oauth/claude-code-client-metadata")
	assert.True(t, web.Accepts("https://claude.ai/api/mcp/auth_callback"))
	for _, other := range []string{"", "https://claude.ai/api/mcp/auth_callback/", "https://claude.ai/api/mcp/auth_callback?x=1", "https://evil.example/api/mcp/auth_callback",
		"http://claude.ai/api/mcp/auth_callback", "https://claude.ai:444/api/mcp/auth_callback", "http://localhost/callback"} {
		assert.False(t, web.Accepts(other), other)
	}
	for _, local := range []string{"http://localhost/callback", "http://localhost:3118/callback", "http://127.0.0.1:61000/callback"} {
		assert.True(t, code.Accepts(local), local)
	}
	for _, other := range []string{"http://localhost:3118/other", "https://localhost:3118/callback", "http://localhost.evil.example:3118/callback",
		"http://evil.example/callback", "http://me@localhost:3118/callback", "http://localhost:3118/callback?x=1", "http://localhost:3118/callback#x"} {
		assert.False(t, code.Accepts(other), other)
	}
}
