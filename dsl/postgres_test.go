package dsl

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestPostgresLedgerStartsReadOnlyRepeatableRead(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TRACT_TEST_POSTGRES_DSN to verify the PostgreSQL snapshot")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	snapshot, err := NewPostgresLedger(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = snapshot.Close() }()

	var readOnly, isolation string
	err = snapshot.tx.QueryRowContext(ctx, `
		SELECT current_setting('transaction_read_only'), current_setting('transaction_isolation')
	`).Scan(&readOnly, &isolation)
	if err != nil {
		t.Fatal(err)
	}
	if readOnly != "on" || isolation != "repeatable read" {
		t.Fatalf("expected read-only repeatable read, got read_only=%s, isolation=%s", readOnly, isolation)
	}
}
