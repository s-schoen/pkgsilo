package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/feature/package/service"
)

// Problem types of the package endpoints.
var (
	repositoryNotFoundType = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	packageNotFoundType = envelope.DefineProblemType(
		"package-not-found", "Package not found", http.StatusNotFound)
	packageExistsType = envelope.DefineProblemType(
		"package-exists", "Package exists", http.StatusConflict)
	versionTooOldType = envelope.DefineProblemType(
		"version-too-old", "Version too old", http.StatusConflict)
	packageTooLargeType = envelope.DefineProblemType(
		"package-too-large", "Package too large", http.StatusRequestEntityTooLarge)
	invalidPackageType = envelope.DefineProblemType(
		"invalid-package", "Invalid package", http.StatusUnprocessableEntity)
	distributionNotFoundType = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound)
	packageNotPublishedType = envelope.DefineProblemType(
		"package-not-published", "Package not published", http.StatusNotFound)
	signingKeyExpiredType = envelope.DefineProblemType(
		"signing-key-expired", "Signing key expired", http.StatusUnprocessableEntity)
)

var (
	repositoryNotFoundProblem = repositoryNotFoundType.New(envelope.Occurrence{
		Detail: "The repository does not exist.",
	})
	packageNotFoundProblem = packageNotFoundType.New(envelope.Occurrence{
		Detail: "The repository has no package with this ID.",
	})
	packageExistsProblem = packageExistsType.New(envelope.Occurrence{
		Detail: "The repository already has a package with this name, version and architecture, but with other " +
			"content. Packages are never overwritten: upload a new version.",
	})
	packageTooLargeProblem = packageTooLargeType.New(envelope.Occurrence{
		Detail: "The package is larger than the largest package allowed.",
	})
	distributionNotFoundProblem = distributionNotFoundType.New(envelope.Occurrence{
		Detail: "The repository has no distribution with this name.",
	})
	packageNotPublishedProblem = packageNotPublishedType.New(envelope.Occurrence{
		Detail: "The package is not published in this distribution.",
	})
	bodyBrokenOffProblem = envelope.BadRequestProblem.New(envelope.Occurrence{
		Detail: "The request body broke off: the connection closed, or the body stopped arriving for too long.",
	})
	unsupportedMediaTypeProblem = envelope.UnsupportedMediaTypeProblem.New(envelope.Occurrence{
		Detail: "The Content-Type must be one of " + strings.Join(uploadMediaTypes, ", ") + ".",
	})
	forbiddenProblem = envelope.ForbiddenProblem.New(envelope.Occurrence{
		Detail: "The policies do not allow this action on the package.",
	})
)

// invalidPackageProblem returns the problem of an upload that isn't a valid package, with the reason.
func invalidPackageProblem(reason string) envelope.Problem {
	return invalidPackageType.New(envelope.Occurrence{Detail: reason})
}

// signingKeyExpiredProblem returns the problem of a change that would rebuild the indexes of distributions whose
// repository's signing key, with the given ID, has expired.
func signingKeyExpiredProblem(signingKeyID uuid.UUID) envelope.Problem {
	return signingKeyExpiredType.New(envelope.Occurrence{
		Detail: "The signing key " + signingKeyID.String() + " that signs the repository has expired, so it can't " +
			"sign the indexes that this change would rebuild, and nothing was changed. Extend its expiry, or have " +
			"the repository link another key.",
	})
}

// versionTooOldProblem returns the problem of a change that would publish a package into a distribution whose limit
// of versions wouldn't keep it. Its members of its own tell clients what the detail tells a human. A name or version
// that the actor may not read is left out, as from a response, and the detail names the package only by both.
func versionTooOldProblem(err *service.VersionTooOldError) envelope.Problem {
	extensions := map[string]any{"distribution": err.Distribution, "maxVersions": err.MaxVersions}
	name, nameVisible := err.Name.Get()
	if nameVisible {
		extensions["name"] = name
	}
	version, versionVisible := err.Version.Get()
	if versionVisible {
		extensions["version"] = version
	}
	subject := "this version"
	if nameVisible && versionVisible {
		subject = name + " " + version
	}

	return versionTooOldType.New(envelope.Occurrence{
		Detail: "The distribution " + err.Distribution + " keeps only the highest versions of each package, at most " +
			strconv.Itoa(err.MaxVersions) + ", and " + subject + " would not be among them, so nothing was changed. " +
			"Publish a higher version, or raise the distribution's maxVersions.",
		Extensions: extensions,
	})
}

// detailedProblem returns the problem of a service error that carries details of its own, if err is one.
func detailedProblem(err error) (envelope.Problem, bool) {
	if invalid, ok := errors.AsType[*service.InvalidPackageError](err); ok {
		return invalidPackageProblem(invalid.Reason), true
	}
	if expired, ok := errors.AsType[*service.SigningKeyExpiredError](err); ok {
		return signingKeyExpiredProblem(expired.SigningKeyID), true
	}
	if tooOld, ok := errors.AsType[*service.VersionTooOldError](err); ok {
		return versionTooOldProblem(tooOld), true
	}

	return envelope.Problem{}, false
}

// writeError answers a service error with its problem. Unexpected errors are logged and answered with 500,
// without exposing their details.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if problem, ok := detailedProblem(err); ok {
		envelope.WriteProblem(w, problem)
		return
	}

	switch {
	case errors.Is(err, authz.ErrDenied):
		envelope.WriteProblem(w, forbiddenProblem)
	case errors.Is(err, service.ErrRepositoryNotFound):
		envelope.WriteProblem(w, repositoryNotFoundProblem)
	case errors.Is(err, service.ErrPackageNotFound):
		envelope.WriteProblem(w, packageNotFoundProblem)
	case errors.Is(err, service.ErrPackageExists):
		envelope.WriteProblem(w, packageExistsProblem)
	case errors.Is(err, service.ErrPackageTooLarge):
		envelope.WriteProblem(w, packageTooLargeProblem)
	case errors.Is(err, service.ErrDistributionNotFound):
		envelope.WriteProblem(w, distributionNotFoundProblem)
	case errors.Is(err, service.ErrPackageNotPublished):
		envelope.WriteProblem(w, packageNotPublishedProblem)
	default:
		h.logger.ErrorContext(r.Context(), "package request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}
