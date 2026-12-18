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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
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

// sessionEndTimeout limits the wait for PostgreSQL to end the session of a canceled run, which takes it a moment.
const sessionEndTimeout = 5 * time.Second

// ErrNewerDatabase is returned for a database with an applied migration that the Migrator doesn't have.
var ErrNewerDatabase = errors.New("the database is newer than this version of pkgsilo")

// ErrPending is returned by Migrator.CheckNonePending for a database with pending migrations.
var ErrPending = errors.New("the database has pending migrations")

// Migrator migrates a database. Create it with New.
type Migrator struct {
	db       *sqlx.DB
	provider *goose.Provider
	log      *slog.Logger
}

// Status is the state of one migration in a database.
type Status struct {
	Version int64
	// Name is the migration's name, such as create_groups.
	Name string
	// AppliedAt is when the migration was applied, in UTC, and zero while it's pending.
	AppliedAt time.Time
}

// appliedMigration is a migration that the version table records as applied.
type appliedMigration struct {
	Version   int64
	AppliedAt time.Time
}

// New returns a Migrator that migrates db with the goose SQL files at the root of fsys and logs to log.
func New(db *sqlx.DB, fsys fs.FS, log *slog.Logger) (*Migrator, error) {
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(lockPeriodSeconds, lockAttempts))
	if err != nil {
		return nil, fmt.Errorf("create session locker: %w", err)
	}

	m := &Migrator{db: db, log: log}
	m.provider, err = goose.NewProvider(goose.DialectPostgres, db.DB, fsys,
		goose.WithSessionLocker(&sessionLocker{SessionLocker: locker, check: m.checkNotNewer}),
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}

	return m, nil
}

