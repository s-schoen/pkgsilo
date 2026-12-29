package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/config"
	"pkgsilo/test/databasetest"
)

// setServerEnv configures the server by the environment to use the database at dbURL. Its API listens on a free port,
// which testServer.addr returns.
func setServerEnv(t *testing.T, dbURL string) {
	t.Helper()

	for key, value := range map[string]string{
		"ENV":                                "",
		"LOG_LEVEL":                          "",
		"DATABASE_URL":                       dbURL,
		"STORAGE_DIR":                        t.TempDir(),
		"API_KEY_PEPPER":                     "test-pepper-of-at-least-32-characters",
		"SIGNING_KEY_SECRET":                 "test-signing-key-secret-of-32-characters",
		"HTTP_ADDR":                          "127.0.0.1:0",
		"TLS_CERT_FILE":                      "",
		"TLS_KEY_FILE":                       "",
		"HSTS_MAX_AGE":                       "",
		"METRICS_ADDR":                       "",
		"OTEL_EXPORTER_OTLP_ENDPOINT":        "",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "",
	} {
		t.Setenv(key, value)
	}
}

// requireServes starts the server, checks that it's healthy, stops it, and returns its log.
func requireServes(t *testing.T) string {
	t.Helper()

	return whileServing(t, func(s *testServer) { s.requireHealthy(t) })
}

// whileServing starts the server, calls check, stops the server, and returns its log.
func whileServing(t *testing.T, check func(s *testServer)) string {
	t.Helper()

	s := startServer(t)
	check(s)

	return s.stop(t)
}

// testServer is a server that startServer started.
type testServer struct {
	cancel context.CancelFunc
	// done gets the error of the server once it has stopped.
	done chan error
	log  *logBuffer
}

// logBuffer is a buffer that the server writes its log to while a test reads it.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// startServer starts the server, configured by the environment, which may change once startServer returns. The server
// stops at the end of the test at the latest.
func startServer(t *testing.T) *testServer {
	t.Helper()

	cfg, err := config.Load()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	s := &testServer{cancel: cancel, done: make(chan error, 1), log: new(logBuffer)}
	go func() { s.done <- runServer(ctx, cfg, io.MultiWriter(os.Stderr, s.log)) }()

	return s
}

// addr waits until the listener of that name, api or metrics, accepts connections, and returns its address, which
// the server logs.
func (s *testServer) addr(t *testing.T, listener string) string {
	t.Helper()

	deadline := time.After(30 * time.Second)
	for {
		if addr := s.loggedAddr(t, listener); addr != "" {
			return addr
		}
		select {
		case err := <-s.done:
			require.FailNow(t, "the server stopped", "error: %v", err)
		case <-deadline:
			require.FailNow(t, "the server doesn't listen in time", listener)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// loggedAddr returns the address that the log names for the listener, empty if it doesn't yet.
func (s *testServer) loggedAddr(t *testing.T, listener string) string {
	t.Helper()

	for line := range strings.Lines(s.log.String()) {
		var entry struct {
			Msg    string `json:"msg"`
			Server string `json:"server"`
			Addr   string `json:"addr"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		if entry.Msg == "server started" && entry.Server == listener {
			return entry.Addr
		}
	}

	return ""
}

// requireHealthy checks that the server, which serves HTTP, answers the health check with 200.
func (s *testServer) requireHealthy(t *testing.T) {
	t.Helper()

	res := get(t, http.DefaultClient, "http://"+s.addr(t, "api")+"/api/v1/health")
	require.Equal(t, http.StatusOK, res.status)
}

// stop stops the server, which must not fail, and returns its log.
func (s *testServer) stop(t *testing.T) string {
	t.Helper()

	s.cancel()
	require.NoError(t, <-s.done)

	return s.log.String()
}

// TestRunServer_MigrateOnStart checks that the server starts on an empty database, and again on the migrated one,
// whether it migrates or not.
func TestRunServer_MigrateOnStart(t *testing.T) {
	setServerEnv(t, databasetest.NewEmptyURL(t))

	// Empty is the default, on.
	t.Setenv("MIGRATE_ON_START", "")
	requireServes(t)
	requireServes(t)

	t.Setenv("MIGRATE_ON_START", "false")
	requireServes(t)
}

// TestRunServer_WarnsWithoutIdentities checks that every start without identities logs how to create an administrator,
// and creates nothing itself, and that a start with an identity doesn't.
func TestRunServer_WarnsWithoutIdentities(t *testing.T) {
	const command = "`pkgsilo identity create <username> --admin`"
	dbURL := databasetest.NewEmptyURL(t)
	setServerEnv(t, dbURL)
	t.Setenv("MIGRATE_ON_START", "true")

	assert.Equal(t, 1, strings.Count(requireServes(t), command))
	assert.Equal(t, 1, strings.Count(requireServes(t), command))
	for _, table := range []string{"identities", "groups", "api_keys"} {
		assert.Zero(t, count(t, dbURL, "SELECT count(*) FROM "+table), table)
	}

	code, _, stderr := runIdentity(t, strings.NewReader(testPassword), "create", "ada", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, requireServes(t), command)
}

// TestRunServer_ConcurrentFirstStarts checks that two servers that start at once on an empty database, which both
// migrate, both come up.
func TestRunServer_ConcurrentFirstStarts(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("MIGRATE_ON_START", "true")

	setServerEnv(t, dbURL)
	first := startServer(t)
	second := startServer(t)

	first.requireHealthy(t)
	second.requireHealthy(t)
	first.stop(t)
	second.stop(t)
}

func TestRun_MigrateOnStartOff_Pending(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	setServerEnv(t, dbURL)
	t.Setenv("MIGRATE_ON_START", "false")

	var stdout, stderr bytes.Buffer
	code := run(nil, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "`pkgsilo migrate up`")
	assert.Contains(t, stderr.String(), "20261024201528_create_identities")
	assert.Zero(t, countTables(t, dbURL), "the check writes nothing")
}

// countTables returns the number of tables in the database at dbURL.
func countTables(t *testing.T, dbURL string) int {
	t.Helper()

	var tables int
	require.NoError(t, openDatabase(t, dbURL).GetContext(t.Context(), &tables,
		`SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`))

	return tables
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
				code := run(nil, strings.NewReader(""), &stdout, &stderr)

				assert.Equal(t, 1, code)
				assert.Contains(t, stderr.String(), tt.want)
			})
		}
	}
}
