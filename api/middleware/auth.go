package middleware

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

const (
	KeyHeader = "X-Tract-Key"
)

// abortWithCode writes the standard dual error payload (legacy flat "error"
// string + structured "error_detail") and aborts the request. The status is
// resolved from the error-code catalog.
func abortWithCode(c *gin.Context, code apierror.ErrorCode, message string) {
	resp := apierror.NewErrorResponse(code, message, nil)
	c.AbortWithStatusJSON(apierror.StatusForCode(resp.Error.Code), gin.H{
		"error":        message,
		"error_detail": resp.Error,
	})
}

// pathToResource maps URL paths to their corresponding resource types.
// This is used by the authentication middleware to determine the required permissions.
var pathToResource = map[string]Resource{
	"ledgers":             ResourceLedgers,
	"balances":            ResourceBalances,
	"accounts":            ResourceAccounts,
	"identities":          ResourceIdentities,
	"transactions":        ResourceTransactions,
	"balance-monitors":    ResourceBalanceMonitors,
	"hooks":               ResourceHooks,
	"webhooks":            ResourceWebhooks,
	"api-keys":            ResourceAPIKeys,
	"search":              ResourceSearch,
	"reconciliation":      ResourceReconciliation,
	"workflows":           ResourceWorkflows,
	"workflow-runs":       ResourceWorkflows,
	"workflow-activities": ResourceWorkflows,
	"metadata":            ResourceMetadata,
	"backup":              ResourceBackup,
	"billing":             ResourceBilling,
}

// readQueryPaths are POST endpoints that only read data; they accept :read or :write scopes.
var readQueryPaths = map[string]bool{
	"/ledgers/filter":      true,
	"/balances/filter":     true,
	"/accounts/filter":     true,
	"/identities/filter":   true,
	"/transactions/filter": true,
	"/multi-search":        true,
}

func isReadQueryPath(path string) bool {
	if readQueryPaths[path] {
		return true
	}
	collection, ok := strings.CutPrefix(path, "/search/")
	return ok && collection != "" && collection != "reindex" && !strings.Contains(collection, "/")
}

// Permits reports whether scopes authorize a request, along with the permission the
// request needs. The resource is empty when the path belongs to none, which no scope
// authorizes.
//
// It is the whole decision Authenticate makes about a scoped key, exported so the
// account isolation test can ask which routes such a key reaches.
func Permits(scopes []string, method, path string) (Resource, Action, bool) {
	resource := getResourceFromPath(path)
	if resource == "" {
		return "", "", false
	}
	action := methodToAction[method]
	allowed := HasPermission(scopes, resource, method)
	if method == http.MethodPost && isReadQueryPath(path) {
		action = ActionRead
		allowed = allowed || HasPermission(scopes, resource, http.MethodGet)
	}
	return resource, action, allowed
}

// AuthMiddleware handles authentication and authorization for API routes.
// It supports both master key and API key authentication using the X-Tract-Key header.
type AuthMiddleware struct {
	service *tract.Tract
	// sessions is nil when the deployment has no console; its cookie then means nothing.
	sessions *consoleauth.Service
}

// NewAuthMiddleware creates a new instance of AuthMiddleware.
//
// Parameters:
// - tract: The Tract service used to validate API keys.
//
// Returns:
// - *AuthMiddleware: A new instance of the authentication middleware.
func NewAuthMiddleware(tract *tract.Tract) *AuthMiddleware {
	return &AuthMiddleware{service: tract}
}

// getResourceFromPath determines the resource type from the URL path.
//
// Parameters:
// - path: The URL path to analyze.
//
// Returns:
// - Resource: The determined resource type, or empty string if not found.
func getResourceFromPath(path string) Resource {
	// Remove leading slash and get first path segment
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 0 {
		return ""
	}

	// Special case for mocked-account
	if parts[0] == "mocked-account" {
		return ResourceAccounts
	}

	// Special case for multi-search
	if parts[0] == "multi-search" {
		return ResourceSearch
	}

	if parts[0] == "refund-transaction" {
		return ResourceTransactions
	}

	// Treat paths like /entity-id/metadata as the metadata resource.
	if parts[len(parts)-1] == "metadata" {
		return ResourceMetadata
	}

	// Check if the path segment maps to a known resource
	if resource, ok := pathToResource[parts[0]]; ok {
		return resource
	}

	return ""
}

