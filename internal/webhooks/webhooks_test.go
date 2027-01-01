package webhooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const loja, outra = "acct_loja", "acct_outra"

// queued is one thing that was asked of the queue.
type queued struct {
	webhook, delivery string
	attempt           int
	in                time.Duration
}

// world is an account, somebody who listens, and a clock.
type world struct {
	*Service
	store    Store
	mu       sync.Mutex
	now      time.Time
	queue    []queued
	srv      *httptest.Server
	status   int
	received []*http.Request
	bodies   []string
}

func eachStore(t *testing.T, test func(t *testing.T, w *world)) {
	t.Run("memory", func(t *testing.T) { test(t, newWorld(t, &MemoryStore{})) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
		}
		db, err := sql.Open("postgres", dsn)
		require.NoError(t, err)
		clean := func() {
			_, err := db.Exec(`DELETE FROM tract.account_webhooks WHERE owner_id IN ($1, $2)`, loja, outra)
			require.NoError(t, err)
		}
		clean()
		t.Cleanup(func() { clean(); _ = db.Close() })
		test(t, newWorld(t, NewPostgresStore(db)))
	})
}

func newWorld(t *testing.T, store Store) *world {
	t.Helper()
	w := &world{store: store, now: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC), status: http.StatusNoContent}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.received, w.bodies = append(w.received, r), append(w.bodies, string(raw))
		rw.Header().Set("Location", "/elsewhere")
		rw.WriteHeader(w.status)
	}))
	t.Cleanup(w.srv.Close)
	w.Service = NewService(store, Config{AllowPrivate: true, Now: func() time.Time { return w.now },
		Enqueue: func(_ context.Context, webhook, delivery string, attempt int, in time.Duration) error {
			w.queue = append(w.queue, queued{webhook, delivery, attempt, in})
			return nil
		}})
	return w
}

func ptr[T any](v T) *T { return &v }

func (w *world) listen(t *testing.T, owner string, events ...string) (*Webhook, string) {
	t.Helper()
	hook, secret, err := w.Create(t.Context(), owner, Change{URL: ptr(w.srv.URL + "/tract"), Events: &events})
	require.NoError(t, err)
	return hook, secret
}

// work does everything that is in the queue now, passing the time each has to wait, and returns
// how many attempts it made.
func (w *world) work(t *testing.T) int {
	t.Helper()
	n := 0
	for len(w.queue) > 0 {
		next := w.queue[0]
		w.queue = w.queue[1:]
		w.now = w.now.Add(next.in)
		require.NoError(t, w.Attempt(t.Context(), next.webhook, next.delivery, next.attempt))
		n++
	}
	return n
}

func (w *world) only(t *testing.T, owner string, hook *Webhook) *Delivery {
	t.Helper()
	list, err := w.Deliveries(t.Context(), owner, hook.ID, "", "", 10)
	require.NoError(t, err)
	require.Len(t, list, 1)
	return list[0]
}

func TestAnEventArrivesSigned(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, secret := w.listen(t, loja, ReconciliationCompleted)
		assert.True(t, strings.HasPrefix(secret, "whsec_"))
		w.Announce(t.Context(), loja, ReconciliationCompleted, map[string]string{"reference": loja + ":1001", "source": "@" + loja + ":caixa"})
		w.Announce(t.Context(), loja, TransactionApplied, "nobody asked for this one")
		w.Announce(t.Context(), outra, ReconciliationCompleted, "somebody else's")
		require.Equal(t, 1, w.work(t))

		require.Len(t, w.received, 1)
		got, sent := w.received[0], w.bodies[0]
		var event struct {
			ID, Type  string
			Timestamp time.Time
			Data      map[string]string
		}
		require.NoError(t, json.Unmarshal([]byte(sent), &event))
		assert.Equal(t, ReconciliationCompleted, event.Type)
		assert.Equal(t, map[string]string{"reference": "1001", "source": "@caixa"}, event.Data, "names come as the account knows them")
		assert.Equal(t, event.ID, got.Header.Get("webhook-id"))
		signature, err := Sign(secret, event.ID, w.now, []byte(sent))
		require.NoError(t, err)
		assert.Equal(t, signature, got.Header.Get("webhook-signature"))

		d := w.only(t, loja, hook)
		assert.Equal(t, Delivered, d.Status)
		assert.Equal(t, http.StatusNoContent, d.Response)
		assert.Empty(t, d.Payload, "a list does not carry what was sent")
		one, err := w.Delivery(t.Context(), loja, hook.ID, d.ID)
		require.NoError(t, err)
		assert.Equal(t, sent, string(one.Payload), "to the byte")
	})
}

// The example of the specification, so that the libraries of others agree with us.
func TestSignatureOfTheSpecification(t *testing.T) {
	signature, err := Sign("whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw", "msg_p5jXN8AQM9LWM0D4loKWxJek", time.Unix(1614265330, 0), []byte(`{"test": 2432232314}`))
	require.NoError(t, err)
	assert.Equal(t, "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=", signature)
}

