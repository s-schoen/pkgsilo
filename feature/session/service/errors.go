package service

import (
	"errors"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/feature/session/repository"
)

var (
	// ErrSessionNotFound is returned when the identity has no session with the requested ID, the session has
	// expired, or the actor may not read it.
	ErrSessionNotFound = errors.New("session not found")
	// ErrIdentityNotFound is returned when the identity of a session doesn't exist, or the actor may not read
	// it.
	ErrIdentityNotFound = errors.New("identity not found")
	// ErrMalformedToken is returned when a presented token doesn't have the format of a token.
	ErrMalformedToken = errors.New("malformed token")
	// ErrUnknownToken is returned when a presented token belongs to no session.
	ErrUnknownToken = errors.New("unknown token")
	// ErrExpiredSession is returned when a presented token belongs to a session that has expired.
	ErrExpiredSession = errors.New("expired session")
	// ErrUnknownCredentials is the reason of a rejected login when no identity has the username, or the
	// identity has no password.
	ErrUnknownCredentials = errors.New("unknown credentials")
	// ErrInvalidPassword is the reason of a rejected login when the password doesn't match the identity's.
	ErrInvalidPassword = errors.New("invalid password")
	// ErrDisabledIdentity is returned when a presented token belongs to a session whose identity is disabled,
	// and is the reason of a rejected login when the password matches the identity's, but the identity is
	// disabled.
	ErrDisabledIdentity = errors.New("disabled identity")
)

// RejectedError reports that a login's username and password aren't accepted. It matches its Reason.
type RejectedError struct {
	// IdentityID is the identity with the username, or the nil UUID if no identity has it. It's for the
	// logs only: no session is created for it.
	IdentityID uuid.UUID
	// Reason is ErrUnknownCredentials, ErrInvalidPassword or ErrDisabledIdentity.
	Reason error
}

func (e *RejectedError) Error() string {
	return "login rejected: " + e.Reason.Error()
}

// Unwrap returns the reason.
func (e *RejectedError) Unwrap() error {
	return e.Reason
}

// translateError replaces the errors of the repository and of the owner loader with their domain errors.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrSessionNotFound
	case errors.Is(err, authz.ErrOwnerNotFound):
		return ErrIdentityNotFound
	default:
		return err
	}
}
