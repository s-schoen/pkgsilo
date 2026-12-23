package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/password/repository"
	"pkgsilo/feature/password/repository/mocks"
	"pkgsilo/test/servicetest"
)

// newTestVerifier returns a verifier on a mock repository.
func newTestVerifier(t *testing.T) (Verifier, *mocks.MockPasswordRepository) {
	t.Helper()

	repo := mocks.NewMockPasswordRepository(t)

	return NewVerifier(repo), repo
}

// expectCredentials makes the repository return the identity with the username ada and the given hash.
func expectCredentials(repo *mocks.MockPasswordRepository, hash *string) {
	repo.EXPECT().GetCredentials(mock.Anything, "ada").
		Return(repository.CredentialsRecord{IdentityID: identityID, Hash: hash}, nil)
}

// expectDisabledCredentials is like expectCredentials for a disabled identity.
func expectDisabledCredentials(repo *mocks.MockPasswordRepository, hash *string) {
	repo.EXPECT().GetCredentials(mock.Anything, "ada").
		Return(repository.CredentialsRecord{IdentityID: identityID, Hash: hash, Disabled: true}, nil)
}

func TestVerifier_Verify(t *testing.T) {
	t.Parallel()
	// The mock fails the test on a rehash, which a current hash doesn't need.
	verifier, repo := newTestVerifier(t)
	expectCredentials(repo, new(storedHash))

	got, err := verifier.Verify(t.Context(), "ada", currentPassword)
	require.NoError(t, err)

	assert.Equal(t, Verified{IdentityID: identityID, PasswordHash: storedHash}, got)
}

// TestVerifier_Verify_Rejected checks that a rejection tells its reason and the identity, if one has the
// username, and returns no identity to authenticate as.
func TestVerifier_Verify_Rejected(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		expect   func(repo *mocks.MockPasswordRepository)
		password string
		want     RejectedError
	}{
		{
			name: "unknown identity",
			expect: func(repo *mocks.MockPasswordRepository) {
				repo.EXPECT().GetCredentials(mock.Anything, "ada").Return(repository.CredentialsRecord{},
					fmt.Errorf("get credentials: %w", repository.ErrIdentityNotFound))
			},
			password: currentPassword,
			want:     RejectedError{IdentityID: uuid.Nil(), Reason: ErrUnknownCredentials},
		},
		{
			name:     "no password",
			expect:   func(repo *mocks.MockPasswordRepository) { expectCredentials(repo, nil) },
			password: currentPassword,
			want:     RejectedError{IdentityID: identityID, Reason: ErrUnknownCredentials},
		},
		{
			name:     "wrong password",
			expect:   func(repo *mocks.MockPasswordRepository) { expectCredentials(repo, new(storedHash)) },
			password: "correct horse ",
			want:     RejectedError{IdentityID: identityID, Reason: ErrInvalidPassword},
		},
		{
			name:     "empty password",
			expect:   func(repo *mocks.MockPasswordRepository) { expectCredentials(repo, new(storedHash)) },
			password: "",
			want:     RejectedError{IdentityID: identityID, Reason: ErrInvalidPassword},
		},
		{
			name:     "disabled identity",
			expect:   func(repo *mocks.MockPasswordRepository) { expectDisabledCredentials(repo, new(storedHash)) },
			password: currentPassword,
			want:     RejectedError{IdentityID: identityID, Reason: ErrDisabledIdentity},
		},
		{
			name: "disabled identity with an outdated hash",
			expect: func(repo *mocks.MockPasswordRepository) {
				expectDisabledCredentials(repo, new(hashWith(outdatedParams)))
			},
			password: currentPassword,
			want:     RejectedError{IdentityID: identityID, Reason: ErrDisabledIdentity},
		},
		{
			name:     "wrong password of a disabled identity",
			expect:   func(repo *mocks.MockPasswordRepository) { expectDisabledCredentials(repo, new(storedHash)) },
			password: "wrong",
			want:     RejectedError{IdentityID: identityID, Reason: ErrInvalidPassword},
		},
		{
			name:     "no password of a disabled identity",
			expect:   func(repo *mocks.MockPasswordRepository) { expectDisabledCredentials(repo, nil) },
			password: currentPassword,
			want:     RejectedError{IdentityID: identityID, Reason: ErrUnknownCredentials},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test on a rehash.
			verifier, repo := newTestVerifier(t)
			tt.expect(repo)

			got, err := verifier.Verify(t.Context(), "ada", tt.password)

			assert.Equal(t, Verified{}, got)
			rejected, ok := errors.AsType[*RejectedError](err)
			require.True(t, ok, "%v is no *RejectedError", err)
			assert.Equal(t, tt.want, *rejected)
			require.ErrorIs(t, err, tt.want.Reason)
			assert.NotContains(t, err.Error(), "ada")
			assert.NotContains(t, err.Error(), "horse")
		})
	}
}

