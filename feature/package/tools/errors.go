package tools

import (
	"errors"
	"strconv"
	"uuid"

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

// signingKeyExpiredError returns the error that answers a call that would rebuild the indexes of distributions
// whose repository's signing key, with the given ID, has expired.
func signingKeyExpiredError(signingKeyID uuid.UUID) *mcpserver.ToolError {
	return mcpserver.DefineError("signing_key_expired",
		"The signing key "+signingKeyID.String()+" that signs the repository has expired, so it can't sign the "+
			"indexes that this call would rebuild. Nothing was changed. Extend its expiry with signingkey_update, "+
			"or unlink it from the repository with the REST API's PATCH /api/v1/repositories/{id}.")
}

// versionTooOldError returns the error that answers a call that would publish a package into a distribution whose
// limit of versions wouldn't keep it. It names the package if the actor may read both its name and its version.
func versionTooOldError(err *service.VersionTooOldError) *mcpserver.ToolError {
	subject := "this version"
	if err.Name.Visible && err.Version.Visible {
		subject = err.Name.Value + " " + err.Version.Value
	}

	return mcpserver.DefineError("version_too_old",
		"The distribution "+err.Distribution+" keeps only the highest versions of each package, at most "+
			strconv.Itoa(err.MaxVersions)+", and "+subject+" would not be among them. Nothing was "+
			"changed. Publish a higher version, or raise the distribution's maxVersions with "+
			"repository_update_distribution.")
}

// translateError replaces the service's errors with their tool errors. Denials are left to mcpserver.
func translateError(err error) error {
	if expired, ok := errors.AsType[*service.SigningKeyExpiredError](err); ok {
		return signingKeyExpiredError(expired.SigningKeyID)
	}
	if tooOld, ok := errors.AsType[*service.VersionTooOldError](err); ok {
		return versionTooOldError(tooOld)
	}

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
