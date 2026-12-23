package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	passwordservice "pkgsilo/feature/password/service"
	passwordmocks "pkgsilo/feature/password/service/mocks"
	"pkgsilo/feature/session/repository"
	"pkgsilo/feature/session/repository/mocks"
	"pkgsilo/test/servicetest"
)

var (
	now        = time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC)
	identityID = uuid.MustParse("7a2d3b4c-5e6f-4071-8b8c-0d1e2f3a4b5c")
	sessionID  = uuid.MustParse("1b2c3d4e-5f60-4718-89ab-cdef01234567")
	lifetimes  = Lifetimes{IdleTimeout: time.Hour, MaxAge: 24 * time.Hour}
	errDB      = errors.New("connection refused")
)

const (
	presentedToken = "pss_PRESENTEDTOKEN"
	// passwordHash is the hash of ada's password once it's verified.
	passwordHash = "$argon2id$ada"
)

// verified is what the verifier returns for ada's password.
var verified = passwordservice.Verified{IdentityID: identityID, PasswordHash: passwordHash}

// newTestService returns a service on a mock repository and verifier, whose clock stands at now.
func newTestService(t *testing.T) (*sessionService, *mocks.MockSessionRepository, *passwordmocks.MockVerifier) {
	t.Helper()

	repo := mocks.NewMockSessionRepository(t)
	verifier := passwordmocks.NewMockVerifier(t)

	// The owner loader fails the test on any call: only the sessions of an identity are governed by policies.
	return newSessionService(repo, verifier, authz.AllowAll(), authzmocks.NewMockOwnerLoader(t), lifetimes,
		func() time.Time { return now }), repo, verifier
}

// hashOf returns the SHA-256 of token.
func hashOf(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

// storedRecord returns the record of ada's session, created at the given time and last seen at lastSeenAt.
func storedRecord(createdAt, lastSeenAt time.Time) repository.SessionRecord {
	return repository.SessionRecord{
		ID:         sessionID,
		IdentityID: identityID,
		TokenHash:  hashOf(presentedToken),
		CreatedAt:  createdAt,
		LastSeenAt: lastSeenAt,
		ExpiresAt:  createdAt.Add(lifetimes.MaxAge),
		UserAgent:  "Mozilla/5.0",
	}
}

// credential returns the record of a session whose identity is enabled, as the lookup by hash returns it.
func credential(rec repository.SessionRecord) repository.CredentialRecord {
	return repository.CredentialRecord{SessionRecord: rec}
}

// expectLogin makes the verifier accept ada and the repository delete the expired sessions.
func expectLogin(repo *mocks.MockSessionRepository, verifier *passwordmocks.MockVerifier) {
	verifier.EXPECT().Verify(mock.Anything, "ada", "correct horse").Return(verified, nil)
	repo.EXPECT().DeleteExpired(mock.Anything, now, now.Add(-time.Hour)).Return(nil)
}

// expectInsert makes the repository store any record while ada's password has the verified hash, capturing
// the record into rec, and return it as stored.
func expectInsert(repo *mocks.MockSessionRepository, rec *repository.SessionRecord) {
	repo.EXPECT().Insert(mock.Anything, servicetest.Capture(rec), passwordHash).
		RunAndReturn(func(_ context.Context, r repository.SessionRecord, _ string) (repository.SessionRecord, error) {
			return r, nil
		})
}

func TestSessionService_Login(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		ip     netip.Addr
		wantIP *string
	}{
		{name: "known IP", ip: netip.MustParseAddr("192.0.2.1"), wantIP: new("192.0.2.1")},
		{name: "unknown IP", ip: netip.Addr{}, wantIP: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, verifier := newTestService(t)
			expectLogin(repo, verifier)
			var rec repository.SessionRecord
			expectInsert(repo, &rec)

			got, err := svc.Login(t.Context(), LoginInput{
				Username: "ada", Password: "correct horse", ClientIP: tt.ip, UserAgent: "Mozilla/5.0",
			})
			require.NoError(t, err)

			assert.True(t, strings.HasPrefix(got.Token, "pss_"), "the token has the prefix")
			assert.GreaterOrEqual(t, len(got.Token)-len("pss_"), 52, "rand.Text holds 26 characters of 5 bits each")
			assert.Equal(t, hashOf(got.Token), rec.TokenHash, "only the token's hash is stored")
			assert.Equal(t, repository.SessionRecord{
				ID: rec.ID, IdentityID: identityID, TokenHash: rec.TokenHash, CreatedAt: now, LastSeenAt: now,
				ExpiresAt: now.Add(24 * time.Hour), ClientIP: tt.wantIP, UserAgent: "Mozilla/5.0",
			}, rec)
			assert.Equal(t, CurrentSession{
				ID: rec.ID, IdentityID: identityID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(24 * time.Hour),
			}, got.CurrentSession)
		})
	}
}

