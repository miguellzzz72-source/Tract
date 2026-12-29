package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestSizeLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const limit = 1024 // 1 KiB

	newRouter := func() *gin.Engine {
		r := gin.New()
		r.Use(RequestSizeLimit(limit))
		echo := func(c *gin.Context) {
			body, err := io.ReadAll(c.Request.Body)
			if err != nil {
				c.String(http.StatusRequestEntityTooLarge, "too large")
				return
			}
			c.String(http.StatusOK, "read %d bytes", len(body))
		}
		r.POST("/echo", echo)
		r.POST("/reconciliation/sources/:id/upload", echo)
		return r
	}

	t.Run("body within the limit is read normally", func(t *testing.T) {
		r := newRouter()
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/echo", strings.NewReader(strings.Repeat("a", 512)))
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("body over the limit cannot be fully read", func(t *testing.T) {
		r := newRouter()
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/echo", strings.NewReader(strings.Repeat("a", limit*4)))
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code,
			"an oversized body must be rejected, not read into memory")
	})

	t.Run("multipart uploads are not capped by this middleware", func(t *testing.T) {
		r := newRouter()
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/reconciliation/sources/src_1/upload", strings.NewReader(strings.Repeat("a", limit*4)))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, "uploads enforce their own larger limit")
	})

	t.Run("a multipart header does not lift the cap of another route", func(t *testing.T) {
		r := newRouter()
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/echo", strings.NewReader(strings.Repeat("a", limit*4)))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	})

	t.Run("non-positive limit disables the cap", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestSizeLimit(0))
		r.POST("/echo", func(c *gin.Context) {
			body, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			c.String(http.StatusOK, "read %d bytes", len(body))
		})
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/echo", strings.NewReader(strings.Repeat("a", 100000)))
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}
