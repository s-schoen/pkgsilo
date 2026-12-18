package migration_test

import (
	"bytes"
	"context"
	"database/sql"
	"testing"
	"testing/fstest"
	"time"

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