func TestSessionService_Login_TokensDiffer(t *testing.T) {
	t.Parallel()
	svc, repo, verifier := newTestService(t)
	verifier.EXPECT().Verify(mock.Anything, "ada", "correct horse").Return(verified, nil).Times(2)
	repo.EXPECT().DeleteExpired(mock.Anything, mock.Anything, mock.Anything).Return(nil).Times(2)
	var rec repository.SessionRecord
	expectInsert(repo, &rec)
	in := LoginInput{Username: "ada", Password: "correct horse"}

	first, err := svc.Login(t.Context(), in)
	require.NoError(t, err)
	second, err := svc.Login(t.Context(), in)
	require.NoError(t, err)

	assert.NotEqual(t, first.Token, second.Token)
	assert.NotEqual(t, first.ID, second.ID)
}

// TestSessionService_Login_EndsPresentedSession checks that a login ends the session of the token that the
// request carries, so that a planted token can't become logged in, and ignores a value that's no token.
func TestSessionService_Login_EndsPresentedSession(t *testing.T) {
	t.Parallel()
	t.Run("token", func(t *testing.T) {
		t.Parallel()
		svc, repo, verifier := newTestService(t)
		expectLogin(repo, verifier)
		repo.EXPECT().DeleteByHash(mock.Anything, hashOf(presentedToken)).Return(nil)
		var rec repository.SessionRecord
		expectInsert(repo, &rec)

		_, err := svc.Login(t.Context(), LoginInput{
			Username: "ada", Password: "correct horse", PresentedToken: presentedToken,
		})

		require.NoError(t, err)
	})
	t.Run("not a token", func(t *testing.T) {
		t.Parallel()
		// The mock fails the test on a DeleteByHash.
		svc, repo, verifier := newTestService(t)
		expectLogin(repo, verifier)
		var rec repository.SessionRecord
		expectInsert(repo, &rec)

		_, err := svc.Login(t.Context(), LoginInput{
			Username: "ada", Password: "correct horse", PresentedToken: "psk_APIKEY",
		})

		require.NoError(t, err)
	})
}

// TestSessionService_Login_Rejected checks that a rejection of the verifier becomes the service's own, with
// its reason and identity, and that it writes nothing.
func TestSessionService_Login_Rejected(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		cause *passwordservice.RejectedError
		want  RejectedError
	}{
		{
			name:  "unknown",
			cause: &passwordservice.RejectedError{Reason: passwordservice.ErrUnknownCredentials},
			want:  RejectedError{Reason: ErrUnknownCredentials},
		},
		{
			name:  "invalid",
			cause: &passwordservice.RejectedError{IdentityID: identityID, Reason: passwordservice.ErrInvalidPassword},
			want:  RejectedError{IdentityID: identityID, Reason: ErrInvalidPassword},
		},
		{
			name:  "disabled",
			cause: &passwordservice.RejectedError{IdentityID: identityID, Reason: passwordservice.ErrDisabledIdentity},
			want:  RejectedError{IdentityID: identityID, Reason: ErrDisabledIdentity},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The repository mock fails the test on any call.
			svc, _, verifier := newTestService(t)
			verifier.EXPECT().Verify(mock.Anything, "ada", "wrong").
				Return(passwordservice.Verified{}, fmt.Errorf("verify: %w", tt.cause))

			_, err := svc.Login(t.Context(), LoginInput{Username: "ada", Password: "wrong", PresentedToken: presentedToken})

			rejected, ok := errors.AsType[*RejectedError](err)
			require.True(t, ok, "a *RejectedError: %v", err)
			assert.Equal(t, tt.want, *rejected)
			servicetest.AssertTranslated(t, err, tt.want.Reason, tt.cause.Reason)
		})
	}
}

