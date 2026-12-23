// Package apptest serves the whole application to end-to-end tests.
//
// It depends on every feature through app, so only the end-to-end tests at the root of a feature
// can import it, not the tests of the feature's layer packages.
package apptest

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/app"
	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/logger"
	"pkgsilo/core/router"
	"pkgsilo/core/secretbox"
	"pkgsilo/core/telemetry"
	apikeyapi "pkgsilo/feature/apikey/api"
	apikeyrepo "pkgsilo/feature/apikey/repository"
	apikeyservice "pkgsilo/feature/apikey/service"
	groupapi "pkgsilo/feature/group/api"
	identityapi "pkgsilo/feature/identity/api"
	identityservice "pkgsilo/feature/identity/service"
	sessionapi "pkgsilo/feature/session/api"
	sessionservice "pkgsilo/feature/session/service"
	"pkgsilo/test/apitest"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/mcptest"
	"pkgsilo/test/telemetrytest"
)

const (
	// apiKeyPepper is the secret key of the API key hashes in the tests' databases.
	apiKeyPepper = "test-pepper-of-at-least-32-characters"
	// signingKeySecret is the secret that the private signing keys are encrypted under in the tests' databases.
	signingKeySecret = "test-signing-key-secret-of-32-characters"
	// apiKeyHeader is the header that holds a request's API key.
	apiKeyHeader = "X-API-Key" //nolint:gosec // The name of a header, not a credential.
	// sessionCookie is the name of the session cookie.
	sessionCookie = "__Host-session"
)

// AdminPassword is the password of the identity admin, which the client of New authenticates as.
const AdminPassword = "admin-password"

// MaxPackageSize is the size of the largest package that the application accepts.
const MaxPackageSize = 1 << 20

// DefaultSessionLifetimes are the session lifetimes of the configuration's defaults, which New serves the
// application with.
var DefaultSessionLifetimes = sessionservice.Lifetimes{IdleTimeout: time.Hour, MaxAge: 24 * time.Hour}

// New returns a client for the application, wired as cmd/main.go serves it with metrics disabled, on a
// new database with all migrations applied and the administrator admin, whose password is AdminPassword. The
// client authenticates as admin: use its Anonymous method for requests without a credential. It checks every response
// against the OpenAPI document, as apitest.Client.WithDocument does. The application logs to
// the test's output, which is shown for failed tests and with -v. New skips the test in short mode.
func New(t *testing.T) *apitest.Client {
	t.Helper()

	api, _ := NewWithDB(t)

	return api
}

// NewWithDB is like New and also returns the application's database, for what the API can't set up.
func NewWithDB(t *testing.T) (*apitest.Client, *sqlx.DB) {
	t.Helper()

	return newApp(t, t.TempDir(), noop.NewMeterProvider(), tracenoop.NewTracerProvider())
}

// NewWithStorage is like New and also returns the application's storage directory, for checking the files that
// it keeps.
func NewWithStorage(t *testing.T) (api *apitest.Client, storageDir string) {
	t.Helper()

	storageDir = t.TempDir()
	api, _ = newApp(t, storageDir, noop.NewMeterProvider(), tracenoop.NewTracerProvider())

	return api, storageDir
}

// NewWithMetrics is like New, but with metrics enabled, and also returns a client for the application's
// metrics listener, which serves the metrics that the application records, at telemetry.MetricsPath.
func NewWithMetrics(t *testing.T) (api, metrics *apitest.Client) {
	t.Helper()

	tel := newTelemetry(t)
	api, _ = newApp(t, t.TempDir(), tel.MeterProvider(), tracenoop.NewTracerProvider())

	return api, apitest.NewClient(t, tel.Handler())
}

// NewWithTracing is like New, but with tracing enabled, and also returns the recorder that holds the spans
// that the application creates once they end. The application records no metrics.
func NewWithTracing(t *testing.T) (api *apitest.Client, spans *telemetrytest.Recorder) {
	t.Helper()

	spans = telemetrytest.New(t)
	api, _ = newApp(t, t.TempDir(), noop.NewMeterProvider(), spans.TracerProvider())

	return api, spans
}

