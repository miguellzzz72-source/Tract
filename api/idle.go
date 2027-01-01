package api

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// marksUse says that somebody is using Tract. The files of the console and the checks of a
// monitor do not count: they ask nothing of the database, and a monitor never stops.
func (a Api) marksUse(c *gin.Context) {
	if route := c.FullPath(); usesTract(route) {
		a.tract.Idle().Touch(c.Request.Context())
	}
	c.Next()
}

func usesTract(route string) bool {
	switch route {
	case "", "/", "/health", "/metrics":
		return false
	}
	return !strings.HasPrefix(route, "/app") && !strings.HasPrefix(route, "/studio")
}
