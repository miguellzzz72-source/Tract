package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/assistant"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	claudeCode = "https://claude.ai/oauth/claude-code-client-metadata"
	claudeBack = "http://localhost:3118/callback"
)

// offline is a web where no assistant can be read, so the descriptions that come with Tract
// are the ones in use.
type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("no route") }

// newAssistantWorld is a deployment behind a real address, which a real client can reach.
func newAssistantWorld(t *testing.T) (*isolationWorld, *httptest.Server) {
	t.Helper()
	w := newIsolationWorld(t, nil, false)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { w.router.ServeHTTP(rw, r) }))
	t.Cleanup(srv.Close)
	w.router = NewAPI(w.core).WithReconciliation(w.stores).WithReconciliationLedger(w.ledger).WithConsole(w.console).WithWebhooks(w.webhooks).
		WithBilling(billing.NewService(billing.NewMemoryStore(), billing.Config{DefaultOwner: "operator_" + w.tag, SignupEnabled: true})).
		WithAudit(&audit.MemoryStore{}).WithAssistants(srv.URL+"/app/", "test", assistant.NewClients(nil, offline{})).Router()
	return w, srv
}

// agree is the person: it opens the address the assistant asked for and presses a button.
func (b *browser) agree(t *testing.T, srv *httptest.Server, asked string, allow bool) url.Values {
	t.Helper()
	at, err := url.Parse(asked)
	require.NoError(t, err)
	assert.Equal(t, srv.URL+"/oauth/authorize", strings.TrimSuffix(asked, "?"+at.RawQuery))
	rec := b.do(http.MethodGet, at.RequestURI(), "")
	require.Equal(t, http.StatusFound, rec.Code)
	_, query, _ := strings.Cut(rec.Header().Get("Location"), srv.URL+"/app/#/autorizar?")
	rec = b.do(http.MethodGet, "/console/assistants/request?"+query, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"name":"Claude Code","host":"claude.ai","returns_to":"localhost:3118","local":true}`, rec.Body.String())
	return b.answer(t, query, allow)
}

func (b *browser) answer(t *testing.T, query string, allow bool) url.Values {
	t.Helper()
	asked, err := url.ParseQuery(query)
	require.NoError(t, err)
	body := map[string]any{"allow": allow}
	for name := range asked {
		body[name] = asked.Get(name)
	}
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	rec := b.do(http.MethodPost, "/console/assistants", string(raw))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	to, err := url.Parse(stringField(t, rec.Body.Bytes(), "redirect_to"))
	require.NoError(t, err)
	assert.Equal(t, claudeBack, to.Scheme+"://"+to.Host+to.Path)
	return to.Query()
}

// connect is the whole way in with the official client: it finds the server by itself, asks,
// the person agrees, and it starts a session.
func (b *browser) connect(t *testing.T, srv *httptest.Server) (*mcp.ClientSession, error) {
	t.Helper()
	handler, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		ClientIDMetadataDocumentConfig: &auth.ClientIDMetadataDocumentConfig{URL: claudeCode},
		RedirectURL:                    claudeBack, RequestRefreshToken: true,
		AuthorizationCodeFetcher: func(_ context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			back := b.agree(t, srv, args.URL, true)
			return &auth.AuthorizationResult{Code: back.Get("code"), State: back.Get("state"), Iss: back.Get("iss")}, nil
		},
	})
	require.NoError(t, err)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", OAuthHandler: handler, MaxRetries: -1}, nil)
	if err == nil {
		t.Cleanup(func() { _ = session.Close() })
	}
	return session, err
}

func ask(t *testing.T, session *mcp.ClientSession, tool string, args map[string]any) (text string, failed bool) {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err, tool)
	require.Len(t, result.Content, 1)
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func TestAssistantReadsOneAccount(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine, other, operator := w.signUp(t, "a", "7331"), w.signUp(t, "b", "2112"), w.operator(t, "9449")
	session, err := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleOwner).connect(t, srv)
	require.NoError(t, err)
	before := w.snapshot(t, mine)

	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
		assert.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
		assert.NotEmpty(t, tool.Title, tool.Name)
	}

	// Each tool with what is ours, and with what belongs to somebody else.
	for tool, try := range map[string]struct {
		args   func(*tenant) map[string]any
		marker string
	}{
		"resumo_da_conciliacao": {nil, mine.run},
		"listar_divergencias":   {func(v *tenant) map[string]any { return map[string]any{"conciliacao_id": v.run, "situacao": "todas"} }, "7331.02"},
		"listar_conciliacoes":   {func(v *tenant) map[string]any { return map[string]any{"fonte": v.source} }, mine.run},
		"pares_para_revisar":    {func(v *tenant) map[string]any { return map[string]any{"conciliacao_id": v.run} }, "[]"},
		"listar_fechamentos":    {func(v *tenant) map[string]any { return map[string]any{"fonte": v.source} }, mine.close},
		"buscar_pagamentos":     {func(v *tenant) map[string]any { return map[string]any{"fonte": v.source} }, "7331.01"},
		"conferir_taxas":        {func(v *tenant) map[string]any { return map[string]any{"conciliacao_id": v.run} }, "BRL"},
		"saldos_do_livro":       {nil, mine.balance},
		"lancamentos_do_livro":  {nil, mine.transaction},
	} {
		assert.True(t, names[tool], tool)
		delete(names, tool)
		clean := func(text string) {
			for _, v := range []*tenant{other, operator} {
				for _, marker := range v.markers {
					assert.NotContains(t, text, marker, tool)
				}
			}
		}
		if try.args == nil {
			text, failed := ask(t, session, tool, nil)
			assert.False(t, failed, text)
			assert.Contains(t, text, try.marker, tool)
			clean(text)
			continue
		}
		text, failed := ask(t, session, tool, try.args(mine))
		assert.False(t, failed, text)
		assert.Contains(t, text, try.marker, tool)
		clean(text)
		for _, v := range []*tenant{other, operator} {
			text, failed := ask(t, session, tool, try.args(v))
			assert.True(t, failed, "%s read %s: %s", tool, v.name, text)
		}
	}
	assert.Empty(t, names, "a tool without a case here")
	assert.Equal(t, before, w.snapshot(t, mine), "it only reads")
}

func TestAssistantAnswersAboutAPeriod(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine := w.signUp(t, "a", "7331")
	session, err := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleOwner).connect(t, srv)
	require.NoError(t, err)

	// March is the last one and has nothing open. What January left is still there.
	text, failed := ask(t, session, "resumo_da_conciliacao", nil)
	require.False(t, failed, text)
	assert.Contains(t, text, mine.closedRun)
	assert.NotContains(t, text, `"divergencias_abertas": 0,
      "conferencias"`)
	text, failed = ask(t, session, "listar_divergencias", nil)
	require.False(t, failed, text)
	assert.Contains(t, text, "7331.02")
	text, failed = ask(t, session, "listar_divergencias", map[string]any{"de": "2026-01-01", "ate": "2026-01-31"})
	require.False(t, failed, text)
	assert.Contains(t, text, "7331.02")
	assert.Contains(t, text, "7331.03")
	assert.Contains(t, text, "aberta")
	text, _ = ask(t, session, "listar_divergencias", map[string]any{"de": "2026-02-01", "ate": "2026-02-28"})
	assert.Contains(t, text, "Nenhuma divergência tem linha nesses dias")
	text, _ = ask(t, session, "listar_divergencias", map[string]any{"de": "2026-01-01", "limite": 1})
	assert.Contains(t, text, "A lista veio cortada")

	for name, args := range map[string]map[string]any{
		"a date":    {"de": "31/01/2026"},
		"backwards": {"de": "2026-02-01", "ate": "2026-01-01"},
		"a status":  {"situacao": "qualquer"},
		"a source":  {"fonte": "banco que não existe"},
		"a path":    {"conciliacao_id": "../../api-keys"},
	} {
		text, failed := ask(t, session, "listar_divergencias", args)
		assert.True(t, failed, name+": "+text)
	}
}

func TestAssistantReadsWhatThePersonReads(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine := w.signUp(t, "a", "7331")
	session, err := w.signIn(t, mine.owner, "leo@cliente.com", consoleauth.RoleViewer).connect(t, srv)
	require.NoError(t, err)
	text, failed := ask(t, session, "resumo_da_conciliacao", nil)
	assert.False(t, failed, text)
	for _, tool := range []string{"saldos_do_livro", "lancamentos_do_livro"} {
		text, failed := ask(t, session, tool, nil)
		assert.True(t, failed, tool)
		assert.Contains(t, text, "só donos")
		assert.NotContains(t, text, mine.balance)
	}
}

// tokensOf goes the same way by hand, for the tests that need the tokens themselves.
func (b *browser) tokensOf(t *testing.T, srv *httptest.Server) (access, refresh string) {
	t.Helper()
	back := b.answer(t, goodAsk(srv).Encode(), true)
	assert.Equal(t, "s1", back.Get("state"))
	assert.Equal(t, srv.URL, back.Get("iss"))
	status, body := trade(t, srv, url.Values{"grant_type": {"authorization_code"}, "code": {back.Get("code")}, "client_id": {claudeCode},
		"redirect_uri": {claudeBack}, "code_verifier": {strings.Repeat("v", 43)}, "resource": {srv.URL + "/mcp"}})
	require.Equal(t, http.StatusOK, status, body)
	return body["access_token"].(string), body["refresh_token"].(string)
}

func goodAsk(srv *httptest.Server) url.Values {
	return url.Values{"response_type": {"code"}, "client_id": {claudeCode}, "redirect_uri": {claudeBack}, "state": {"s1"},
		// The S256 of 43 times "v".
		"code_challenge": {"7w_YNF9DSfIdPf_pRjSq646_kPr-2-o9NAl16JGghdM"}, "code_challenge_method": {"S256"}, "resource": {srv.URL + "/mcp"}}
}

func trade(t *testing.T, srv *httptest.Server, form url.Values) (int, map[string]any) {
	t.Helper()
	res, err := http.PostForm(srv.URL+"/oauth/token", form)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	var body map[string]any
	require.NoError(t, json.NewDecoder(res.Body).Decode(&body))
	return res.StatusCode, body
}

func knock(t *testing.T, srv *httptest.Server, method, path, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = res.Body.Close()
	return res
}

func TestAssistantTokenOpensOnlyTheTools(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine := w.signUp(t, "a", "7331")
	ana := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleOwner)
	access, refresh := ana.tokensOf(t, srv)
	assert.Equal(t, http.StatusOK, knock(t, srv, http.MethodPost, "/mcp", access).StatusCode)
	assert.Equal(t, http.StatusMethodNotAllowed, knock(t, srv, http.MethodGet, "/mcp", access).StatusCode)

	for name, token := range map[string]string{"nobody": "", "a guess": "tract_at_" + strings.Repeat("x", 43), "a renewal token": refresh,
		"an API key": mine.key, "the master key": isolationMasterKey} {
		res := knock(t, srv, http.MethodPost, "/mcp", token)
		assert.Equal(t, http.StatusUnauthorized, res.StatusCode, name)
		assert.Contains(t, res.Header.Get("WWW-Authenticate"), `resource_metadata="`+srv.URL+`/.well-known/oauth-protected-resource/mcp"`, name)
	}
	for _, path := range []string{"/reconciliation/sources", "/api-keys", "/console/auth/me", "/balances"} {
		assert.Equal(t, http.StatusUnauthorized, knock(t, srv, http.MethodGet, path, access).StatusCode, path)
		assert.Equal(t, http.StatusUnauthorized, w.do(http.MethodGet, path, access, "", "", nil).Code, path)
	}
	assertErrorCode(t, w.do(http.MethodGet, "/console/assistants", mine.key, "", "", nil), http.StatusForbidden, apierror.ErrAuthUnknownResource)

	status, body := trade(t, srv, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {claudeCode}})
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, http.StatusOK, knock(t, srv, http.MethodPost, "/mcp", body["access_token"].(string)).StatusCode)
	for want, form := range map[string]url.Values{
		"invalid_grant":          {"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {"https://chatgpt.com/oauth/client.json"}},
		"unsupported_grant_type": {"grant_type": {"client_credentials"}, "client_id": {claudeCode}},
		"invalid_target":         {"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {claudeCode}, "resource": {"https://evil.example/mcp"}},
	} {
		status, body := trade(t, srv, form)
		assert.Equal(t, http.StatusBadRequest, status, want)
		assert.Equal(t, want, body["error"])
	}
}

func TestAssistantIsDisconnected(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine, other := w.signUp(t, "a", "7331"), w.signUp(t, "b", "2112")
	ana, leo := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleOwner), w.signIn(t, mine.owner, "leo@cliente.com", consoleauth.RoleViewer)
	stranger := w.signIn(t, other.owner, "dono@outro.com", consoleauth.RoleOwner)
	access, refresh := leo.tokensOf(t, srv)

	var list struct {
		Enabled    bool
		Address    string
		Assistants []struct {
			ID     string `json:"assistant_id"`
			Name   string
			Person string
		}
	}
	require.NoError(t, json.Unmarshal(ana.do(http.MethodGet, "/console/assistants", "").Body.Bytes(), &list))
	assert.True(t, list.Enabled)
	assert.Equal(t, srv.URL+"/mcp", list.Address)
	require.Len(t, list.Assistants, 1)
	assert.Equal(t, "leo@cliente.com", list.Assistants[0].Person)
	path := "/console/assistants/" + list.Assistants[0].ID
	assert.NotContains(t, stranger.do(http.MethodGet, "/console/assistants", "").Body.String(), "ast_")
	assertErrorCode(t, stranger.do(http.MethodDelete, path, ""), http.StatusNotFound, apierror.ErrConAssistantNotFound)
	assert.Equal(t, http.StatusOK, knock(t, srv, http.MethodPost, "/mcp", access).StatusCode)

	assert.Equal(t, http.StatusNoContent, ana.do(http.MethodDelete, path, "").Code)
	assert.Equal(t, http.StatusUnauthorized, knock(t, srv, http.MethodPost, "/mcp", access).StatusCode, "at once")
	status, _ := trade(t, srv, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {claudeCode}})
	assert.Equal(t, http.StatusBadRequest, status)

	log := ana.do(http.MethodGet, "/console/activity?kind=assistant", "").Body.String()
	assert.Contains(t, log, "assistant.connected")
	assert.Contains(t, log, "assistant.disconnected")
	assert.Contains(t, log, "leo@cliente.com")
	assert.NotContains(t, log, access)
}

func TestAssistantAsksProperly(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine := w.signUp(t, "a", "7331")
	ana := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleOwner)
	with := func(name, value string) url.Values {
		ask := goodAsk(srv)
		ask.Set(name, value)
		return ask
	}
	// Who is asking, or where to answer, does not hold: nothing is sent anywhere.
	for name, asked := range map[string]url.Values{
		"a stranger":      with("client_id", "https://evil.example/client.json"),
		"another address": with("redirect_uri", "https://evil.example/callback"),
	} {
		assertErrorCode(t, ana.do(http.MethodGet, "/console/assistants/request?"+asked.Encode(), ""), http.StatusBadRequest, apierror.ErrConAssistantUnknown)
		body, _ := json.Marshal(map[string]any{"client_id": asked.Get("client_id"), "redirect_uri": asked.Get("redirect_uri"), "allow": true,
			"response_type": "code", "code_challenge": asked.Get("code_challenge"), "code_challenge_method": "S256"})
		rec := ana.do(http.MethodPost, "/console/assistants", string(body))
		assertErrorCode(t, rec, http.StatusBadRequest, apierror.ErrConAssistantUnknown)
		assert.NotContains(t, rec.Body.String(), "tract_ac_", name)
	}
	// The program asked wrong: it is told, whatever the person pressed.
	for want, asked := range map[string]url.Values{
		"unsupported_response_type": with("response_type", "token"),
		"invalid_request":           with("code_challenge_method", "plain"),
		"invalid_target":            with("resource", "https://evil.example/mcp"),
	} {
		back := ana.answer(t, asked.Encode(), true)
		assert.Equal(t, want, back.Get("error"))
		assert.Empty(t, back.Get("code"))
		assert.Contains(t, ana.do(http.MethodGet, "/console/assistants/request?"+asked.Encode(), "").Body.String(), "redirect_to")
	}
	back := ana.answer(t, goodAsk(srv).Encode(), false)
	assert.Equal(t, "access_denied", back.Get("error"))
	assert.Equal(t, srv.URL, back.Get("iss"))
	assert.Equal(t, "s1", back.Get("state"))
	assert.NotContains(t, ana.do(http.MethodGet, "/console/activity?kind=assistant", "").Body.String(), "assistant.connected")

	out := &browser{w: w}
	assert.Equal(t, http.StatusUnauthorized, out.do(http.MethodPost, "/console/assistants", `{"allow":true}`).Code)
	forged := &browser{w: w, cookie: ana.cookie}
	assertErrorCode(t, forged.do(http.MethodPost, "/console/assistants", `{"allow":true}`), http.StatusForbidden, apierror.ErrAuthCSRFInvalid)
}

func TestAssistantsNeedAPublicAddress(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, "acct_x", "ana@cliente.com", consoleauth.RoleOwner)
	for _, path := range []string{"/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server", "/oauth/authorize"} {
		assertErrorCode(t, b.do(http.MethodGet, path, ""), http.StatusNotFound, apierror.ErrConAssistantsOff)
	}
	assert.Contains(t, b.do(http.MethodGet, "/console/assistants", "").Body.String(), `"enabled":false`)
}

func TestAssistantLimit(t *testing.T) {
	w, srv := newAssistantWorld(t)
	mine := w.signUp(t, "a", "7331")
	access, _ := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleOwner).tokensOf(t, srv)
	another, _ := w.signIn(t, mine.owner, "leo@cliente.com", consoleauth.RoleViewer).tokensOf(t, srv)
	for range assistantBurst {
		require.Equal(t, http.StatusOK, knock(t, srv, http.MethodPost, "/mcp", access).StatusCode)
	}
	assert.Equal(t, http.StatusTooManyRequests, knock(t, srv, http.MethodPost, "/mcp", access).StatusCode)
	assert.Equal(t, http.StatusOK, knock(t, srv, http.MethodPost, "/mcp", another).StatusCode, "one does not use up the other's")
}
