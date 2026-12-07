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
	invalidSigningKeyType = envelope.DefineProblemType(
		"invalid-signing-key", "Invalid signing key", http.StatusUnprocessableEntity)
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

	switch {
	case errors.Is(err, authz.ErrDenied):
		envelope.WriteProblem(w, forbiddenProblem)
	case errors.Is(err, service.ErrSigningKeyNotFound):
		envelope.WriteProblem(w, signingKeyNotFoundProblem)
	case errors.Is(err, service.ErrSigningKeyNameTaken):
		envelope.WriteProblem(w, signingKeyNameTakenProblem)
	case errors.Is(err, service.ErrSigningKeyExists):
		envelope.WriteProblem(w, signingKeyExistsProblem)
	case errors.Is(err, service.ErrInvalidUserID):
		envelope.WriteProblem(w, invalidUserIDProblem)
	case errors.Is(err, service.ErrInvalidExpiry):
		envelope.WriteProblem(w, invalidExpiryProblem)
	default:
		h.logger.ErrorContext(r.Context(), "signing key request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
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
