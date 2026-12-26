package tools

import (
	"errors"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/repository/service"
)

var (
	// errRepositoryNotFound answers a call for a repository that doesn't exist or that the actor may not read,
	// which the service doesn't tell apart.
	errRepositoryNotFound = mcpserver.DefineError("repository_not_found",
		"The repository does not exist, or the policies do not allow you to read it.")
	// errRepositoryNameTaken answers a call that creates a repository with a name that another repository has.
	errRepositoryNameTaken = mcpserver.DefineError("repository_name_taken",
		"Another repository already has this name. Nothing was created. Choose another name, or find the "+
			"existing repository with repository_list and its name.")
	// errDistributionNameTaken answers a call that creates a distribution with a name that another
	// distribution of the repository has.
	errDistributionNameTaken = mcpserver.DefineError("distribution_name_taken",
		"The repository already has a distribution with this name. Nothing was created. Choose another name, or "+
			"use the existing distribution, which repository_list_distributions lists.")
	// errDistributionNotFound answers a call that changes or deletes a distribution that the repository doesn't have,
	// or that changes one whose repository's distributions the actor may not read, which the service doesn't tell
	// apart.
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name, or the policies do not allow you to read its "+
			"distributions. Nothing was changed. List its distributions with repository_list_distributions.")
	// errSigningKeyNotFound answers a call that links a signing key that doesn't exist or that the actor may not
	// read, which the service doesn't tell apart.
	errSigningKeyNotFound = mcpserver.DefineError("signing_key_not_found",
		"The signing key that signingKeyId names does not exist, or the policies do not allow you to read it. "+
			"Nothing was changed. Find the signing keys with signingkey_list.")
	// errSigningKeyExpired answers a call that links a signing key that has expired.
	errSigningKeyExpired = mcpserver.DefineError("signing_key_expired",
		"The signing key that signingKeyId names has expired, so it can't sign the repository. Nothing was "+
			"changed. Extend its expiry with signingkey_update, or link another key.")
)

// indexKeyExpiredError returns the error that answers a call that would rebuild the indexes of the repository's
// distributions, whose signing key with the given ID has expired.
func indexKeyExpiredError(signingKeyID uuid.UUID) *mcpserver.ToolError {
	return mcpserver.DefineError("signing_key_expired",
		"The signing key "+signingKeyID.String()+" that signs the repository has expired, so it can't sign the "+
			"indexes that this call would rebuild. Nothing was changed. Extend its expiry with signingkey_update, "+
			"or link another key with repository_update.")
}

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	if expired, ok := errors.AsType[*service.SigningKeyExpiredError](err); ok {
		return indexKeyExpiredError(expired.SigningKeyID)
	}

	switch {
	case errors.Is(err, service.ErrRepositoryNotFound):
		return errRepositoryNotFound
	case errors.Is(err, service.ErrRepositoryNameTaken):
		return errRepositoryNameTaken
	case errors.Is(err, service.ErrDistributionNameTaken):
		return errDistributionNameTaken
	case errors.Is(err, service.ErrDistributionNotFound):
		return errDistributionNotFound
	case errors.Is(err, service.ErrSigningKeyNotFound):
		return errSigningKeyNotFound
	case errors.Is(err, service.ErrSigningKeyExpired):
		return errSigningKeyExpired
	default:
		return err
	}
}
