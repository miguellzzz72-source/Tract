package middleware

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/model"
)

// AssistantKeyName starts the name an assistant goes by where an API key's name would be.
const AssistantKeyName = "assistant:"

// assistantScopes is everything an assistant may read, whoever connected it. People who own
// balances, keys, billing and webhooks are not in it.
var assistantScopes = []string{"reconciliation:read", "ledgers:read", "balances:read", "transactions:read"}

// assistantPaths check by themselves who is calling.
var assistantPaths = map[string]bool{
	"/.well-known/oauth-protected-resource":     true,
	"/.well-known/oauth-protected-resource/mcp": true,
	"/.well-known/oauth-authorization-server":   true,
	"/oauth/authorize":                          true,
	"/oauth/token":                              true,
	"/mcp":                                      true,
}

type assistantContextKey struct{}

type assistantReader struct {
	assistant *consoleauth.Assistant
	user      *consoleauth.User
}

// AsAssistant makes the requests of a context the ones of an assistant. Only this process can
// write in a context: nothing a client sends reaches it.
func AsAssistant(ctx context.Context, assistant *consoleauth.Assistant, user *consoleauth.User) context.Context {
	return context.WithValue(ctx, assistantContextKey{}, assistantReader{assistant, user})
}

func assistantOf(r *http.Request) (assistantReader, bool) {
	if r == nil {
		return assistantReader{}, false
	}
	reader, ok := r.Context().Value(assistantContextKey{}).(assistantReader)
	return reader, ok
}

// authenticateAssistant lets an assistant read what both it and the person who connected it may.
func (m *AuthMiddleware) authenticateAssistant(c *gin.Context) bool {
	reader, ok := assistantOf(c.Request)
	if !ok {
		return false
	}
	role := reader.user.Role.Scopes()
	scopes := slices.DeleteFunc(slices.Clone(assistantScopes), func(scope string) bool { return !slices.Contains(role, scope) })
	_, _, allowed := Permits(scopes, c.Request.Method, c.Request.URL.Path)
	if c.Request.Method != http.MethodGet || !allowed {
		abortWithCode(c, apierror.ErrAuthInsufficientPermissions, "this assistant may not read this")
		return true
	}
	c.Set("apiKey", &model.APIKey{APIKeyID: reader.assistant.ID, Name: AssistantKeyName + reader.assistant.Name,
		OwnerID: reader.user.OwnerID, Scopes: scopes, ExpiresAt: time.Now().Add(time.Hour)})
	c.Next()
	return true
}
