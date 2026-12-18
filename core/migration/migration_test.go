package migration_test

import (
	"bytes"
	"context"
	"database/sql"
	"net"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3/lock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"golang.org/x/sync/errgroup"

	"pkgsilo/core/database"
	"pkgsilo/core/migration"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
)

const (
	createFirst  = "CREATE TABLE first (id int);"
	createSecond = "CREATE TABLE second (id int);"
	createThird  = "CREATE TABLE third (id int);"
)

// files returns migration files with the given up sections, by file name.
func files(ups map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, up := range ups {
		fsys[name] = &fstest.MapFile{Data: []byte("-- +goose Up\n" + up + "\n\n-- +goose Down\nSELECT 1;\n")}
	}

	return fsys
}

// open returns a connection to the database at dbURL with a pool of one connection, the fewest that a Migrator may
// get.
func open(t *testing.T, dbURL string) *sqlx.DB {
	t.Helper()

	db, err := database.Open(t.Context(), database.Options{URL: dbURL, MaxConns: 1},
		metricnoop.NewMeterProvider(), tracenoop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// openSlowCancel is like open, but the connection of a cancel request takes a while to establish, as on a slow network.
func openSlowCancel(t *testing.T, dbURL string) *sqlx.DB {
	t.Helper()

	cfg, err := pgx.ParseConfig(dbURL)
	require.NoError(t, err)
	dial := cfg.DialFunc
	var dials atomic.Int64
	cfg.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		// The first one is the pool's only connection.
		if dials.Add(1) > 1 {
			time.Sleep(300 * time.Millisecond)
		}

		return dial(ctx, network, addr)
	}
	db := sqlx.NewDb(stdlib.OpenDB(*cfg), "pgx")
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// up migrates db up with the files of the given up sections and returns the log entries.
func up(ctx context.Context, t *testing.T, db *sqlx.DB, ups map[string]string) ([]map[string]any, error) {
	t.Helper()

	log, buf := loggertest.NewJSON()
	m, err := migration.New(db, files(ups), log)
	require.NoError(t, err)
	err = m.Up(ctx)

	return loggertest.Entries(t, bytes.NewBuffer(buf.Bytes())), err
}

// versions returns the versions that db records as applied, in the order they were applied.
func versions(t *testing.T, db *sqlx.DB) []int64 {
	t.Helper()

	var applied []int64
	require.NoError(t, db.SelectContext(t.Context(), &applied,
		`SELECT version_id FROM goose_db_version WHERE version_id > 0 ORDER BY id`))

	return applied
}

// tableExists reports whether db has the table of the given name.
func tableExists(t *testing.T, db *sqlx.DB, name string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, db.GetContext(t.Context(), &exists, `SELECT to_regclass($1) IS NOT NULL`, name))

	return exists
}

// waitForQuery waits until the last query of another connection to db's database matches the LIKE pattern.
func waitForQuery(t *testing.T, db *sqlx.DB, pattern string) {
	t.Helper()

	require.Eventually(t, func() bool {
		var found bool
		err := db.GetContext(t.Context(), &found, `
			SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid() AND query LIKE $1)`, pattern)

		return err == nil && found
	}, 10*time.Second, 20*time.Millisecond)
}

func TestNew_NoMigrations(t *testing.T) {
	t.Parallel()

	_, err := migration.New(sqlx.NewDb(new(sql.DB), "pgx"), fstest.MapFS{}, loggertest.Discard())

	require.Error(t, err)
}

func TestMigrator_Up(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	ups := map[string]string{"1_create_first.sql": createFirst, "2_create_second.sql": createSecond}

	entries, err := up(t.Context(), t, db, ups)

	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2}, versions(t, db))
	assert.True(t, tableExists(t, db, "first"))
	assert.True(t, tableExists(t, db, "second"))
	require.Len(t, entries, 2)
	for i, name := range []string{"create_first", "create_second"} {
		assert.Equal(t, "INFO", entries[i]["level"])
		assert.Equal(t, "applied migration", entries[i]["msg"])
		assert.InDelta(t, i+1, entries[i]["version"], 0)
		assert.Equal(t, name, entries[i]["name"])
		assert.Contains(t, entries[i], "duration")
	}

	// A second run changes nothing.
	entries, err = up(t.Context(), t, db, ups)

	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2}, versions(t, db))
	require.Len(t, entries, 1)
	assert.Equal(t, "no pending migrations", entries[0]["msg"])
}

