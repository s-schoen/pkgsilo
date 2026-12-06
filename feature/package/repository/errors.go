package repository

import (
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"pkgsilo/core/blobstore"
)

var (
	// ErrNotFound is returned when the repository has no package record with the requested ID or identity.
	ErrNotFound = errors.New("package record not found")
	// ErrDuplicate is returned when the repository already has a package record with the name, version and
	// architecture.
	ErrDuplicate = errors.New("duplicate package")
	// ErrRepositoryNotFound is returned when a package record refers to a repository that doesn't exist.
	ErrRepositoryNotFound = errors.New("repository of the package record not found")
	// ErrDistributionNotFound is returned when the repository of a package has no distribution with a name to
	// publish it into.
	ErrDistributionNotFound = errors.New("distribution of the publication not found")
	// ErrNotPublished is returned when a package isn't published in the distribution to take it out of.
	ErrNotPublished = errors.New("package not published")
	// ErrFileNotFound is returned when no file is stored for the package.
	ErrFileNotFound = errors.New("package file not found")
)

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

// constraint is a constraint of the packages table, by the SQLSTATE of its violation and its name.
type constraint struct {
	code, name string
}

// constraintErrors are the repository errors of the constraints whose violations have a repository meaning.
var constraintErrors = map[constraint]error{
	{uniqueViolation, "packages_repository_id_name_version_architecture_key"}: ErrDuplicate,
	{foreignKeyViolation, "packages_repository_id_fkey"}:                      ErrRepositoryNotFound,
	{foreignKeyViolation, "publications_package_fkey"}:                        ErrNotFound,
	{foreignKeyViolation, "publications_distribution_fkey"}:                   ErrDistributionNotFound,
}

// translateError replaces PostgreSQL errors that have a repository meaning with their repository errors.
func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}

	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	if translated, ok := constraintErrors[constraint{pgErr.Code, pgErr.ConstraintName}]; ok {
		return translated
	}

	return err
}

// translateFileError replaces the blob store's errors that have a repository meaning with their repository
// errors.
func translateFileError(err error) error {
	if errors.Is(err, blobstore.ErrNotFound) {
		return ErrFileNotFound
	}

	return err
}
