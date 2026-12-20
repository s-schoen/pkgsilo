// Command pkgsilo serves the HTTP API and the web UI, migrates the database, and manages identities.
package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jmoiron/sqlx"
	"go.opentelemetry.io/otel"
	"golang.org/x/sync/errgroup"

	"pkgsilo/app"
	"pkgsilo/core/blobstore"
	"pkgsilo/core/config"
	"pkgsilo/core/database"
	"pkgsilo/core/logger"
	"pkgsilo/core/migration"
	"pkgsilo/core/router"
	"pkgsilo/core/secretbox"
	"pkgsilo/core/server"
	"pkgsilo/core/telemetry"
	sessionservice "pkgsilo/feature/session/service"
	"pkgsilo/migrations"
	"pkgsilo/ui"
)

// telemetryShutdownTimeout bounds the shutdown of the telemetry once the servers have stopped.
const telemetryShutdownTimeout = 5 * time.Second

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run executes the command line args and returns the exit code of the process. It is canceled by SIGINT and SIGTERM.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Restore default signal handling once the first signal arrives, so a second one force-quits.
	context.AfterFunc(ctx, stop)

	cmd := newRootCommand()
	cmd.SetArgs(args)
	cmd.SetIn(stdin)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if err := cmd.ExecuteContext(ctx); err != nil {
		// The process exits either way, so a failed write has nowhere left to be reported.
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

// runServer starts the server, configured by the environment, and serves until ctx is canceled.
func runServer(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log := logger.New(os.Stderr, logger.Options{Dev: cfg.IsDev(), Level: cfg.LogLevel})
	// Only for third-party code logging through slog: our own code uses the injected logger.
	slog.SetDefault(log)

	log.InfoContext(ctx, "starting pkgsilo", "version", version)
	if !ui.Built {
		log.WarnContext(ctx,
			"built without the web ui: / serves a placeholder page, build with `task build:prod` to embed the ui")
	}

	// Before the database is opened, so that a wrong path doesn't show up only after the migrations.
	certificate, err := loadCertificate(cfg)
	if err != nil {
		return fmt.Errorf("load the tls certificate: %w", err)
	}

	tel, err := setUpTelemetry(ctx, cfg, log)
	if err != nil {
		return err
	}
	// Deferred first, so that it runs last, once the servers and the database have stopped recording.
	defer shutDownTelemetry(ctx, log, tel)

	db, err := database.Open(ctx, database.Options{URL: cfg.DatabaseURL, MaxConns: cfg.DatabaseMaxConns},
		tel.MeterProvider(), tel.TracerProvider())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer closeLogged(log, "database", db.Close)

	log.InfoContext(ctx, "database connected")
	if err := migrateOnStart(ctx, db, cfg.MigrateOnStart, log); err != nil {
		return err
	}

	storage, err := app.OpenStorage(ctx, cfg.StorageDir, tel.TracerProvider())
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	defer closeLogged(log, "storage", storage.Close)

	if err := bootstrap(ctx, db, cfg.APIKeyPepper, log); err != nil {
		return err
	}

	signingKeys, err := openSigningKeys(ctx, cfg, db, tel)
	if err != nil {
		return err
	}

	buildIndexes(ctx, cfg, db, storage, signingKeys, log, tel)

	h := newHandler(cfg, db, storage, signingKeys, log, tel)

	return serve(ctx, cfg, certificate, log, h, tel)
}

// setUpTelemetry returns the telemetry that cfg turns on, and makes it the global one of OpenTelemetry, whose own
// errors go to log.
func setUpTelemetry(ctx context.Context, cfg config.Config, log *slog.Logger) (*telemetry.Telemetry, error) {
	// OpenTelemetry reports its own errors, such as failed exports, to a global handler, which would
	// otherwise print them with the standard library's log.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		log.ErrorContext(ctx, "opentelemetry", "error", err)
	}))

	tel, err := telemetry.New(ctx, telemetry.Options{
		Metrics: cfg.MetricsEnabled(), Tracing: cfg.TracingEnabled(), ServiceVersion: version,
	})
	if err != nil {
		return nil, fmt.Errorf("set up telemetry: %w", err)
	}
	// Only for third-party code recording metrics or creating spans: our own code uses the injected
	// providers. No global propagator: pkgsilo makes no outbound calls to propagate a trace to.
	otel.SetMeterProvider(tel.MeterProvider())
	otel.SetTracerProvider(tel.TracerProvider())

	return tel, nil
}

