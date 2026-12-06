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
	// errDistributionNotFound answers a call for a distribution that the repository doesn't have or whose
	// distributions the actor may not read, which the service doesn't tell apart.
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name, or the policies do not allow you to read its "+
			"distributions.")
	// errPackageNotPublished answers taking a package out of a distribution that doesn't hold it.
	errPackageNotPublished = mcpserver.DefineError("package_not_published",
		"The package is not published in this distribution.")
)

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound):
		return errRepositoryNotFound
	case errors.Is(err, service.ErrPackageNotFound):
		return errPackageNotFound
	case errors.Is(err, service.ErrDistributionNotFound):
		return errDistributionNotFound
	case errors.Is(err, service.ErrPackageNotPublished):
		return errPackageNotPublished
	default:
		return err
	}
}
