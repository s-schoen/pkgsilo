package tools

import (
	"errors"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/index/service"
)

var (
	// errRepositoryNotFound answers a call for a repository that doesn't exist or that the actor may not read,
	// which the service doesn't tell apart.
	errRepositoryNotFound = mcpserver.DefineError("repository_not_found",
		"The repository does not exist, or the policies do not allow you to read it.")
	// errDistributionNotFound answers a call for a distribution that the repository doesn't have, or whose
	// repository's distributions the actor may not read.
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name, or the policies do not allow you to read its "+
			"distributions. List them with repository_list_distributions.")
	// errIndexNotFound answers a call for a distribution whose index hasn't been built yet.
	errIndexNotFound = mcpserver.DefineError("distribution_not_found",
		"The distribution has no index yet. It's built when the application starts.")
)

// translateError replaces the service's errors with their tool errors.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound):
		return errRepositoryNotFound
	case errors.Is(err, service.ErrDistributionNotFound):
		return errDistributionNotFound
	case errors.Is(err, service.ErrIndexNotFound):
		return errIndexNotFound
	default:
		return err
	}
}
