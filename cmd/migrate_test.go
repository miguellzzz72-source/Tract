package main

import (
	"database/sql"
	"testing"

	"github.com/miguellzzz72-source/tract/config"
	migrate "github.com/rubenv/sql-migrate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunMigrations_UpAndDown(t *testing.T) {
	dsn := createScratchDatabase(t)
	config.MockConfig(&config.Configuration{
		DataSource: config.DataSourceConfig{Dns: dsn},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
	})

	// Up: a fresh database must receive every embedded migration.
	applied, err := runMigrations(migrate.Up, 0)
	require.NoError(t, err)
	assert.Greater(t, applied, 0, "a fresh database must apply at least one migration")

	// The core schema must genuinely exist afterwards.
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	var tableCount int
	require.NoError(t, db.QueryRow(
		`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'tract'`,
	).Scan(&tableCount))
	assert.Greater(t, tableCount, 5, "migrate up must create the tract schema tables")

	// Up again: idempotent, nothing new to apply.
	applied, err = runMigrations(migrate.Up, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, applied, "re-running migrate up must apply nothing")

	// Down: rollbacks must execute against the same schema.
	rolledBack, err := runMigrations(migrate.Down, 0)
	require.NoError(t, err)
	assert.Greater(t, rolledBack, 0, "migrate down must roll back at least one migration")
}

// TestMigrateDown_KeepsTheRest: a plain `migrate down` used to erase the whole database.
func TestMigrateDown_KeepsTheRest(t *testing.T) {
	dsn := createScratchDatabase(t)
	config.MockConfig(&config.Configuration{
		DataSource: config.DataSourceConfig{Dns: dsn},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
	})
	total, err := runMigrations(migrate.Up, 0)
	require.NoError(t, err)
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	applied := func() (n int) {
		t.Helper()
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM tract.gorp_migrations`).Scan(&n))
		return n
	}
	down := func(args ...string) error {
		cmd := migrateDownCommands()
		cmd.SetArgs(args)
		return cmd.Execute()
	}

	require.NoError(t, down())
	assert.Equal(t, total-1, applied())
	require.NoError(t, down("--steps", "2"))
	assert.Equal(t, total-3, applied())
	require.ErrorIs(t, down("--steps", "0"), errNothingToRollBack)
	require.Error(t, down("--steps", "2", "--all"))
	assert.Equal(t, total-3, applied())

	// What was rolled back comes again.
	n, err := runMigrations(migrate.Up, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, n)

	require.NoError(t, down("--all"))
	assert.Equal(t, 0, applied())
}

// TestMigrateUp_OlderVersionStarts: going back to an older version must work, and must
// not be able to roll back what lies under the newer migrations.
func TestMigrateUp_OlderVersionStarts(t *testing.T) {
	dsn := createScratchDatabase(t)
	config.MockConfig(&config.Configuration{
		DataSource: config.DataSourceConfig{Dns: dsn},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
	})
	total, err := runMigrations(migrate.Up, 0)
	require.NoError(t, err)
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec(`INSERT INTO tract.gorp_migrations (id, applied_at) VALUES ('9999999999.sql', now())`)
	require.NoError(t, err)

	n, err := runMigrations(migrate.Up, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	_, err = runMigrations(migrate.Down, 1)
	require.Error(t, err)
	var left int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM tract.gorp_migrations`).Scan(&left))
	assert.Equal(t, total+1, left)
}

func TestRunMigrations_BadDSNFailsFast(t *testing.T) {
	config.MockConfig(&config.Configuration{
		DataSource: config.DataSourceConfig{Dns: "postgres://%zz-invalid-dsn"},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
	})

	_, err := runMigrations(migrate.Up, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error connecting to database")
}

func TestMigrateCommands_Wiring(t *testing.T) {
	cmd := migrateCommands(&tractInstance{})
	subcommands := make(map[string]bool)
	for _, sub := range cmd.Commands() {
		subcommands[sub.Use] = true
	}
	assert.True(t, subcommands["up"], "migrate must expose the up subcommand")
	assert.True(t, subcommands["down"], "migrate must expose the down subcommand")
}

func TestMigrateUpCommand_RunsViaCobra(t *testing.T) {
	dsn := createScratchDatabase(t)
	config.MockConfig(&config.Configuration{
		DataSource: config.DataSourceConfig{Dns: dsn},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
	})

	// Execute the actual cobra command (bypassing root preRun, which needs a
	// tract.json file) and verify it migrated the scratch database.
	upCmd := migrateUpCommands()
	require.NoError(t, upCmd.RunE(upCmd, nil))

	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	var exists bool
	require.NoError(t, db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'tract' AND table_name = 'gorp_migrations')`,
	).Scan(&exists))
	assert.True(t, exists, "the cobra up command must record applied migrations")
}

func TestMigrateUpCommand_ReturnsErrorOnFailure(t *testing.T) {
	// A migration failure must surface as an error so the CLI exits non-zero
	// (compose/k8s chain `migrate up && tract start`).
	config.MockConfig(&config.Configuration{
		DataSource: config.DataSourceConfig{Dns: "postgres://invalid:invalid@127.0.0.1:1/nope?sslmode=disable&connect_timeout=2"},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
	})

	upCmd := migrateUpCommands()
	require.Error(t, upCmd.RunE(upCmd, nil), "migrate up must return an error when migrations fail")
}
