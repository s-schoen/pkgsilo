package repository

import (
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrNotFound is returned when no repository record has the requested ID.
	ErrNotFound = errors.New("repository record not found")
	// ErrDuplicateName is returned when another repository record already has the name.
	ErrDuplicateName = errors.New("duplicate repository name")
	// ErrInvalidFormat is returned when a repository record has a format that the table doesn't accept, which
	// is a bug in the caller.
	ErrInvalidFormat = errors.New("invalid repository format")
	// ErrDuplicateDistributionName is returned when the repository already has a distribution record with the
	// name.
	ErrDuplicateDistributionName = errors.New("duplicate distribution name")
	// ErrDistributionNotFound is returned when the repository has no distribution record with the name.
	ErrDistributionNotFound = errors.New("distribution record not found")
	// ErrSigningKeyNotFound is returned when a repository record links a signing key that doesn't exist.
	ErrSigningKeyNotFound = errors.New("signing key record not found")
)

const (
	uniqueViolation     = "23505"
	checkViolation      = "23514"
	foreignKeyViolation = "23503"
)

// constraint is a constraint of the repositories and distributions tables, by the SQLSTATE of its
// violation and its name.
type constraint struct {
	code, name string
}

// constraintErrors are the repository errors of the constraints whose violations have a repository
// meaning.
var constraintErrors = map[constraint]error{
	{uniqueViolation, "repositories_name_key"}:                ErrDuplicateName,
	{checkViolation, "repositories_format_check"}:             ErrInvalidFormat,
	{uniqueViolation, "distributions_pkey"}:                   ErrDuplicateDistributionName,
	{foreignKeyViolation, "distributions_repository_id_fkey"}: ErrNotFound,
	{foreignKeyViolation, "repositories_signing_key_id_fkey"}: ErrSigningKeyNotFound,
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