// NewInstance returns a client for another instance of the application on db, which NewWithDB returned
// together with api. The client authenticates like api. The instances share nothing but the database, like
// the instances of a deployment, not even the storage directory. Unlike in a deployment, they also share db's
// connection pool. The new instance records no metrics and creates no spans.
func NewInstance(t *testing.T, api *apitest.Client, db *sqlx.DB) *apitest.Client {
	t.Helper()

	return api.WithHandler(newHandler(t, db, t.TempDir(), noop.NewMeterProvider(), tracenoop.NewTracerProvider()))
}

// newApp returns a client for the application on a new database with all migrations applied and the
// administrator admin, storing its files in storageDir, and that database. The client authenticates as admin and
// checks every response against the OpenAPI document of the application. As in cmd/main.go, the application
// and its database record their metrics with meterProvider and create their spans with
// tracerProvider.
func newApp(
	t *testing.T, storageDir string, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
) (*apitest.Client, *sqlx.DB) {
	t.Helper()

	db := databasetest.NewWithProviders(t, meterProvider, tracerProvider)

	key := createAdmin(t, db)
	client := apitest.NewClient(t, newHandler(t, db, storageDir, meterProvider, tracerProvider)).
		WithDocument(app.Docs().JSON())

	return client.WithHeader(apiKeyHeader, key), db
}

// createAdmin creates the administrator admin in db, as pkgsilo identity create admin --admin does, with the
// password AdminPassword and an API key that never expires, which it returns.
func createAdmin(t *testing.T, db *sqlx.DB) string {
	t.Helper()

	_, err := app.CreateAdministrator(t.Context(), db,
		identityservice.IdentityInput{Username: "admin", DisplayName: "Administrator"}, AdminPassword, false,
		loggertest.Discard())
	require.NoError(t, err)
	adminID, err := app.FindIdentity(t.Context(), db, "admin")
	require.NoError(t, err)

	apiKeys := apikeyservice.NewAPIKeyService(apikeyrepo.NewPostgresAPIKeyRepository(db), authz.AllowAll(),
		authz.NewOwners(db, identityservice.Actions().Read()), []byte(apiKeyPepper), loggertest.Discard())
	created, err := apiKeys.Create(t.Context(), audit.SystemActor(), adminID, apikeyservice.APIKeyInput{Name: "test"})
	require.NoError(t, err)

	return created.Key
}

// newTelemetry returns the telemetry of an application instance with metrics on, which is shut down at the
// end of the test, after the database has been closed.
func newTelemetry(t *testing.T) *telemetry.Telemetry {
	t.Helper()

	tel, err := telemetry.New(t.Context(), telemetry.Options{Metrics: true, ServiceVersion: "test"})
	require.NoError(t, err)
	t.Cleanup(func() {
		//nolint:usetesting // The test's context is already canceled when cleanups run.
		assert.NoError(t, tel.Shutdown(context.Background()))
	})

	return tel
}

// newHandler returns the application, wired as cmd/main.go serves it, on db and the storage directory dir,
// recording its metrics with meterProvider and creating its spans with tracerProvider, with the default session
// lifetimes and MaxPackageSize. It logs to the test's output.
func newHandler(
	t *testing.T, db *sqlx.DB, dir string, meterProvider metric.MeterProvider, tracerProvider trace.TracerProvider,
) http.Handler {
	t.Helper()

	storage, err := app.OpenStorage(t.Context(), dir, tracerProvider)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, storage.Close()) })

	signingKeys, err := secretbox.New([]byte(signingKeySecret), tracerProvider)
	require.NoError(t, err)

	return app.NewHandler(router.Options{}, db, app.Storage{Files: storage, MaxPackageSize: MaxPackageSize},
		app.Secrets{APIKeyPepper: []byte(apiKeyPepper), SigningKeys: signingKeys}, DefaultSessionLifetimes,
		logger.New(t.Output(), logger.Options{Level: slog.LevelInfo}),
		meterProvider, tracerProvider)
}

