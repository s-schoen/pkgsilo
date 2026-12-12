package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"pkgsilo/core/authn"
	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/feature/index/service"
)

// The path parameters of the index route, which its mount path holds.
const (
	repositoryIDParam     = "repositoryID"
	distributionNameParam = "name"
)

// ViewHandler serves the current index of a distribution to the users of the API.
type ViewHandler struct {
	views  service.ViewService
	logger *slog.Logger
}

// NewViewHandler returns a ViewHandler that reads the indexes through views and logs to logger.
func NewViewHandler(views service.ViewService, logger *slog.Logger) *ViewHandler {
	return &ViewHandler{views: views, logger: logger}
}

// Routes returns the route of a distribution's index, to be mounted by the caller under /api/v1 at the path of
// the index of a distribution, /repositories/{repositoryID}/distributions/{name}/index, behind authn.Require.
func (h *ViewHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.get)

	return r
}

func (h *ViewHandler) get(w http.ResponseWriter, r *http.Request) {
	repositoryID, ok := request.UUIDParam(w, r, repositoryIDParam, repositoryNotFoundProblem)
	if !ok {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	index, err := h.views.Get(r.Context(), authn.Actor(r), repositoryID, chi.URLParam(r, distributionNameParam))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toIndexResponse(index))
}

// writeError answers a service error with its problem. Unexpected errors are logged and answered with 500, without
// exposing their details.
func (h *ViewHandler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, service.ErrRepositoryNotFound):
		envelope.WriteProblem(w, repositoryNotFoundProblem)
	case errors.Is(err, service.ErrDistributionNotFound):
		envelope.WriteProblem(w, distributionNotFoundProblem)
	case errors.Is(err, service.ErrIndexNotFound):
		envelope.WriteProblem(w, indexNotFoundProblem)
	default:
		h.logger.ErrorContext(r.Context(), "index request failed", "error", err)
		envelope.WriteProblem(w, envelope.InternalServerErrorProblem.New(envelope.Occurrence{}))
	}
}
