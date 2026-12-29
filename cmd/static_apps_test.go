package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildAt(t *testing.T, dir, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "assets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte(content), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "assets", "a.js"), []byte("js"), 0o600))
}

func TestConsoleIsServedFromItsBuild(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("TRACT_CONSOLE_DIR", "")
	serve := func(path string) *httptest.ResponseRecorder {
		router := gin.New()
		mountStaticApp(router, consoleApp)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	assert.Equal(t, http.StatusNotFound, serve("/app/").Code, "without a build there is nothing to serve")

	buildAt(t, filepath.Join(root, "console", "dist"), "from the repository")
	assert.Equal(t, "from the repository", serve("/app/").Body.String())
	assert.Equal(t, "js", serve("/app/assets/a.js").Body.String())
	assert.Equal(t, http.StatusNotFound, serve("/app/assets/").Code, "directories are not listed")
	assert.Equal(t, http.StatusNotFound, serve("/app/../go.mod").Code)
	redirect := serve("/app")
	assert.Equal(t, http.StatusMovedPermanently, redirect.Code)
	assert.Equal(t, "/app/", redirect.Header().Get("Location"))

	chosen := t.TempDir()
	buildAt(t, chosen, "from the variable")
	t.Setenv("TRACT_CONSOLE_DIR", chosen)
	assert.Equal(t, "from the variable", serve("/app/").Body.String())
}

func TestStudioIsStillServed(t *testing.T) {
	dir := t.TempDir()
	buildAt(t, dir, "studio")
	t.Setenv("TRACT_STUDIO_DIR", dir)
	router := gin.New()
	mountStaticApp(router, studioApp)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/studio/", nil))
	assert.Equal(t, "studio", rec.Body.String())
}
