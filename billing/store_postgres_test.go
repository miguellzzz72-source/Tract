package billing

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

// testPostgresStore needs a migrated test database, and empties the accounts these tests use.
func testPostgresStore(t *testing.T) *PostgresStore {
	t.Helper()
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	clean := func() {
		for _, table := range []string{"billing_recurrences", "billing_subscriptions", "billing_profiles", "billing_usage"} {
			if _, err := db.Exec(`DELETE FROM tract.` + table + ` WHERE owner_id IN ('acct_a', 'acct_b', 'acct_never', 'acct_paid', 'acct_trial', 'acct_free')`); err != nil {
				t.Fatal(err)
			}
		}
	}
	clean()
	t.Cleanup(func() { clean(); _ = db.Close() })
	return NewPostgresStore(db)
}
