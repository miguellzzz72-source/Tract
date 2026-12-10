package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/request"
	"github.com/stretchr/testify/assert"
)

func TestUpdateMetadata(t *testing.T) {
	router, _, err := setupRouter()
	if err != nil {
		t.Fatalf("Failed to setup router: %v", err)
	}

	t.Run("Missing entity ID", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/metadata", nil)
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusNotFound, resp.Code)
	})

	t.Run("Invalid JSON body", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/ldg_123/metadata", bytes.NewReader([]byte("invalid json")))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusBadRequest, resp.Code)
	})

	t.Run("Valid request with missing metadata field", func(t *testing.T) {
		payload := struct {
			WrongField string `json:"wrong_field"`
		}{
			WrongField: "value",
		}
		payloadBytes, _ := request.ToJsonReq(&payload)
		req := httptest.NewRequest("POST", "/ldg_123/metadata", payloadBytes)
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusBadRequest, resp.Code)
	})
}
