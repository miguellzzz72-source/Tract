package api

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

// reconciliationPage is the single screen a finance person uses.
//
// Embedded rather than served from disk: the binary is the deployment, and a page
// that can be missing at runtime is a page that will be missing at the worst time.
//
//go:embed static/reconciliation.html
var reconciliationPage []byte

// ReconciliationUIPath is the page's route, and the one path the auth middleware
// lets through without a key.
const ReconciliationUIPath = "/reconciliation/ui"

func (a Api) registerReconciliationUIRoutes(router *gin.Engine) {
	router.GET(ReconciliationUIPath, func(c *gin.Context) {
		// The page itself carries no data: it is the same bytes for every caller,
		// and everything it shows arrives from the authenticated endpoints. That is
		// why serving it without a key is not a hole — a browser navigation cannot
		// set a header, and asking for a key before showing a login box is a
		// chicken-and-egg the user would have to solve with curl.
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write(reconciliationPage)
	})
}
