package service

import (
	"errors"
	"fmt"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/feature/package/repository"
	repositoryservice "pkgsilo/feature/repository/service"
)

var (
	// ErrRepositoryNotFound is returned when no repository has the requested ID, or the actor may not read it.
	ErrRepositoryNotFound = errors.New("repository not found")
	// ErrPackageNotFound is returned when the repository has no package with the requested ID, or the actor may
	// not read it.
	ErrPackageNotFound = errors.New("package not found")
	// ErrPackageExists is returned when the repository already has a package with the name, version and
	// architecture of an upload, but with other bytes.
	ErrPackageExists = errors.New("package already exists")
	// ErrPackageTooLarge is returned when an upload is larger than the largest package allowed.
	ErrPackageTooLarge = errors.New("package too large")
	// ErrDistributionNotFound is returned when the repository has no distribution with a name that a request
	// names, or the actor may not read the repository's distributions.
	ErrDistributionNotFound = errors.New("distribution not found")
	// ErrPackageNotPublished is returned when a package to take out of a distribution isn't published in it.
	ErrPackageNotPublished = errors.New("package not published")
	// ErrVersionTooOld is wrapped by a *VersionTooOldError.
	ErrVersionTooOld = errors.New("version too old")
	// ErrInvalidPackage is wrapped by an *InvalidPackageError.
	ErrInvalidPackage = errors.New("invalid package")
	// ErrSigningKeyExpired is wrapped by a *SigningKeyExpiredError.
	ErrSigningKeyExpired = errors.New("signing key expired")
)

// SigningKeyExpiredError is returned when a change would rebuild the indexes of distributions, but the signing key
// that their repository links has expired, so that they can't be signed: nothing changed. It wraps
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

// VersionTooOldError is returned when a change would publish a package into a distribution that wouldn't keep it,
// since the distribution holds as many higher versions of the package as its limit allows: nothing changed. It wraps
// ErrVersionTooOld.
type VersionTooOldError struct {
	// Name and Version are those of the package, each hidden from an actor that may publish it, but not read the
	// field.
	Name, Version authz.Field[string]
	// Distribution is the name of the distribution, and MaxVersions its limit.
	Distribution string
	MaxVersions  int
}

func (e *VersionTooOldError) Error() string {
	return fmt.Sprintf("the version isn't among the %d highest ones that the distribution %s keeps",
		e.MaxVersions, e.Distribution)
}

func (*VersionTooOldError) Unwrap() error {
	return ErrVersionTooOld
}

// InvalidPackageError is returned when an upload isn't a valid package of its repository's format. It wraps
// ErrInvalidPackage.
type InvalidPackageError struct {
	// Reason says what's wrong with the file, for the client, such as `invalid deb package: not an ar archive`.
	Reason string
}

func (e *InvalidPackageError) Error() string {
	return e.Reason
}

func (*InvalidPackageError) Unwrap() error {
	return ErrInvalidPackage
}

// translateError replaces repository errors, and those of the repository feature, with their domain errors.
// repository.ErrFileNotFound stays as it is: a package's file is deleted after its record, so a record without
// one is a lost file, answered like an unexpected error.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrPackageNotFound
	case errors.Is(err, repository.ErrDuplicate):
		return ErrPackageExists
	case errors.Is(err, repository.ErrRepositoryNotFound), errors.Is(err, repositoryservice.ErrRepositoryNotFound):
		return ErrRepositoryNotFound
	case errors.Is(err, repository.ErrDistributionNotFound):
		return ErrDistributionNotFound
	case errors.Is(err, repository.ErrNotPublished):
		return ErrPackageNotPublished
	default:
		return err
	}
}
