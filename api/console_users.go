package api

import (
	"context"
	"net/http"
	"strconv"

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
	audited(c, user.ID, displayName(user), "role", string(user.Role))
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
		// SecondFactor may only be false: turning it on takes the person's own phone.
		SecondFactor *bool `json:"second_factor"`
		// SSOLinked may only be false too: signing in through the provider turns it on.
		SSOLinked *bool `json:"sso_linked"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	id := c.Param("id")
	if req.SecondFactor != nil {
		r.resetSecondFactor(c, owner, actor, id, *req.SecondFactor,
			req.Name != nil || req.Role != nil || req.Disabled != nil || req.Password != nil)
		return
	}
	if req.SSOLinked != nil {
		r.unlinkSSO(c, owner, actor, id, *req.SSOLinked,
			req.Name != nil || req.Role != nil || req.Disabled != nil || req.Password != nil)
		return
	}
	if req.Name == nil && req.Role == nil && req.Disabled == nil && req.Password == nil {
		respondCode(c, apierror.ErrGenValidation, "send name, role, disabled, password, second_factor or sso_linked", nil)
		return
	}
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
	audited(c, user.ID, displayName(user.User), changesOf(req.Role, req.Disabled, req.Name != nil, req.Password != nil, len(user.RevokedKeys))...)
	r.forgetKeys(c.Request.Context(), user)
	c.JSON(http.StatusOK, user)
}

// forgetKeys makes the API forget keys that a change to a user already revoked, and that it
// may still have in its cache.
func (r consoleRoutes) forgetKeys(ctx context.Context, user *consoleauth.Updated) {
	for _, key := range user.RevokedKeys {
		if err := r.tract.RevokeAPIKey(context.WithoutCancel(ctx), key, user.OwnerID); err != nil {
			logrus.WithError(err).WithField("api_key_id", key).Error("console: a revoked key may work for a few more minutes")
		}
	}
}

// resetSecondFactor turns off the factor of a colleague who lost their phone and their
// recovery codes. For oneself there is the route that asks for the password and a code.
func (r consoleRoutes) resetSecondFactor(c *gin.Context, owner, actor, id string, on, mixed bool) {
	switch {
	case on || mixed:
		respondCode(c, apierror.ErrGenValidation, "second_factor can only be false, and is sent alone", nil)
		return
	case id == actor:
		respondCode(c, apierror.ErrGenValidation, "turn off your own at /console/auth/second-factor/disable", nil)
		return
	}
	if err := r.console.ResetSecondFactor(c.Request.Context(), owner, id); err != nil {
		respondConsoleError(c, err)
		return
	}
	logrus.WithFields(logrus.Fields{"by": actorName(actor), "user_id": id}).Info("console: second factor reset")
	audited(c, id, r.personName(c, owner, id), "second_factor", "off")
	c.Status(http.StatusNoContent)
}

// actorName is who to write down. An empty actor is the master key.
func actorName(actor string) string {
	if actor == "" {
		return "master key"
	}
	return actor
}

// logUserChange records who changed who may sign in.
func logUserChange(actor string, user *consoleauth.User, message string) {
	logrus.WithFields(logrus.Fields{
		"by": actorName(actor), "user_id": user.ID, "role": user.Role, "disabled": user.DisabledAt != nil,
	}).Info(message)
}

// changesOf describes a change to a person for the activity log.
func changesOf(role *consoleauth.Role, disabled *bool, renamed, password bool, revokedKeys int) []string {
	var out []string
	if role != nil {
		out = append(out, "role", string(*role))
	}
	if disabled != nil {
		out = append(out, "access", map[bool]string{true: "off", false: "on"}[*disabled])
	}
	out = append(out, "name", yes(renamed), "password", yes(password))
	if revokedKeys > 0 {
		out = append(out, "revoked_keys", strconv.Itoa(revokedKeys))
	}
	return out
}

// yes is the value of a detail that is there only when it happened.
func yes(happened bool) string {
	if happened {
		return "yes"
	}
	return ""
}

// personName finds a colleague's name for the activity log, or nothing.
func (r consoleRoutes) personName(c *gin.Context, owner, id string) string {
	users, err := r.console.Users(c.Request.Context(), owner)
	if err != nil {
		return ""
	}
	for _, user := range users {
		if user.ID == id {
			return displayName(user)
		}
	}
	return ""
}
