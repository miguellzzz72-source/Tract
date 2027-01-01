package idle

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

// two returns what the server and the workers each have, on one Redis and one clock.
func two(t *testing.T) (server, workers *Watch, pass func(time.Duration), store *miniredis.Miniredis) {
	t.Helper()
	store = miniredis.RunT(t)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	watch := func() *Watch {
		client := redis.NewClient(&redis.Options{Addr: store.Addr(), MaxRetries: -1})
		t.Cleanup(func() { _ = client.Close() })
		w := New(client, 3*time.Minute)
		w.now = func() time.Time { return now }
		return w
	}
	return watch(), watch(), func(d time.Duration) { now = now.Add(d); store.FastForward(d) }, store
}

func TestUseInOneProcessWakesTheOther(t *testing.T) {
	ctx := context.Background()
	server, workers, pass, _ := two(t)
	assert.True(t, server.Asleep(ctx))
	assert.True(t, workers.Asleep(ctx))

	server.Touch(ctx)
	assert.False(t, server.Asleep(ctx))
	pass(recheck)
	assert.False(t, workers.Asleep(ctx), "it hears within one recheck")

	pass(3 * time.Minute)
	assert.True(t, server.Asleep(ctx))
	assert.True(t, workers.Asleep(ctx))
}

// Requests that keep coming must not leave a hole because the mark is not written each time.
func TestSteadyUseNeverFallsAsleep(t *testing.T) {
	ctx := context.Background()
	server, workers, pass, _ := two(t)
	for range 200 {
		server.Touch(ctx)
		pass(7 * time.Second)
		assert.False(t, server.Asleep(ctx))
		assert.False(t, workers.Asleep(ctx))
	}
}

// After one request there is time left for what runs a little later: the chain waits thirty
// seconds and the payment projection runs each minute.
func TestLateWorkHasItsTurn(t *testing.T) {
	ctx := context.Background()
	server, workers, pass, _ := two(t)
	server.Touch(ctx)
	pass(29 * time.Second)
	server.Touch(ctx) // not written: too soon after the other
	pass(2 * time.Minute)
	assert.False(t, workers.Asleep(ctx))
}

func TestWithoutRedisItWorksAsAlways(t *testing.T) {
	ctx := context.Background()
	server, workers, pass, store := two(t)
	store.Close()
	assert.False(t, workers.Asleep(ctx))
	server.Touch(ctx)
	pass(time.Hour)
	assert.False(t, server.Asleep(ctx))
}

func TestOffByDefault(t *testing.T) {
	ctx := context.Background()
	none := New(redis.NewClient(&redis.Options{}), 0)
	assert.Nil(t, none)
	none.Touch(ctx)
	assert.False(t, none.Asleep(ctx))
	assert.True(t, none.Wait(ctx, nil))
	assert.Equal(t, Shortest, New(redis.NewClient(&redis.Options{}), time.Second).after)
}

func TestWaitEndsWithTheLoop(t *testing.T) {
	server, _, _, _ := two(t)
	stop := make(chan struct{})
	close(stop)
	assert.False(t, server.Wait(context.Background(), stop))
}
