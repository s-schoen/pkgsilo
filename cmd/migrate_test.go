package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
)

func TestRun_Migrate_Usage(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate"}, &stdout, &stderr)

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

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "up"}, &stdout, &stderr)

	require.Equal(t, 0, code, stderr.String())
	assert.Empty(t, stdout.String())
	assert.Contains(t, stderr.String(), `"name":"create_identities"`)
	db, err := database.Open(t.Context(), database.Options{URL: dbURL, MaxConns: 1},
		noop.NewMeterProvider(), tracenoop.NewTracerProvider())
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var policies int
	require.NoError(t, db.GetContext(t.Context(), &policies, `SELECT count(*) FROM policies`))
	assert.Equal(t, 3, policies)
}

func TestRun_MigrateUp_LogLevel(t *testing.T) {
	t.Setenv("DATABASE_URL", databasetest.NewEmptyURL(t))
	t.Setenv("LOG_LEVEL", "error")

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "up"}, &stdout, &stderr)

	assert.Equal(t, 0, code)
	assert.Empty(t, stderr.String())
}

func TestRun_MigrateUp_WithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "up"}, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "DATABASE_URL")
	assert.Empty(t, stdout.String())
}
