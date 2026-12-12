package api

import (
	"errors"
	"net/http"

	"pkgsilo/core/envelope"
	"pkgsilo/feature/index/service"
)

// notFoundProblem answers every file that a client can't have: a missing repository, distribution, file or
// package, and one that the actor may not pull, alike, so that a client can't tell them apart.
var notFoundProblem = envelope.NotFoundProblem.New(envelope.Occurrence{
	Detail: "The repository has no such file.",
})

// writeError answers a service error with its problem. Unexpected errors are logged and answered with 500, without
// exposing their details.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound),
		errors.Is(err, service.ErrDistributionNotFound),
		errors.Is(err, service.ErrFileNotFound),
		errors.Is(err, service.ErrPackageNotFound):
		envelope.WriteProblem(w, notFoundProblem)
	default:
		h.logger.ErrorContext(r.Context(), "repository file request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}
