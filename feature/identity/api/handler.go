// Package api serves the identity endpoints of the HTTP API.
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
	"pkgsilo/feature/identity/service"
)

// usernameParam is the query parameter that lists only the identity with a username.
const usernameParam = "username"

// Handler serves the identity endpoints.
type Handler struct {
	service service.IdentityService
	logger  *slog.Logger
}

// NewHandler returns a Handler that manages identities through svc and logs to logger.
func NewHandler(svc service.IdentityService, logger *slog.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
}

// Routes returns the identity routes, to be mounted by the caller.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Get("/{id}", h.get)
	r.Put("/{id}", h.replace)
	r.Patch("/{id}", h.patch)
	r.Delete("/{id}", h.delete)

	return r
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, ok := request.ParsePagination(w, r)
	if !ok {
		return
	}

	filter := service.ListFilter{Username: request.StringQueryParam(r, usernameParam)}
	identities, err := h.service.List(r.Context(), authn.Actor(r), filter, page.Offset, page.Limit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	data := make([]IdentityResponse, len(identities.Items))
	for i, identity := range identities.Items {
		data[i] = toIdentityResponse(identity)
	}

	envelope.WriteCollection(w, envelope.NewPagedCollection(data, page.Offset, page.Limit, identities.HasMore))
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body CreateIdentityRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	identity, err := h.service.Create(r.Context(), authn.Actor(r), body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteCreated(w, path.Join(r.URL.Path, identity.ID.String()), toIdentityResponse(identity))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}

	identity, err := h.service.Get(r.Context(), authn.Actor(r), id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toIdentityResponse(identity))
}

func (h *Handler) replace(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}

	var body ReplaceIdentityRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	identity, err := h.service.Replace(r.Context(), authn.Actor(r), id, body.toReplacement())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toIdentityResponse(identity))
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}

	var body PatchIdentityRequest
	if !request.DecodeMergePatch(w, r, &body) {
		return
	}

	identity, err := h.service.Patch(r.Context(), authn.Actor(r), id, body.toPatch())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toIdentityResponse(identity))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), authn.Actor(r), id); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// identityID returns the ID of the identity from the request path, a UUID or request.Me for the actor,
// answering any other value like an unknown identity.
func identityID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return request.IdentityParam(w, r, "id", IdentityNotFoundProblem)
}
