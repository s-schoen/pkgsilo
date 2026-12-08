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
	// errSigningKeyInUse answers a call that deletes a signing key that a repository links. It names no
	// repository, since the actor may not be allowed to read them.
	errSigningKeyInUse = mcpserver.DefineError("signing_key_in_use",
		"A repository is signed with this signing key, so it can't be deleted. Nothing was deleted. Link the "+
			"repositories to another key with repository_update, or unlink them, first.")
	// errInvalidUserID answers a call whose userName and userEmail can't form an OpenPGP user ID.
	errInvalidUserID = mcpserver.DefineError("invalid_user_id",
		"userName and userEmail can't form an OpenPGP user ID. Nothing was generated. Check them against the "+
			"rules of signingkey_generate.")
	// errInvalidExpiry answers a call whose expiry the key can't hold, as one that isn't in the future.
	errInvalidExpiry = mcpserver.DefineError("invalid_expiry",
		"expiresAt must be in the future, and within the 136 years that a key can last. Nothing was generated "+
			"or changed.")
	// errExpiryUnchangeable answers a call that changes the expiry of a key whose primary key holds no secret
	// material.
	errExpiryUnchangeable = mcpserver.DefineError("expiry_unchangeable",
		"The expiry of this key can't be changed: it holds the secret key material of its signing subkey only, "+
			"not of its primary key, which re-issues the self-signatures. Nothing was changed. Change the expiry "+
			"where the primary key is kept.")
)

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrSigningKeyNotFound):
		return errSigningKeyNotFound
	case errors.Is(err, service.ErrSigningKeyNameTaken):
		return errSigningKeyNameTaken
	case errors.Is(err, service.ErrSigningKeyInUse):
		return errSigningKeyInUse
	case errors.Is(err, service.ErrInvalidUserID):
		return errInvalidUserID
	case errors.Is(err, service.ErrInvalidExpiry):
		return errInvalidExpiry
	case errors.Is(err, service.ErrExpiryUnchangeable):
		return errExpiryUnchangeable
	default:
		return err
	}
}
