package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/idle"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

// While nobody uses Tract, the check a platform makes all day does not reach the database.
// There is none in this test, so reaching for it would answer 503.
func TestHealthDoesNotWakeTheDatabase(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = client.Close() })
	router := gin.New()
	router.GET("/health", healthUnlessIdle(idle.New(client, 3*time.Minute)))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"status":"UP","database":"idle"}`, rec.Body.String())
}

func TestTasksRunWithAndWithoutTheWatch(t *testing.T) {
	cnf := &config.Configuration{}
	cnf.Queue.PaymentsProjectionQueue = "projection"
	ran := 0
	handler := (&tractInstance{cnf: cnf}).marksUse(asynq.HandlerFunc(func(context.Context, *asynq.Task) error { ran++; return nil }))
	for _, name := range []string{"projection", "pull"} {
		assert.NoError(t, handler.ProcessTask(context.Background(), asynq.NewTask(name, nil)))
	}
	assert.Equal(t, 2, ran)
}