func TestWhatDoesNotArriveIsTriedAgain(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, _ := w.listen(t, loja, ReconciliationCompleted)
		w.status = http.StatusInternalServerError
		began := w.now
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		assert.Equal(t, len(pauses)+1, w.work(t))
		assert.Greater(t, w.now.Sub(began), 24*time.Hour)
		d := w.only(t, loja, hook)
		assert.Equal(t, Failed, d.Status)
		assert.Equal(t, 500, d.Response)
		assert.Equal(t, "status", d.Problem)
		assert.Nil(t, d.NextAt)
		for _, r := range w.received {
			assert.Equal(t, w.received[0].Header.Get("webhook-id"), r.Header.Get("webhook-id"), "it is the same event every time")
		}

		// Somebody fixes their side and asks for it again.
		w.status = http.StatusOK
		_, err := w.Resend(t.Context(), loja, hook.ID, d.ID)
		require.NoError(t, err)
		assert.Equal(t, 1, w.work(t))
		assert.Equal(t, Delivered, w.only(t, loja, hook).Status)
		now, err := w.Get(t.Context(), loja, hook.ID)
		require.NoError(t, err)
		assert.Nil(t, now.FailingSince)
	})
}

func TestARedirectIsNotFollowed(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, _ := w.listen(t, loja, ReconciliationCompleted)
		w.status = http.StatusFound
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		next := w.queue[0]
		require.NoError(t, w.Attempt(t.Context(), next.webhook, next.delivery, 0))
		assert.Len(t, w.received, 1)
		assert.Equal(t, "redirect", w.only(t, loja, hook).Problem)
	})
}

func TestAnAddressThatFailsForDaysIsTurnedOff(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, _ := w.listen(t, loja, ReconciliationCompleted)
		w.srv.Close()
		for range 5 {
			w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
			w.work(t)
		}
		now, err := w.Get(t.Context(), loja, hook.ID)
		require.NoError(t, err)
		assert.False(t, now.Active)
		require.NotNil(t, now.GaveUpAt)
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		assert.Empty(t, w.queue)
		_, err = w.SendTest(t.Context(), loja, hook.ID)
		assert.ErrorIs(t, err, ErrInvalid)

		now, err = w.Update(t.Context(), loja, hook.ID, Change{Active: ptr(true)})
		require.NoError(t, err)
		assert.Nil(t, now.GaveUpAt)
		assert.Nil(t, now.FailingSince)
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		assert.Len(t, w.queue, 1)
	})
}

// Two workers with the same job, or a job that comes twice, send once.
func TestOneAttemptIsMadeOnce(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		w.listen(t, loja, ReconciliationCompleted)
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		job := w.queue[0]
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := w.Attempt(t.Context(), job.webhook, job.delivery, job.attempt); err != nil {
					assert.ErrorIs(t, err, ErrBusy)
				}
			}()
		}
		wg.Wait()
		assert.Len(t, w.received, 1)
	})
}

// A batch for one address goes out in seconds, and a slow address holds one worker only.
func TestABatchDoesNotWaitAndASlowAddressWaitsAlone(t *testing.T) {
	w := newWorld(t, &MemoryStore{})
	w.listen(t, loja, TransactionApplied)
	for range 200 {
		w.Announce(t.Context(), loja, TransactionApplied, 1)
	}
	jobs := make(chan queued, len(w.queue))
	for _, job := range w.queue {
		jobs <- job
	}
	close(jobs)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				assert.NoError(t, w.Attempt(t.Context(), job.webhook, job.delivery, job.attempt))
			}
		}()
	}
	wg.Wait()
	assert.Len(t, w.received, 200)

	w.leave("lento", slow+time.Second)
	assert.True(t, w.enter(t.Context(), "lento"))
	began := time.Now()
	assert.False(t, w.enter(t.Context(), "lento"))
	assert.Less(t, time.Since(began), turnWait/2, "it does not stand there waiting")
}

func TestTurningOffStopsWhatWasOnItsWay(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, _ := w.listen(t, loja, ReconciliationCompleted)
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		_, err := w.Update(t.Context(), loja, hook.ID, Change{Active: ptr(false)})
		require.NoError(t, err)
		w.work(t)
		assert.Empty(t, w.received)
		d := w.only(t, loja, hook)
		assert.Equal(t, Failed, d.Status)
		assert.Equal(t, offProblem, d.Problem)
		_, err = w.Resend(t.Context(), loja, hook.ID, d.ID)
		assert.ErrorIs(t, err, ErrInvalid)
	})
}

