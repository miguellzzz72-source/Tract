package middleware

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
)

const (
	// SessionCookie holds the token of a person signed in to the console.
	SessionCookie = "tract_session"
	// CSRFHeader carries the session's CSRF token on every write.
	CSRFHeader = "X-Tract-CSRF"

	// ConsolePrefix starts the console's own routes. No scope covers them, so an API
	// key never reaches them; their handlers ask who is signed in.
	ConsolePrefix = "/console/"

	// ConsoleKeyName starts the name a signed-in person goes by where an API key's name
	// would be. No key may have it.
	ConsoleKeyName = "console:"

	sessionContextKey = "consoleSession"

	// sessionKeyTTL is the furthest expiry a signed-in person may give an API key. The
	// session's own is hours away, which no integration could use.
	sessionKeyTTL = 365 * 24 * time.Hour
)

// publicConsolePaths answer before anybody is signed in.
var publicConsolePaths = map[string]bool{
	"/console/auth/status": true,
	"/console/auth/login":  true,
}

// isConsoleAsset reports whether path is the console's static build. Like the studio's,
// it is the same for every visitor and carries no data.
func isConsoleAsset(path string) bool {
	return path == "/app" || strings.HasPrefix(path, "/app/")
}

// UseSessions lets the console's cookie authenticate requests that carry no key.
func (m *AuthMiddleware) UseSessions(sessions *consoleauth.Service) { m.sessions = sessions }

// ConsoleSession returns the session the request was authenticated with, if any.
func ConsoleSession(c *gin.Context) (*consoleauth.Active, bool) {
	v, _ := c.Get(sessionContextKey)
	active, ok := v.(*consoleauth.Active)
	return active, ok
}

// authenticateSession handles a request that has the console's cookie and no
// X-Tract-Key, and reports whether it did. A request with the header is never looked at
// here, even when the header is empty or wrong: the key alone decides it.
//
// The session becomes the principal an API key would be. Everything after this point,
// scopes and account isolation included, works as it does for a key.
func (m *AuthMiddleware) authenticateSession(c *gin.Context, secure bool) bool {
	if m.sessions == nil || c.Request == nil || c.Request.URL == nil || len(c.Request.Header.Values(KeyHeader)) > 0 {
		return false
	}
	token, err := c.Cookie(SessionCookie)
	if err != nil || token == "" {
		return false
	}
	active, err := m.sessions.Resolve(c.Request.Context(), token)
	if errors.Is(err, consoleauth.ErrNoSession) {
		if !secure {
			return false // With authentication off, a stale cookie is no cookie.
		}
		abortWithCode(c, apierror.ErrAuthSessionExpired, "session expired; sign in again")
		return true
	}
	if err != nil {
		logrus.WithError(err).Error("console: could not load the session")
		abortWithCode(c, apierror.ErrGenInternal, "could not check the session")
		return true
	}

	method, path := c.Request.Method, c.Request.URL.Path
	if method != http.MethodGet && method != http.MethodHead &&
		subtle.ConstantTimeCompare([]byte(active.CSRFToken), []byte(c.GetHeader(CSRFHeader))) != 1 {
		abortWithCode(c, apierror.ErrAuthCSRFInvalid, CSRFHeader+" is missing or does not belong to this session")
		return true
	}
	scopes := active.User.Role.Scopes()
	if !strings.HasPrefix(path, ConsolePrefix) {
		if resource, action, allowed := Permits(scopes, method, path); !allowed {
			abortWithCode(c, apierror.ErrAuthInsufficientPermissions,
				"your role does not allow this: "+string(resource)+":"+string(action))
			return true
		}
	}

	if active.Renewed {
		SetSessionCookie(c, token, active.ExpiresAt)
	}
	c.Set(sessionContextKey, active)
	c.Set("apiKey", &model.APIKey{
		APIKeyID:  active.User.ID,
		Name:      ConsoleKeyName + active.User.Email,
		OwnerID:   active.User.OwnerID,
		Scopes:    scopes,
		ExpiresAt: time.Now().Add(sessionKeyTTL),
	})
	c.Next()
	return true
}

// SetSessionCookie gives the browser its session. An empty token takes it away.
func SetSessionCookie(c *gin.Context, token string, expiresAt time.Time) {
	maxAge := -1
	if token != "" {
		maxAge = max(int(time.Until(expiresAt).Seconds()), 1)
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isHTTPS(c),
		SameSite: http.SameSiteStrictMode,
	})
}

// isHTTPS reports whether the browser reached us over TLS, here or at a proxy.
func isHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
