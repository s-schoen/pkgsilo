package api

import (
	"errors"
	"net/http"

	"pkgsilo/core/authn"
	"pkgsilo/core/envelope"
	"pkgsilo/feature/index/service"
)

// Problem types of the index endpoint, which are the repository feature's, since the index is part of a
// distribution.
var (
	repositoryNotFoundType = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	distributionNotFoundType = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound)
)

var (
	repositoryNotFoundProblem = repositoryNotFoundType.New(envelope.Occurrence{
		Detail: "The repository does not exist.",
	})
	distributionNotFoundProblem = distributionNotFoundType.New(envelope.Occurrence{
		Detail: "The repository has no distribution with this name.",
	})
	indexNotFoundProblem = distributionNotFoundType.New(envelope.Occurrence{
		Detail: "The distribution has no index yet. It's built when the application starts.",
	})
)

// notFoundProblem answers every file that a client can't have: a missing repository, distribution, file or
// package, and one that the actor may not pull, alike, so that a client can't tell them apart.
var notFoundProblem = envelope.NotFoundProblem.New(envelope.Occurrence{
	Detail: "The repository has no such file.",
})

// writeError answers a service error with its problem. A file that the anonymous actor can't have answers 401 with
// the challenges of authn instead of 404, so that a client that sends credentials only after a challenge sends
// them, and a missing repository looks like a private one. Unexpected errors are logged and answered with 500,
// without exposing their details.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound),
		errors.Is(err, service.ErrDistributionNotFound),
		errors.Is(err, service.ErrFileNotFound),
		errors.Is(err, service.ErrPackageNotFound):
		h.writeNotFound(w, r)
	default:
		h.logger.ErrorContext(r.Context(), "repository file request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}

// writeNotFound answers a file that the actor can't have: with 401 for the anonymous actor, and with 404 for an
// authenticated one.
func (*Handler) writeNotFound(w http.ResponseWriter, r *http.Request) {
	if authn.IsAnonymous(r) {
		authn.Unauthorized(w, r)
		return
	}
	envelope.WriteProblem(w, notFoundProblem)
}