// TestSessionService_Login_ChangedMeanwhile checks that a login whose password is changed or deleted after it was
// verified is rejected like a wrong password, and one whose identity is disabled since like that of a disabled
// identity, so that no session outlasts the change.
func TestSessionService_Login_ChangedMeanwhile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		cause  error
		reason error
	}{
		{cause: repository.ErrPasswordChanged, reason: ErrInvalidPassword},
		{cause: repository.ErrIdentityDisabled, reason: ErrDisabledIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.cause.Error(), func(t *testing.T) {
			t.Parallel()
			svc, repo, verifier := newTestService(t)
			expectLogin(repo, verifier)
			repo.EXPECT().Insert(mock.Anything, mock.Anything, passwordHash).
				Return(repository.SessionRecord{}, fmt.Errorf("insert: %w", tt.cause))

			_, err := svc.Login(t.Context(), LoginInput{Username: "ada", Password: "correct horse"})

			rejected, ok := errors.AsType[*RejectedError](err)
			require.True(t, ok, "a *RejectedError: %v", err)
			assert.Equal(t, RejectedError{IdentityID: identityID, Reason: tt.reason}, *rejected)
			servicetest.AssertTranslated(t, err, tt.reason, tt.cause)
		})
	}
}

// TestSessionService_Login_RehashFailed checks that a login succeeds when its password couldn't be rehashed,
// and passes the failure on.
func TestSessionService_Login_RehashFailed(t *testing.T) {
	t.Parallel()
	svc, repo, verifier := newTestService(t)
	verifier.EXPECT().Verify(mock.Anything, "ada", "correct horse").Return(passwordservice.Verified{
		IdentityID: identityID, PasswordHash: passwordHash, RehashErr: errDB,
	}, nil)
	repo.EXPECT().DeleteExpired(mock.Anything, now, now.Add(-time.Hour)).Return(nil)
	var rec repository.SessionRecord
	expectInsert(repo, &rec)

	got, err := svc.Login(t.Context(), LoginInput{Username: "ada", Password: "correct horse"})

	require.NoError(t, err)
	assert.Equal(t, rec.ID, got.ID)
	assert.ErrorIs(t, got.RehashErr, errDB)
}

// TestSessionService_Login_UserAgent checks that a session stores its User-Agent as valid UTF-8 without control
// characters, and no more than 512 bytes of it, which PostgreSQL could otherwise reject or store at any size.
func TestSessionService_Login_UserAgent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, userAgent, want string
	}{
		{name: "plain", userAgent: "Mozilla/5.0 (X11; Linux x86_64)", want: "Mozilla/5.0 (X11; Linux x86_64)"},
		{name: "empty", userAgent: "", want: ""},
		{name: "invalid UTF-8", userAgent: "curl/\xff\xfe8.0", want: "curl/\uFFFD8.0"},
		{name: "control characters", userAgent: "curl/8.0\x00\x1b[31m\x7f", want: "curl/8.0[31m"},
		{name: "valid UTF-8", userAgent: "Bücherwurm/1.0 😀", want: "Bücherwurm/1.0 😀"},
		{name: "long", userAgent: strings.Repeat("a", 600), want: strings.Repeat("a", 512)},
		// A 4-byte character that would straddle the limit is left out whole.
		{name: "cut at a character", userAgent: strings.Repeat("a", 510) + "😀", want: strings.Repeat("a", 510)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, verifier := newTestService(t)
			expectLogin(repo, verifier)
			var rec repository.SessionRecord
			expectInsert(repo, &rec)

			_, err := svc.Login(t.Context(), LoginInput{Username: "ada", Password: "correct horse", UserAgent: tt.userAgent})
			require.NoError(t, err)

			assert.Equal(t, tt.want, rec.UserAgent)
			assert.True(t, utf8.ValidString(rec.UserAgent))
		})
	}
}

