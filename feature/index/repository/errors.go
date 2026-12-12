package repository

import (
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"pkgsilo/core/blobstore"
)

var (
	// ErrNotFound is returned when a distribution has no current index version, or no file that a lookup asks
	// for.
	ErrNotFound = errors.New("index record not found")
	// ErrDistributionNotFound is returned when the repository has no distribution with a name that a lock asks
	// for.
	ErrDistributionNotFound = errors.New("distribution not found")
	// ErrPackageNotFound is returned when a version lists a package that doesn't exist, such as one deleted while
	// the version was built.
	ErrPackageNotFound = errors.New("package not found")
	// ErrDuplicateVersion is returned when the distribution already has a version with the number, which only a
	// build without the lock causes, a bug in the caller.
	ErrDuplicateVersion = errors.New("duplicate index version")
	// ErrFileNotFound is returned when the blob of an index file is missing.
	ErrFileNotFound = errors.New("index file not found")
)

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

// constraint is a constraint of the index tables, by the SQLSTATE of its violation and its name.
type constraint struct {
	code, name string
}

// constraintErrors are the repository errors of the constraints whose violations have a repository meaning.
var constraintErrors = map[constraint]error{
	// The index record of a version is missing if its distribution is gone, or was never locked.
	{foreignKeyViolation, "index_versions_index_fkey"}:                        ErrDistributionNotFound,
	{foreignKeyViolation, "indexes_distribution_fkey"}:                        ErrDistributionNotFound,
	{foreignKeyViolation, "index_version_packages_package_id_fkey"}:           ErrPackageNotFound,
	{uniqueViolation, "index_versions_repository_id_distribution_number_key"}: ErrDuplicateVersion,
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

// translateFileError replaces the blob store's errors that have a repository meaning with their repository errors.
func translateFileError(err error) error {
	if errors.Is(err, blobstore.ErrNotFound) {
		return ErrFileNotFound
	}

	return err
}
