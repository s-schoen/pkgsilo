package tools

import (
	"errors"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/package/service"
)

var (
	// errRepositoryNotFound answers a call for a repository that doesn't exist or that the actor may not read,
	// which the service doesn't tell apart.
	errRepositoryNotFound = mcpserver.DefineError("repository_not_found",
		"The repository does not exist, or the policies do not allow you to read it.")
	// errPackageNotFound answers a call for a package that the repository doesn't have or that the actor may not
	// read, which the service doesn't tell apart.
	errPackageNotFound = mcpserver.DefineError("package_not_found",
		"The repository has no package with this ID, or the policies do not allow you to read it.")
)

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound):
		return errRepositoryNotFound
	case errors.Is(err, service.ErrPackageNotFound):
		return errPackageNotFound
	default:
		return err
	}
}
