package main

import (
	"fmt"
	"io"
	"log/slog"
	"text/tabwriter"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/spf13/cobra"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/config"
	"pkgsilo/core/database"
	"pkgsilo/core/logger"
	"pkgsilo/core/migration"
	"pkgsilo/migrations"
)

// newMigrateCommand returns the command migrate, which prints its usage, with its subcommands.
func newMigrateCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Migrate the database",
		Long:  "Migrates the database at DATABASE_URL. Of the other environment variables, only ENV and LOG_LEVEL are read.",
		Args:  cobra.NoArgs,
		// Without it, cobra prints the usage for an unknown argument too, and succeeds.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newMigrateUpCommand(), newMigrateDownCommand(), newMigrateStatusCommand())

	return cmd
}

// newMigrateUpCommand returns the command migrate up, which applies every pending migration.
func newMigrateUpCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "up",
		Short: "Apply every pending migration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withMigrator(cmd, func(m *migration.Migrator) error {
				return m.Up(cmd.Context())
			})
		},
	}
}

// newMigrateDownCommand returns the command migrate down, which reverts the migrations newer than its flag --to. The
// flag is mandatory, since it's the only protection against reverting more than intended.
func newMigrateDownCommand() *cobra.Command {
	const toFlag = "to"
	var to int64
	cmd := &cobra.Command{
		Use:   "down --to <version>",
		Short: "Revert every migration newer than a version",
		Long: "Reverts every migration newer than the version, newest first, which deletes the data that they hold. " +
			"Stop every instance of pkgsilo and back up the database before.",
		Args:                  cobra.NoArgs,
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withMigrator(cmd, func(m *migration.Migrator) error {
				return m.Down(cmd.Context(), to)
			})
		},
	}
	cmd.Flags().Int64Var(&to, toFlag, 0, "the `version` to keep, as migrate status lists it, or 0 to revert everything")
	if err := cmd.MarkFlagRequired(toFlag); err != nil {
		panic(err) // Only for a flag that isn't defined.
	}

	return cmd
}

// newMigrateStatusCommand returns the command migrate status, which prints the state of every migration.
func newMigrateStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "List the migrations and when each was applied",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withMigrator(cmd, func(m *migration.Migrator) error {
				statuses, err := m.Status(cmd.Context())
				if err != nil {
					return fmt.Errorf("read migration status: %w", err)
				}

				return printStatuses(cmd.OutOrStdout(), statuses)
			})
		},
	}
}

// printStatuses writes statuses to w as a table.
func printStatuses(w io.Writer, statuses []migration.Status) error {
	// The writer keeps its first error, which Flush returns.
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(table, "VERSION\tNAME\tAPPLIED AT")
	for _, status := range statuses {
		appliedAt := "pending"
		if !status.AppliedAt.IsZero() {
			appliedAt = status.AppliedAt.Format(time.RFC3339)
		}
		_, _ = fmt.Fprintf(table, "%d\t%s\t%s\n", status.Version, status.Name, appliedAt)
	}
	if err := table.Flush(); err != nil {
		return fmt.Errorf("print migration status: %w", err)
	}

	return nil
}

// withMigrator calls fn with a migrator of pkgsilo's migrations, on the database that the environment configures,
// which logs to cmd's stderr.
func withMigrator(cmd *cobra.Command, fn func(m *migration.Migrator) error) error {
	return withDatabase(cmd, func(_ *sqlx.DB, m *migration.Migrator, _ *slog.Logger) error {
		return fn(m)
	})
}

// withMigratedDatabase calls fn with the database that the environment configures, and a logger to cmd's stderr. It
// fails without calling fn if migrations are pending or the database is newer than pkgsilo, and never migrates.
func withMigratedDatabase(cmd *cobra.Command, fn func(db *sqlx.DB, log *slog.Logger) error) error {
	return withDatabase(cmd, func(db *sqlx.DB, m *migration.Migrator, log *slog.Logger) error {
		if err := m.CheckNonePending(cmd.Context()); err != nil {
			return fmt.Errorf("check migrations: %w", err)
		}

		return fn(db, log)
	})
}

// withDatabase calls fn with the database that the environment configures and a migrator of pkgsilo's migrations on
// it, and the logger to cmd's stderr that both log to. Of the environment, it reads only config.Base.
func withDatabase(
	cmd *cobra.Command, fn func(db *sqlx.DB, m *migration.Migrator, log *slog.Logger) error,
) error {
	cfg, err := config.LoadBase()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	log := logger.New(cmd.ErrOrStderr(), logger.Options{Dev: cfg.IsDev(), Level: cfg.LogLevel})

	db, err := database.Open(cmd.Context(), database.Options{URL: cfg.DatabaseURL, MaxConns: 1},
		metricnoop.NewMeterProvider(), tracenoop.NewTracerProvider())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer closeLogged(log, "database", db.Close)

	m, err := migration.New(db, migrations.FS, log)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}

	return fn(db, m, log)
}