func TestWhatTheQueueLostIsFound(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, _ := w.listen(t, loja, ReconciliationCompleted)
		w.Announce(t.Context(), loja, ReconciliationCompleted, 1)
		w.queue = nil
		require.NoError(t, w.Rescue(t.Context()))
		mine := func() (n int) {
			for _, q := range w.queue {
				if q.webhook == hook.ID {
					n++
				}
			}
			return n
		}
		assert.Zero(t, mine(), "it may still be on its way")
		w.now = w.now.Add(11 * time.Minute)
		require.NoError(t, w.Rescue(t.Context()))
		assert.Equal(t, 1, mine())
		w.work(t)
		assert.Equal(t, Delivered, w.only(t, loja, hook).Status)
		w.now = w.now.Add(Kept + time.Minute)
		require.NoError(t, w.Rescue(t.Context()))
		list, err := w.Deliveries(t.Context(), loja, hook.ID, "", "", 10)
		require.NoError(t, err)
		assert.Empty(t, list)
	})
}

func TestEachAccountHasItsOwn(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		hook, _ := w.listen(t, loja, ReconciliationCompleted)
		w.Announce(ctx, loja, ReconciliationCompleted, 1)
		d := w.only(t, loja, hook)
		list, err := w.List(ctx, outra)
		require.NoError(t, err)
		assert.Empty(t, list)
		for name, try := range map[string]func() error{
			"get":        func() error { _, err := w.Get(ctx, outra, hook.ID); return err },
			"update":     func() error { _, err := w.Update(ctx, outra, hook.ID, Change{Active: ptr(false)}); return err },
			"secret":     func() error { _, _, err := w.RenewSecret(ctx, outra, hook.ID); return err },
			"delete":     func() error { _, err := w.Delete(ctx, outra, hook.ID); return err },
			"test":       func() error { _, err := w.SendTest(ctx, outra, hook.ID); return err },
			"deliveries": func() error { _, err := w.Deliveries(ctx, outra, hook.ID, "", "", 10); return err },
			"delivery":   func() error { _, err := w.Delivery(ctx, outra, hook.ID, d.ID); return err },
			"resend":     func() error { _, err := w.Resend(ctx, outra, hook.ID, d.ID); return err },
		} {
			assert.ErrorIs(t, try(), ErrNotFound, name)
		}
		_, err = w.Delete(ctx, loja, hook.ID)
		require.NoError(t, err)
		w.work(t)
		assert.Empty(t, w.received)
	})
}

func TestWhatAnAddressMayBe(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		ctx, events := t.Context(), &[]string{ReconciliationClosed}
		public := NewService(w.store, Config{})
		for _, url := range []string{"", "erp", "http://erp.example.com/x", "https://localhost/x", "https://127.0.0.1/x", "https://10.0.0.8/x",
			"https://169.254.169.254/latest", "https://me:pw@erp.example.com/x", "ftp://erp.example.com", "https://erp.example.com/#x"} {
			_, _, err := public.Create(ctx, loja, Change{URL: &url, Events: events})
			assert.ErrorIs(t, err, ErrInvalid, url)
		}
		good := "https://erp.example.com/tract?loja=1"
		for name, change := range map[string]Change{"no events": {URL: &good, Events: &[]string{}}, "no such event": {URL: &good, Events: &[]string{"x"}},
			"no list": {URL: &good}, "two lines": {URL: &good, Events: events, Description: ptr("a\nb")}} {
			_, _, err := public.Create(ctx, loja, change)
			assert.ErrorIs(t, err, ErrInvalid, name)
		}
		for range MaxPerAccount {
			_, _, err := public.Create(ctx, loja, Change{URL: &good, Events: events})
			require.NoError(t, err)
		}
		_, _, err := public.Create(ctx, loja, Change{URL: &good, Events: events})
		assert.ErrorIs(t, err, ErrLimit)
		_, _, err = public.Create(ctx, outra, Change{URL: &good, Events: events})
		assert.NoError(t, err)
	})
}

func TestANewSecretSignsWhatComesNext(t *testing.T) {
	eachStore(t, func(t *testing.T, w *world) {
		hook, old := w.listen(t, loja, ReconciliationCompleted)
		_, secret, err := w.RenewSecret(t.Context(), loja, hook.ID)
		require.NoError(t, err)
		assert.NotEqual(t, old, secret)
		_, err = w.SendTest(t.Context(), loja, hook.ID)
		require.NoError(t, err)
		w.work(t)
		signature, err := Sign(secret, w.received[0].Header.Get("webhook-id"), w.now, []byte(w.bodies[0]))
		require.NoError(t, err)
		assert.Equal(t, signature, w.received[0].Header.Get("webhook-signature"))
	})
}

func TestNobodyIsToldByANilService(t *testing.T) {
	var s *Service
	s.Announce(t.Context(), loja, ReconciliationCompleted, 1)
	assert.False(t, s.Wanted(t.Context(), loja, ReconciliationCompleted))
}
