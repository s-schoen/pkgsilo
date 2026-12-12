package api

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/authn"
	"pkgsilo/core/router"
	"pkgsilo/feature/apikey/service"
	"pkgsilo/feature/apikey/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/telemetrytest"
)

// requestWithAuthorization returns a request with the given Authorization header.
func requestWithAuthorization(t *testing.T, authorization string) *http.Request {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.Header.Set("Authorization", authorization)

	return req
}

// basic returns the Authorization header of Basic authentication with username and password.
func basic(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

func TestBasicAuthenticator_Method(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "api_key_basic", NewBasicAuthenticator(mocks.NewMockAPIKeyService(t)).Method())
}

func TestBasicAuthenticator_Challenge(t *testing.T) {
	t.Parallel()

	assert.Equal(t, `Basic realm="pkgsilo"`, NewBasicAuthenticator(mocks.NewMockAPIKeyService(t)).Challenge())
}

func TestBasicAuthenticator_Authenticate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		authorization string
	}{
		{"token username", basic("token", presentedKey)},
		{"other username", basic("alice", presentedKey)},
		{"empty username", basic("", presentedKey)},
		{"lowercase scheme", "basic " + base64.StdEncoding.EncodeToString([]byte("token:"+presentedKey))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := mocks.NewMockAPIKeyService(t)
			svc.EXPECT().Authenticate(mock.Anything, presentedKey).Return(authenticatedKey, nil)

			got, err := NewBasicAuthenticator(svc).Authenticate(requestWithAuthorization(t, tt.authorization))
			require.NoError(t, err)

			assert.Equal(t, authn.Principal{IdentityID: ciIdentityID}, got)
		})
	}
}

func TestBasicAuthenticator_Authenticate_PasswordWithColon(t *testing.T) {
	t.Parallel()
	svc := mocks.NewMockAPIKeyService(t)
	svc.EXPECT().Authenticate(mock.Anything, "a:b").
		Return(service.AuthenticatedKey{}, fmt.Errorf("authenticate: %w", service.ErrMalformedKey))

	_, err := NewBasicAuthenticator(svc).Authenticate(requestWithAuthorization(t, basic("token", "a:b")))

	assert.ErrorIs(t, err, authn.ErrMalformedCredentials, "the password must be everything after the first colon")
}

func TestBasicAuthenticator_Authenticate_NoCredentials(t *testing.T) {
	t.Parallel()
	// The mock fails the test on any call.
	authenticator := NewBasicAuthenticator(mocks.NewMockAPIKeyService(t))
	tests := []struct {
		name          string
		authorization string
	}{
		{"no header", ""},
		{"bearer", "Bearer " + presentedKey},
		{"api key", "ApiKey " + presentedKey},
		{"scheme only", "Basic"},
		{"scheme prefix", "Basicx" + strings.TrimPrefix(basic("token", presentedKey), "Basic")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := authenticator.Authenticate(requestWithAuthorization(t, tt.authorization))

			assert.ErrorIs(t, err, authn.ErrNoCredentials)
		})
	}
	t.Run("X-API-Key", func(t *testing.T) {
		t.Parallel()
		_, err := authenticator.Authenticate(requestWithKey(t, presentedKey))

		assert.ErrorIs(t, err, authn.ErrNoCredentials)
	})
}

func TestBasicAuthenticator_Authenticate_Malformed(t *testing.T) {
	t.Parallel()
	// The mock fails the test on any call.
	authenticator := NewBasicAuthenticator(mocks.NewMockAPIKeyService(t))
	tests := []struct {
		name          string
		authorization string
	}{
		{"not base64", "Basic " + presentedKey + "!"},
		{"no colon", "Basic " + base64.StdEncoding.EncodeToString([]byte(presentedKey))},
		{"empty password", basic("token", "")},
		{"empty credentials", "Basic "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := authenticator.Authenticate(requestWithAuthorization(t, tt.authorization))

			require.ErrorIs(t, err, authn.ErrMalformedCredentials)
			assert.NotContains(t, err.Error(), presentedKey, "errors are logged and must never hold the key")
		})
	}
}

