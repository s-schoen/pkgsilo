package tools

import (
	"errors"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/signingkey/service"
)

var (
	// errSigningKeyNotFound answers a call for a signing key that doesn't exist or that the actor may not read,
	// which the service doesn't tell apart.
	errSigningKeyNotFound = mcpserver.DefineError("signing_key_not_found",
		"The signing key does not exist, or the policies do not allow you to read it.")
	// errSigningKeyNameTaken answers a call that gives a signing key a name that another signing key has.
	errSigningKeyNameTaken = mcpserver.DefineError("signing_key_name_taken",
		"Another signing key already has this name. Nothing was changed. Choose another name, or find the "+
			"existing signing key with signingkey_list and its name.")
	// errInvalidUserID answers a call whose userName and userEmail can't form an OpenPGP user ID.
	errInvalidUserID = mcpserver.DefineError("invalid_user_id",
		"userName and userEmail can't form an OpenPGP user ID. Nothing was generated. Check them against the "+
			"rules of signingkey_generate.")
	// errInvalidExpiry answers a call whose expiry the key can't hold, as one that passed while the call was on
	// its way.
	errInvalidExpiry = mcpserver.DefineError("invalid_expiry",
		"expiresAt must be in the future, and within the 136 years that a key can last. Nothing was generated.")
)

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrSigningKeyNotFound):
		return errSigningKeyNotFound
	case errors.Is(err, service.ErrSigningKeyNameTaken):
		return errSigningKeyNameTaken
	case errors.Is(err, service.ErrInvalidUserID):
		return errInvalidUserID
	case errors.Is(err, service.ErrInvalidExpiry):
		return errInvalidExpiry
	default:
		return err
	}
}
