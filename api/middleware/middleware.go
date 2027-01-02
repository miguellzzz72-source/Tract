package middleware

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/didip/tollbooth/v7"
	"github.com/didip/tollbooth/v7/limiter"
	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
)

// RateLimitMiddleware creates a middleware for rate limiting using Tollbooth.
// It sets up rate limiting based on the configuration parameters and applies it to incoming requests.
//
// Parameters:
// - conf: The configuration object containing rate limit settings.
//
// Returns:
// - gin.HandlerFunc: A middleware function that applies rate limiting to requests.
func RateLimitMiddleware(conf *config.Configuration) gin.HandlerFunc {
	if conf.RateLimit.RequestsPerSecond == nil || conf.RateLimit.Burst == nil {
		// Rate limiting is disabled if RequestsPerSecond or Burst are not set.
		return func(c *gin.Context) {
			c.Next()
		}
	}

	rps := *conf.RateLimit.RequestsPerSecond
	burst := *conf.RateLimit.Burst
	cleanupSec := config.DEFAULT_CLEANUP_SEC
	if conf.RateLimit.CleanupIntervalSec != nil {
		cleanupSec = *conf.RateLimit.CleanupIntervalSec
	}
	ttl := time.Duration(cleanupSec) * time.Second

	// Create a new Tollbooth limiter with the specified rate and expiration time.
	lmt := tollbooth.NewLimiter(rps, &limiter.ExpirableOptions{
		DefaultExpirationTTL: ttl,
	})
	lmt.SetBurst(burst)

	// Middleware function that applies rate limiting to requests.
	return func(c *gin.Context) {
		if _, ok := assistantOf(c.Request); ok {
			c.Next() // The request it came in was counted.
			return
		}
		httpError := tollbooth.LimitByRequest(lmt, c.Writer, c.Request)
		if httpError != nil {
			// Respond with an error if the request exceeds the rate limit.
			// Tollbooth's status code stays authoritative for the response.
			c.AbortWithStatusJSON(httpError.StatusCode, gin.H{
				"error":        httpError.Message,
				"error_detail": apierror.NewErrorResponse(apierror.ErrGenRateLimited, httpError.Message, nil).Error,
			})
			return
		}
		c.Next()
	}
}

// MetricsAuth returns a middleware that controls access to the /metrics endpoint.
//
// Behavior based on secure mode and token configuration:
//   - Secure mode OFF, no token: open access (no auth required)
//   - Secure mode OFF, token set: require bearer token
//   - Secure mode ON, token set: require bearer token
//   - Secure mode ON, no token: block all access (misconfiguration)
//
// When authentication is required, requests must include "Authorization: Bearer <token>".
// This uses the standard Authorization header that Prometheus natively supports via
// its scrape_configs authorization block.
func MetricsAuth(secure bool, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if secure && token == "" {
			abortWithCode(c, apierror.ErrAuthMetricsDisabled, "Metrics endpoint unavailable: metrics_bearer_token must be configured when secure mode is enabled")
			return
		}

		if token == "" {
			c.Next()
			return
		}

		auth := c.GetHeader("Authorization")
		if auth == "" {
			abortWithCode(c, apierror.ErrAuthMetricsTokenRequired, "Authorization required for metrics endpoint")
			return
		}

		const prefix = "Bearer "
		if !strings.HasPrefix(auth, prefix) {
			abortWithCode(c, apierror.ErrAuthMetricsTokenRequired, "Authorization header must use Bearer scheme")
			return
		}

		provided := auth[len(prefix):]
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			abortWithCode(c, apierror.ErrAuthInvalidBearerToken, "Invalid bearer token")
			return
		}

		c.Next()
	}
}

