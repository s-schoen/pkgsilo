package server

import (
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
			opts := Options{Addr: freeAddr(t)}
			if tt.tls {
				opts.Certificate = certificate
			}
			logger, log := loggertest.NewJSON()
			stop := start(t, opts, logger)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, tt.scheme+"://"+opts.Addr, nil)
			require.NoError(t, err)
			res, err := client.Do(req)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())
			stop()

			assert.Equal(t, http.StatusNoContent, res.StatusCode)
			assert.Equal(t, tt.wantProto, res.Proto)
			started := findEntry(loggertest.Entries(t, log), "server started")
			require.NotNil(t, started)
			assert.Equal(t, opts.Addr, started["addr"])
			assert.Equal(t, tt.tls, started["tls"])
		})
	}
}

// TestRun_FailedHandshake checks that a handshake that a client fails is logged at warn level.
func TestRun_FailedHandshake(t *testing.T) {
	t.Parallel()
	certificate, _ := newCertificate(t)
	opts := Options{Addr: freeAddr(t), Certificate: certificate}
	logger, log := loggertest.NewJSON()
	stop := start(t, opts, logger)

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", opts.Addr)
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
	// start's own connections fail their handshake too.
	require.NotEmpty(t, levels)
	for _, level := range levels {
		assert.Equal(t, "WARN", level)
	}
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

// freeAddr returns a loopback address whose port is free now, since Run doesn't tell which one it got for port 0.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, l.Close())

	return l.Addr().String()
}

// start runs a server with opts that answers every request with 204, and waits until it accepts connections. The
// returned function stops it, after which its log is complete.
func start(t *testing.T, opts Options, logger *slog.Logger) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, opts, logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	}()

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		conn, err := new(net.Dialer).DialContext(ctx, "tcp", opts.Addr)
		if assert.NoError(c, err) {
			_ = conn.Close()
		}
	}, 10*time.Second, 10*time.Millisecond)

	return func() {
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
