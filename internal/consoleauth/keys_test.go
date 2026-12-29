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

// addKey stores an API key for the PostgreSQL store to find. The one in memory does not
// look.
func addKey(t *testing.T, store Store, id string) string {
	t.Helper()
	pg, ok := store.(*PostgresStore)
	if !ok {
		return id
	}
	_, err := pg.db.Exec(`
		INSERT INTO tract.api_keys (api_key_id, key, name, owner_id, scopes, expires_at)
		VALUES ($1, $1, 'k', 'default', '{}', NOW() + INTERVAL '1 hour')`, id)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pg.db.Exec(`DELETE FROM tract.api_keys WHERE api_key_id = $1`, id) })
	return id
}

func TestKeysGoWithTheirCreator(t *testing.T) {
	yes, viewer, owner, name, password := true, RoleViewer, RoleOwner, "Bia", "senha escolhida pelo dono"
	for _, tc := range []struct {
		name    string
		change  UserChange
		revoked bool
	}{
		{"deactivated", UserChange{Disabled: &yes}, true},
		{"demoted", UserChange{Role: &viewer}, true},
		{"password reset", UserChange{Password: &password}, true},
		{"renamed", UserChange{Name: &name, Role: &owner}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eachStore(t, func(t *testing.T, store Store) {
				svc, _, ana := bootstrapped(t, store)
				ctx := t.Context()
				bia, err := svc.CreateUser(ctx, DefaultOwner, NewUser{Email: "bia@empresa.com", Role: RoleOwner, Password: goodPassword})
				require.NoError(t, err)
				require.NoError(t, svc.OwnKey(ctx, bia, addKey(t, store, "api_key_t1")))
				require.NoError(t, svc.OwnKey(ctx, bia, addKey(t, store, "api_key_t2")))
				require.NoError(t, svc.OwnKey(ctx, ana, addKey(t, store, "api_key_t3")))
				addKey(t, store, "api_key_t4")

				got, err := svc.UpdateUser(ctx, DefaultOwner, bia.ID, tc.change)
				require.NoError(t, err)
				if !tc.revoked {
					assert.Empty(t, got.RevokedKeys)
					return
				}
				assert.ElementsMatch(t, []string{"api_key_t1", "api_key_t2"}, got.RevokedKeys)
				if pg, ok := store.(*PostgresStore); ok {
					var left int
					require.NoError(t, pg.db.QueryRow(`SELECT COUNT(*) FROM tract.api_keys
						WHERE api_key_id LIKE 'api_key_t_' AND NOT is_revoked AND revoked_at IS NULL`).Scan(&left))
					assert.Equal(t, 2, left)
				}
				again, err := svc.UpdateUser(ctx, DefaultOwner, bia.ID, tc.change)
				require.NoError(t, err)
				assert.Empty(t, again.RevokedKeys, "each key is revoked once")

				// Whoever still holds the old session's user cannot own another key.
				assert.ErrorIs(t, svc.OwnKey(ctx, bia, addKey(t, store, "api_key_t5")), ErrNoSession)
			})
		})
	}
}

func TestOwnPasswordChangeKeepsKeys(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, ana := bootstrapped(t, store)
		require.NoError(t, svc.OwnKey(t.Context(), ana, addKey(t, store, "api_key_t1")))
		require.NoError(t, svc.ChangePassword(t.Context(), ana, goodPassword, "outra senha bem longa"))
		reset := "senha escolhida pelo dono"
		got, err := svc.UpdateUser(t.Context(), DefaultOwner, ana.ID, UserChange{Password: &reset})
		require.NoError(t, err)
		assert.Equal(t, []string{"api_key_t1"}, got.RevokedKeys, "it was still valid until the reset")
	})
}

// TestPostgresKeyWaitsForADeactivation holds a deactivation open before its commit. A key
// that did not wait would be missed by it and stay valid.
func TestPostgresKeyWaitsForADeactivation(t *testing.T) {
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
	_, _, ana := bootstrapped(t, store)
	addKey(t, store, "api_key_t1")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `UPDATE tract.console_users SET disabled_at = NOW() WHERE user_id = $1`, ana.ID)
	require.NoError(t, err)
	owned := make(chan error, 1)
	go func() { owned <- store.OwnKey(ctx, ana, "api_key_t1") }()
	select {
	case err := <-owned:
		t.Fatalf("the key did not wait: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, tx.Commit())
	assert.ErrorIs(t, <-owned, ErrNoSession)
}
