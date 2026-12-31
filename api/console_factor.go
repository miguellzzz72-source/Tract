package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
	"rsc.io/qr"
)

// BeginConsoleFactor answers with the secret for the authenticator app, as text and as a QR
// code. The factor is off until EnableConsoleFactor.
func (r consoleRoutes) BeginConsoleFactor(c *gin.Context) {
	var req consoleCredentials
	r.withSession(c, &req, func(active *consoleauth.Active) error {
		factor, err := r.console.BeginSecondFactor(c.Request.Context(), active.User, req.Password)
		if err != nil {
			return err
		}
		size, path, err := qrPath(factor.URL)
		if err != nil {
			return err
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"secret": factor.Secret, "url": factor.URL, "qr": gin.H{"size": size, "path": path}})
		return nil
	})
}

// EnableConsoleFactor turns the factor on with a code from the app, and answers with the
// recovery codes. They are shown this once.
func (r consoleRoutes) EnableConsoleFactor(c *gin.Context) {
	var req consoleCredentials
	r.withSession(c, &req, func(active *consoleauth.Active) error {
		codes, err := r.console.EnableSecondFactor(c.Request.Context(), active.User, authz.SessionToken(c), req.Code)
		if err != nil {
			return err
		}
		logrus.WithField("user_id", active.User.ID).Info("console: second factor on")
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"recovery_codes": codes})
		return nil
	})
}

// DisableConsoleFactor turns the caller's factor off. It asks for the password and a code.
func (r consoleRoutes) DisableConsoleFactor(c *gin.Context) {
	var req consoleCredentials
	r.withSession(c, &req, func(active *consoleauth.Active) error {
		if err := r.console.DisableSecondFactor(c.Request.Context(), active.User, req.Password, req.Code); err != nil {
			return err
		}
		logrus.WithField("user_id", active.User.ID).Info("console: second factor off")
		c.Status(http.StatusNoContent)
		return nil
	})
}

// withSession runs something a signed-in person confirms with their password or a code. A
// wrong one counts like a failed sign-in: the session may be somebody else's browser.
func (r consoleRoutes) withSession(c *gin.Context, req any, do func(active *consoleauth.Active) error) {
	active, ok := requireSession(c)
	if !ok || !bindConsoleJSON(c, req) {
		return
	}
	attempt, ok := r.limits.begin(c, r.clientIP(c), active.User.Email)
	if !ok {
		return
	}
	err := do(active)
	if !errors.Is(err, consoleauth.ErrWrongPassword) && !errors.Is(err, consoleauth.ErrCodeInvalid) {
		attempt.excuse()
	}
	if err != nil {
		respondConsoleError(c, err)
	}
}

// qrPath draws a QR code as the path of an SVG, one unit per module, so that the page needs
// no library and no image from anywhere else.
func qrPath(text string) (size int, path string, err error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return 0, "", fmt.Errorf("console: draw the QR code: %w", err)
	}
	var b strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			start := x
			for x < code.Size && code.Black(x, y) {
				x++
			}
			if x > start {
				fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start, y, x-start, x-start)
			}
		}
	}
	return code.Size, b.String(), nil
}
