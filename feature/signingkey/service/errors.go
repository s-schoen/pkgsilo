package service

import (
	"errors"
	"fmt"

	"pkgsilo/core/openpgp"
	"pkgsilo/feature/signingkey/repository"
)

var (
	// ErrSigningKeyNotFound is returned when no signing key has the requested ID, or the actor may not read it.
	ErrSigningKeyNotFound = errors.New("signing key not found")
	// ErrSigningKeyNameTaken is returned when another signing key already has the name.
	ErrSigningKeyNameTaken = errors.New("signing key name already taken")
	// ErrSigningKeyExists is returned when another signing key already has the fingerprint.
	ErrSigningKeyExists = errors.New("signing key already exists")
	// ErrSigningKeyInUse is returned when a signing key to delete is linked by a repository. It names no
	// repository, since the actor may not be allowed to read them.
	ErrSigningKeyInUse = errors.New("signing key in use")
	// ErrSigningKeyExpired is returned by CheckUse and Sign for a signing key that has expired, and so can't sign.
	ErrSigningKeyExpired = errors.New("signing key expired")
	// ErrInvalidUserID is wrapped by the error returned for a user name or email that can't form a user ID. The
	// error's text says why.
	ErrInvalidUserID = errors.New("invalid user ID")
	// ErrInvalidExpiry is wrapped by the error returned for an expiry that isn't in the future. The error's text
	// says why.
	ErrInvalidExpiry = errors.New("invalid expiry")
	// ErrExpiryUnchangeable is wrapped by the error returned for changing the expiry of a key whose primary key
	// holds no secret material, only a subkey that signs does, as when the primary key is kept offline: only the
	// primary key can re-issue the self-signatures.
	ErrExpiryUnchangeable = errors.New("expiry can't be changed")
	// ErrInvalidSigningKey is wrapped by an *InvalidSigningKeyError.
	ErrInvalidSigningKey = errors.New("invalid signing key")
	// ErrSecretChanged is returned by CheckSecret when stored private keys are sealed under another secret than
	// the configured one.
	ErrSecretChanged = errors.New("the signing key secret changed: the stored private keys were encrypted " +
		"under another SIGNING_KEY_SECRET, and rotating it isn't supported; start with the previous secret")
)

// InvalidSigningKeyError is returned when an imported text isn't a private key that can sign repositories. It wraps
// ErrInvalidSigningKey.
type InvalidSigningKeyError struct {
	// Reason says what's wrong with the key, for the client, such as `invalid OpenPGP key: revoked key: the key is
	// revoked`.
	Reason string
}

func (e *InvalidSigningKeyError) Error() string {
	return e.Reason
}

func (*InvalidSigningKeyError) Unwrap() error {
	return ErrInvalidSigningKey
}

// translateError replaces repository errors with their domain errors. repository.ErrInvalidOrigin stays as it
// is: the service sets the origin, so it reveals a bug and is answered like one.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrSigningKeyNotFound
	case errors.Is(err, repository.ErrDuplicateName):
		return ErrSigningKeyNameTaken
	case errors.Is(err, repository.ErrDuplicateFingerprint):
		return ErrSigningKeyExists
	case errors.Is(err, repository.ErrInUse):
		return ErrSigningKeyInUse
	default:
		return err
	}
}

// translateKeyError replaces the errors of core/openpgp about the caller's input with their domain errors, which
// keep the text that says why.
func translateKeyError(err error) error {
	switch {
	case errors.Is(err, openpgp.ErrInvalidUserID):
		return fmt.Errorf("%w: %w", ErrInvalidUserID, err)
	case errors.Is(err, openpgp.ErrInvalidExpiry):
		return fmt.Errorf("%w: %w", ErrInvalidExpiry, err)
	case errors.Is(err, openpgp.ErrInvalid):
		return &InvalidSigningKeyError{Reason: err.Error()}
	default:
		return err
	}
}

// translateExpiryError replaces the errors of changing the expiry of a stored key that answer the caller, about
// the expiry or what the key holds, with their domain errors, which keep the text that says why. Any other error,
// even one about the key's content, stays as it is: the key was valid when it was stored.
func translateExpiryError(err error) error {
	switch {
	case errors.Is(err, openpgp.ErrInvalidExpiry):
		return fmt.Errorf("%w: %w", ErrInvalidExpiry, err)
	case errors.Is(err, openpgp.ErrCannotCertify):
		return fmt.Errorf("%w: %w", ErrExpiryUnchangeable, err)
	default:
		return err
	}
}

// translateSignError replaces the error of core/openpgp for a key that expired, which a signing subkey can do
// before the key's own expiry, with ErrSigningKeyExpired. Any other error stays as it is: the key was valid when
// it was stored.
func translateSignError(err error) error {
	if errors.Is(err, openpgp.ErrKeyExpired) {
		return fmt.Errorf("%w: %w", ErrSigningKeyExpired, err)
	}

	return err
}
