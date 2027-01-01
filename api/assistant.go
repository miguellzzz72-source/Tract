package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/assistant"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"
)

// How Claude, ChatGPT and others read an account (docs/assistants.md). The program finds out
// where to ask through the .well-known documents, sends the person to the console to agree,
// trades the code it gets back for its own tokens, and then uses the tools at /mcp.

const (
	assistantPath  = "/mcp"
	assistantScope = "read"
	// How many calls one connection may make at once, and how many come back per hour. A
	// question takes a handful; a program in a loop takes all of them.
	assistantBurst, assistantPerHour = 120, 1200

	resourceMetadataPath = "/.well-known/oauth-protected-resource"
)

// assistants is what a deployment needs to let them in.
type assistants struct {
	// issuer is the public address of this server, without a slash at the end.
	issuer  string
	clients *assistant.Clients
	serve   http.Handler
}

// WithAssistants lets people connect assistants. consoleURL is where they open the console,
// and ends in /app/: the address of this server is what comes before.
func (a *Api) WithAssistants(consoleURL, version string, clients *assistant.Clients) *Api {
	on := &assistants{issuer: strings.TrimSuffix(strings.TrimSuffix(consoleURL, "/"), "/app"), clients: clients}
	tools := assistant.NewServer(version, func(req *mcp.CallToolRequest) assistant.API {
		return assistantAPI{router: a.router, who: req.Extra.TokenInfo}
	})
	stream := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools }, &mcp.StreamableHTTPOptions{
		// Each request stands alone, so a restart or a second server loses nobody.
		Stateless: true, JSONResponse: true,
		// It is against pages that call a server on the visitor's machine, which carry no
		// token. A proxy on this machine looks the same.
		DisableLocalhostProtection: true,
	})
	limits := &assistantLimits{calls: newAllowance(assistantBurst, assistantPerHour)}
	on.serve = auth.RequireBearerToken(a.verifyAssistant, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: on.issuer + resourceMetadataPath + assistantPath, Scopes: []string{assistantScope},
		AllowMissingExpiration: true, // The store only answers with what has not expired.
	})(limits.wrap(stream))
	a.assistants = on
	return a
}

// address is what people paste in the assistant.
func (on *assistants) address() string { return on.issuer + assistantPath }

type assistantReader struct {
	assistant *consoleauth.Assistant
	user      *consoleauth.User
}

func (a *Api) verifyAssistant(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	if a.console == nil || !consoleauth.LooksLikeAssistant(token) {
		return nil, auth.ErrInvalidToken
	}
	a.tract.Idle().Touch(ctx)
	connection, user, err := a.console.ResolveAssistant(ctx, token)
	if errors.Is(err, consoleauth.ErrAssistantGrant) {
		return nil, auth.ErrInvalidToken
	}
	if err != nil {
		logrus.WithError(err).Error("assistant: could not check a token")
		return nil, errors.New("could not check the token")
	}
	return &auth.TokenInfo{Scopes: []string{assistantScope}, UserID: user.ID,
		Extra: map[string]any{"reader": assistantReader{connection, user}}}, nil
}

type assistantLimits struct {
	mu    sync.Mutex
	calls *allowance
}

func (l *assistantLimits) spend(id string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.calls.left(id, now) {
		return false
	}
	l.calls.add(id, now, 1)
	return true
}

func (l *assistantLimits) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reader, ok := readerOf(auth.TokenInfoFromContext(r.Context())); !ok || !l.spend(reader.assistant.ID, time.Now()) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "too many requests from this assistant; wait a minute", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func readerOf(info *auth.TokenInfo) (assistantReader, bool) {
	if info == nil {
		return assistantReader{}, false
	}
	reader, ok := info.Extra["reader"].(assistantReader)
	return reader, ok
}

// assistantAPI asks this same router, as the person who connected the assistant. So the rules
// about who sees what are the ones of every other request.
type assistantAPI struct {
	router http.Handler
	who    *auth.TokenInfo
}

func (a assistantAPI) Get(ctx context.Context, path string, query url.Values) (int, []byte) {
	reader, ok := readerOf(a.who)
	if !ok {
		return http.StatusUnauthorized, nil
	}
	req, err := http.NewRequestWithContext(authz.AsAssistant(ctx, reader.assistant, reader.user), http.MethodGet, path+"?"+query.Encode(), nil)
	if err != nil {
		return http.StatusInternalServerError, nil
	}
	answer := &captured{header: http.Header{}, status: http.StatusOK}
	a.router.ServeHTTP(answer, req)
	return answer.status, answer.body.Bytes()
}

// captured keeps an answer that goes nowhere but back to this process.
type captured struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captured) Header() http.Header         { return c.header }
func (c *captured) WriteHeader(status int)      { c.status = status }
func (c *captured) Write(b []byte) (int, error) { return c.body.Write(b) }

