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
)

const (
	uniqueViolation = "23505"
	checkViolation  = "23514"

	nameUniqueKeyName = "repositories_name_key"
	formatCheckName   = "repositories_format_check"
)

// translateError replaces PostgreSQL errors that have a repository meaning with their repository errors.
func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}

	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	switch {
	case pgErr.Code == uniqueViolation && pgErr.ConstraintName == nameUniqueKeyName:
		return ErrDuplicateName
	case pgErr.Code == checkViolation && pgErr.ConstraintName == formatCheckName:
		return ErrInvalidFormat
	default:
		return err
	}
}
