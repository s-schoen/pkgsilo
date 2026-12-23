package api

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/packagefile"
	"pkgsilo/feature/package/service"
)

// The media types of an upload: any of them for a package of either format, since the repository's format
// decides how it's parsed.
const (
	octetStreamMediaType = "application/octet-stream"
	debMediaType         = "application/vnd.debian.binary-package"
	rpmMediaType         = "application/x-rpm"
)

// uploadMediaTypes are the media types of an upload.
var uploadMediaTypes = []string{octetStreamMediaType, debMediaType, rpmMediaType}

// fileMediaTypes are the media types of a package's file, by format.
var fileMediaTypes = map[string]string{
	packagefile.FormatDeb: debMediaType,
	packagefile.FormatRPM: rpmMediaType,
}

// PackageResponse is the representation of a package in responses. A field that the caller may not read is
// absent.
type PackageResponse struct {
	ID             uuid.UUID                             `json:"id"`
	Name           envelope.Field[string]                `json:"name,omitzero" jsonschema:"The name of the package, such as hello."`
	Version        envelope.Field[string]                `json:"version,omitzero" jsonschema:"The version in its format's canonical form, without an epoch of 0 unless a deb's upstream version holds a colon: [epoch:]upstream[-revision] for deb, [epoch:]version-release for rpm."`
	Architecture   envelope.Field[string]                `json:"architecture,omitzero" jsonschema:"The architecture that the package states, such as amd64, all, x86_64 or noarch."`
	Filename       envelope.Field[string]                `json:"filename,omitzero" jsonschema:"The name of the file, derived from the name, version and architecture: name_version_architecture.deb without the epoch, or name-version-release.architecture.rpm."`
	Size           envelope.Field[int64]                 `json:"size,omitzero" jsonschema:"The size of the file in bytes."`
	SHA256         envelope.Field[string]                `json:"sha256,omitzero" jsonschema:"The SHA-256 of the file, in lowercase hex."`
	Summary        envelope.Field[string]                `json:"summary,omitzero" jsonschema:"The one-line summary: the first line of a deb's Description, an rpm's Summary."`
	Description    envelope.Field[string]                `json:"description,omitzero" jsonschema:"The description, which may span lines: the rest of a deb's Description, an rpm's Description."`
	Maintainer     envelope.Field[string]                `json:"maintainer,omitzero" jsonschema:"The maintainer: a deb's Maintainer, an rpm's Packager. Empty if the package states none."`
	Homepage       envelope.Field[string]                `json:"homepage,omitzero" jsonschema:"The homepage: a deb's Homepage, an rpm's URL. Empty if the package states none."`
	Distributions  envelope.Field[[]string]              `json:"distributions,omitzero" jsonschema:"The names of the distributions of the repository that the package is published in, in order."`
	Publications   envelope.Field[[]PublicationResponse] `json:"publications,omitzero" jsonschema:"Who published the package into each of its distributions and when, in the order of distributions. Absent too if the caller may not read distributions."`
	CreatedBy      envelope.Field[uuid.UUID]             `json:"createdBy,omitzero" jsonschema:"The identity that uploaded the package."`
	CreatedAt      envelope.Field[time.Time]             `json:"createdAt,omitzero" jsonschema:"When the package was uploaded. Packages never change."`
	AllowedActions envelope.Field[[]PackageAction]       `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow the caller to do to it, such as package:download. package:publish is listed if it's allowed into at least one of the repository's distributions, and package:unpublish if it's allowed from at least one the package is in. Absent only from an uploaded package that the caller may not read."`
}

// PublicationResponse is the representation of the publication of a package in a distribution, in PackageResponse.
type PublicationResponse struct {
	Distribution string     `json:"distribution" jsonschema:"The name of the distribution."`
	CreatedBy    *uuid.UUID `json:"createdBy" jsonschema:"The identity that published the package into it, null if it was published before pkgsilo recorded that."`
	CreatedAt    *time.Time `json:"createdAt" jsonschema:"When the package was published into it, null if it was published before pkgsilo recorded that."`
}

func toPublicationResponses(field authz.Field[[]service.Publication]) ([]PublicationResponse, bool) {
	publications := make([]PublicationResponse, len(field.Value))
	for i, p := range field.Value {
		publications[i] = PublicationResponse{Distribution: p.Distribution, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt}
	}

	return publications, field.Visible
}

