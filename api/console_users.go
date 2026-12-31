package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

// requireUserAdmin lets through a signed-in owner, for the account they belong to, and
// the master key, for the operator's. The master key is how a deployment whose only
// owner forgot the password gets back in. It returns the account and who is asking.
func requireUserAdmin(c *gin.Context) (ownerID, actorID string, ok bool) {
	if active, signedIn := authz.ConsoleSession(c); signedIn {
		if active.User.Role != consoleauth.RoleOwner {
			respondCode(c, apierror.ErrAuthInsufficientPermissions, "only an owner manages users", nil)
			return "", "", false
		}
		return active.User.OwnerID, active.User.ID, true
	}
	if hasMasterKey(c) {
		return consoleauth.DefaultOwner, "", true
	}
	respondCode(c, apierror.ErrAuthSessionExpired, "sign in to the console first", nil)
	return "", "", false
}

// ListConsoleUsers lists the people of the caller's account.
func (r consoleRoutes) ListConsoleUsers(c *gin.Context) {
	owner, _, ok := requireUserAdmin(c)
	if !ok {
		return
	}
	users, err := r.console.Users(c.Request.Context(), owner)
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	c.JSON(http.StatusOK, users)
}

// CreateConsoleUser adds a person to the caller's account.
func (r consoleRoutes) CreateConsoleUser(c *gin.Context) {
	owner, actor, ok := requireUserAdmin(c)
	if !ok || r.refuseUnverified(c) {
		return
	}
	var req struct {
		Email    string           `json:"email"`
		Name     string           `json:"name"`
		Role     consoleauth.Role `json:"role"`
		Password string           `json:"password"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	user, err := r.console.CreateUser(c.Request.Context(), owner,
		consoleauth.NewUser{Email: req.Email, Name: req.Name, Role: req.Role, Password: req.Password})
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	logUserChange(actor, user, "console: user created")
	c.JSON(http.StatusCreated, user)
}

// UpdateConsoleUser changes a person's name, role or password, or deactivates them. Taking
// their access away revokes the API keys they created; the answer lists them.
func (r consoleRoutes) UpdateConsoleUser(c *gin.Context) {
	owner, actor, ok := requireUserAdmin(c)
	if !ok {
		return
	}
	var req struct {
		Name     *string           `json:"name"`
		Role     *consoleauth.Role `json:"role"`
		Disabled *bool             `json:"disabled"`
		Password *string           `json:"password"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	if req.Name == nil && req.Role == nil && req.Disabled == nil && req.Password == nil {
		respondCode(c, apierror.ErrGenValidation, "send name, role, disabled or password", nil)
		return
	}
	id := c.Param("id")
	if req.Password != nil && id == actor {
		respondCode(c, apierror.ErrGenValidation,
			"change your own password at /console/auth/password, which asks for the current one", nil)
		return
	}
	user, err := r.console.UpdateUser(c.Request.Context(), owner, id,
		consoleauth.UserChange{Name: req.Name, Role: req.Role, Disabled: req.Disabled, Password: req.Password})
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	logUserChange(actor, user.User, "console: user changed")
	// They are revoked already. This makes the API forget the ones it has in its cache.
	for _, key := range user.RevokedKeys {
		if err := r.tract.RevokeAPIKey(context.WithoutCancel(c.Request.Context()), key, owner); err != nil {
			logrus.WithError(err).WithField("api_key_id", key).Error("console: a revoked key may work for a few more minutes")
		}
	}
	c.JSON(http.StatusOK, user)
}

// logUserChange records who changed who may sign in. An empty actor is the master key.
func logUserChange(actor string, user *consoleauth.User, message string) {
	if actor == "" {
		actor = "master key"
	}
	logrus.WithFields(logrus.Fields{
		"by": actor, "user_id": user.ID, "role": user.Role, "disabled": user.DisabledAt != nil,
	}).Info(message)
}
