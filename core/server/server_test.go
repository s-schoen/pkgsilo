package server

import (
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/loggertest"
)

// TestRun checks that the server serves HTTPS with HTTP/2 if it has a certificate, and HTTP otherwise.
func TestRun(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		tls       bool
		scheme    string
		wantProto string
	}{
		"http":  {tls: false, scheme: "http", wantProto: "HTTP/1.1"},
		"https": {tls: true, scheme: "https", wantProto: "HTTP/2.0"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			certificate, client := newCertificate(t)
			if !tt.tls {
				certificate = nil
			}
			logger, log := loggertest.NewJSON()
			addr, stop := start(t, certificate, logger)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, tt.scheme+"://"+addr, nil)
			require.NoError(t, err)
			res, err := client.Do(req)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())
			stop()

			assert.Equal(t, http.StatusNoContent, res.StatusCode)
			assert.Equal(t, tt.wantProto, res.Proto)
			started := findEntry(loggertest.Entries(t, log), "server started")
			require.NotNil(t, started)
			assert.Equal(t, addr, started["addr"])
			assert.Equal(t, tt.tls, started["tls"])
		})
	}
}

// TestRun_FailedHandshake checks that a handshake that a client fails is logged at warn level.
func TestRun_FailedHandshake(t *testing.T) {
	t.Parallel()
	certificate, _ := newCertificate(t)
	logger, log := loggertest.NewJSON()
	addr, stop := start(t, certificate, logger)

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = io.WriteString(conn, "this is not a TLS handshake")
	require.NoError(t, err)
	// Until the server closes the connection, after it has logged the error.
	_, _ = io.Copy(io.Discard, conn)
	stop()

	var levels []any
	for _, entry := range loggertest.Entries(t, log) {
		if msg, _ := entry["msg"].(string); msg != "" && entry["level"] != "INFO" {
			assert.Contains(t, msg, "TLS handshake error")
			levels = append(levels, entry["level"])
		}
	}
	assert.Equal(t, []any{"WARN"}, levels)
}

// TestRun_AddrInUse checks that the server fails if another one has its port, and doesn't log that it started.
func TestRun_AddrInUse(t *testing.T) {
	t.Parallel()
	other := listen(t)
	logger, log := loggertest.NewJSON()

	err := Run(t.Context(), Options{Addr: other.Addr().String()}, logger, http.NotFoundHandler())

	require.ErrorIs(t, err, syscall.EADDRINUSE)
	assert.Empty(t, loggertest.Entries(t, log))
}

// newCertificate returns a certificate for 127.0.0.1, that of httptest, and a client that trusts it.
func newCertificate(t *testing.T) (*tls.Certificate, *http.Client) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)

	return &srv.TLS.Certificates[0], srv.Client()
}

// listen returns a listener on a free loopback port, which nothing else can take until the test ends.
func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })

	return l
}

// start runs a server that answers every request with 204, over HTTPS if certificate isn't nil, and returns its
// address, which accepts connections already. The returned function stops it, after which its log is complete.
func start(t *testing.T, certificate *tls.Certificate, logger *slog.Logger) (addr string, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	l := listen(t)
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, l, certificate, logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	}()

	return l.Addr().String(), func() {
		cancel()
		require.NoError(t, <-done)
	}
}

// findEntry returns the first log entry with the message msg, nil if there's none.
func findEntry(entries []map[string]any, msg string) map[string]any {
	for _, entry := range entries {
		if entry["msg"] == msg {
			return entry
		}
	}

	return nil
}