func TestBasicAuthenticator_Authenticate_Rejected(t *testing.T) {
	t.Parallel()
	tests := []struct {
		cause  error
		reason error
	}{
		{service.ErrMalformedKey, authn.ErrMalformedCredentials},
		{service.ErrUnknownKey, authn.ErrUnknownCredentials},
		{service.ErrExpiredKey, authn.ErrExpiredCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.cause.Error(), func(t *testing.T) {
			t.Parallel()
			svc := mocks.NewMockAPIKeyService(t)
			svc.EXPECT().Authenticate(mock.Anything, presentedKey).
				Return(service.AuthenticatedKey{}, fmt.Errorf("authenticate: %w", tt.cause))

			_, err := NewBasicAuthenticator(svc).Authenticate(requestWithAuthorization(t, basic("token", presentedKey)))

			require.ErrorIs(t, err, tt.reason)
			require.ErrorIs(t, err, authn.ErrInvalidCredentials)
			assert.ErrorContains(t, err, tt.cause.Error(), "the logs must tell the cause")
		})
	}
}

// TestBasicAuthenticator_Require checks the responses, the challenge and the logs of requests behind the
// same middleware as in the application.
func TestBasicAuthenticator_Require(t *testing.T) {
	t.Parallel()
	errExpired := fmt.Errorf("api key %s: %w", ciKey.ID, service.ErrExpiredKey)
	tests := []struct {
		name          string
		authorization string
		err           error
		wantCall      bool
		wantStatus    int
		// wantKeyID is whether the request's log record names the API key.
		wantKeyID bool
	}{
		{
			name:          "accepted",
			authorization: basic("token", presentedKey),
			wantCall:      true,
			wantStatus:    http.StatusNoContent,
			wantKeyID:     true,
		},
		{
			name:          "expired",
			authorization: basic("token", presentedKey),
			err:           errExpired,
			wantCall:      true,
			wantStatus:    http.StatusUnauthorized,
		},
		{
			name:       "no credentials",
			wantStatus: http.StatusUnauthorized,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := mocks.NewMockAPIKeyService(t)
			if tt.wantCall {
				svc.EXPECT().Authenticate(mock.Anything, presentedKey).Return(authenticatedKey, tt.err)
			}
			logger, buf := loggertest.NewJSON()
			r := router.New(router.Options{}, logger, noop.NewMeterProvider(), tracenoop.NewTracerProvider())
			telemetry := telemetrytest.New(t)
			r.With(authn.Require(logger, telemetry.MeterProvider(), tracenoop.NewTracerProvider(),
				NewBasicAuthenticator(svc))).
				Get("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

			resp := apitest.NewClient(t, r).Do(requestWithAuthorization(t, tt.authorization))
			resp.AssertStatus(tt.wantStatus)

			if tt.wantStatus == http.StatusUnauthorized {
				assert.Equal(t, `Basic realm="pkgsilo"`, resp.Header().Get("WWW-Authenticate"))
			}
			assert.NotContains(t, buf.String(), presentedKey, "the logs must never hold the key")
			entries := loggertest.Entries(t, buf)
			request := entries[len(entries)-1]
			require.Equal(t, "request", request["msg"])
			if tt.wantKeyID {
				assert.Equal(t, ciKey.ID.String(), request["api_key_id"])
				assert.Equal(t, "api_key_basic", request["auth_method"])
			} else {
				assert.NotContains(t, request, "api_key_id")
			}
			if tt.wantCall {
				points := telemetry.SumPoints[int64](t, "pkgsilo.authn.attempts")
				require.Len(t, points, 1)
				method, _ := points[0].Attributes.Value("pkgsilo.authn.method")
				assert.Equal(t, "api_key_basic", method.AsString(), "the metrics count it under its own method")
			}
		})
	}
}
