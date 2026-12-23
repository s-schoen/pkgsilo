package tools

import (
	"errors"

	"pkgsilo/core/mcpserver"
	identitytools "pkgsilo/feature/identity/tools"
	"pkgsilo/feature/session/service"
)

// errSessionNotFound answers a call for a session that the identity doesn't have, that has expired, or that the
// actor may not read, which the service doesn't tell apart.
var errSessionNotFound = mcpserver.DefineError("session_not_found",
	"The identity has no session with this ID, the session has expired, or the policies do not allow you to read it.")

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrSessionNotFound):
		return errSessionNotFound
	case errors.Is(err, service.ErrIdentityNotFound):
		// The error of the identity tools, so that agents recognize a missing identity in one way.
		return identitytools.ErrIdentityNotFound
	default:
		return err
	}
}
