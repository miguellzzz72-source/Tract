package consoleauth

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresFirstUserWaitsForAnother holds one bootstrap open between its insert and
// its commit. The second one cannot see that row, so only waiting tells it to refuse.
func TestPostgresFirstUserWaitsForAnother(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	clean := func() {
		_, err := db.Exec(`DELETE FROM tract.console_users`)
		require.NoError(t, err)
	}
	clean()
	t.Cleanup(func() { clean(); _ = db.Close() })

	store := NewPostgresStore(db)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	user := func(id string) *User {
		return &User{ID: id, Email: id + "@empresa.com", Role: RoleOwner, OwnerID: DefaultOwner, PasswordHash: "h", CreatedAt: time.Now()}
	}

	inserted, release, first := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		first <- store.serialized(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, insertUser, insertArgs(user("usr_1"))...)
			close(inserted)
			<-release
			return err
		})
	}()
	<-inserted
	second := make(chan error, 1)
	go func() { second <- store.CreateFirstUser(ctx, user("usr_2")) }()
	select {
	case err := <-second:
		t.Errorf("the second bootstrap did not wait: %v", err)
		second <- err
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	assert.NoError(t, <-first)
	assert.ErrorIs(t, <-second, ErrAlreadySetUp)
}