// TestVerifier_Verify_RejectedStillHashes checks that a username without a password, and one of a disabled
// identity, is checked with a hash too, so that it takes as long as a wrong password: a canceled request fails
// before it hashes, instead of being rejected.
func TestVerifier_Verify_RejectedStillHashes(t *testing.T) {
	t.Parallel()
	tests := map[string]func(repo *mocks.MockPasswordRepository){
		"unknown identity": func(repo *mocks.MockPasswordRepository) {
			repo.EXPECT().GetCredentials(mock.Anything, "ada").Return(repository.CredentialsRecord{},
				fmt.Errorf("get credentials: %w", repository.ErrIdentityNotFound))
		},
		"no password": func(repo *mocks.MockPasswordRepository) { expectCredentials(repo, nil) },
		"disabled identity": func(repo *mocks.MockPasswordRepository) {
			expectDisabledCredentials(repo, new(storedHash))
		},
	}
	for name, expect := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			verifier, repo := newTestVerifier(t)
			expect(repo)
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			_, err := verifier.Verify(ctx, "ada", currentPassword)

			require.ErrorIs(t, err, context.Canceled)
			require.NotErrorIs(t, err, ErrUnknownCredentials)
			require.NotErrorIs(t, err, ErrDisabledIdentity)
		})
	}
}

// TestVerifier_Verify_Rehash checks that a password whose hash has outdated parameters is rehashed with the
// current ones once it's verified, in place of the old hash only.
func TestVerifier_Verify_Rehash(t *testing.T) {
	t.Parallel()
	verifier, repo := newTestVerifier(t)
	outdated := hashWith(outdatedParams)
	expectCredentials(repo, &outdated)
	var newHash string
	repo.EXPECT().UpdateHash(mock.Anything, identityID, outdated, servicetest.Capture(&newHash)).Return(true, nil)

	got, err := verifier.Verify(t.Context(), "ada", currentPassword)
	require.NoError(t, err)

	assert.Equal(t, Verified{IdentityID: identityID, PasswordHash: newHash}, got,
		"the password has the new hash once it's verified")
	assertHashOf(t, currentPassword, newHash)
}

// TestVerifier_Verify_ChangedMeanwhile checks that a password that changed between being read and rehashed
// still verifies with the hash it was read with: the change wins, and what the login creates must not outlast
// it.
func TestVerifier_Verify_ChangedMeanwhile(t *testing.T) {
	t.Parallel()
	verifier, repo := newTestVerifier(t)
	outdated := hashWith(outdatedParams)
	expectCredentials(repo, &outdated)
	repo.EXPECT().UpdateHash(mock.Anything, identityID, outdated, mock.Anything).Return(false, nil)

	got, err := verifier.Verify(t.Context(), "ada", currentPassword)
	require.NoError(t, err)

	assert.Equal(t, Verified{IdentityID: identityID, PasswordHash: outdated}, got)
}

// TestVerifier_Verify_RehashFails checks that a password verifies with its old hash when the rehash fails,
// which Verify reports without failing.
func TestVerifier_Verify_RehashFails(t *testing.T) {
	t.Parallel()
	outdated := hashWith(outdatedParams)
	verifier, repo := newTestVerifier(t)
	expectCredentials(repo, &outdated)
	repo.EXPECT().UpdateHash(mock.Anything, identityID, outdated, mock.Anything).Return(false, errDB)

	got, err := verifier.Verify(t.Context(), "ada", currentPassword)
	require.NoError(t, err, "a correct password must verify without its rehash")

	assert.Equal(t, identityID, got.IdentityID)
	assert.Equal(t, outdated, got.PasswordHash)
	require.ErrorIs(t, got.RehashErr, errDB)
	assert.NotContains(t, got.RehashErr.Error(), "horse")
}

// TestVerifier_Verify_WrongPasswordIsNotRehashed checks that only a verified password is rehashed.
func TestVerifier_Verify_WrongPasswordIsNotRehashed(t *testing.T) {
	t.Parallel()
	// The mock fails the test on a rehash.
	verifier, repo := newTestVerifier(t)
	outdated := hashWith(outdatedParams)
	expectCredentials(repo, &outdated)

	_, err := verifier.Verify(t.Context(), "ada", "wrong")

	assert.ErrorIs(t, err, ErrInvalidPassword)
}

func TestVerifier_Verify_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		expect func(repo *mocks.MockPasswordRepository)
		want   error
	}{
		{
			name: "lookup fails",
			expect: func(repo *mocks.MockPasswordRepository) {
				repo.EXPECT().GetCredentials(mock.Anything, "ada").Return(repository.CredentialsRecord{}, errDB)
			},
			want: errDB,
		},
		{
			name:   "malformed hash",
			expect: func(repo *mocks.MockPasswordRepository) { expectCredentials(repo, new("$2a$10$bcrypt")) },
			want:   errMalformedHash,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			verifier, repo := newTestVerifier(t)
			tt.expect(repo)

			got, err := verifier.Verify(t.Context(), "ada", currentPassword)

			assert.Equal(t, Verified{}, got)
			require.ErrorIs(t, err, tt.want)
			require.NotErrorIs(t, err, ErrUnknownCredentials)
			assert.NotErrorIs(t, err, ErrInvalidPassword)
		})
	}
}
