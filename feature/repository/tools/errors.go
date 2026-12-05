package tools

import (
	"errors"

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
	// errDistributionNotFound answers a call that deletes a distribution that the repository doesn't have.
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name. Nothing was deleted. List its distributions with "+
			"repository_list_distributions.")
)

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound):
		return errRepositoryNotFound
	case errors.Is(err, service.ErrRepositoryNameTaken):
		return errRepositoryNameTaken
	case errors.Is(err, service.ErrDistributionNameTaken):
		return errDistributionNameTaken
	case errors.Is(err, service.ErrDistributionNotFound):
		return errDistributionNotFound
	default:
		return err
	}
}
