package service

import (
	"errors"
	"fmt"
	"uuid"

	"pkgsilo/feature/repository/repository"
	signingkeyservice "pkgsilo/feature/signingkey/service"
)

var (
	// ErrRepositoryNotFound is returned when no repository has the requested ID, or the actor may not read it.
	ErrRepositoryNotFound = errors.New("repository not found")
	// ErrRepositoryNameTaken is returned when another repository already has the name.
	ErrRepositoryNameTaken = errors.New("repository name already taken")
	// ErrDistributionNameTaken is returned when the repository already has a distribution with the name.
	ErrDistributionNameTaken = errors.New("distribution name already taken")
	// ErrDistributionNotFound is returned when the repository has no distribution with the name.
	ErrDistributionNotFound = errors.New("distribution not found")
	// ErrSigningKeyNotFound is returned when no signing key has the ID that a repository is linked to, or the
	// actor may not read it.
	ErrSigningKeyNotFound = errors.New("signing key not found")
	// ErrSigningKeyExpired is returned when the signing key that a repository is linked to has expired, and so
	// can't sign. A change that the key would have to sign the indexes of wraps it in a *SigningKeyExpiredError.
	ErrSigningKeyExpired = errors.New("signing key expired")
)

// SigningKeyExpiredError is returned when a change would rebuild the indexes of a repository's distributions, but
// the signing key that the repository links has expired, so that they can't be signed: nothing changed. It wraps
// ErrSigningKeyExpired.
type SigningKeyExpiredError struct {
	// SigningKeyID is the ID of the expired key.
	SigningKeyID uuid.UUID
}

func (e *SigningKeyExpiredError) Error() string {
	return fmt.Sprintf("signing key %s expired", e.SigningKeyID)
}

func (*SigningKeyExpiredError) Unwrap() error {
	return ErrSigningKeyExpired
}

// translateError replaces repository errors, and those of the signing key feature, with their domain errors.
// repository.ErrInvalidFormat stays as it is: the transports validate the format with FormatRules, so it reveals
// a bug and is answered like one.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrRepositoryNotFound
	case errors.Is(err, repository.ErrDuplicateName):
		return ErrRepositoryNameTaken
	case errors.Is(err, repository.ErrDuplicateDistributionName):
		return ErrDistributionNameTaken
	case errors.Is(err, repository.ErrDistributionNotFound):
		return ErrDistributionNotFound
	case errors.Is(err, repository.ErrSigningKeyNotFound), errors.Is(err, signingkeyservice.ErrSigningKeyNotFound):
		return ErrSigningKeyNotFound
	case errors.Is(err, signingkeyservice.ErrSigningKeyExpired):
		return ErrSigningKeyExpired
	default:
		return err
	}
}
