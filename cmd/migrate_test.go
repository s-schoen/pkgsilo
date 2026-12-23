package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
)

// openDatabase returns a connection to the database at dbURL, which is closed when the test ends.
func openDatabase(t *testing.T, dbURL string) *sqlx.DB {
	t.Helper()

	db, err := database.Open(t.Context(), database.Options{URL: dbURL, MaxConns: 1},
		noop.NewMeterProvider(), tracenoop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// migrate runs pkgsilo migrate with args, which must succeed, and returns what it printed to stdout.
func migrate(t *testing.T, args ...string) string {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := run(append([]string{"migrate"}, args...), strings.NewReader(""), &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())

	return stdout.String()
}

func TestRun_Migrate_Usage(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate"}, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 0, code)
	assert.Contains(t, stdout.String(), "pkgsilo migrate [command]")
	assert.Contains(t, stdout.String(), "Apply every pending migration")
	assert.Empty(t, stderr.String())
}

// TestRun_MigrateUp checks that migrate up migrates an empty database with DATABASE_URL alone, without the
// variables that only the server requires.
func TestRun_MigrateUp(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	for _, key := range []string{"STORAGE_DIR", "API_KEY_PEPPER", "SIGNING_KEY_SECRET", "ENV", "LOG_LEVEL"} {
		// Registers the restore, which os.Unsetenv alone wouldn't.
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
	t.Setenv("DATABASE_URL", dbURL)
	// A server would refuse to start with these.
	t.Setenv("TLS_CERT_FILE", "/does/not/exist")
	t.Setenv("TLS_KEY_FILE", "")

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "up"}, strings.NewReader(""), &stdout, &stderr)

	require.Equal(t, 0, code, stderr.String())
	assert.Empty(t, stdout.String())
	assert.Contains(t, stderr.String(), `"name":"create_identities"`)
	db := openDatabase(t, dbURL)
	var policies int
	require.NoError(t, db.GetContext(t.Context(), &policies, `SELECT count(*) FROM policies`))
	assert.Equal(t, 4, policies)
}

func TestRun_MigrateUp_LogLevel(t *testing.T) {
	t.Setenv("DATABASE_URL", databasetest.NewEmptyURL(t))
	t.Setenv("LOG_LEVEL", "error")

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "up"}, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr.String())
}

func TestRun_MigrateUp_WithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "up"}, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "DATABASE_URL")
	assert.Empty(t, stdout.String())
}

// TestRun_MigrateDown checks that the real migrations revert completely, so that they apply again.
func TestRun_MigrateDown(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	db := openDatabase(t, dbURL)
	tables := func() []string {
		t.Helper()
		var names []string
		require.NoError(t, db.SelectContext(t.Context(), &names,
			`SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename`))

		return names
	}

	migrate(t, "up")
	migrated := tables()
	require.Contains(t, migrated, "identities")

	assert.Empty(t, migrate(t, "down", "--to", "0"))
	assert.Equal(t, []string{"goose_db_version"}, tables())

	migrate(t, "up")
	assert.Equal(t, migrated, tables())
}

func TestRun_MigrateDown_UnknownVersion(t *testing.T) {
	t.Setenv("DATABASE_URL", databasetest.NewEmptyURL(t))

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "down", "--to", "1"}, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "this version of pkgsilo has no migration 1")
	assert.Empty(t, stdout.String())
}

func TestRun_MigrateStatus(t *testing.T) {
	t.Setenv("DATABASE_URL", databasetest.NewEmptyURL(t))
	migrate(t, "up")
	migrate(t, "down", "--to", "20261024201528")

	lines := strings.Split(strings.TrimSpace(migrate(t, "status")), "\n")

	require.Greater(t, len(lines), 2)
	assert.Equal(t, []string{"VERSION", "NAME", "APPLIED", "AT"}, strings.Fields(lines[0]))
	first := strings.Fields(lines[1])
	require.Len(t, first, 3)
	assert.Equal(t, []string{"20261024201528", "create_identities"}, first[:2])
	appliedAt, err := time.Parse(time.RFC3339, first[2])
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), appliedAt, time.Minute)
	assert.Equal(t, []string{"20261102185939", "create_groups", "pending"}, strings.Fields(lines[2]))
}

func TestRun_MigrateStatus_NewerDatabase(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")
	_, err := openDatabase(t, dbURL).ExecContext(t.Context(),
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (99990101000000, true)`)
	require.NoError(t, err)

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "status"}, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "the database is newer than this version of pkgsilo")
	assert.Empty(t, stdout.String())
}