// TestMigrator_Up_Failure checks that a failing migration leaves neither its changes nor its version, keeps and logs
// those before it, and succeeds once it's fixed.
func TestMigrator_Up_Failure(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))

	entries, err := up(t.Context(), t, db, map[string]string{
		"1_create_first.sql":  createFirst,
		"2_create_second.sql": createSecond + "\nSELECT 1 / 0;",
	})

	require.ErrorContains(t, err, "division by zero")
	assert.Equal(t, []int64{1}, versions(t, db))
	assert.False(t, tableExists(t, db, "second"))
	require.Len(t, entries, 1)
	assert.Equal(t, "create_first", entries[0]["name"])

	_, err = up(t.Context(), t, db, map[string]string{
		"1_create_first.sql": createFirst, "2_create_second.sql": createSecond,
	})

	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2}, versions(t, db))
	assert.True(t, tableExists(t, db, "second"))
}

func TestMigrator_Up_Concurrent(t *testing.T) {
	t.Parallel()
	dbURL := databasetest.NewEmptyURL(t)
	// Slow enough that the runs overlap.
	ups := map[string]string{
		"1_create_first.sql": "SELECT pg_sleep(0.3);\n" + createFirst, "2_create_second.sql": createSecond,
	}

	var g errgroup.Group
	for range 2 {
		m, err := migration.New(open(t, dbURL), files(ups), loggertest.Discard())
		require.NoError(t, err)
		g.Go(func() error { return m.Up(t.Context()) })
	}

	require.NoError(t, g.Wait())
	assert.Equal(t, []int64{1, 2}, versions(t, open(t, dbURL)))
}

func TestMigrator_Up_NewerDatabase(t *testing.T) {
	t.Parallel()
	tests := map[string]map[string]string{
		"nothing pending": {"1_create_first.sql": createFirst, "2_create_second.sql": createSecond},
		"pending migration": {
			"1_create_first.sql": createFirst, "2_create_second.sql": createSecond, "4_create_fourth.sql": "SELECT 1;",
		},
	}
	for name, ups := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := open(t, databasetest.NewEmptyURL(t))
			_, err := up(t.Context(), t, db, map[string]string{
				"1_create_first.sql": createFirst, "2_create_second.sql": createSecond, "3_create_third.sql": createThird,
			})
			require.NoError(t, err)

			_, err = up(t.Context(), t, db, ups)

			require.ErrorIs(t, err, migration.ErrNewerDatabase)
			assert.Equal(t, []int64{1, 2, 3}, versions(t, db))
		})
	}
}

// TestMigrator_Up_NewerDatabaseMessage pins the error that tells the operator what to do.
func TestMigrator_Up_NewerDatabaseMessage(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	_, err := up(t.Context(), t, db, map[string]string{
		"1_create_first.sql": createFirst, "2_create_second.sql": createSecond, "3_create_third.sql": createThird,
	})
	require.NoError(t, err)

	_, err = up(t.Context(), t, db, map[string]string{"1_create_first.sql": createFirst})

	require.EqualError(t, err, "the database is newer than this version of pkgsilo, which doesn't have its migrations "+
		"3, 2: run `pkgsilo migrate down --to 1` with the newer version, or restore a backup")
}

// TestMigrator_Up_NewerOnceLocked checks that a run that waited for the lock refuses a database that became newer
// meanwhile, and releases the lock.
func TestMigrator_Up_NewerOnceLocked(t *testing.T) {
	t.Parallel()
	dbURL := databasetest.NewEmptyURL(t)
	// Its only connection, which holds the lock as another process that migrates would.
	other := open(t, dbURL)
	_, err := other.ExecContext(t.Context(), `SELECT pg_advisory_lock($1)`, lock.DefaultLockID)
	require.NoError(t, err)

	m, err := migration.New(open(t, dbURL), files(map[string]string{"1_create_first.sql": createFirst}),
		loggertest.Discard())
	require.NoError(t, err)
	var g errgroup.Group
	g.Go(func() error { return m.Up(t.Context()) })
	waitForQuery(t, other, "SELECT pg_try_advisory_lock%")
	_, err = other.ExecContext(t.Context(), `INSERT INTO goose_db_version (version_id, is_applied) VALUES (2, true)`)
	require.NoError(t, err)
	_, err = other.ExecContext(t.Context(), `SELECT pg_advisory_unlock($1)`, lock.DefaultLockID)
	require.NoError(t, err)

	require.ErrorIs(t, g.Wait(), migration.ErrNewerDatabase)
	assert.False(t, tableExists(t, other, "first"))
	var free bool
	require.NoError(t, other.GetContext(t.Context(), &free, `SELECT pg_try_advisory_lock($1)`, lock.DefaultLockID))
	assert.True(t, free)
}