// PackageAction is the name of an action that the caller may do to a package, as PackageResponse lists them: one
// of service.Actions().Allowable().
type PackageAction string

// EnumValues returns the names of the actions that PackageResponse can list, the enum of its schema.
func (PackageAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toPackageResponse(p service.Package) PackageResponse {
	return PackageResponse{
		ID:             p.ID,
		Name:           envelope.NewField(p.Name.Get()),
		Version:        envelope.NewField(p.Version.Get()),
		Architecture:   envelope.NewField(p.Architecture.Get()),
		Filename:       envelope.NewField(p.Filename.Get()),
		Size:           envelope.NewField(p.Size.Get()),
		SHA256:         envelope.NewField(p.SHA256.Get()),
		Summary:        envelope.NewField(p.Summary.Get()),
		Description:    envelope.NewField(p.Description.Get()),
		Maintainer:     envelope.NewField(p.Maintainer.Get()),
		Homepage:       envelope.NewField(p.Homepage.Get()),
		Distributions:  envelope.NewField(p.Distributions.Get()),
		Publications:   envelope.NewField(toPublicationResponses(p.Publications)),
		CreatedBy:      envelope.NewField(p.CreatedBy.Get()),
		CreatedAt:      envelope.NewField(p.CreatedAt.Get()),
		AllowedActions: envelope.NewActions[PackageAction](p.AllowedActions),
	}
}

// PackageDependenciesResponse is the representation of a package's dependencies in responses. Its member is never
// hidden; it's an envelope.Field only because every member of a representation is.
type PackageDependenciesResponse struct {
	Dependencies envelope.Field[[]DependencyGroupResponse] `json:"dependencies,omitzero" jsonschema:"The dependencies that the package states, grouped by kind: first what it needs, then what it doesn't go with, last what it provides. A kind that it states none of is left out, and so are an rpm's requirements on rpmlib, features of rpm itself. Empty if it states none."`
}

// DependencyGroupResponse holds the dependencies of one kind.
type DependencyGroupResponse struct {
	Kind  DependencyKind `json:"kind" jsonschema:"The kind, named after the deb field or the rpm tag that states it: preDepends, depends, breaks and replaces only for deb, requires, supplements and obsoletes only for rpm, the others for both. An rpm's Requires(missingok), which may be missing, is in recommends."`
	Items []string       `json:"items" jsonschema:"The dependencies as the package's format writes them, in the package's order: such as libc6 (>= 2.34) or default-mta | mail-transport-agent, whose alternatives | separates, for deb, and hello >= 1:2.10 for rpm. Never empty."`
}

// DependencyKind is the name of a kind of dependency, as DependencyGroupResponse names it: one of
// service.DependencyKinds().
type DependencyKind string

// EnumValues returns the names of the kinds, the enum of the schema.
func (DependencyKind) EnumValues() []string {
	return service.DependencyKinds()
}

func toPackageDependenciesResponse(groups []service.DependencyGroup) PackageDependenciesResponse {
	dependencies := make([]DependencyGroupResponse, len(groups))
	for i, group := range groups {
		dependencies[i] = DependencyGroupResponse{Kind: DependencyKind(group.Kind), Items: group.Items}
	}

	return PackageDependenciesResponse{Dependencies: envelope.Visible(dependencies)}
}

// UpdatePublicationsRequest is the body of a request that publishes packages into a distribution and takes others
// out of it, in one step.
type UpdatePublicationsRequest struct {
	Distribution string `json:"distribution" jsonschema:"The name of the distribution of the repository, such as stable."`
	// Publish and Unpublish are absent for a change that only unpublishes or only publishes.
	Publish   []uuid.UUID `json:"publish,omitzero" jsonschema:"The IDs of the packages of the repository to publish into the distribution. A package that it holds already stays. At least one ID in publish or unpublish, and none in both."`
	Unpublish []uuid.UUID `json:"unpublish,omitzero" jsonschema:"The IDs of the packages of the repository to take out of the distribution, each published there. At least one ID in publish or unpublish, and none in both."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r UpdatePublicationsRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Publish, service.PublishRules(r.Unpublish)...),
		validation.Field(&r.Unpublish, service.UnpublishRules(r.Publish)...),
	)
}

func (r UpdatePublicationsRequest) toChange() service.PublicationChange {
	return service.PublicationChange{Distribution: r.Distribution, Publish: r.Publish, Unpublish: r.Unpublish}
}

// PackageOverviewResponse is the representation of the package overview in responses. None of its own members is
// hidden; they are envelope.Fields only because every member of a representation is.
type PackageOverviewResponse struct {
	Repositories envelope.Field[[]RepositoryOverviewResponse] `json:"repositories,omitzero" jsonschema:"The repositories that the caller may read, in the order of their creation, those without packages included."`
	Uploads      envelope.Field[[]UploadDayResponse]          `json:"uploads,omitzero" jsonschema:"The uploads per UTC day, oldest first, from the first day of the month 11 months ago until today, of the packages whose createdAt the caller may read. Days without uploads are left out. Only packages that still exist count, so this isn't the growth of the repositories."`
	Latest       envelope.Field[[]LatestPackageResponse]      `json:"latest,omitzero" jsonschema:"The 10 newest packages, newest first, out of those whose createdAt the caller may read."`
}

// RepositoryOverviewResponse is the representation of a repository in the package overview.
type RepositoryOverviewResponse struct {
	RepositoryID uuid.UUID             `json:"repositoryId" jsonschema:"The ID of the repository."`
	Packages     int                   `json:"packages" jsonschema:"The number of packages that the caller may read."`
	Size         envelope.Field[int64] `json:"size,omitzero" jsonschema:"The size of the package files in bytes, of the packages whose size the caller may read. Absent if there are packages, but the caller may read the size of none."`
	Unpublished  envelope.Field[int]   `json:"unpublished,omitzero" jsonschema:"The number of packages in no distribution, of those whose distributions the caller may read. Absent if there are packages, but the caller may read the distributions of none."`
}

// UploadDayResponse is the representation of a day with uploads in the package overview.
type UploadDayResponse struct {
	Date     string `json:"date" jsonschema:"The UTC day, as YYYY-MM-DD."`
	Packages int    `json:"packages" jsonschema:"The number of packages uploaded on the day that still exist."`
}

// LatestPackageResponse is the representation of one of the newest packages in the package overview. A field that
// the caller may not read is absent.
type LatestPackageResponse struct {
	ID           uuid.UUID                 `json:"id" jsonschema:"The ID of the package."`
	RepositoryID uuid.UUID                 `json:"repositoryId" jsonschema:"The ID of the package's repository."`
	Name         envelope.Field[string]    `json:"name,omitzero" jsonschema:"The name of the package, such as hello."`
	Version      envelope.Field[string]    `json:"version,omitzero" jsonschema:"The version in its format's canonical form."`
	Architecture envelope.Field[string]    `json:"architecture,omitzero" jsonschema:"The architecture that the package states, such as amd64."`
	CreatedBy    envelope.Field[uuid.UUID] `json:"createdBy,omitzero" jsonschema:"The identity that uploaded the package."`
	CreatedAt    time.Time                 `json:"createdAt" jsonschema:"When the package was uploaded."`
}

func toPackageOverviewResponse(o service.Overview) PackageOverviewResponse {
	repositories := make([]RepositoryOverviewResponse, len(o.Repositories))
	for i, r := range o.Repositories {
		repositories[i] = RepositoryOverviewResponse{
			RepositoryID: r.RepositoryID,
			Packages:     r.Packages,
			Size:         envelope.NewField(r.Size.Get()),
			Unpublished:  envelope.NewField(r.Unpublished.Get()),
		}
	}
	uploads := make([]UploadDayResponse, len(o.Uploads))
	for i, d := range o.Uploads {
		uploads[i] = UploadDayResponse{Date: d.Date.Format(time.DateOnly), Packages: d.Packages}
	}
	latest := make([]LatestPackageResponse, len(o.Latest))
	for i, p := range o.Latest {
		latest[i] = LatestPackageResponse{
			ID:           p.ID,
			RepositoryID: p.RepositoryID,
			Name:         envelope.NewField(p.Name.Get()),
			Version:      envelope.NewField(p.Version.Get()),
			Architecture: envelope.NewField(p.Architecture.Get()),
			CreatedBy:    envelope.NewField(p.CreatedBy.Get()),
			CreatedAt:    p.CreatedAt,
		}
	}

	return PackageOverviewResponse{
		Repositories: envelope.Visible(repositories),
		Uploads:      envelope.Visible(uploads),
		Latest:       envelope.Visible(latest),
	}
}