func TestSessionService_Login_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		expect func(repo *mocks.MockSessionRepository, verifier *passwordmocks.MockVerifier)
	}{
		{
			name: "verify",
			expect: func(_ *mocks.MockSessionRepository, verifier *passwordmocks.MockVerifier) {
				verifier.EXPECT().Verify(mock.Anything, "ada", "correct horse").Return(passwordservice.Verified{}, errDB)
			},
		},
		{
			name: "delete expired",
			expect: func(repo *mocks.MockSessionRepository, verifier *passwordmocks.MockVerifier) {
				verifier.EXPECT().Verify(mock.Anything, "ada", "correct horse").Return(verified, nil)
				repo.EXPECT().DeleteExpired(mock.Anything, mock.Anything, mock.Anything).Return(errDB)
			},
		},
		{
			name: "delete presented",
			expect: func(repo *mocks.MockSessionRepository, verifier *passwordmocks.MockVerifier) {
				expectLogin(repo, verifier)
				repo.EXPECT().DeleteByHash(mock.Anything, mock.Anything).Return(errDB)
			},
		},
		{
			name: "insert",
			expect: func(repo *mocks.MockSessionRepository, verifier *passwordmocks.MockVerifier) {
				expectLogin(repo, verifier)
				repo.EXPECT().DeleteByHash(mock.Anything, mock.Anything).Return(nil)
				repo.EXPECT().Insert(mock.Anything, mock.Anything, passwordHash).Return(repository.SessionRecord{}, errDB)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, verifier := newTestService(t)
			tt.expect(repo, verifier)

			_, err := svc.Login(t.Context(), LoginInput{
				Username: "ada", Password: "correct horse", PresentedToken: presentedToken,
			})

			require.ErrorIs(t, err, errDB)
			assert.NotErrorIs(t, err, ErrUnknownCredentials)
		})
	}
}

func TestSessionService_Authenticate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		lastSeenAt time.Time
		// updated tells that the last use is written.
		updated bool
	}{
		{name: "seen recently", lastSeenAt: now.Add(-lastSeenInterval + time.Microsecond), updated: false},
		{name: "seen a minute ago", lastSeenAt: now.Add(-lastSeenInterval), updated: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test on an UpdateLastSeen that it doesn't expect.
			svc, repo, _ := newTestService(t)
			repo.EXPECT().GetByHash(mock.Anything, hashOf(presentedToken)).
				Return(credential(storedRecord(now.Add(-time.Hour), tt.lastSeenAt)), nil)
			if tt.updated {
				repo.EXPECT().UpdateLastSeen(mock.Anything, sessionID, now).Return(nil)
			}

			got, err := svc.Authenticate(t.Context(), presentedToken)
			require.NoError(t, err)

			assert.Equal(t, AuthenticatedSession{ID: sessionID, IdentityID: identityID}, got)
		})
	}
}

func TestSessionService_Authenticate_Malformed(t *testing.T) {
	t.Parallel()
	// The mock fails the test on any call.
	svc, _, _ := newTestService(t)

	for _, token := range []string{"", "psk_APIKEY", "PSS_TOKEN"} {
		_, err := svc.Authenticate(t.Context(), token)

		assert.ErrorIs(t, err, ErrMalformedToken, token)
	}
}

func TestSessionService_Authenticate_Unknown(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	repo.EXPECT().GetByHash(mock.Anything, hashOf(presentedToken)).
		Return(repository.CredentialRecord{}, fmt.Errorf("get: %w", repository.ErrNotFound))

	_, err := svc.Authenticate(t.Context(), presentedToken)

	servicetest.AssertTranslated(t, err, ErrUnknownToken, repository.ErrNotFound)
}

// TestSessionService_Authenticate_Expired checks both limits at their bounds: a session has expired once
// either is reached.
func TestSessionService_Authenticate_Expired(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		rec  repository.SessionRecord
	}{
		{name: "idle", rec: storedRecord(now.Add(-2*time.Hour), now.Add(-time.Hour))},
		{name: "too old", rec: storedRecord(now.Add(-24*time.Hour), now)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test on an UpdateLastSeen.
			svc, repo, _ := newTestService(t)
			repo.EXPECT().GetByHash(mock.Anything, hashOf(presentedToken)).Return(credential(tt.rec), nil)

			_, err := svc.Authenticate(t.Context(), presentedToken)

			assert.ErrorIs(t, err, ErrExpiredSession)
		})
	}
}

func TestSessionService_Authenticate_DisabledIdentity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		rec  repository.SessionRecord
		want error
	}{
		// Its last use is due to be written.
		{name: "valid session", rec: storedRecord(now.Add(-time.Hour), now.Add(-time.Hour/2)), want: ErrDisabledIdentity},
		{name: "expired session", rec: storedRecord(now.Add(-24*time.Hour), now), want: ErrExpiredSession},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test on an UpdateLastSeen.
			svc, repo, _ := newTestService(t)
			repo.EXPECT().GetByHash(mock.Anything, hashOf(presentedToken)).
				Return(repository.CredentialRecord{SessionRecord: tt.rec, IdentityDisabled: true}, nil)

			got, err := svc.Authenticate(t.Context(), presentedToken)

			assert.Equal(t, AuthenticatedSession{}, got)
			require.ErrorIs(t, err, tt.want)
			assert.ErrorContains(t, err, sessionID.String(), "the logs must tell which session was rejected")
		})
	}
}

