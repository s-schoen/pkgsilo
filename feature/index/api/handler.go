// Package api serves what package clients read from the repositories under /repos/: the index files of the
// distributions, the packages' files in the pool and the repositories' public keys, in the layouts that apt and
// rpm-md clients expect. These routes are for package clients, not for the API, so they're not in the OpenAPI
// document. It also serves a distribution's current index to the users of the API under /api/v1 (ViewHandler),
// which Docs describes.
package api

import (
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"uuid"

	"github.com/go-chi/chi/v5"

	"pkgsilo/core/authn"
	"pkgsilo/core/server"
	"pkgsilo/feature/index/service"
)

// The path parameters of the routes.
const (
	repositoryParam   = "repository"
	distributionParam = "distribution"
	packageIDParam    = "packageID"
	filenameParam     = "filename"
)

// The Cache-Control values of the files: one that a client must check again before it uses a stored copy, for a
// file whose path stays while its content changes, such as Release, and two that never change, for a file whose
// path names its content, such as by its hash. That one is public only if the anonymous principal may pull it, and
// private otherwise, so that no shared cache keeps a response that only an authenticated client may read.
const (
	cacheRevalidate      = "no-cache"
	cacheImmutable       = "private, max-age=31536000, immutable"
	cacheImmutablePublic = "public, max-age=31536000, immutable"
)

// Handler serves the files of the repositories to package clients.
type Handler struct {
	clients service.ClientService
	logger  *slog.Logger
}

// NewHandler returns a Handler that reads the files through clients and logs to logger.
func NewHandler(clients service.ClientService, logger *slog.Logger) *Handler {
	return &Handler{clients: clients, logger: logger}
}

// Routes returns the routes of the repositories' files, GET and HEAD only, to be mounted by the caller at /repos
// behind authn.RequireOrAnonymous, so that a policy can make a distribution public:
//
//   - /{repository}/dists/{distribution}/… the index files of a distribution, by path or by hash;
//   - /{repository}/pool/{packageID}/{filename} a package's file;
//   - /{repository}/key.asc the repository's public key.
//
// A file that the anonymous actor can't have answers 401 with the challenges of authn, so that a client that
// sends credentials only after a challenge, such as yum, sends them; an authenticated actor gets a 404. Dot
// segments are resolved before routing, since some clients, such as yum, send rpm-md's relative locations
// unresolved. A directory has no listing.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(h.cleanPath)
	// A path that names no file, such as a directory, answers like a missing file.
	r.NotFound(h.writeNotFound)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		r.Method(method, "/{"+repositoryParam+"}/key.asc", http.HandlerFunc(h.publicKey))
		r.Method(method, "/{"+repositoryParam+"}/pool/{"+packageIDParam+"}/{"+filenameParam+"}",
			http.HandlerFunc(h.poolFile))
		r.Method(method, "/{"+repositoryParam+"}/dists/{"+distributionParam+"}/*", http.HandlerFunc(h.indexFile))
	}

	return r
}

// cleanPath resolves the dot segments and doubled slashes of the path that the routes match, the part after the
// prefix that they're mounted at, so that ../ can't leave it. A path that the client percent-encoded is decoded
// first, so that an encoded dot segment is resolved too.
func (h *Handler) cleanPath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rctx := chi.RouteContext(r.Context())
		routePath := rctx.RoutePath
		if routePath == "" {
			routePath = r.URL.Path
		} else if r.URL.RawPath != "" {
			// chi routes the raw path when the client encoded the path in a way of its own.
			decoded, err := url.PathUnescape(routePath)
			if err != nil {
				h.writeNotFound(w, r)
				return
			}
			routePath = decoded
		}
		rctx.RoutePath = path.Clean("/" + routePath)

		next.ServeHTTP(w, r)
	})
}

func (h *Handler) indexFile(w http.ResponseWriter, r *http.Request) {
	file, err := h.clients.IndexFile(r.Context(), authn.Actor(r), chi.URLParam(r, repositoryParam),
		chi.URLParam(r, distributionParam), chi.URLParam(r, "*"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.serve(w, r, file)
}

func (h *Handler) poolFile(w http.ResponseWriter, r *http.Request) {
	packageID, err := uuid.Parse(chi.URLParam(r, packageIDParam))
	if err != nil {
		h.writeError(w, r, service.ErrPackageNotFound)
		return
	}

	file, err := h.clients.PoolFile(r.Context(), authn.Actor(r), chi.URLParam(r, repositoryParam), packageID,
		chi.URLParam(r, filenameParam))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.serve(w, r, file)
}

func (h *Handler) publicKey(w http.ResponseWriter, r *http.Request) {
	file, err := h.clients.PublicKey(r.Context(), authn.Actor(r), chi.URLParam(r, repositoryParam))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.serve(w, r, file)
}

// serve answers with the file, its content type and caching, and closes it. It answers ranges and conditional
// requests by its hash, as its ETag, or else by its modification time.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, file service.ClientFile) {
	defer func() {
		if err := file.Content.Close(); err != nil {
			h.logger.ErrorContext(r.Context(), "close repository file", "error", err)
		}
	}()

	w.Header().Set("Content-Type", file.ContentType)
	switch {
	case file.Immutable && file.Public:
		w.Header().Set("Cache-Control", cacheImmutablePublic)
	case file.Immutable:
		w.Header().Set("Cache-Control", cacheImmutable)
	default:
		w.Header().Set("Cache-Control", cacheRevalidate)
	}
	if file.SHA256 != "" {
		w.Header().Set("ETag", `"`+file.SHA256+`"`)
	}
	// Sets Content-Length, and Last-Modified unless the time is zero. A package takes as long to send as it's
	// large.
	response := server.LongResponse(w)
	defer response.Done()
	http.ServeContent(response, r, "", file.ModifiedAt, file.Content)
}
