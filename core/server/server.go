// Package server runs the HTTP server, whose timeouts a handler that receives or sends a file of any size lifts
// with LongBody and LongResponse.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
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
	// Addr is the TCP address to listen on, e.g. ":8080". Port 0 takes a free one, which the log names.
	Addr string
	// Certificate is the certificate chain of the server with its private key. Set, the server serves HTTPS, over
	// HTTP/1.1 and HTTP/2, with Go's default TLS versions and ciphers. Nil: it serves HTTP.
	Certificate *tls.Certificate
}

// Run serves handler on opts.Addr until ctx is canceled, then shuts down gracefully.
func Run(ctx context.Context, opts Options, logger *slog.Logger, handler http.Handler) error {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", opts.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	return serve(ctx, listener, opts.Certificate, logger, handler)
}

// serve serves handler on listener, which it closes, over HTTPS if certificate isn't nil, until ctx is canceled,
// then shuts down gracefully.
func serve(
	ctx context.Context, listener net.Listener, certificate *tls.Certificate, logger *slog.Logger, handler http.Handler,
) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
		IdleTimeout:       60 * time.Second,
		// Any client can cause these errors, such as a port scanner that fails the TLS handshake.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	serveListener := srv.Serve
	if certificate != nil {
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{*certificate}}
		serveListener = func(l net.Listener) error { return srv.ServeTLS(l, "", "") }
	}

	errCh := make(chan error, 1)
	go func() {
		logger.InfoContext(ctx, "server started", "addr", listener.Addr().String(), "tls", certificate != nil)
		errCh <- serveListener(listener)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.InfoContext(ctx, "shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	logger.InfoContext(ctx, "server stopped")

	return nil
}
