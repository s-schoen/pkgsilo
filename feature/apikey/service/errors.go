package service

import (
	"errors"

	"pkgsilo/core/authz"
	"pkgsilo/feature/apikey/repository"
)

var (
	// ErrAPIKeyNotFound is returned when the identity has no API key with the requested ID, or the actor
	// may not read it.
	ErrAPIKeyNotFound = errors.New("api key not found")
	// ErrIdentityNotFound is returned when the identity of an API key doesn't exist, or the actor may not
	// read it.
	ErrIdentityNotFound = errors.New("identity not found")
	// ErrMalformedKey is returned when a presented key doesn't have the format of a key.
	ErrMalformedKey = errors.New("malformed key")
	// ErrUnknownKey is returned when a presented key belongs to no API key.
	ErrUnknownKey = errors.New("unknown key")
	// ErrExpiredKey is returned when a presented key belongs to an API key that has expired.
	ErrExpiredKey = errors.New("expired key")
	// ErrDisabledIdentity is returned when a presented key belongs to an API key whose identity is disabled.
	ErrDisabledIdentity = errors.New("disabled identity")
)

// translateError replaces the errors of the repository and of the owner loader with their domain errors.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrAPIKeyNotFound
	case errors.Is(err, repository.ErrIdentityNotFound), errors.Is(err, authz.ErrOwnerNotFound):
		return ErrIdentityNotFound
	default:
		return err
	}
}
