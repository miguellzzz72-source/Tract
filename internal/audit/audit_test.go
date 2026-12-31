package audit

import (
	"crypto/rand"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStores(t *testing.T) {
	t.Run("memory", func(t *testing.T) { testStore(t, &MemoryStore{}) })
	t.Run("postgres", func(t *testing.T) {
		db := testDB(t)
		testStore(t, NewPostgresStore(db))
		for _, change := range []string{`UPDATE tract.audit_events SET actor_name = 'x'`, `DELETE FROM tract.audit_events`, `TRUNCATE tract.audit_events`} {
			_, err := db.Exec(change)
			assert.ErrorContains(t, err, "cannot be changed or removed", change)
		}
	})
}

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// testStore uses accounts of its own, because nothing it writes can be removed.
func testStore(t *testing.T, store Store) {
	ctx, mine, day := t.Context(), "acct_"+rand.Text(), time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	for i, action := range []string{"user.created", "username.x", "key.created", "user.changed"} {
		require.NoError(t, store.Record(ctx, Event{OwnerID: mine, At: day.AddDate(0, 0, i), Action: action,
			Actor: Actor{Kind: Person, ID: "usr_1", Name: "Ana"}, TargetID: "t", TargetName: "João %_", Details: map[string]string{"role": "viewer"}, ClientIP: "10.0.0.1"}))
	}
	require.NoError(t, store.Record(ctx, Event{OwnerID: "acct_" + rand.Text(), At: day, Action: "user.created", Actor: Actor{Kind: MasterKey}}))

	list := func(q Query) (out []string) {
		q.OwnerID = mine
		if q.Limit == 0 {
			q.Limit = 10
		}
		events, err := store.Events(ctx, q)
		require.NoError(t, err)
		for _, e := range events {
			out = append(out, e.Action)
		}
		return out
	}
	assert.Equal(t, []string{"user.changed", "key.created", "username.x", "user.created"}, list(Query{}))
	assert.Equal(t, []string{"user.changed", "user.created"}, list(Query{Actions: []string{"user."}}))
	assert.Equal(t, []string{"user.changed", "key.created", "user.created"}, list(Query{Actions: []string{"user.", "key."}}))
	assert.Equal(t, []string{"key.created", "username.x"}, list(Query{From: day.AddDate(0, 0, 1), To: day.AddDate(0, 0, 3)}))
	assert.Empty(t, list(Query{Actions: []string{"%"}}), "a filter is text, not a pattern")
	assert.Len(t, list(Query{Limit: 2}), 2)

	all, err := store.Events(ctx, Query{OwnerID: mine, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []string{"username.x", "user.created"}, list(Query{Before: all[1].ID}))
	first := all[3]
	assert.True(t, first.At.Equal(day))
	assert.Equal(t, Actor{Kind: Person, ID: "usr_1", Name: "Ana"}, first.Actor)
	assert.Equal(t, "João %_", first.TargetName)
	assert.Equal(t, map[string]string{"role": "viewer"}, first.Details)
	assert.Equal(t, "10.0.0.1", first.ClientIP)
}
