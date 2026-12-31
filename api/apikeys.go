package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	coremodel "github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
)

var (
	errAPIKeyOwnerRequired    = errors.New("owner is required")
	errAPIKeyCrossOwnerAccess = errors.New("cannot manage API keys for another owner")
	errAPIKeyScopeEscalation  = errors.New("cannot grant scopes broader than caller")
	errAPIKeyOutlivesCaller   = errors.New("cannot create a key that expires after the caller's own")
	errAPIKeyManagesKeys      = errors.New("a key created in the console cannot manage API keys")
	errMissingAPIKeyPrincipal = errors.New("authenticated API key principal missing")
)

func isMasterKeyRequest(c *gin.Context) bool {
	isMasterKey, _ := c.Get("isMasterKey")
	isMaster, _ := isMasterKey.(bool)
	return isMaster
}

func currentAPIKeyPrincipal(c *gin.Context) (*coremodel.APIKey, bool) {
	apiKeyValue, exists := c.Get("apiKey")
	if !exists {
		return nil, false
	}

	apiKey, ok := apiKeyValue.(*coremodel.APIKey)
	return apiKey, ok
}

func resolveAPIKeyOwner(isMaster bool, principal *coremodel.APIKey, requestedOwner string, ownerRequired bool) (string, error) {
	if isMaster {
		if ownerRequired && requestedOwner == "" {
			return "", errAPIKeyOwnerRequired
		}
		return requestedOwner, nil
	}

	if principal == nil {
		return "", errMissingAPIKeyPrincipal
	}

	if requestedOwner != "" && requestedOwner != principal.OwnerID {
		return "", errAPIKeyCrossOwnerAccess
	}

	return principal.OwnerID, nil
}

func validateGrantedScopes(isMaster bool, principal *coremodel.APIKey, requestedScopes []string) error {
	if isMaster {
		return nil
	}

	if principal == nil {
		return errMissingAPIKeyPrincipal
	}

	if !authz.CanGrantScopes(principal.Scopes, requestedScopes) {
		return errAPIKeyScopeEscalation
	}

	return nil
}

// validateGrantedExpiry keeps a key from outliving the one that created it. Otherwise a
// key about to expire, or a leaked one, could be traded for one that never does.
func validateGrantedExpiry(isMaster bool, principal *coremodel.APIKey, expiresAt time.Time) error {
	if isMaster {
		return nil
	}
	if principal == nil {
		return errMissingAPIKeyPrincipal
	}
	if expiresAt.After(principal.ExpiresAt) {
		return errAPIKeyOutlivesCaller
	}
	return nil
}

// validateSessionScopes keeps the keys a person creates in the console from creating
// others. Those would have no person behind them, and would survive that person losing
// their access.
func validateSessionScopes(requestedScopes []string) error {
	for _, scope := range requestedScopes {
		if resource, _ := authz.ParseScope(scope); resource == authz.ResourceAPIKeys {
			return errAPIKeyManagesKeys
		}
	}
	return nil
}

// impersonatesPerson reports whether a key's name reads like somebody signed in to the
// console. The name is recorded next to the decisions the key takes.
func impersonatesPerson(name string) bool {
	visible := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
	return strings.HasPrefix(visible, authz.ConsoleKeyName)
}

func writeAPIKeyAuthorizationError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}

	switch err {
	case errAPIKeyOwnerRequired:
		respondCode(c, apierror.ErrAPIKeyOwnerRequired, err.Error(), nil)
	case errMissingAPIKeyPrincipal:
		respondCode(c, apierror.ErrAuthMissingPrincipal, err.Error(), nil)
	case errAPIKeyCrossOwnerAccess:
		respondCode(c, apierror.ErrAuthCrossOwnerAccess, err.Error(), nil)
	case errAPIKeyScopeEscalation, errAPIKeyOutlivesCaller, errAPIKeyManagesKeys:
		respondCode(c, apierror.ErrAuthScopeEscalation, err.Error(), nil)
	default:
		respondError(c, err)
	}

	return true
}

