package middleware

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
)

const (
	// SessionCookie holds the token of a person signed in to the console over plain HTTP.
	SessionCookie = "tract_session"
	// SecureSessionCookie is its name over HTTPS. Browsers take a __Host- cookie only from
	// this very host and only over HTTPS, so a neighbouring subdomain cannot plant one.
	SecureSessionCookie = "__Host-" + SessionCookie
	// CSRFHeader carries the session's CSRF token on every write.
	CSRFHeader = "X-Tract-CSRF"

	// ConsoleKeyName starts the name a signed-in person goes by where an API key's name
	// would be. No key may have it.
	ConsoleKeyName = "console:"

	sessionContextKey = "consoleSession"

	// sessionKeyTTL is the furthest expiry a signed-in person may give an API key. The
	// session's own is hours away, which no integration could use.
	sessionKeyTTL = 365 * 24 * time.Hour
)

// publicConsoleRoutes answer before anybody is signed in.
var publicConsoleRoutes = map[string]bool{
	"GET /console/auth/status":  true,
	"POST /console/auth/login":  true,
	"POST /console/auth/signup": true,
	"POST /console/auth/forgot": true,
	"POST /console/auth/reset":  true,
	"POST /console/auth/verify": true,
	"POST /console/auth/sso":    true,
}

// ssoReturnPath is where the providers send people back, followed by one account's name for it.
const ssoReturnPath = "/console/auth/sso/callback/"

// sessionConsoleRoutes are the console's own routes, as the router knows them. No scope
// covers them, so an API key never reaches them, and a session does without the check of
// its role because their handlers ask who is signed in. A route that is not listed here is
// refused.
var sessionConsoleRoutes = map[string]bool{
	"POST /console/auth/bootstrap":             true,
	"POST /console/auth/logout":                true,
	"GET /console/auth/me":                     true,
	"POST /console/auth/password":              true,
	"POST /console/auth/second-factor":         true,
	"POST /console/auth/second-factor/enable":  true,
	"POST /console/auth/second-factor/disable": true,
	"POST /console/auth/verify/resend":         true,
	"GET /console/users":                       true,
	"POST /console/users":                      true,
	"PUT /console/users/:id":                   true,
	"GET /console/sso":                         true,
	"PUT /console/sso":                         true,
	"DELETE /console/sso":                      true,
	"POST /console/sso/verify":                 true,
	"GET /console/assistants":                  true,
	"GET /console/assistants/request":          true,
	"POST /console/assistants":                 true,
	"DELETE /console/assistants/:id":           true,
	"GET /console/today":                       true,
	"GET /console/devices":                     true,
	"POST /console/devices":                    true,
	"PUT /console/devices/:id":                 true,
	"DELETE /console/devices/:id":              true,
	"POST /console/devices/:id/test":           true,
	"GET /console/activity":                    true,
	"GET /console/activity.csv":                true,
	"GET /console/export":                      true,
}

// isConsoleAsset reports whether path is the console's static build. Like the studio's,
// it is the same for every visitor and carries no data.
func isConsoleAsset(path string) bool {
	return path == "/app" || strings.HasPrefix(path, "/app/")
}

// isPublicConsole reports whether the request needs nobody signed in: those two routes,
// and reading the static build.
func isPublicConsole(r *http.Request) bool {
	if isConsoleAsset(r.URL.Path) {
		return r.Method == http.MethodGet || r.Method == http.MethodHead
	}
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, ssoReturnPath) {
		return true
	}
	return publicConsoleRoutes[r.Method+" "+r.URL.Path]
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
	token := SessionToken(c)
	if token == "" {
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
	if !sessionConsoleRoutes[method+" "+c.FullPath()] {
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

// SessionToken returns the token the browser sent, or nothing. Over HTTPS only the
// __Host- cookie counts.
func SessionToken(c *gin.Context) string {
	token, err := c.Cookie(sessionCookieName(c))
	if err != nil {
		return ""
	}
	return token
}

func sessionCookieName(c *gin.Context) string {
	if secureCookies(c) {
		return SecureSessionCookie
	}
	return SessionCookie
}

// SetSessionCookie gives the browser its session. An empty token takes it away.
func SetSessionCookie(c *gin.Context, token string, expiresAt time.Time) {
	maxAge := -1
	if token != "" {
		maxAge = max(int(time.Until(expiresAt).Seconds()), 1)
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName(c),
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secureCookies(c),
		SameSite: http.SameSiteStrictMode,
	})
}

// ssoCookie holds the secret of a browser that left for a sign-in provider.
const ssoCookie = "tract_sso"

func ssoCookieName(c *gin.Context) string {
	if secureCookies(c) {
		return "__Host-" + ssoCookie
	}
	return ssoCookie
}

// SetSSOCookie ties a sign-in at a provider to this browser, so that nobody can make a
// visitor finish somebody else's. It is Lax and not Strict because the way back starts at
// another site. An empty secret takes it away.
func SetSSOCookie(c *gin.Context, secret string, ttl time.Duration) {
	maxAge := -1
	if secret != "" {
		maxAge = int(ttl.Seconds())
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: ssoCookieName(c), Value: secret, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secureCookies(c), SameSite: http.SameSiteLaxMode})
}

// SSOCookie returns the secret this browser left with, or nothing.
func SSOCookie(c *gin.Context) string {
	secret, _ := c.Cookie(ssoCookieName(c))
	return secret
}

// secureCookies reports whether the browser is told to send the cookie over HTTPS only:
// when it reached us over HTTPS, or when the deployment says that everybody does. Each
// proxy on the way adds to X-Forwarded-Proto, so the browser's own connection is the first
// value.
func secureCookies(c *gin.Context) bool {
	if conf, err := config.Fetch(); err == nil && conf != nil && conf.Server.SecureCookies {
		return true
	}
	first, _, _ := strings.Cut(c.GetHeader("X-Forwarded-Proto"), ",")
	return c.Request.TLS != nil || strings.EqualFold(strings.TrimSpace(first), "https")
}

// isHTTPS decides on Strict-Transport-Security, which a browser remembers for a year and
// for every subdomain. So it takes less for an answer: TLS here, or one proxy saying so.
func isHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
