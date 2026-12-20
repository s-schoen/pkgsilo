// Package server runs the HTTP server, whose timeouts a handler that receives or sends a file of any size lifts
// with LongBody and LongResponse.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const shutdownTimeout = 10 * time.Second

// timeout is how long a request may take to arrive, from its header to the end of its body, and how long its
// response may take to be written, from the end of its header. A long transfer applies it to each read or write
// instead (see LongBody and LongResponse).
const timeout = 15 * time.Second

// Options configures the HTTP server.
type Options struct {
	// Addr is the TCP address to listen on, e.g. ":8080".
	Addr string
	// Certificate is the certificate chain of the server with its private key. Set, the server serves HTTPS, over
	// HTTP/1.1 and HTTP/2, with Go's default TLS versions and ciphers. Nil: it serves HTTP.
	Certificate *tls.Certificate
}

// Run serves handler on opts.Addr until ctx is canceled, then shuts down gracefully.
func Run(ctx context.Context, opts Options, logger *slog.Logger, handler http.Handler) error {
	srv := &http.Server{
		Addr:              opts.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
		IdleTimeout:       60 * time.Second,
		// Any client can cause these errors, such as a port scanner that fails the TLS handshake.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	listenAndServe := srv.ListenAndServe
	if opts.Certificate != nil {
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{*opts.Certificate}}
		listenAndServe = func() error { return srv.ListenAndServeTLS("", "") }
	}

	errCh := make(chan error, 1)
	go func() {
		logger.InfoContext(ctx, "server started", "addr", opts.Addr, "tls", opts.Certificate != nil)
		errCh <- listenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	logger.InfoContext(ctx, "shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}

	logger.InfoContext(ctx, "server stopped")

	return nil
}
