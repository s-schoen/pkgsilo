// Package api serves the repository endpoints of the HTTP API.
package api

import (
	"log/slog"
	"net/http"
	"path"
	"uuid"

	"github.com/go-chi/chi/v5"

	"pkgsilo/core/authn"
	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/feature/repository/service"
)

// nameParam is the query parameter that lists only the repository with a name.
const nameParam = "name"

// Handler serves the repository endpoints.
type Handler struct {
	service service.RepositoryService
	logger  *slog.Logger
}

// NewHandler returns a Handler that manages repositories through svc and logs to logger.
func NewHandler(svc service.RepositoryService, logger *slog.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
}

// Routes returns the repository routes, to be mounted by the caller.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Get("/{id}", h.get)
	r.Put("/{id}", h.replace)
	r.Patch("/{id}", h.patch)
	r.Delete("/{id}", h.delete)
	r.Get("/{id}/distributions", h.listDistributions)
	r.Post("/{id}/distributions", h.createDistribution)
	r.Get("/{id}/distributions/{name}", h.getDistribution)
	r.Patch("/{id}/distributions/{name}", h.patchDistribution)
	r.Delete("/{id}/distributions/{name}", h.deleteDistribution)

	return r
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, ok := request.ParsePagination(w, r)
	if !ok {
		return
	}

	filter := service.ListFilter{Name: request.StringQueryParam(r, nameParam)}
	repositories, err := h.service.List(r.Context(), authn.Actor(r), filter, page.Offset, page.Limit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	data := make([]RepositoryResponse, len(repositories.Items))
	for i, repository := range repositories.Items {
		data[i] = toRepositoryResponse(repository)
	}

	envelope.WriteCollection(w, envelope.NewPagedCollection(data, page.Offset, page.Limit, repositories.HasMore))
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body CreateRepositoryRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	repository, err := h.service.Create(r.Context(), authn.Actor(r), body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteCreated(w, path.Join(r.URL.Path, repository.ID.String()), toRepositoryResponse(repository))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	repository, err := h.service.Get(r.Context(), authn.Actor(r), id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toRepositoryResponse(repository))
}

func (h *Handler) replace(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	var body ReplaceRepositoryRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	repository, err := h.service.Replace(r.Context(), authn.Actor(r), id, body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toRepositoryResponse(repository))
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	var body PatchRepositoryRequest
	if !request.DecodeMergePatch(w, r, &body) {
		return
	}

	repository, err := h.service.Patch(r.Context(), authn.Actor(r), id, body.toPatch())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toRepositoryResponse(repository))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), authn.Actor(r), id); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listDistributions(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	page, ok := request.ParsePagination(w, r)
	if !ok {
		return
	}

	distributions, err := h.service.ListDistributions(r.Context(), authn.Actor(r), id, page.Offset, page.Limit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	data := make([]DistributionResponse, len(distributions.Items))
	for i, distribution := range distributions.Items {
		data[i] = toDistributionResponse(distribution)
	}

	envelope.WriteCollection(w, envelope.NewPagedCollection(data, page.Offset, page.Limit, distributions.HasMore))
}

func (h *Handler) createDistribution(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	var body CreateDistributionRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	distribution, err := h.service.CreateDistribution(r.Context(), authn.Actor(r), id, body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteCreated(w, path.Join(r.URL.Path, distribution.Name), toDistributionResponse(distribution))
}

func (h *Handler) getDistribution(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	distribution, err := h.service.GetDistribution(r.Context(), authn.Actor(r), id, chi.URLParam(r, "name"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toDistributionResponse(distribution))
}

func (h *Handler) patchDistribution(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	var body PatchDistributionRequest
	if !request.DecodeMergePatch(w, r, &body) {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	name := chi.URLParam(r, "name")
	distribution, err := h.service.PatchDistribution(r.Context(), authn.Actor(r), id, name, body.toPatch())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toDistributionResponse(distribution))
}

func (h *Handler) deleteDistribution(w http.ResponseWriter, r *http.Request) {
	id, ok := repositoryID(w, r)
	if !ok {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	name := chi.URLParam(r, "name")
	if err := h.service.DeleteDistribution(r.Context(), authn.Actor(r), id, name); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// repositoryID returns the repository ID from the request path, answering one that isn't a UUID like an
// unknown one.
func repositoryID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return request.UUIDParam(w, r, "id", repositoryNotFoundProblem)
}
