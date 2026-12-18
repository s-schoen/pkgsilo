// Package migration applies the SQL migrations of a database with goose. It's the only package that imports goose.
package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	goosedb "github.com/pressly/goose/v3/database"
	"github.com/pressly/goose/v3/lock"
)

// Waiting for another migration to finish: a try every lockPeriodSeconds, for 5 minutes.
const (
	lockPeriodSeconds = 1
	lockAttempts      = 5 * 60
)

// ErrNewerDatabase is returned for a database with an applied migration that the Migrator doesn't have.
var ErrNewerDatabase = errors.New("the database is newer than this version of pkgsilo")

// Migrator migrates a database. Create it with New.
type Migrator struct {
	db       *sqlx.DB
	provider *goose.Provider
	store    goosedb.Store
	log      *slog.Logger
}

// New returns a Migrator that migrates db with the goose SQL files at the root of fsys and logs to log.
func New(db *sqlx.DB, fsys fs.FS, log *slog.Logger) (*Migrator, error) {
	store, err := goosedb.NewStore(goosedb.DialectPostgres, goose.DefaultTablename)
	if err != nil {
		return nil, fmt.Errorf("create version store: %w", err)
	}
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(lockPeriodSeconds, lockAttempts))
	if err != nil {
		return nil, fmt.Errorf("create session locker: %w", err)
	}

	m := &Migrator{db: db, store: store, log: log}
	m.provider, err = goose.NewProvider(goose.DialectPostgres, db.DB, fsys,
		goose.WithSessionLocker(checkingLocker{SessionLocker: locker, check: m.checkNotNewer}),
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}

	return m, nil
}

// Up applies every pending migration, oldest first, each in a transaction of its own together with its version, and
// logs it. A migration that fails, or that the cancellation of ctx interrupts, leaves nothing behind, and those
// before it stay applied.
//
// Up holds an advisory lock while it migrates, for which it waits up to 5 minutes, so that concurrent calls apply
// each migration once. It fails with ErrNewerDatabase on a newer database, and on a pending migration that is older
// than an applied one.
func (m *Migrator) Up(ctx context.Context) error {
	// goose ignores applied versions that it has no file for, and takes the lock, under which checkingLocker checks
	// again, only if there are pending migrations.
	if err := m.checkNotNewer(ctx, m.db); err != nil {
		return err
	}

	results, err := m.provider.Up(ctx)
	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		results = partial.Applied
	}
	for _, result := range results {
		m.log.InfoContext(ctx, "applied migration",
			"version", result.Source.Version, "name", migrationName(result.Source), "duration", result.Duration)
	}
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if len(results) == 0 {
		m.log.InfoContext(ctx, "no pending migrations")
	}

	return nil
}

// checkNotNewer returns ErrNewerDatabase if the database of conn has an applied migration that m doesn't have. It
// writes nothing.
func (m *Migrator) checkNotNewer(ctx context.Context, conn goosedb.DBTxConn) error {
	var migrated bool
	err := conn.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", m.store.Tablename()).Scan(&migrated)
	if err != nil {
		return fmt.Errorf("check version table: %w", err)
	}
	if !migrated {
		return nil
	}

	applied, err := m.store.ListMigrations(ctx, conn)
	if err != nil {
		return fmt.Errorf("list applied migrations: %w", err)
	}

	// goose records version 0 when it creates its table.
	known := map[int64]bool{0: true}
	var newest int64
	for _, source := range m.provider.ListSources() {
		known[source.Version] = true
		newest = source.Version
	}
	var unknown []string
	for _, migration := range applied {
		if !known[migration.Version] {
			unknown = append(unknown, strconv.FormatInt(migration.Version, 10))
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("%w, which doesn't have its migrations %s: "+
			"run `pkgsilo migrate down --to %d` with the newer version, or restore a backup",
			ErrNewerDatabase, strings.Join(unknown, ", "), newest)
	}

	return nil
}

// migrationName returns the name of the migration in source: create_groups for 20261102185939_create_groups.sql.
func migrationName(source *goose.Source) string {
	_, name, _ := strings.Cut(strings.TrimSuffix(path.Base(source.Path), ".sql"), "_")

	return name
}

// checkingLocker is a lock.SessionLocker that runs check once it holds the lock, since another process may have
// migrated the database while it waited.
type checkingLocker struct {
	lock.SessionLocker

	check func(ctx context.Context, conn goosedb.DBTxConn) error
}

// SessionLock takes the lock on conn and runs the check, whose error releases the lock.
func (l checkingLocker) SessionLock(ctx context.Context, conn *sql.Conn) error {
	if err := l.SessionLocker.SessionLock(ctx, conn); err != nil {
		return fmt.Errorf("wait for another migration to finish: %w", err)
	}

	if err := l.check(ctx, conn); err != nil {
		// Closing conn only returns it to the pool, which would keep the lock.
		return errors.Join(err, l.SessionUnlock(context.WithoutCancel(ctx), conn))
	}

	return nil
}