// injectAPIKeyToMetadata modifies the request body to include the API key ID in the meta_data.
// This function reads the request body, adds or updates the meta_data field, and sets the modified
// body back to the request.
//
// Parameters:
// - c: The Gin context containing the request.
// - apiKeyID: The API key ID to inject into the metadata.
//
// Returns:
// - error: An error if the body processing fails.
func injectAPIKeyToMetadata(c *gin.Context, apiKeyID string) error {
	// Only proceed if this is a POST request
	if c.Request.Method != "POST" {
		return nil
	}

	// Check if the request body is nil
	if c.Request.Body == nil {
		return nil
	}

	// Only JSON carries a metadata object. Reading a multipart upload into memory
	// to fail json.Unmarshal on it logged an error for every file upload and, on a
	// large one, allocated the whole body for nothing.
	if ct := c.GetHeader("Content-Type"); ct != "" &&
		!strings.Contains(strings.ToLower(ct), "application/json") {
		return nil
	}

	// Read the request body
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return err
	}
	_ = c.Request.Body.Close()

	// Parse the request body as JSON
	var bodyMap map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &bodyMap); err != nil {
		// If not valid JSON, restore the original body and continue
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		return err
	}

	// Check if meta_data field exists
	metaData, ok := bodyMap["meta_data"].(map[string]interface{})
	if !ok {
		// If meta_data doesn't exist or is not an object, create it
		metaData = make(map[string]interface{})
	}

	// Add the API key ID to meta_data
	metaData["TRACT_GENERATED_BY"] = apiKeyID

	// Update the meta_data in the body
	bodyMap["meta_data"] = metaData

	// Convert back to JSON
	modifiedBody, err := json.Marshal(bodyMap)
	if err != nil {
		// If marshaling fails, restore the original body and continue
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		return err
	}

	// Set the modified body back to the request
	c.Request.Body = io.NopCloser(bytes.NewBuffer(modifiedBody))
	c.Request.ContentLength = int64(len(modifiedBody))

	return nil
}

