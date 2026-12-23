// Package api serves the package endpoints of the HTTP API.
package api

import (
	"log/slog"
	"mime"
	"net/http"
	"path"
	"slices"
	"uuid"

	"github.com/go-chi/chi/v5"

	"pkgsilo/core/authn"
	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/core/server"
	"pkgsilo/feature/package/service"
)

// The path parameters of the package endpoints, which are mounted under the repository's path.
const (
	repositoryIDParam = "repositoryID"
	packageIDParam    = "packageID"
)

// The query parameters that list only the packages with a name, an architecture or in a distribution. An upload
// takes distributionParam once for each distribution to publish into.
const (
	nameParam         = "name"
	architectureParam = "architecture"
	distributionParam = "distribution"
)

// distributionNameParam is the path parameter of the distribution to publish a package into or take it out of.
const distributionNameParam = "name"

// Handler serves the package endpoints.
type Handler struct {
	service service.PackageService
	logger  *slog.Logger
}

// NewHandler returns a Handler that manages packages through svc and logs to logger.
func NewHandler(svc service.PackageService, logger *slog.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
}

// Routes returns the package routes, to be mounted by the caller under the path of a repository, with the
// parameter repositoryID.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.upload)
	r.Post("/publications", h.updatePublications)
	r.Get("/{"+packageIDParam+"}", h.get)
	r.Delete("/{"+packageIDParam+"}", h.delete)
	r.Get("/{"+packageIDParam+"}/dependencies", h.dependencies)
	r.Get("/{"+packageIDParam+"}/file", h.download)
	r.Put("/{"+packageIDParam+"}/distributions/{"+distributionNameParam+"}", h.publish)
	r.Delete("/{"+packageIDParam+"}/distributions/{"+distributionNameParam+"}", h.unpublish)

	return r
}

// OverviewRoutes returns the routes on the packages of all repositories, to be mounted by the caller.
func (h *Handler) OverviewRoutes() chi.Router {
	r := chi.NewRouter()
	r.Get("/overview", h.overview)

	return r
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	overview, err := h.service.Overview(r.Context(), authn.Actor(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toPackageOverviewResponse(overview))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	repositoryID, ok := repositoryID(w, r)
	if !ok {
		return
	}
	page, ok := request.ParsePagination(w, r)
	if !ok {
		return
	}

	filter := service.ListFilter{
		Name:         request.StringQueryParam(r, nameParam),
		Architecture: request.StringQueryParam(r, architectureParam),
		Distribution: request.StringQueryParam(r, distributionParam),
	}
	packages, err := h.service.List(r.Context(), authn.Actor(r), repositoryID, filter, page.Offset, page.Limit)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	data := make([]PackageResponse, len(packages.Items))
	for i, pkg := range packages.Items {
		data[i] = toPackageResponse(pkg)
	}

	envelope.WriteCollection(w, envelope.NewPagedCollection(data, page.Offset, page.Limit, packages.HasMore))
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	repositoryID, ok := repositoryID(w, r)
	if !ok {
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(uploadMediaTypes, mediaType) {
		envelope.WriteProblem(w, unsupportedMediaTypeProblem)
		return
	}

	// The service reads the body only after it checked that the caller may read the repository, and caps it. A
	// distribution name that breaks the rules of one is no distribution's, which the service reports.
	distributions := r.URL.Query()[distributionParam]
	// It takes as long to arrive as the package is large.
	body := server.LongBody(w, r.Body)
	upload, err := func() (service.Upload, error) {
		// Deferred, so that a panic is answered in time too.
		defer body.Done()
		return h.service.Upload(r.Context(), authn.Actor(r), repositoryID, body, distributions)
	}()
	if err != nil {
		// The service fails with the body's error, which is the client's.
		if body.Err() != nil {
			envelope.WriteProblem(w, bodyBrokenOffProblem)
			return
		}
		h.writeError(w, r, err)
		return
	}

	if !upload.Created {
		envelope.WriteResource(w, toPackageResponse(upload.Package))
		return
	}
	envelope.WriteCreated(w, path.Join(r.URL.Path, upload.Package.ID.String()), toPackageResponse(upload.Package))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	repositoryID, packageID, ok := packageIDs(w, r)
	if !ok {
		return
	}

	pkg, err := h.service.Get(r.Context(), authn.Actor(r), repositoryID, packageID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toPackageResponse(pkg))
}

func (h *Handler) dependencies(w http.ResponseWriter, r *http.Request) {
	repositoryID, packageID, ok := packageIDs(w, r)
	if !ok {
		return
	}

	groups, err := h.service.Dependencies(r.Context(), authn.Actor(r), repositoryID, packageID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	envelope.WriteResource(w, toPackageDependenciesResponse(groups))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	repositoryID, packageID, ok := packageIDs(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), authn.Actor(r), repositoryID, packageID); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	repositoryID, packageID, ok := packageIDs(w, r)
	if !ok {
		return
	}

	file, err := h.service.Download(r.Context(), authn.Actor(r), repositoryID, packageID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	defer func() {
		if err := file.Content.Close(); err != nil {
			h.logger.ErrorContext(r.Context(), "close package file", "error", err)
		}
	}()

	w.Header().Set("Content-Type", fileMediaTypes[file.Format])
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": file.Filename,
	}))
	// Sets Content-Length, and answers ranges and conditional requests. The file takes as long to send as it's
	// large.
	response := server.LongResponse(w)
	defer response.Done()
	http.ServeContent(response, r, "", file.CreatedAt, file.Content)
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	repositoryID, packageID, ok := packageIDs(w, r)
	if !ok {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	distribution := chi.URLParam(r, distributionNameParam)

	if !request.EnsureEmptyBody(w, r) {
		return
	}

	if err := h.service.Publish(r.Context(), authn.Actor(r), repositoryID, packageID, distribution); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) unpublish(w http.ResponseWriter, r *http.Request) {
	repositoryID, packageID, ok := packageIDs(w, r)
	if !ok {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	distribution := chi.URLParam(r, distributionNameParam)
	if err := h.service.Unpublish(r.Context(), authn.Actor(r), repositoryID, packageID, distribution); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) updatePublications(w http.ResponseWriter, r *http.Request) {
	repositoryID, ok := repositoryID(w, r)
	if !ok {
		return
	}

	var body UpdatePublicationsRequest
	if !request.DecodeJSON(w, r, &body) {
		return
	}

	// A name that breaks the rules of a distribution name is no distribution's, which the service reports.
	if err := h.service.UpdatePublications(r.Context(), authn.Actor(r), repositoryID, body.toChange()); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// repositoryID returns the repository ID from the request path, answering one that isn't a UUID like an unknown
// one.
func repositoryID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return request.UUIDParam(w, r, repositoryIDParam, repositoryNotFoundProblem)
}

// packageIDs returns the repository and package IDs from the request path, answering one that isn't a UUID like
// an unknown one.
func packageIDs(w http.ResponseWriter, r *http.Request) (repository, pkg uuid.UUID, ok bool) {
	repository, ok = repositoryID(w, r)
	if !ok {
		return uuid.UUID{}, uuid.UUID{}, false
	}
	pkg, ok = request.UUIDParam(w, r, packageIDParam, packageNotFoundProblem)

	return repository, pkg, ok
}