func TestSessionService_Authenticate_Errors(t *testing.T) {
	t.Parallel()
	t.Run("get", func(t *testing.T) {
		t.Parallel()
		svc, repo, _ := newTestService(t)
		repo.EXPECT().GetByHash(mock.Anything, mock.Anything).Return(repository.CredentialRecord{}, errDB)

		_, err := svc.Authenticate(t.Context(), presentedToken)

		require.ErrorIs(t, err, errDB)
		assert.NotErrorIs(t, err, ErrUnknownToken)
	})
	t.Run("update last seen", func(t *testing.T) {
		t.Parallel()
		svc, repo, _ := newTestService(t)
		repo.EXPECT().GetByHash(mock.Anything, mock.Anything).
			Return(credential(storedRecord(now.Add(-time.Hour), now.Add(-time.Hour/2))), nil)
		repo.EXPECT().UpdateLastSeen(mock.Anything, sessionID, now).Return(errDB)

		_, err := svc.Authenticate(t.Context(), presentedToken)

		assert.ErrorIs(t, err, errDB)
	})
}

// TestSessionService_ErrorsHoldNoSecrets checks that no error holds the username, the password or a token.
func TestSessionService_ErrorsHoldNoSecrets(t *testing.T) {
	t.Parallel()
	svc, repo, verifier := newTestService(t)
	verifier.EXPECT().Verify(mock.Anything, "ada", "correct horse").
		Return(passwordservice.Verified{}, &passwordservice.RejectedError{Reason: passwordservice.ErrUnknownCredentials})
	repo.EXPECT().GetByHash(mock.Anything, mock.Anything).
		Return(credential(storedRecord(now.Add(-48*time.Hour), now)), nil)

	_, loginErr := svc.Login(t.Context(), LoginInput{Username: "ada", Password: "correct horse"})
	_, authErr := svc.Authenticate(t.Context(), presentedToken)

	for _, err := range []error{loginErr, authErr} {
		require.Error(t, err)
		for _, secret := range []string{"ada", "horse", "PRESENTEDTOKEN"} {
			assert.NotContains(t, err.Error(), secret)
		}
	}
}

func TestSessionService_GetCurrent(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	rec := storedRecord(now.Add(-time.Hour), now)
	repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(rec, nil)

	got, err := svc.GetCurrent(t.Context(), identityID, sessionID)
	require.NoError(t, err)

	assert.Equal(t, CurrentSession{
		ID: sessionID, IdentityID: identityID, CreatedAt: rec.CreatedAt, LastSeenAt: now, ExpiresAt: rec.ExpiresAt,
	}, got)
}

func TestSessionService_GetCurrent_NotFound(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	repo.EXPECT().Get(mock.Anything, identityID, sessionID).
		Return(repository.SessionRecord{}, fmt.Errorf("get: %w", repository.ErrNotFound))

	_, err := svc.GetCurrent(t.Context(), identityID, sessionID)

	servicetest.AssertTranslated(t, err, ErrSessionNotFound, repository.ErrNotFound)
}

func TestSessionService_DeleteCurrent(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	repo.EXPECT().Delete(mock.Anything, identityID, sessionID).Return(nil)

	require.NoError(t, svc.DeleteCurrent(t.Context(), identityID, sessionID))
}

func TestSessionService_DeleteCurrent_NotFound(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	repo.EXPECT().Delete(mock.Anything, identityID, sessionID).Return(fmt.Errorf("delete: %w", repository.ErrNotFound))

	err := svc.DeleteCurrent(t.Context(), identityID, sessionID)

	servicetest.AssertTranslated(t, err, ErrSessionNotFound, repository.ErrNotFound)
}

func TestSessionService_EndSessions(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	repo.EXPECT().DeleteByIdentity(mock.Anything, identityID).Return(nil)

	require.NoError(t, svc.EndSessions(t.Context(), identityID))
}

func TestSessionService_EndSessions_Fails(t *testing.T) {
	t.Parallel()
	svc, repo, _ := newTestService(t)
	repo.EXPECT().DeleteByIdentity(mock.Anything, identityID).Return(errDB)

	assert.ErrorIs(t, svc.EndSessions(t.Context(), identityID), errDB)
}
