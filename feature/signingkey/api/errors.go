package api

import (
	"errors"
	"net/http"
	"slices"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/feature/signingkey/service"
)

// Problem types of the signing key endpoints.
var (
	signingKeyNotFoundType = envelope.DefineProblemType(
		"signing-key-not-found", "Signing key not found", http.StatusNotFound)
	signingKeyNameTakenType = envelope.DefineProblemType(
		"signing-key-name-taken", "Signing key name taken", http.StatusConflict)
	signingKeyExistsType = envelope.DefineProblemType(
		"signing-key-exists", "Signing key exists", http.StatusConflict)
	signingKeyInUseType = envelope.DefineProblemType(
		"signing-key-in-use", "Signing key in use", http.StatusConflict)
	invalidSigningKeyType = envelope.DefineProblemType(
		"invalid-signing-key", "Invalid signing key", http.StatusUnprocessableEntity)
	signingKeyExpiryUnchangeableType = envelope.DefineProblemType(
		"signing-key-expiry-unchangeable", "Signing key expiry unchangeable", http.StatusUnprocessableEntity)
)

var (
	signingKeyNotFoundProblem = signingKeyNotFoundType.New(envelope.Occurrence{
		Detail: "The signing key does not exist.",
	})
	signingKeyNameTakenProblem = signingKeyNameTakenType.New(envelope.Occurrence{
		Detail: "The signing key name is already taken.",
	})
	signingKeyExistsProblem = signingKeyExistsType.New(envelope.Occurrence{
		Detail: "A signing key with the same fingerprint already exists.",
	})
	// signingKeyInUseProblem names no repository, since the caller may not be allowed to read them.
	signingKeyInUseProblem = signingKeyInUseType.New(envelope.Occurrence{
		Detail: "The signing key signs a repository. Link the repositories to another key, or unlink them, first.",
	})
	forbiddenProblem = envelope.ForbiddenProblem.New(envelope.Occurrence{
		Detail: "The policies do not allow this action on the signing key.",
	})
	// invalidUserIDProblem and invalidExpiryProblem answer the key's own refusal of a member that passed
	// validation, as when the expiry passed while the request was on its way.
	invalidUserIDProblem = request.InvalidBodyProblem(envelope.ValidationError{
		Pointer: "#/userName", Detail: "cannot form an OpenPGP user ID together with userEmail",
	})
	invalidExpiryProblem = request.InvalidBodyProblem(envelope.ValidationError{
		Pointer: "#/expiresAt", Detail: "must be in the future, and within the 136 years that a key can last",
	})
	// expiryUnchangeableProblem answers a change of the expiry of a key whose primary key holds no secret
	// material, whatever the value: a problem of the key, not of the body, so that clients tell it apart from an
	// invalid expiry.
	expiryUnchangeableProblem = signingKeyExpiryUnchangeableType.New(envelope.Occurrence{
		Detail: "The expiry of this key can't be changed: it holds the secret key material of its signing " +
			"subkey only, not of its primary key, which re-issues the self-signatures. Change the expiry where " +
			"the primary key is kept.",
	})
)

// invalidSigningKeyProblem returns the problem of an imported key that can't sign repositories, with the reason.
func invalidSigningKeyProblem(reason string) envelope.Problem {
	return invalidSigningKeyType.New(envelope.Occurrence{Detail: reason})
}

// writeError answers a service error with its problem. Unexpected errors are logged and answered with 500, without
// exposing their details.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if fieldsDenied, ok := errors.AsType[*authz.FieldsDeniedError](err); ok {
		envelope.WriteProblem(w, request.FieldsDeniedProblem(deniedMembers(fieldsDenied.Fields)...))
		return
	}
	if invalid, ok := errors.AsType[*service.InvalidSigningKeyError](err); ok {
		envelope.WriteProblem(w, invalidSigningKeyProblem(invalid.Reason))
		return
	}

	if problem, ok := problemOf(err); ok {
		envelope.WriteProblem(w, problem)
		return
	}

	h.logger.ErrorContext(r.Context(), "signing key request failed", "error", err)
	envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
}

// problemOf returns the problem of a denial or of a service error that has a fixed one, and false for any other
// error.
func problemOf(err error) (envelope.Problem, bool) {
	switch {
	case errors.Is(err, authz.ErrDenied):
		return forbiddenProblem, true
	case errors.Is(err, service.ErrSigningKeyNotFound):
		return signingKeyNotFoundProblem, true
	case errors.Is(err, service.ErrSigningKeyNameTaken):
		return signingKeyNameTakenProblem, true
	case errors.Is(err, service.ErrSigningKeyExists):
		return signingKeyExistsProblem, true
	case errors.Is(err, service.ErrSigningKeyInUse):
		return signingKeyInUseProblem, true
	case errors.Is(err, service.ErrInvalidUserID):
		return invalidUserIDProblem, true
	case errors.Is(err, service.ErrInvalidExpiry):
		return invalidExpiryProblem, true
	case errors.Is(err, service.ErrExpiryUnchangeable):
		return expiryUnchangeableProblem, true
	default:
		return envelope.Problem{}, false
	}
}

// deniedMembers returns the request members of the denied fields, so that the problem points to members that the
// body has: the field userIds is made by userName, with userEmail, which share its action.
func deniedMembers(fields []string) []string {
	members := slices.Clone(fields)
	for i, field := range members {
		if field == userIDsField {
			members[i] = "userName"
		}
	}

	return members
}

// userIDsField is the field of the user IDs, which userName and userEmail set on a generated key.
const userIDsField = "userIds"
