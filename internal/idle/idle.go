// Package idle lets the database of a small deployment sleep while nobody uses Tract.
//
// A free PostgreSQL stops when it has no queries and bills the hours it is up, while the
// background loops of Tract ask it for work every second. Nothing can be waiting for them
// unless a request or a task ran since they last looked, so each of those marks Tract as in
// use, and the loops ask the database only while the mark lasts. The mark is in Redis
// because the server and the workers are two processes.
package idle

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

const (
	key = "tract:in-use"
	// Shortest is the least time the mark can last. Shorter than this, work that is done a
	// little after the request, like sealing it in the chain, would miss its turn.
	Shortest = 2 * time.Minute
	// recheck is how long a loop believes that Tract is idle before asking Redis again.
	recheck = 5 * time.Second
	timeout = 2 * time.Second
)

// Watch knows whether Tract is in use. A nil Watch is the default: always in use.
type Watch struct {
	client redis.UniversalClient
	after  time.Duration
	now    func() time.Time

	mu         sync.Mutex
	marked     time.Time // when this process last wrote the mark
	inUseUntil time.Time
	checked    time.Time // when Redis last said there was no mark
}

// New returns a Watch that calls Tract idle when it was not used for the given time, or nil
// when that is zero.
func New(client redis.UniversalClient, after time.Duration) *Watch {
	if client == nil || after <= 0 {
		return nil
	}
	return &Watch{client: client, after: max(after, Shortest), now: time.Now}
}

// Touch says that Tract is being used now. Redis hears it a few times per period and not
// once per request.
func (w *Watch) Touch(ctx context.Context) {
	if w == nil {
		return
	}
	now := w.now()
	w.mu.Lock()
	if now.Sub(w.marked) < w.after/6 {
		w.mu.Unlock()
		return
	}
	w.marked, w.inUseUntil = now, now.Add(w.after)
	w.mu.Unlock()

	// The caller may hang up right after this, and the mark still has to be written.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if err := w.client.Set(ctx, key, 1, w.after).Err(); err != nil {
		logrus.WithError(err).Warn("idle: could not mark Tract as in use")
		w.mu.Lock()
		w.marked = time.Time{}
		w.mu.Unlock()
	}
}

// Asleep says that nobody uses Tract, so the database should not be asked for anything. When
// Redis does not answer it says no: work done late is worse than a database awake.
func (w *Watch) Asleep(ctx context.Context) bool {
	if w == nil {
		return false
	}
	now := w.now()
	w.mu.Lock()
	inUse, fresh := now.Before(w.inUseUntil), now.Sub(w.checked) < recheck
	w.mu.Unlock()
	if inUse || fresh {
		return !inUse
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	left, err := w.client.PTTL(ctx, key).Result()
	if err != nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if left > 0 {
		w.inUseUntil = now.Add(min(left, w.after))
		return false
	}
	w.checked = now
	return true
}

// Wait returns when Tract is in use. It returns false if stop is closed or ctx ends first.
func (w *Watch) Wait(ctx context.Context, stop <-chan struct{}) bool {
	for w.Asleep(ctx) {
		select {
		case <-ctx.Done():
			return false
		case <-stop:
			return false
		case <-time.After(recheck):
		}
	}
	return ctx.Err() == nil
}