// MCP returns a client for the MCP endpoint of the application that api sends its requests to, which
// authenticates like api: with its X-API-Key, or with none for the client of api.Anonymous.
//
// It takes an API client rather than returning one more client from New and its variants, so that every
// API client a test holds, such as the one of NewIdentity, has its MCP counterpart without a variant of
// each. The SDK's client speaks HTTP to a URL, so the application is served on an httptest server on a
// loopback address for it, which is closed at the end of the test, and a RoundTripper adds the headers of
// api to every request. The client connects on its first call: use its Connect method to see a refused
// connection, such as that of an anonymous client.
func MCP(t *testing.T, api *apitest.Client) *mcptest.Client {
	t.Helper()

	server := httptest.NewServer(api.Handler())
	t.Cleanup(server.Close)

	return mcptest.Connect(t, server.URL+mcptest.Path, api.Header())
}

// NewIdentity creates an identity with the given username and an API key of its own through the client
// admin. It returns the identity and a client that authenticates as it, which only has the access that
// policies give an identity outside the administrators group.
func NewIdentity(admin *apitest.Client, username string) (identityapi.IdentityResponse, *apitest.Client) {
	const identitiesPath = "/api/v1/identities"

	created := admin.Post(identitiesPath, `{"username":"`+username+`","displayName":"`+username+`"}`).
		DecodeResource[identityapi.IdentityResponse](http.StatusCreated)
	key := admin.Post(identitiesPath+"/"+created.ID.String()+"/api-keys", `{"name":"test"}`).
		DecodeResource[apikeyapi.CreatedKeyResponse](http.StatusCreated)

	return created, admin.WithHeader(apiKeyHeader, key.Key.Value)
}

// AdministratorsGroup returns the ID of the group administrators, which New created with admin
// as its member and a policy that grants it everything. It finds the group by its name through the client
// admin.
func AdministratorsGroup(t *testing.T, admin *apitest.Client) uuid.UUID {
	t.Helper()

	groups := admin.Get("/api/v1/groups").DecodeCollection[groupapi.GroupResponse](http.StatusOK).Data
	for _, group := range groups {
		if group.Name.Value == "administrators" {
			return group.ID
		}
	}
	require.FailNow(t, "no group named administrators on the first page")

	return uuid.Nil()
}

// SetPassword resets the password of the identity with the given ID to password through the client admin.
func SetPassword(admin *apitest.Client, identityID uuid.UUID, password string) {
	body, err := json.Marshal(map[string]string{"newPassword": password})
	if err != nil {
		panic(err)
	}
	admin.Put("/api/v1/identities/"+identityID.String()+"/password", string(body)).AssertStatus(http.StatusOK)
}

// LogIn logs in as the identity with the given username and password through the client api, which sends no
// credential for it. It returns the new session and a client that sends only its session cookie, like a
// browser on the API's origin.
func LogIn(
	t *testing.T, api *apitest.Client, username, password string,
) (sessionapi.CurrentSessionResponse, *apitest.Client) {
	t.Helper()

	body, err := json.Marshal(map[string]string{"username": username, "password": password})
	require.NoError(t, err)
	resp := api.Anonymous().Post("/api/v1/sessions", string(body))
	session := resp.DecodeResource[sessionapi.CurrentSessionResponse](http.StatusCreated)

	return session, api.Anonymous().WithHeader("Cookie", SessionCookie(t, resp))
}

// SessionCookie returns the session cookie that resp sets as a browser sends it back in its Cookie header,
// failing the test if resp sets none.
func SessionCookie(t *testing.T, resp *apitest.Response) string {
	t.Helper()

	for _, cookie := range resp.Result().Cookies() {
		if cookie.Name == sessionCookie {
			return cookie.Name + "=" + cookie.Value
		}
	}
	require.FailNow(t, "the response sets no session cookie")

	return ""
}