func TestMigrator_Up_OutOfOrder(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	_, err := up(t.Context(), t, db, map[string]string{
		"1_create_first.sql": createFirst, "3_create_third.sql": createThird,
	})
	require.NoError(t, err)

	_, err = up(t.Context(), t, db, map[string]string{
		"1_create_first.sql": createFirst, "2_create_second.sql": createSecond, "3_create_third.sql": createThird,
	})

	require.ErrorContains(t, err, "out-of-order")
	assert.Equal(t, []int64{1, 3}, versions(t, db))
	assert.False(t, tableExists(t, db, "second"))
}

// TestMigrator_Up_Canceled checks that canceling the context rolls the running migration back, and that the next run
// succeeds.
func TestMigrator_Up_Canceled(t *testing.T) {
	t.Parallel()
	dbURL := databasetest.NewEmptyURL(t)
	observer := open(t, dbURL)
	m, err := migration.New(open(t, dbURL),
		files(map[string]string{"1_create_first.sql": createFirst + "\nSELECT pg_sleep(60);"}), loggertest.Discard())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	var g errgroup.Group
	g.Go(func() error { return m.Up(ctx) })
	waitForQuery(t, observer, "SELECT pg_sleep%")
	cancel()

	require.ErrorIs(t, g.Wait(), context.Canceled)
	assert.False(t, tableExists(t, observer, "first"))
	assert.Empty(t, versions(t, observer))

	_, err = up(t.Context(), t, observer, map[string]string{"1_create_first.sql": createFirst})
	require.NoError(t, err)
	assert.Equal(t, []int64{1}, versions(t, observer))
}

// TestMigrator_Canceled_ReleasesLock checks that a canceled run returns only once PostgreSQL has stopped the migration
// and released the lock: the process may exit right after, and what still runs then would block the next run.
func TestMigrator_Canceled_ReleasesLock(t *testing.T) {
	t.Parallel()
	const sleep = "SELECT pg_sleep(60);"
	tests := map[string]struct {
		file string
		run  func(ctx context.Context, m *migration.Migrator) error
	}{
		"up": {
			file: "-- +goose Up\n" + sleep + "\n",
			run:  func(ctx context.Context, m *migration.Migrator) error { return m.Up(ctx) },
		},
		"down": {
			file: "-- +goose Up\nSELECT 1;\n\n-- +goose Down\n" + sleep + "\n",
			run: func(ctx context.Context, m *migration.Migrator) error {
				if err := m.Up(ctx); err != nil {
					return err
				}

				return m.Down(ctx, 0)
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dbURL := databasetest.NewEmptyURL(t)
			observer := open(t, dbURL)
			m, _ := newMigrator(t, openSlowCancel(t, dbURL), fstest.MapFS{"1_sleep.sql": {Data: []byte(tt.file)}})

			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			var g errgroup.Group
			g.Go(func() error { return tt.run(ctx, m) })
			waitForQuery(t, observer, "SELECT pg_sleep%")
			cancel()

			require.ErrorIs(t, g.Wait(), context.Canceled)
			var free bool
			require.NoError(t, observer.GetContext(t.Context(), &free, `SELECT pg_try_advisory_lock($1)`, lock.DefaultLockID))
			assert.True(t, free)
		})
	}
}

// threeMigrations returns migrations that create the tables first, second and third, and drop them on the way down.
func threeMigrations() fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, table := range map[string]string{
		"1_create_first.sql": "first", "2_create_second.sql": "second", "3_create_third.sql": "third",
	} {
		fsys[name] = &fstest.MapFile{Data: []byte(
			"-- +goose Up\nCREATE TABLE " + table + " (id int);\n\n-- +goose Down\nDROP TABLE " + table + ";\n")}
	}

	return fsys
}

