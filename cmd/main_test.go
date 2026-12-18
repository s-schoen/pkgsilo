package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/databasetest"
)

// setServerEnv configures the server by the environment to use the database at dbURL, and returns the address
// of its API.
func setServerEnv(t *testing.T, dbURL string) string {
	t.Helper()

	// A port that is free now, since the server doesn't tell which one it got for port 0.
	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())

	for key, value := range map[string]string{
		"DATABASE_URL":                       dbURL,
		"STORAGE_DIR":                        t.TempDir(),
		"API_KEY_PEPPER":                     "test-pepper-of-at-least-32-characters",
		"SIGNING_KEY_SECRET":                 "test-signing-key-secret-of-32-characters",
		"HTTP_ADDR":                          addr,
		"METRICS_ADDR":                       "",
		"OTEL_EXPORTER_OTLP_ENDPOINT":        "",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "",
	} {
		t.Setenv(key, value)
	}

	return addr
}

// requireServes starts the server, waits until it's healthy at addr, and stops it.
func requireServes(t *testing.T, addr string) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runServer(ctx) }()

	deadline := time.After(30 * time.Second)
	for !healthy(t, addr) {
		select {
		case err := <-done:
			require.FailNow(t, "the server stopped", "error: %v", err)
		case <-deadline:
			require.FailNow(t, "the server isn't healthy in time")
		case <-time.After(20 * time.Millisecond):
		}
	}

	cancel()
	require.NoError(t, <-done)
}

// healthy reports whether the server at addr answers its health check with 200.
func healthy(t *testing.T, addr string) bool {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/v1/health", nil)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = res.Body.Close() }()

	return res.StatusCode == http.StatusOK
}

// TestRunServer_MigrateOnStart checks that the server starts on an empty database, and again on the migrated one,
// whether it migrates or not.
func TestRunServer_MigrateOnStart(t *testing.T) {
	addr := setServerEnv(t, databasetest.NewEmptyURL(t))

	// Empty is the default, on.
	t.Setenv("MIGRATE_ON_START", "")
	requireServes(t, addr)
	requireServes(t, addr)

	t.Setenv("MIGRATE_ON_START", "false")
	requireServes(t, addr)
}

func TestRun_MigrateOnStartOff_Pending(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	setServerEnv(t, dbURL)
	t.Setenv("MIGRATE_ON_START", "false")

	var stdout, stderr bytes.Buffer
	code := run(nil, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "`pkgsilo migrate up`")
	assert.Contains(t, stderr.String(), "20261024201528_create_identities")
	var tables int
	require.NoError(t, openDatabase(t, dbURL).GetContext(t.Context(), &tables,
		`SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`))
	assert.Zero(t, tables, "the check writes nothing")
}

// TestRun_MigrateOnStart_Refusals checks that the server refuses a newer database and an out-of-order migration,
// whether it migrates or not.
func TestRun_MigrateOnStart_Refusals(t *testing.T) {
	tests := map[string]struct {
		change string
		want   string
	}{
		"newer database": {
			change: `INSERT INTO goose_db_version (version_id, is_applied) VALUES (99990101000000, true)`,
			want:   "the database is newer than this version of pkgsilo",
		},
		"out of order": {
			change: `DELETE FROM goose_db_version WHERE version_id = 20261102185939`,
			want:   "out-of-order",
		},
	}
	for name, tt := range tests {
		for _, migrateOnStart := range []string{"true", "false"} {
			t.Run(name+" "+migrateOnStart, func(t *testing.T) {
				dbURL := databasetest.NewEmptyURL(t)
				setServerEnv(t, dbURL)
				t.Setenv("MIGRATE_ON_START", migrateOnStart)
				migrate(t, "up")
				_, err := openDatabase(t, dbURL).ExecContext(t.Context(), tt.change)
				require.NoError(t, err)

				var stdout, stderr bytes.Buffer
				code := run(nil, &stdout, &stderr)

				assert.Equal(t, 1, code)
				assert.Contains(t, stderr.String(), tt.want)
			})
		}
	}
}