// Authenticate returns a middleware function that handles authentication and authorization for all routes.
// It checks for the X-Tract-Key header and validates it against either the master key or API keys.
// For API keys, it verifies the key's validity and checks permissions based on the resource and HTTP method.
// For POST requests with API keys, it injects the API key ID into the metadata of the request body.
// A request without the header may be authenticated by the console's session cookie instead.
//
// Returns:
// - gin.HandlerFunc: A middleware function that performs the authentication.
//
// Responses:
// - 200 OK: When authentication succeeds.
// - 401 Unauthorized: When the API key is missing or invalid.
// - 403 Forbidden: When the API key lacks sufficient permissions.
func (m *AuthMiddleware) Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		// An assistant comes from this process, already checked; see AsAssistant.
		if m.authenticateAssistant(c) {
			return
		}

		// Skip auth for root path
		if c.Request != nil && c.Request.URL != nil && c.Request.URL.Path == "/" {
			c.Next()
			return
		}

		// Skip auth for health endpoint (server health check only)
		if c.Request != nil && c.Request.URL != nil && c.Request.URL.Path == "/health" {
			c.Next()
			return
		}

		// Skip X-Tract-Key auth for metrics endpoint, it uses its own bearer token auth
		if c.Request != nil && c.Request.URL != nil && c.Request.URL.Path == "/metrics" {
			c.Next()
			return
		}

		// Skip auth for how assistants get in. The documents are public, the token route
		// checks the code it is given, and /mcp checks its own token. All exact paths.
		if c.Request != nil && c.Request.URL != nil && assistantPaths[c.Request.URL.Path] {
			c.Next()
			return
		}

		// Skip auth for the workflow studio's static assets.
		//
		// A browser navigation cannot carry a custom header, so the shell and
		// its JS must be readable without one. This exposes no data: the assets
		// are the same for every user, and every request the app makes to the
		// API still goes through this middleware with X-Tract-Key.
		if c.Request != nil && c.Request.URL != nil &&
			(c.Request.URL.Path == "/studio" || strings.HasPrefix(c.Request.URL.Path, "/studio/")) {
			c.Next()
			return
		}

		// Skip auth for the console's static assets, for the same reason, and for the two
		// routes somebody needs before being signed in.
		if c.Request != nil && c.Request.URL != nil && isPublicConsole(c.Request) {
			c.Next()
			return
		}

		// Skip auth for the reconciliation page.
		//
		// Exact path, not a prefix: /reconciliation/ui is the page, and every
		// /reconciliation/... endpoint it calls still needs the key. A prefix here
		// would open the whole API.
		if c.Request != nil && c.Request.URL != nil &&
			(c.Request.URL.Path == "/reconciliation/ui" || c.Request.URL.Path == "/signup") {
			c.Next()
			return
		}

		// Skip auth for provider webhooks.
		//
		// The caller is a payment provider, not a client: it cannot send
		// X-Tract-Key and has no way to obtain one. The receiver authenticates the
		// delivery itself — the provider's own secret proves origin, the signature
		// over the body proves integrity — and answers 401 when either fails. This
		// moves the check to where the caller can satisfy it; it does not remove
		// one. Both prefixes are exact: a prefix here would open the whole API.
		if c.Request != nil && c.Request.URL != nil &&
			(strings.HasPrefix(c.Request.URL.Path, "/reconciliation/webhooks/") ||
				strings.HasPrefix(c.Request.URL.Path, "/payments/webhooks/")) {
			c.Next()
			return
		}

		// Billing: the plan catalog is public pricing information, and provider
		// webhooks authenticate themselves with the provider's signature. Both
		// are exact/prefix-scoped so no account route opens up; every other
		// /billing/ endpoint still requires a key.
		if c.Request != nil && c.Request.URL != nil &&
			(c.Request.URL.Path == "/billing/plans" ||
				strings.HasPrefix(c.Request.URL.Path, "/billing/webhooks/")) {
			c.Next()
			return
		}

		// Check if secure mode is enabled
		conf, err := config.Fetch()
		insecure := err == nil && conf != nil && !conf.Server.Secure
		if m.authenticateSession(c, !insecure) {
			return
		}
		if insecure {
			// Skip authentication when secure mode is disabled
			c.Next()
			return
		}

		key := extractKey(c)
		if key == "" {
			abortWithCode(c, apierror.ErrAuthMissingAPIKey, "Authentication required. Use X-Tract-Key header")
			return
		}

		// First check if it's the master key
		if err == nil && conf != nil && conf.Server.SecretKey != "" &&
			subtle.ConstantTimeCompare([]byte(conf.Server.SecretKey), []byte(key)) == 1 {
			// Master key has all permissions
			c.Set("isMasterKey", true)
			c.Next()
			return
		}

		// If not master key, try API key authentication
		apiKey, err := m.service.GetAPIKeyByKey(c.Request.Context(), key)
		if err != nil {
			abortWithCode(c, apierror.ErrAuthInvalidAPIKey, "Invalid API key")
			return
		}

		if !apiKey.IsValid() {
			abortWithCode(c, apierror.ErrAuthExpiredAPIKey, "API key is expired or revoked")
			return
		}

		// Determine required resource from path
		if c.Request == nil || c.Request.URL == nil {
			abortWithCode(c, apierror.ErrGenInternal, "Invalid request")
			return
		}

		// Check if API key has permission for this resource and method
		resource, action, allowed := Permits(apiKey.Scopes, c.Request.Method, c.Request.URL.Path)
		if resource == "" {
			abortWithCode(c, apierror.ErrAuthUnknownResource, "Unknown resource type")
			return
		}
		if !allowed {
			abortWithCode(c, apierror.ErrAuthInsufficientPermissions, "Insufficient permissions for "+string(resource)+":"+string(action))
			return
		}

		// For POST requests, inject the API key ID into the metadata
		if c.Request.Method == "POST" && c.Request.Body != nil {
			if err := injectAPIKeyToMetadata(c, apiKey.APIKeyID); err != nil {
				logrus.Error("Failed to inject API key ID into metadata:", err)
			}
		}

		// Update last used timestamp in background.
		//
		// The id is copied and the context is a fresh one on purpose. Reading
		// c.Request from a goroutine races with the rest of the pipeline, and the
		// request context is cancelled the moment the response is written — so the
		// update would be cancelled before it ran, every time, silently.
		apiKeyID := apiKey.APIKeyID
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = m.service.UpdateLastUsed(ctx, apiKeyID)
		}()

		c.Set("apiKey", apiKey)
		c.Next()
	}
}

// extractKey retrieves the authentication key from the X-Tract-Key header.
//
// Parameters:
// - c: The Gin context containing the request headers.
//
// Returns:
// - string: The authentication key, or empty string if not found.
func extractKey(c *gin.Context) string {
	return c.GetHeader(KeyHeader)
}
