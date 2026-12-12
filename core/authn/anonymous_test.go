package authn_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"

	"pkgsilo/core/audit"
	"pkgsilo/core/authn"
	"pkgsilo/core/envelope"
	"pkgsilo/test/loggertest"
)

// serveOrAnonymous sends a request like serve, through RequireOrAnonymous to a handler that reports whether the
// request is anonymous in anonymous and answers with answer.
func serveOrAnonymous(
	t *testing.T, anonymous *bool, answer http.HandlerFunc, authenticators ...authn.Authenticator,
) served {
	t.Helper()

	return serveThrough(t, authn.RequireOrAnonymous, loggertest.Discard(),
		func(w http.ResponseWriter, r *http.Request) {
			*anonymous = authn.IsAnonymous(r)
			answer(w, r)
		}, authenticators...)
}

func noContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func TestRequireOrAnonymous_PassesMissingCredentialsOnAsTheAnonymousActor(t *testing.T) {
	t.Parallel()
	first := newAuthenticator(t, "first")
	first.EXPECT().Authenticate(mock.Anything).Return(authn.Principal{}, authn.ErrNoCredentials)
	var anonymous bool

	got := serveOrAnonymous(t, &anonymous, noContent, first)

	assert.Equal(t, http.StatusNoContent, got.rec.Code)
	require.NotNil(t, got.principal)
	assert.Equal(t, authn.Principal{IdentityID: audit.AnonymousActor(), Method: authn.AnonymousMethod},
		*got.principal)
	assert.True(t, anonymous)
	assertAttempts(t, got, map[string]string{"pkgsilo.authn.outcome": "missing"})
	assertNotPassed(t, got, codes.Unset)
}

// TestRequireOrAnonymous_AnswersRejectedCredentialsWith401 checks that a rejected credential never falls back to
// the anonymous actor.
func TestRequireOrAnonymous_AnswersRejectedCredentialsWith401(t *testing.T) {
	t.Parallel()
	first := newAuthenticator(t, "first")
	first.EXPECT().Authenticate(mock.Anything).
		Return(authn.Principal{}, fmt.Errorf("%w: no such key", authn.ErrUnknownCredentials))
	second := newAuthenticator(t, "second")
	var anonymous bool

	got := serveOrAnonymous(t, &anonymous, noContent, first, second)

	assert.Equal(t, http.StatusUnauthorized, got.rec.Code)
	assert.JSONEq(t, unauthorizedBody, got.rec.Body.String())
	assert.Equal(t, []string{"first", "second"}, got.rec.Header().Values("WWW-Authenticate"))
	assert.Nil(t, got.principal)
}

func TestRequireOrAnonymous_PassesAValidCredentialOn(t *testing.T) {
	t.Parallel()
	id := uuid.NewV7()
	first := newAuthenticator(t, "first")
	first.EXPECT().Authenticate(mock.Anything).Return(authn.Principal{IdentityID: id}, nil)
	anonymous := true

	got := serveOrAnonymous(t, &anonymous, noContent, first)

	assert.Equal(t, http.StatusNoContent, got.rec.Code)
	require.NotNil(t, got.principal)
	assert.Equal(t, authn.Principal{IdentityID: id, Method: "first"}, *got.principal)
	assert.False(t, anonymous)
}

// TestUnauthorized_ChallengesLikeRequire checks that a handler that denies the anonymous actor answers with the
// 401 of a missing credential, with the challenges of every method.
func TestUnauthorized_ChallengesLikeRequire(t *testing.T) {
	t.Parallel()
	first := newAuthenticator(t, "first")
	first.EXPECT().Authenticate(mock.Anything).Return(authn.Principal{}, authn.ErrNoCredentials)
	second := newAuthenticator(t, "second")
	second.EXPECT().Authenticate(mock.Anything).Return(authn.Principal{}, authn.ErrNoCredentials)
	var anonymous bool

	got := serveOrAnonymous(t, &anonymous, authn.Unauthorized, first, second)

	assert.Equal(t, http.StatusUnauthorized, got.rec.Code)
	assert.Equal(t, envelope.ProblemJSONMediaType, got.rec.Header().Get("Content-Type"))
	assert.JSONEq(t, unauthorizedBody, got.rec.Body.String())
	assert.Equal(t, []string{"first", "second"}, got.rec.Header().Values("WWW-Authenticate"))
}

// TestUnauthorized_PanicsForAnAuthenticatedRequest checks that a handler can't answer an authenticated actor with
// a challenge, which would make it send its credentials again rather than tell it that the object is missing.
func TestUnauthorized_PanicsForAnAuthenticatedRequest(t *testing.T) {
	t.Parallel()
	first := newAuthenticator(t, "first")
	first.EXPECT().Authenticate(mock.Anything).Return(authn.Principal{IdentityID: uuid.NewV7()}, nil)

	assert.Panics(t, func() {
		serveThrough(t, authn.Require, loggertest.Discard(), authn.Unauthorized, first)
	})
}

func TestIsAnonymous_PanicsWithoutPrincipal(t *testing.T) {
	t.Parallel()

	assert.Panics(t, func() { authn.IsAnonymous(httptest.NewRequest(http.MethodGet, "/", nil)) })
}