// newHandler returns the application of app.NewHandler, configured by cfg, on db and storage, sealing the private
// signing keys with signingKeys, logging to log and recording with tel.
func newHandler(
	cfg config.Config, db *sqlx.DB, storage blobstore.Store, signingKeys *secretbox.Box, log *slog.Logger,
	tel *telemetry.Telemetry,
) http.Handler {
	sessionLifetimes := sessionservice.Lifetimes{
		IdleTimeout: time.Duration(cfg.SessionIdleTimeout), MaxAge: time.Duration(cfg.SessionMaxAge),
	}

	opts := router.Options{
		TrustedProxies: cfg.TrustedProxies, Dev: cfg.IsDev(), HSTSMaxAge: time.Duration(cfg.HSTSMaxAge),
	}

	return app.NewHandler(opts, db,
		app.Storage{Files: storage, MaxPackageSize: int64(cfg.MaxPackageSize)},
		app.Secrets{APIKeyPepper: cfg.APIKeyPepper, SigningKeys: signingKeys}, sessionLifetimes,
		log, tel.MeterProvider(), tel.TracerProvider())
}

// buildIndexes builds the outdated indexes with app.BuildIndexes, before pkgsilo serves clients. A failure is
// logged and the start goes on: the distributions keep the indexes they had.
func buildIndexes(
	ctx context.Context, cfg config.Config, db *sqlx.DB, storage blobstore.Store, signingKeys *secretbox.Box,
	log *slog.Logger, tel *telemetry.Telemetry,
) {
	err := app.BuildIndexes(ctx, db, app.Storage{Files: storage, MaxPackageSize: int64(cfg.MaxPackageSize)},
		app.Secrets{APIKeyPepper: cfg.APIKeyPepper, SigningKeys: signingKeys}, log, tel.MeterProvider(),
		tel.TracerProvider())
	if err != nil {
		log.ErrorContext(ctx, "building the outdated indexes failed", "error", err)
	}
}

// openSigningKeys returns the secret box of the private signing keys, from SIGNING_KEY_SECRET, after checking that
// the keys in db are sealed under it, so that a changed secret stops the start.
func openSigningKeys(
	ctx context.Context, cfg config.Config, db *sqlx.DB, tel *telemetry.Telemetry,
) (*secretbox.Box, error) {
	box, err := secretbox.New(cfg.SigningKeySecret, tel.TracerProvider())
	if err != nil {
		return nil, fmt.Errorf("set up the signing key secret: %w", err)
	}
	if err := app.CheckSigningKeySecret(ctx, db, box); err != nil {
		return nil, fmt.Errorf("check the signing key secret: %w", err)
	}

	return box, nil
}

// bootstrap seeds an empty database with app.Bootstrap and logs the bootstrap key that it creates.
func bootstrap(ctx context.Context, db *sqlx.DB, apiKeyPepper []byte, log *slog.Logger) error {
	apiKey, err := app.Bootstrap(ctx, db, apiKeyPepper)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	if apiKey != "" {
		log.WarnContext(ctx,
			"created identity admin with an api key that never expires: create your own key and delete this one",
			"api_key", apiKey)
	}

	return nil
}

// migrateOnStart applies the pending migrations to db if apply is true. Otherwise, it returns an error if there are
// any.
func migrateOnStart(ctx context.Context, db *sqlx.DB, apply bool, log *slog.Logger) error {
	m, err := migration.New(db, migrations.FS, log)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}

	if !apply {
		if err := m.CheckNonePending(ctx); err != nil {
			return fmt.Errorf("check migrations, since MIGRATE_ON_START is off: %w", err)
		}

		return nil
	}
	if err := m.Up(ctx); err != nil {
		return fmt.Errorf("migrate the database: %w", err)
	}

	return nil
}

// closeLogged calls closeFn and logs its error as the failed close of what.
func closeLogged(log *slog.Logger, what string, closeFn func() error) {
	if err := closeFn(); err != nil {
		log.Error("close", "what", what, "error", err)
	}
}

// serve serves the API handler h, over HTTPS if certificate isn't nil, and, if enabled, the metrics of tel, always
// over HTTP, each on its own listener, until ctx is canceled or one of them fails, which stops the other.
func serve(
	ctx context.Context, cfg config.Config, certificate *tls.Certificate, log *slog.Logger, h http.Handler,
	tel *telemetry.Telemetry,
) error {
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		opts := server.Options{Addr: cfg.HTTPAddr, Certificate: certificate}
		if err := server.Run(gctx, opts, log.With("server", "api"), h); err != nil {
			return fmt.Errorf("run api server: %w", err)
		}
		return nil
	})
	if cfg.MetricsEnabled() {
		g.Go(func() error {
			err := server.Run(gctx, server.Options{Addr: cfg.MetricsAddr}, log.With("server", "metrics"), tel.Handler())
			if err != nil {
				return fmt.Errorf("run metrics server: %w", err)
			}
			return nil
		})
	}

	return g.Wait() //nolint:wrapcheck // Wrapped by the goroutines above.
}

// shutDownTelemetry shuts tel down, within telemetryShutdownTimeout even if ctx is canceled already, and
// logs a failure.
func shutDownTelemetry(ctx context.Context, log *slog.Logger, tel *telemetry.Telemetry) {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), telemetryShutdownTimeout)
	defer cancel()
	if err := tel.Shutdown(shutdownCtx); err != nil {
		log.ErrorContext(shutdownCtx, "shut down telemetry", "error", err)
	}
}
