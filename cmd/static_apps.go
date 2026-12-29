package main

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// staticApp is a browser build served from disk. It is not embedded so that `go build`
// keeps working on a machine without Node; when the build is absent the API simply does
// not expose it.
type staticApp struct {
	path   string // where it is served
	source string // its directory in the repository, built into dist
	env    string // the variable that overrides where the build is
	beside string // the directory next to the binary, for a deployment
}

var (
	studioApp  = staticApp{path: "/studio", source: "web", env: "TRACT_STUDIO_DIR", beside: "studio"}
	consoleApp = staticApp{path: "/app", source: "console", env: "TRACT_CONSOLE_DIR", beside: "console"}
)

// dir locates the build. An explicit variable wins, then the repository layout used in
// development, then a directory next to the binary.
func (s staticApp) dir() (string, bool) {
	candidates := []string{os.Getenv(s.env)}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, s.source, "dist"))
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), s.beside))
	}
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !info.IsDir() {
			return dir, true
		}
	}
	return "", false
}

func mountStaticApp(router *gin.Engine, app staticApp) {
	dir, ok := app.dir()
	if !ok {
		logrus.Infof("%s not served: build it with `cd %s && npm install && npm run build` or point %s at the build output",
			app.path, app.source, app.env)
		return
	}
	router.Static(app.path, dir)
	router.GET(app.path, func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, app.path+"/")
	})
}
