/*
Package main provides the CLI commands for managing database migrations in the Tract application.
This includes commands for applying and rolling back migrations.
*/

package main

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	migrate "github.com/rubenv/sql-migrate"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// migrateCommands creates the root command for migration-related operations.
func migrateCommands(_ *tractInstance) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "start tract migration",
	}

	// Add subcommands for migrating up and down.
	cmd.AddCommand(migrateUpCommands())
	cmd.AddCommand(migrateDownCommands())

	return cmd
}

// runMigrations fetches the configuration, connects to the database, and
// applies (or rolls back) the embedded SQL migrations in the "tract" schema.
// steps bounds how many; zero means no limit. It returns the number of migrations applied.
func runMigrations(direction migrate.MigrationDirection, steps int) (int, error) {
	// Define the source of the migrations.
	migrations := migrate.EmbedFileSystemMigrationSource{
		FileSystem: tract.SQLFiles,
		Root:       "sql",
	}

	// Fetch the configuration.
	cnf, err := config.Fetch()
	if err != nil {
		return 0, fmt.Errorf("error fetching config: %w", err)
	}

	// Connect to the database.
	db, err := database.ConnectDB(cnf.DataSource)
	if err != nil {
		return 0, fmt.Errorf("error connecting to database: %w", err)
	}
	defer func() { _ = db.Close() }()

	// Going back to an older version leaves migrations it does not know in the database.
	// They only add, so the older one can start; refusing would make going back impossible.
	// Rolling back still refuses: undoing an older migration under a newer one is not safe.
	set := migrate.MigrationSet{SchemaName: "tract", IgnoreUnknown: direction == migrate.Up}
	if direction == migrate.Up {
		warnNewerDatabase(set, db, migrations)
	}
	return set.ExecMax(db, "postgres", migrations, direction, steps)
}

// warnNewerDatabase says when the database was last used by a newer version.
func warnNewerDatabase(set migrate.MigrationSet, db *sql.DB, source migrate.MigrationSource) {
	known, err := source.FindMigrations()
	if err != nil {
		return // The run that follows reports it.
	}
	applied, err := set.GetMigrationRecords(db, "postgres")
	if err != nil {
		return
	}
	ids := make(map[string]bool, len(known))
	for _, m := range known {
		ids[m.Id] = true
	}
	newer := 0
	for _, record := range applied {
		if !ids[record.Id] {
			newer++
		}
	}
	if newer > 0 {
		logrus.Warnf("the database has %d migration(s) of a newer version of Tract; they stay as they are", newer)
	}
}

// migrateUpCommands creates the command for applying migrations.
func migrateUpCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "up",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := runMigrations(migrate.Up, 0)
			if err != nil {
				return fmt.Errorf("error migrating up: %w", err)
			}
			logrus.Infof("Applied %d migrations!\n", n)
			return nil
		},
	}

	return cmd
}

// errNothingToRollBack keeps `--steps 0` from meaning everything.
var errNothingToRollBack = errors.New("--steps must be 1 or more; to erase every table use --all")

// migrateDownCommands creates the command for rolling back migrations.
func migrateDownCommands() *cobra.Command {
	var (
		steps int
		all   bool
	)
	cmd := &cobra.Command{
		Use:           "down",
		Short:         "roll back the last migration",
		Long:          "Rolls back the last migration, or the last --steps. The data in what it removes is lost, so copy the database first.",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if steps < 1 {
				return errNothingToRollBack
			}
			limit := steps
			if all {
				limit = 0
			}
			n, err := runMigrations(migrate.Down, limit)
			if err != nil {
				return fmt.Errorf("error migrating down: %w", err)
			}
			logrus.Infof("Rolled back %d migrations!\n", n)
			return nil
		},
	}
	cmd.Flags().IntVar(&steps, "steps", 1, "how many migrations to roll back")
	cmd.Flags().BoolVar(&all, "all", false, "roll back every migration, erasing all tables and data")
	cmd.MarkFlagsMutuallyExclusive("steps", "all")

	return cmd
}
