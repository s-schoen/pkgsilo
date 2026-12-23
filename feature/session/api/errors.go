package api

import (
	"errors"
	"fmt"
	"net/http"

	"pkgsilo/core/authn"
	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	identityapi "pkgsilo/feature/identity/api"
	"pkgsilo/feature/session/service"
)

// sessionNotFoundType is the problem type of a request for a session that doesn't exist, and of one for the
// current session that isn't authenticated with one, such as one with an API key.
var sessionNotFoundType = envelope.DefineProblemType("session-not-found", "Session not found", http.StatusNotFound)

var (
	noCurrentSessionProblem = sessionNotFoundType.New(envelope.Occurrence{
		Detail: "The request is not authenticated with a session.",
	})
	sessionNotFoundProblem = sessionNotFoundType.New(envelope.Occurrence{
		Detail: "The identity has no session with this ID.",
	})
	forbiddenProblem = envelope.ForbiddenProblem.New(envelope.Occurrence{
		Detail: "The policies do not allow this action on the session.",
	})
	// unauthorizedProblem answers every rejected login, whatever the reason, like authn.Require answers a
	// rejected credential.
	unauthorizedProblem = envelope.UnauthorizedProblem.New(envelope.Occurrence{})
)

// toAuthnError returns the error of a login for authn.LoginRecorder: a rejection wraps the authn reason error
// that fits, and every other error stays as it is.
func toAuthnError(err error) error {
	switch {
	case errors.Is(err, service.ErrUnknownCredentials):
		return fmt.Errorf("%w: %w", authn.ErrUnknownCredentials, err)
	case errors.Is(err, service.ErrDisabledIdentity):
		return fmt.Errorf("%w: %w", authn.ErrDisabledCredentials, err)
	case errors.Is(err, service.ErrInvalidPassword):
		return fmt.Errorf("%w: %w", authn.ErrInvalidCredentials, err)
	default:
		return err
	}
}

// writeCurrentError is writeError for the current session, which the request turns out not to have if it's
// missing.
func (h *Handler) writeCurrentError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, service.ErrSessionNotFound) {
		envelope.WriteProblem(w, noCurrentSessionProblem)
		return
	}

	h.writeError(w, r, err)
}

// writeError answers a service error with its problem. Unexpected errors are logged and answered with 500,
// without exposing their details.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, authz.ErrDenied):
		envelope.WriteProblem(w, forbiddenProblem)
	case errors.Is(err, service.ErrSessionNotFound):
		envelope.WriteProblem(w, sessionNotFoundProblem)
	case errors.Is(err, service.ErrIdentityNotFound):
		// The problem of the identity endpoints, so that clients recognize a missing identity in one way.
		envelope.WriteProblem(w, identityapi.IdentityNotFoundProblem)
	default:
		h.logger.ErrorContext(r.Context(), "session request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}
