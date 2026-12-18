package main

import (
	"fmt"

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
	cmd.AddCommand(newMigrateUpCommand())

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

// withMigrator calls fn with a migrator of pkgsilo's migrations, on the database that the environment configures,
// which logs to cmd's stderr.
func withMigrator(cmd *cobra.Command, fn func(m *migration.Migrator) error) error {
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

	return fn(m)
}