// CreateAPIKey creates a new API key for the authenticated user
//
// Parameters:
// - c: The Gin context containing the request and response
//
// Responses:
// - 400 Bad Request: If there's an error in the request body
// - 201 Created: If the API key is successfully created
func (a Api) CreateAPIKey(c *gin.Context) {
	var req model.CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, err.Error(), nil)
		return
	}

	if impersonatesPerson(req.Name) {
		respondCode(c, apierror.ErrGenValidation,
			"name cannot start with "+authz.ConsoleKeyName+", which marks people signed in to the console", nil)
		return
	}

	if a.refuseUnverified(c) {
		return
	}

	isMaster := isMasterKeyRequest(c)
	principal, _ := currentAPIKeyPrincipal(c)
	session, signedIn := authz.ConsoleSession(c)

	ownerID, err := resolveAPIKeyOwner(isMaster, principal, req.Owner, true)
	if writeAPIKeyAuthorizationError(c, err) {
		return
	}

	if err := validateGrantedScopes(isMaster, principal, req.Scopes); writeAPIKeyAuthorizationError(c, err) {
		return
	}

	if signedIn {
		if err := validateSessionScopes(req.Scopes); writeAPIKeyAuthorizationError(c, err) {
			return
		}
	}

	if err := validateGrantedExpiry(isMaster, principal, req.ExpiresAt); writeAPIKeyAuthorizationError(c, err) {
		return
	}

	apiKey, err := a.tract.CreateAPIKey(c.Request.Context(), req.Name, ownerID, req.Scopes, req.ExpiresAt)
	if err != nil {
		respondError(c, err)
		return
	}

	if signedIn && !a.keepSessionKey(c, session, apiKey) {
		return
	}

	audited(c, apiKey.APIKeyID, apiKey.Name, "scopes", strings.Join(apiKey.Scopes, ", "), "expires", apiKey.ExpiresAt.UTC().Format(time.DateOnly))
	c.JSON(http.StatusCreated, apiKey)
}

// keepSessionKey records who created a key in the console. When it cannot, the key is
// revoked and nobody ever sees it, because nothing would revoke it with the person.
func (a Api) keepSessionKey(c *gin.Context, session *consoleauth.Active, key *coremodel.APIKey) bool {
	err := a.console.OwnKey(c.Request.Context(), session.User, key.APIKeyID)
	if err == nil {
		return true
	}
	if rerr := a.tract.RevokeAPIKey(context.WithoutCancel(c.Request.Context()), key.APIKeyID, key.OwnerID); rerr != nil {
		logrus.WithError(rerr).WithField("api_key_id", key.APIKeyID).Error("console: could not revoke a key nobody received")
	}
	if errors.Is(err, consoleauth.ErrNoSession) {
		respondCode(c, apierror.ErrAuthSessionExpired, "your access changed; sign in again", nil)
		return false
	}
	logrus.WithError(err).Error("console: could not record who created a key")
	respondCode(c, apierror.ErrGenInternal, sanitizedInternalMessage, nil)
	return false
}

// ListAPIKeys lists all API keys for the authenticated user
//
// Parameters:
// - c: The Gin context containing the request and response
//
// Responses:
// - 200 OK: Returns the list of API keys
// - 500 Internal Server Error: If there's an error retrieving the keys
func (a Api) ListAPIKeys(c *gin.Context) {
	isMaster := isMasterKeyRequest(c)
	principal, _ := currentAPIKeyPrincipal(c)

	ownerID, err := resolveAPIKeyOwner(isMaster, principal, c.Query("owner"), isMaster)
	if writeAPIKeyAuthorizationError(c, err) {
		return
	}

	keys, err := a.tract.ListAPIKeys(c.Request.Context(), ownerID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, keys)
}

// RevokeAPIKey revokes an API key
//
// Parameters:
// - c: The Gin context containing the request and response
//
// Responses:
// - 204 No Content: If the API key is successfully revoked
// - 404 Not Found: If the API key is not found
// - 403 Forbidden: If the user doesn't own the API key
func (a Api) RevokeAPIKey(c *gin.Context) {
	id := c.Param("id")
	isMaster := isMasterKeyRequest(c)
	principal, _ := currentAPIKeyPrincipal(c)

	ownerID, err := resolveAPIKeyOwner(isMaster, principal, c.Query("owner"), isMaster)
	if writeAPIKeyAuthorizationError(c, err) {
		return
	}

	if err := a.tract.RevokeAPIKey(c.Request.Context(), id, ownerID); err != nil {
		switch err {
		case database.ErrAPIKeyNotFound:
			respondCode(c, apierror.ErrAPIKeyNotFound, "API key not found", nil)
		case database.ErrInvalidAPIKey:
			// In the revoke flow this means the key belongs to another owner —
			// an authorization failure, so 403 (not 401) stays correct.
			respondCode(c, apierror.ErrAuthCrossOwnerAccess, "unauthorized", nil)
		default:
			respondError(c, err)
		}
		return
	}

	c.Status(http.StatusNoContent)
}
