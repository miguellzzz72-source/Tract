package api

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// marksUse says that somebody is using Tract. The files of the console and the checks of a
// monitor do not count: they ask nothing of the database, and a monitor never stops.
// An assistant counts once its token is known to be one, since anybody can knock there.
func (a Api) marksUse(c *gin.Context) {
	if route := c.FullPath(); usesTract(route) {
		a.tract.Idle().Touch(c.Request.Context())
	}
	c.Next()
}

func usesTract(route string) bool {
	switch route {
	case "", "/", "/health", "/metrics", assistantPath, "/oauth/token", "/oauth/authorize":
		return false
	}
	return !strings.HasPrefix(route, "/.well-known/") && !strings.HasPrefix(route, "/app") && !strings.HasPrefix(route, "/studio")
}
