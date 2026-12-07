// Package api serves the signing key endpoints of the HTTP API.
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
	"pkgsilo/feature/signingkey/service"
)

// nameParam is the query parameter that lists only the signing key with a name.
const nameParam = "name"

// Handler serves the signing key endpoints.
type Handler struct {
	service service.SigningKeyService
	logger  *slog.Logger
}

// NewHandler returns a Handler that manages signing keys through svc and logs to logger.
func NewHandler(svc service.SigningKeyService, logger *slog.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
}

// Routes returns the signing key routes, to be mounted by the caller.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.generate)
	r.Post("/import", h.importKey)
	r.Get("/{id}", h.get)
	r.Put("/{id}", h.replace)
	r.Patch("/{id}", h.patch)
	r.Delete("/{id}", h.delete)
	r.Post("/{id}/export", h.export)

	return r
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, ok := request.ParsePagination(w, r)
	if !ok {
		return
	}

	filter := service.ListFilter{Name: request.StringQueryParam(r, nameParam)}
	keys, err := h.service.List(r.Context(), authn.Actor(r), filter, page.Offset, page.Limit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	data := make([]SigningKeyResponse, len(keys.Items))
	for i, key := range keys.Items {
		data[i] = toSigningKeyResponse(key)
	}

	envelope.WriteCollection(w, envelope.NewPagedCollection(data, page.Offset, page.Limit, keys.HasMore))
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	var body GenerateSigningKeyRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	key, err := h.service.Generate(r.Context(), authn.Actor(r), body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteCreated(w, path.Join(r.URL.Path, key.ID.String()), toSigningKeyResponse(key))
}

func (h *Handler) importKey(w http.ResponseWriter, r *http.Request) {
	var body ImportSigningKeyRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	key, err := h.service.Import(r.Context(), authn.Actor(r), body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteCreated(w, path.Join(path.Dir(r.URL.Path), key.ID.String()), toSigningKeyResponse(key))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := signingKeyID(w, r)
	if !ok {
		return
	}

	key, err := h.service.Get(r.Context(), authn.Actor(r), id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toSigningKeyResponse(key))
}

func (h *Handler) replace(w http.ResponseWriter, r *http.Request) {
	id, ok := signingKeyID(w, r)
	if !ok {
		return
	}

	var body ReplaceSigningKeyRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	key, err := h.service.Replace(r.Context(), authn.Actor(r), id, body.toInput())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toSigningKeyResponse(key))
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := signingKeyID(w, r)
	if !ok {
		return
	}

	var body PatchSigningKeyRequest
	if !request.DecodeMergePatch(w, r, &body) {
		return
	}

	key, err := h.service.Patch(r.Context(), authn.Actor(r), id, body.toPatch())
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toSigningKeyResponse(key))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := signingKeyID(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), authn.Actor(r), id); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	id, ok := signingKeyID(w, r)
	if !ok {
		return
	}

	if !request.EnsureEmptyBody(w, r) {
		return
	}

	privateKey, err := h.service.Export(r.Context(), authn.Actor(r), id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	defer clear(privateKey)

	// The response holds an unprotected private key, which must not end up in a cache.
	w.Header().Set("Cache-Control", "no-store")
	envelope.WriteResource(w, ExportedSigningKeyResponse{PrivateKey: envelope.NewField(string(privateKey), true)})
}

// signingKeyID returns the signing key ID from the request path, answering one that isn't a UUID like an unknown
// one.
func signingKeyID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return request.UUIDParam(w, r, "id", signingKeyNotFoundProblem)
}
