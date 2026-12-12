package service

import (
	"errors"
	"fmt"
	"uuid"

	"pkgsilo/feature/index/repository"
	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
	signingkeyservice "pkgsilo/feature/signingkey/service"
)

var (
	// ErrRepositoryNotFound is returned when no repository has the requested ID.
	ErrRepositoryNotFound = errors.New("repository not found")
	// ErrDistributionNotFound is returned when the repository has no distribution with a name that a request
	// names.
	ErrDistributionNotFound = errors.New("distribution not found")
	// ErrIndexNotFound is returned when a distribution's index hasn't been built yet.
	ErrIndexNotFound = errors.New("index not found")
	// ErrFileNotFound is returned when an index has no file at the path that a client asks for, or a repository no
	// public key.
	ErrFileNotFound = errors.New("file not found")
	// ErrPackageNotFound is returned when a client asks for a package that isn't in the repository's pool, or that
	// no index that it may pull lists, or by another filename.
	ErrPackageNotFound = errors.New("package not found")
	// ErrSigningKeyExpired is wrapped by a *SigningKeyExpiredError.
	ErrSigningKeyExpired = errors.New("signing key expired")
)

// SigningKeyExpiredError is returned when the signing key that a repository links has expired, so that its
// indexes can't be signed, and so not built: nothing that would change them can change until the key is extended
// or unlinked. It wraps ErrSigningKeyExpired.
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

// translateError replaces repository errors, and those of the repository and package features, with their domain
// errors.
// repository.ErrPackageNotFound and repository.ErrDuplicateVersion stay as they are: the build reads the packages
// and the version under the lock, so they reveal a bug.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrDistributionNotFound),
		errors.Is(err, repositoryservice.ErrDistributionNotFound):
		return ErrDistributionNotFound
	case errors.Is(err, repositoryservice.ErrRepositoryNotFound),
		errors.Is(err, packageservice.ErrRepositoryNotFound):
		return ErrRepositoryNotFound
	case errors.Is(err, packageservice.ErrPackageNotFound):
		return ErrPackageNotFound
	default:
		return err
	}
}

// translateSignError replaces the signing key service's error for an expired key with a *SigningKeyExpiredError
// that names the key with the given ID.
func translateSignError(err error, signingKeyID uuid.UUID) error {
	if errors.Is(err, signingkeyservice.ErrSigningKeyExpired) {
		return &SigningKeyExpiredError{SigningKeyID: signingKeyID}
	}

	return err
}