// MetricsAuthHandler wraps an http.Handler with bearer token authentication.
// This is the non-Gin equivalent of MetricsAuth, used for the worker monitoring server
// which uses a standard http.ServeMux instead of Gin.
// Same secure mode logic as MetricsAuth: blocks access when secure=true and token is empty.
func MetricsAuthHandler(secure bool, token string, next http.Handler) http.Handler {
	if secure && token == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeMetricsAuthError(w, apierror.ErrAuthMetricsDisabled, "Metrics endpoint unavailable: metrics_bearer_token must be configured when secure mode is enabled")
		})
	}

	if token == "" {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			writeMetricsAuthError(w, apierror.ErrAuthMetricsTokenRequired, "Authorization required for metrics endpoint")
			return
		}

		const prefix = "Bearer "
		if !strings.HasPrefix(auth, prefix) {
			writeMetricsAuthError(w, apierror.ErrAuthMetricsTokenRequired, "Authorization header must use Bearer scheme")
			return
		}

		provided := auth[len(prefix):]
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			writeMetricsAuthError(w, apierror.ErrAuthInvalidBearerToken, "Invalid bearer token")
			return
		}

		next.ServeHTTP(w, r)
	})
}

// writeMetricsAuthError is the plain net/http counterpart of abortWithCode.
// It also fixes the previous handler, which sent JSON bodies through
// http.Error and therefore with a text/plain content type.
func writeMetricsAuthError(w http.ResponseWriter, code apierror.ErrorCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apierror.StatusForCode(code))
	payload := map[string]interface{}{
		"error":        message,
		"error_detail": apierror.NewErrorResponse(code, message, nil).Error,
	}
	_ = json.NewEncoder(w).Encode(payload)
}

// SecurityHeaders sets security headers to the response.
// It sets the following headers:
// - X-Content-Type-Options: nosniff
// - X-Frame-Options: DENY
// - Referrer-Policy: strict-origin-when-cross-origin
// - Content-Security-Policy: default-src 'none'; frame-ancestors 'none'
// - Cache-Control: no-store
// - Strict-Transport-Security: max-age=31536000; includeSubDomains
//
// Returns:
// - gin.HandlerFunc: A middleware function that sets security headers to the response.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		// The API answers JSON: nothing may be loaded or executed. The Workflow
		// Studio is a single-page app served from this same router, and
		// default-src 'none' blocks its own script and stylesheet — which is why it
		// rendered a blank page in a browser while every test passed, because a test
		// does not run a CSP.
		policy := "default-src 'none'; frame-ancestors 'none'"
		if p := c.Request.URL.Path; p == "/studio" || strings.HasPrefix(p, "/studio/") ||
			p == "/reconciliation/ui" {
			policy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
				"img-src 'self' data:; connect-src 'self'; font-src 'self'; " +
				"base-uri 'none'; frame-ancestors 'none'"
		}
		if isConsoleAsset(c.Request.URL.Path) {
			// The console holds a session, so it gets the narrower version: nothing
			// inline, and no form may be submitted anywhere.
			policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
				"connect-src 'self'; font-src 'self'; manifest-src 'self'; worker-src 'self'; " +
				"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
		}
		c.Header("Content-Security-Policy", policy)
		c.Header("Cache-Control", "no-store")
		if isHTTPS(c) {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		c.Next()
	}
}

// uploadRoutes are the routes that take a file. Their handlers apply their own, larger
// MaxUploadSizeMB limit before they read the body.
var uploadRoutes = map[string]bool{
	"/reconciliation/upload":             true,
	"/reconciliation/sources/:id/upload": true,
	"/reconciliation/ledger/import":      true,
}

// RequestSizeLimit caps the size of non-upload request bodies so a large POST
// cannot exhaust memory before a handler (or the auth middleware that reads the
// body to inject the API key) consumes it.
//
// Multipart requests to uploadRoutes are skipped. The content type alone is not
// enough: the caller chooses it, and a handler that reads JSON reads it whatever the
// header says. A new upload route has to be listed, or it keeps the smaller limit.
func RequestSizeLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body == nil || maxBytes <= 0 {
			c.Next()
			return
		}
		if uploadRoutes[c.FullPath()] && strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/form-data") {
			c.Next()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