// newMigrator returns a migrator of db with the files in fsys, and the buffer that it logs to.
func newMigrator(t *testing.T, db *sqlx.DB, fsys fstest.MapFS) (*migration.Migrator, *bytes.Buffer) {
	t.Helper()

	log, buf := loggertest.NewJSON()
	m, err := migration.New(db, fsys, log)
	require.NoError(t, err)

	return m, buf
}

func TestMigrator_Down(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	m, buf := newMigrator(t, db, threeMigrations())
	require.NoError(t, m.Up(t.Context()))
	buf.Reset()

	require.NoError(t, m.Down(t.Context(), 1))

	assert.Equal(t, []int64{1}, versions(t, db))
	assert.True(t, tableExists(t, db, "first"))
	assert.False(t, tableExists(t, db, "second"))
	assert.False(t, tableExists(t, db, "third"))
	entries := loggertest.Entries(t, bytes.NewBuffer(buf.Bytes()))
	require.Len(t, entries, 2)
	for i, name := range []string{"create_third", "create_second"} {
		assert.Equal(t, "INFO", entries[i]["level"])
		assert.Equal(t, "reverted migration", entries[i]["msg"])
		assert.InDelta(t, 3-i, entries[i]["version"], 0)
		assert.Equal(t, name, entries[i]["name"])
		assert.Contains(t, entries[i], "duration")
	}

	// A second run changes nothing.
	buf.Reset()
	require.NoError(t, m.Down(t.Context(), 1))

	assert.Equal(t, []int64{1}, versions(t, db))
	entries = loggertest.Entries(t, bytes.NewBuffer(buf.Bytes()))
	require.Len(t, entries, 1)
	assert.Equal(t, "no migrations to revert", entries[0]["msg"])

	require.NoError(t, m.Down(t.Context(), 0))

	assert.Empty(t, versions(t, db))
	assert.False(t, tableExists(t, db, "first"))
}

// TestMigrator_Down_Failure checks that a migration that fails to revert stays applied, and that those before it are
// reverted and logged.
func TestMigrator_Down_Failure(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	fsys := threeMigrations()
	fsys["2_create_second.sql"].Data = append(fsys["2_create_second.sql"].Data, "SELECT 1 / 0;\n"...)
	m, buf := newMigrator(t, db, fsys)
	require.NoError(t, m.Up(t.Context()))
	buf.Reset()

	err := m.Down(t.Context(), 0)

	require.ErrorContains(t, err, "division by zero")
	assert.Equal(t, []int64{1, 2}, versions(t, db))
	assert.True(t, tableExists(t, db, "second"))
	assert.False(t, tableExists(t, db, "third"))
	entries := loggertest.Entries(t, bytes.NewBuffer(buf.Bytes()))
	require.Len(t, entries, 1)
	assert.Equal(t, "create_third", entries[0]["name"])
}

func TestMigrator_Down_UnknownVersion(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	m, _ := newMigrator(t, db, threeMigrations())
	require.NoError(t, m.Up(t.Context()))

	for _, to := range []int64{-1, 4} {
		require.ErrorContains(t, m.Down(t.Context(), to), "this version of pkgsilo has no migration")
	}

	assert.Equal(t, []int64{1, 2, 3}, versions(t, db))
}

func TestMigrator_NewerDatabase(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	newer, _ := newMigrator(t, db, threeMigrations())
	require.NoError(t, newer.Up(t.Context()))
	fsys := threeMigrations()
	delete(fsys, "3_create_third.sql")
	older, _ := newMigrator(t, db, fsys)

	// 3 is a version that only the newer pkgsilo has.
	for _, to := range []int64{0, 1, 3} {
		require.ErrorIs(t, older.Down(t.Context(), to), migration.ErrNewerDatabase)
	}
	_, err := older.Status(t.Context())
	require.ErrorIs(t, err, migration.ErrNewerDatabase)

	assert.Equal(t, []int64{1, 2, 3}, versions(t, db))
}

