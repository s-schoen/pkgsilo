package repository

import (
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrNotFound is returned when no signing key record has the requested ID.
	ErrNotFound = errors.New("signing key record not found")
	// ErrDuplicateName is returned when another signing key record already has the name.
	ErrDuplicateName = errors.New("duplicate signing key name")
	// ErrDuplicateFingerprint is returned when another signing key record already has the fingerprint.
	ErrDuplicateFingerprint = errors.New("duplicate signing key fingerprint")
	// ErrInvalidOrigin is returned when a signing key record has an origin that the table doesn't accept, which is
	// a bug in the caller.
	ErrInvalidOrigin = errors.New("invalid signing key origin")
	// ErrInUse is returned when a signing key record to delete is linked by a repository.
	ErrInUse = errors.New("signing key record in use")
)

const (
	uniqueViolation   = "23505"
	checkViolation    = "23514"
	restrictViolation = "23001"
)

// constraint is a constraint of the signing_keys table, or one that references it, by the SQLSTATE of its
// violation and its name.
type constraint struct {
	code, name string
}

// constraintErrors are the repository errors of the constraints whose violations have a repository meaning.
var constraintErrors = map[constraint]error{
	{uniqueViolation, "signing_keys_name_key"}:        ErrDuplicateName,
	{uniqueViolation, "signing_keys_fingerprint_key"}: ErrDuplicateFingerprint,
	{checkViolation, "signing_keys_origin_check"}:     ErrInvalidOrigin,
	// The repositories' reference restricts deletes. Deletes are the only writes that violate it here.
	{restrictViolation, "repositories_signing_key_id_fkey"}: ErrInUse,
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