func (a Api) registerAssistantRoutes(router *gin.Engine) {
	router.GET(resourceMetadataPath, a.GetAssistantResource)
	router.GET(resourceMetadataPath+assistantPath, a.GetAssistantResource)
	router.GET("/.well-known/oauth-authorization-server", a.GetAssistantAuthorization)
	router.GET("/oauth/authorize", a.AskAssistantAccess)
	router.POST("/oauth/token", a.TradeAssistantToken)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		router.Handle(method, assistantPath, a.ServeAssistant)
	}
}

// requireAssistants answers for a deployment that lets none in.
func (a Api) requireAssistants(c *gin.Context) bool {
	if a.assistants == nil || a.console == nil {
		respondCode(c, apierror.ErrConAssistantsOff, "this deployment accepts no assistants: set console.url to the public address of the console", nil)
		return false
	}
	return true
}

// ServeAssistant answers the tools. Without a token it says where to get one.
func (a Api) ServeAssistant(c *gin.Context) {
	if a.requireAssistants(c) {
		a.assistants.serve.ServeHTTP(c.Writer, c.Request)
	}
}

// GetAssistantResource says who gives access to /mcp (RFC 9728).
func (a Api) GetAssistantResource(c *gin.Context) {
	if !a.requireAssistants(c) {
		return
	}
	c.Header("Access-Control-Allow-Origin", "*")
	c.JSON(http.StatusOK, gin.H{"resource": a.assistants.address(), "authorization_servers": []string{a.assistants.issuer},
		"scopes_supported": []string{assistantScope}, "bearer_methods_supported": []string{"header"}, "resource_name": "Tract"})
}

// GetAssistantAuthorization says how to ask for access (RFC 8414).
func (a Api) GetAssistantAuthorization(c *gin.Context) {
	if !a.requireAssistants(c) {
		return
	}
	c.Header("Access-Control-Allow-Origin", "*")
	c.JSON(http.StatusOK, gin.H{
		"issuer": a.assistants.issuer, "authorization_endpoint": a.assistants.issuer + "/oauth/authorize",
		"token_endpoint": a.assistants.issuer + "/oauth/token", "response_types_supported": []string{"code"},
		"response_modes_supported": []string{"query"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"},
		// offline_access is there because some ask for it before they expect a renewal token.
		"scopes_supported":                               []string{assistantScope, "offline_access"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

// AskAssistantAccess sends the person to the console, which signs them in if they are not and
// asks. Everything in the address is checked there and again when they agree.
func (a Api) AskAssistantAccess(c *gin.Context) {
	if !a.requireAssistants(c) {
		return
	}
	if len(c.Request.URL.RawQuery) > 8<<10 {
		respondCode(c, apierror.ErrGenValidation, "the address is too long", nil)
		return
	}
	c.Redirect(http.StatusFound, a.assistants.issuer+"/app/#/autorizar?"+c.Request.URL.RawQuery)
}

// TradeAssistantToken gives an assistant its tokens, in the words of RFC 6749.
func (a Api) TradeAssistantToken(c *gin.Context) {
	if !a.requireAssistants(c) {
		return
	}
	refuse := func(code, why string) {
		c.JSON(http.StatusBadRequest, gin.H{"error": code, "error_description": why})
	}
	if c.ContentType() != "application/x-www-form-urlencoded" {
		refuse("invalid_request", "the body must be application/x-www-form-urlencoded")
		return
	}
	if resource := c.PostForm("resource"); resource != "" && !a.assistants.isResource(resource) {
		refuse("invalid_target", "this server only gives access to "+a.assistants.address())
		return
	}
	ctx, client := c.Request.Context(), c.PostForm("client_id")
	var tokens *consoleauth.AssistantTokens
	var err error
	switch c.PostForm("grant_type") {
	case "authorization_code":
		tokens, err = a.console.TradeCode(ctx, c.PostForm("code"), client, c.PostForm("redirect_uri"), c.PostForm("code_verifier"))
	case "refresh_token":
		tokens, err = a.console.RenewAssistant(ctx, c.PostForm("refresh_token"), client)
	default:
		refuse("unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
		return
	}
	if errors.Is(err, consoleauth.ErrAssistantGrant) {
		refuse("invalid_grant", err.Error())
		return
	}
	if err != nil {
		logrus.WithError(err).Error("assistant: could not trade an authorization")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "temporarily_unavailable", "error_description": "try again in a moment"})
		return
	}
	a.tract.Idle().Touch(ctx)
	c.JSON(http.StatusOK, gin.H{"access_token": tokens.Access, "token_type": "Bearer", "expires_in": int(tokens.ExpiresIn.Seconds()),
		"refresh_token": tokens.Refresh, "scope": assistantScope})
}

func (on *assistants) isResource(asked string) bool {
	return strings.TrimSuffix(asked, "/") == on.address()
}
