package api

import (
	"errors"
	"net/http"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/feature/repository/service"
)

// Problem types of the repository endpoints.
var (
	repositoryNotFoundType = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	repositoryNameTakenType = envelope.DefineProblemType(
		"repository-name-taken", "Repository name taken", http.StatusConflict)
	distributionNameTakenType = envelope.DefineProblemType(
		"distribution-name-taken", "Distribution name taken", http.StatusConflict)
	distributionNotFoundType = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound)
	signingKeyNotFoundType = envelope.DefineProblemType(
		"signing-key-not-found", "Signing key not found", http.StatusNotFound)
	signingKeyExpiredType = envelope.DefineProblemType(
		"signing-key-expired", "Signing key expired", http.StatusUnprocessableEntity)
)

var (
	repositoryNotFoundProblem = repositoryNotFoundType.New(envelope.Occurrence{
		Detail: "The repository does not exist.",
	})
	repositoryNameTakenProblem = repositoryNameTakenType.New(envelope.Occurrence{
		Detail: "The repository name is already taken.",
	})
	distributionNameTakenProblem = distributionNameTakenType.New(envelope.Occurrence{
		Detail: "The repository already has a distribution with this name.",
	})
	distributionNotFoundProblem = distributionNotFoundType.New(envelope.Occurrence{
		Detail: "The repository has no distribution with this name.",
	})
	signingKeyNotFoundProblem = signingKeyNotFoundType.New(envelope.Occurrence{
		Detail: "The signing key that signingKeyId names does not exist.",
	})
	signingKeyExpiredProblem = signingKeyExpiredType.New(envelope.Occurrence{
		Detail: "The signing key that signingKeyId names has expired, so it can't sign the repository. Extend " +
			"its expiry, or link another key.",
	})
	forbiddenProblem = envelope.ForbiddenProblem.New(envelope.Occurrence{
		Detail: "The policies do not allow this action on the repository, or the use of its signing key.",
	})
)

// indexKeyExpiredProblem returns the problem of a change that would rebuild the indexes of the repository's
// distributions, whose signing key with the given ID has expired.
func indexKeyExpiredProblem(signingKeyID uuid.UUID) envelope.Problem {
	return signingKeyExpiredType.New(envelope.Occurrence{
		Detail: "The signing key " + signingKeyID.String() + " that signs the repository has expired, so it can't " +
			"sign the indexes that this change would rebuild, and nothing was changed. Extend its expiry, or link " +
			"another key.",
	})
}

// detailedProblem returns the problem of a service error that carries details of its own, if err is one.
func detailedProblem(err error) (envelope.Problem, bool) {
	if fieldsDenied, ok := errors.AsType[*authz.FieldsDeniedError](err); ok {
		return request.FieldsDeniedProblem(fieldsDenied.Fields...), true
	}
	if expired, ok := errors.AsType[*service.SigningKeyExpiredError](err); ok {
		return indexKeyExpiredProblem(expired.SigningKeyID), true
	}

	return envelope.Problem{}, false
}

// writeError answers a service error with its problem. Unexpected errors are logged and
// answered with 500, without exposing their details.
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
	case errors.Is(err, service.ErrRepositoryNameTaken):
		envelope.WriteProblem(w, repositoryNameTakenProblem)
	case errors.Is(err, service.ErrDistributionNameTaken):
		envelope.WriteProblem(w, distributionNameTakenProblem)
	case errors.Is(err, service.ErrDistributionNotFound):
		envelope.WriteProblem(w, distributionNotFoundProblem)
	case errors.Is(err, service.ErrSigningKeyNotFound):
		envelope.WriteProblem(w, signingKeyNotFoundProblem)
	case errors.Is(err, service.ErrSigningKeyExpired):
		envelope.WriteProblem(w, signingKeyExpiredProblem)
	default:
		h.logger.ErrorContext(r.Context(), "repository request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}