// Up applies every pending migration, oldest first, each in a transaction of its own together with its version, and
// logs it. A migration that fails, or that the cancellation of ctx interrupts, leaves nothing behind, and those
// before it stay applied. Up returns from a cancellation once PostgreSQL has stopped the migration, so that the process
// may exit, or with an error that says so if that takes longer than 5 seconds.
//
// Up holds an advisory lock while it migrates, for which it waits up to 5 minutes, so that concurrent calls apply
// each migration once. It fails with ErrNewerDatabase on a newer database, and on a pending migration that is older
// than an applied one.
func (m *Migrator) Up(ctx context.Context) error {
	// goose ignores applied versions that it has no file for, and takes the lock, under which sessionLocker checks
	// again, only if there are pending migrations.
	if err := m.checkNotNewer(ctx, m.db); err != nil {
		return err
	}

	results, err := m.provider.Up(ctx)
	results = completed(results, err)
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

// Down reverts every applied migration that is newer than the version to, newest first, each in a transaction of its
// own together with its version, and logs it. The version is one of m's migrations, or 0 to revert all of them. A
// migration that fails to revert, or that the cancellation of ctx interrupts, stays applied, and those reverted before
// it stay reverted. Down returns from a cancellation like Up.
//
// Down holds the same lock as Up, and fails with ErrNewerDatabase on a newer database.
func (m *Migrator) Down(ctx context.Context, to int64) error {
	// Checked again under the lock, but a refusal needn't wait for it. It comes before the check of the version, which
	// may be one that only the newer pkgsilo has.
	if err := m.checkNotNewer(ctx, m.db); err != nil {
		return err
	}
	known := slices.ContainsFunc(m.provider.ListSources(), func(source *goose.Source) bool {
		return source.Version == to
	})
	if to != 0 && !known {
		return fmt.Errorf("this version of pkgsilo has no migration %d: "+
			"pass 0 or a version that `pkgsilo migrate status` lists", to)
	}

	results, err := m.provider.DownTo(ctx, to)
	results = completed(results, err)
	for _, result := range results {
		m.log.InfoContext(ctx, "reverted migration",
			"version", result.Source.Version, "name", migrationName(result.Source), "duration", result.Duration)
	}
	if err != nil {
		return fmt.Errorf("revert migrations: %w", err)
	}
	if len(results) == 0 {
		m.log.InfoContext(ctx, "no migrations to revert")
	}

	return nil
}

// Status returns the state of each of m's migrations, oldest first. It writes nothing to the database and doesn't wait
// for a running migration. It fails with ErrNewerDatabase on a newer database.
func (m *Migrator) Status(ctx context.Context) ([]Status, error) {
	applied, err := listApplied(ctx, m.db)
	if err != nil {
		return nil, err
	}
	if err := m.checkKnown(applied); err != nil {
		return nil, err
	}

	appliedAt := make(map[int64]time.Time, len(applied))
	for _, migration := range applied {
		appliedAt[migration.Version] = migration.AppliedAt
	}
	sources := m.provider.ListSources()
	statuses := make([]Status, 0, len(sources))
	for _, source := range sources {
		statuses = append(statuses, Status{
			Version: source.Version, Name: migrationName(source), AppliedAt: appliedAt[source.Version],
		})
	}

	return statuses, nil
}

// CheckNonePending returns an error that wraps ErrPending and names the pending migrations if there are any. Like Up,
// it fails with ErrNewerDatabase on a newer database, and on a pending migration that is older than an applied one,
// which Up can't apply. Like Status, it writes nothing to the database and doesn't wait for a running migration.
func (m *Migrator) CheckNonePending(ctx context.Context) error {
	statuses, err := m.Status(ctx)
	if err != nil {
		return err
	}

	var pending, outOfOrder []string
	for _, status := range statuses {
		if status.AppliedAt.IsZero() {
			pending = append(pending, fmt.Sprintf("%d_%s", status.Version, status.Name))
		} else {
			// Those pending so far are older than this applied one.
			outOfOrder = pending
		}
	}
	if len(outOfOrder) > 0 {
		return fmt.Errorf("pending migrations are older than an applied one (out-of-order), so they can't be applied: %s",
			strings.Join(outOfOrder, ", "))
	}
	if len(pending) > 0 {
		return fmt.Errorf("%w, which `pkgsilo migrate up` applies: %s", ErrPending, strings.Join(pending, ", "))
	}

	return nil
}

// checkNotNewer returns ErrNewerDatabase if the database of conn has an applied migration that m doesn't have. It
// writes nothing.
func (m *Migrator) checkNotNewer(ctx context.Context, conn goosedb.DBTxConn) error {
	applied, err := listApplied(ctx, conn)
	if err != nil {
		return err
	}

	return m.checkKnown(applied)
}

// checkKnown returns ErrNewerDatabase if m doesn't have one of the applied migrations.
func (m *Migrator) checkKnown(applied []appliedMigration) error {
	known := map[int64]bool{}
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

// listApplied returns the migrations that the database of conn records as applied, the last applied one first. Unlike
// goose's own methods, it doesn't create the version table if it's missing.
func listApplied(ctx context.Context, conn goosedb.DBTxConn) ([]appliedMigration, error) {
	var migrated bool
	err := conn.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", goose.DefaultTablename).Scan(&migrated)
	if err != nil {
		return nil, fmt.Errorf("check version table: %w", err)
	}
	if !migrated {
		return nil, nil
	}

	// goose records version 0 when it creates its table. Its timestamps have no time zone and are in that of the
	// session, which the cast takes into account.
	rows, err := conn.QueryContext(ctx, `
		SELECT version_id, tstamp::timestamptz
		FROM `+goose.DefaultTablename+`
		WHERE version_id > 0
		ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list applied migrations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var applied []appliedMigration
	for rows.Next() {
		var migration appliedMigration
		if err := rows.Scan(&migration.Version, &migration.AppliedAt); err != nil {
			return nil, fmt.Errorf("scan applied migration: %w", err)
		}
		applied = append(applied, migration)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list applied migrations: %w", err)
	}

	return applied, nil
}

// completed returns the migrations that a run of goose completed, given what it returned: if one failed, err holds
// those before it.
func completed(results []*goose.MigrationResult, err error) []*goose.MigrationResult {
	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		return partial.Applied
	}

	return results
}

// migrationName returns the name of the migration in source: create_groups for 20261102185939_create_groups.sql.
func migrationName(source *goose.Source) string {
	_, name, _ := strings.Cut(strings.TrimSuffix(path.Base(source.Path), ".sql"), "_")

	return name
}

// sessionLocker is a lock.SessionLocker that runs check once it holds the lock, since another process may have
// migrated the database while it waited, and that leaves no session behind that still holds the lock.
type sessionLocker struct {
	lock.SessionLocker

	check func(ctx context.Context, conn goosedb.DBTxConn) error
	// ended holds the channel of sessionEnded for each *sql.Conn with the lock. SessionUnlock couldn't get it anymore,
	// since a cancellation closes the connection.
	ended sync.Map
}

// SessionLock takes the lock on conn and runs the check, whose error releases the lock.
func (l *sessionLocker) SessionLock(ctx context.Context, conn *sql.Conn) error {
	ended, err := sessionEnded(conn)
	if err != nil {
		return err
	}
	if err := l.SessionLocker.SessionLock(ctx, conn); err != nil {
		return fmt.Errorf("wait for another migration to finish: %w", err)
	}
	l.ended.Store(conn, ended)

	if err := l.check(ctx, conn); err != nil {
		// Closing conn only returns it to the pool, which would keep the lock.
		return errors.Join(err, l.SessionUnlock(context.WithoutCancel(ctx), conn))
	}

	return nil
}

// SessionUnlock releases the lock of conn. That fails on a connection that a cancellation closed, whose session keeps
// the lock until PostgreSQL has stopped its query. pgx requests that in the background, which the process would cut
// off by exiting, so SessionUnlock waits for the session to end.
func (l *sessionLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	value, _ := l.ended.LoadAndDelete(conn)
	err := l.SessionLocker.SessionUnlock(ctx, conn)
	if err == nil {
		return nil
	}
	err = fmt.Errorf("release the migration lock: %w", err)

	ended, ok := value.(<-chan struct{})
	if !ok {
		return err
	}
	select {
	case <-ended:
		return err
	case <-time.After(sessionEndTimeout):
		return errors.Join(err, fmt.Errorf("the database didn't end the session within %s: "+
			"its last statement may still run, and blocks other migrations until it's done", sessionEndTimeout))
	}
}

// sessionEnded returns a channel that is closed once conn is closed and its session in PostgreSQL has ended, or pgx has
// given up on that.
func sessionEnded(conn *sql.Conn) (<-chan struct{}, error) {
	var ended <-chan struct{}
	err := conn.Raw(func(driverConn any) error {
		pgxConn, ok := driverConn.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("unsupported driver connection %T", driverConn)
		}
		ended = pgxConn.Conn().PgConn().CleanupDone()

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("get driver connection: %w", err)
	}

	return ended, nil
}