// TestMigrator_Down_WaitsForLock checks that Down takes the lock of Up.
func TestMigrator_Down_WaitsForLock(t *testing.T) {
	t.Parallel()
	dbURL := databasetest.NewEmptyURL(t)
	m, _ := newMigrator(t, open(t, dbURL), threeMigrations())
	require.NoError(t, m.Up(t.Context()))
	other := open(t, dbURL)
	_, err := other.ExecContext(t.Context(), `SELECT pg_advisory_lock($1)`, lock.DefaultLockID)
	require.NoError(t, err)

	var g errgroup.Group
	g.Go(func() error { return m.Down(t.Context(), 0) })
	waitForQuery(t, other, "SELECT pg_try_advisory_lock%")
	assert.Equal(t, []int64{1, 2, 3}, versions(t, other))
	_, err = other.ExecContext(t.Context(), `SELECT pg_advisory_unlock($1)`, lock.DefaultLockID)
	require.NoError(t, err)

	require.NoError(t, g.Wait())
	assert.Empty(t, versions(t, other))
}

func TestMigrator_Status(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	// goose stores local times of the session, so a zone other than UTC must not shift them. The pool's only
	// connection keeps the setting.
	_, err := db.ExecContext(t.Context(), `SET TIME ZONE 'Asia/Tokyo'`)
	require.NoError(t, err)
	m, _ := newMigrator(t, db, threeMigrations())
	assertStatus := func(applied int) {
		t.Helper()
		statuses, err := m.Status(t.Context())
		require.NoError(t, err)
		require.Len(t, statuses, 3)
		for i, name := range []string{"create_first", "create_second", "create_third"} {
			assert.Equal(t, int64(i+1), statuses[i].Version)
			assert.Equal(t, name, statuses[i].Name)
			if i < applied {
				assert.WithinDuration(t, time.Now(), statuses[i].AppliedAt, time.Minute)
				assert.Equal(t, time.UTC, statuses[i].AppliedAt.Location())
			} else {
				assert.Zero(t, statuses[i].AppliedAt)
			}
		}
	}

	assertStatus(0)
	assert.False(t, tableExists(t, db, "goose_db_version"), "the status writes nothing")

	require.NoError(t, m.Up(t.Context()))
	assertStatus(3)

	require.NoError(t, m.Down(t.Context(), 1))
	assertStatus(1)
}

func TestMigrator_CheckNonePending(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	m, _ := newMigrator(t, db, threeMigrations())

	err := m.CheckNonePending(t.Context())

	require.ErrorIs(t, err, migration.ErrPending)
	require.EqualError(t, err, "the database has pending migrations, which `pkgsilo migrate up` applies: "+
		"1_create_first, 2_create_second, 3_create_third")
	assert.False(t, tableExists(t, db, "goose_db_version"), "the check writes nothing")

	require.NoError(t, m.Up(t.Context()))
	require.NoError(t, m.CheckNonePending(t.Context()))

	require.NoError(t, m.Down(t.Context(), 2))
	err = m.CheckNonePending(t.Context())
	require.ErrorIs(t, err, migration.ErrPending)
	require.ErrorContains(t, err, ": 3_create_third")
}

func TestMigrator_CheckNonePending_NewerDatabase(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	newer, _ := newMigrator(t, db, threeMigrations())
	require.NoError(t, newer.Up(t.Context()))
	fsys := threeMigrations()
	delete(fsys, "3_create_third.sql")
	older, _ := newMigrator(t, db, fsys)

	require.ErrorIs(t, older.CheckNonePending(t.Context()), migration.ErrNewerDatabase)
}

// TestMigrator_CheckNonePending_OutOfOrder checks that the check doesn't recommend migrate up, which would fail.
func TestMigrator_CheckNonePending_OutOfOrder(t *testing.T) {
	t.Parallel()
	db := open(t, databasetest.NewEmptyURL(t))
	fsys := threeMigrations()
	delete(fsys, "2_create_second.sql")
	before, _ := newMigrator(t, db, fsys)
	require.NoError(t, before.Up(t.Context()))
	fsys = threeMigrations()
	fsys["4_create_fourth.sql"] = &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n")}
	m, _ := newMigrator(t, db, fsys)

	err := m.CheckNonePending(t.Context())

	require.ErrorContains(t, err, "out-of-order")
	require.ErrorContains(t, err, ": 2_create_second")
	require.NotErrorIs(t, err, migration.ErrPending)
	assert.NotContains(t, err.Error(), "4_create_fourth")
}
