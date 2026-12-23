// Package tools offers the package tools of the MCP endpoint, which let an agent manage the packages in the
// repositories that pkgsilo hosts. Packages are binary files, so they're uploaded and downloaded over the HTTP API
// only.
package tools

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/package/service"
)

// ListInput is the input of package_list: the repository, the page of its packages, and optional filters. Its
// Validate is mcpserver.ListInput's, since any repository ID and values can be looked up.
type ListInput struct {
	mcpserver.ListInput

	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository whose packages to list."`
	// Name, Architecture and Distribution are nil if the call leaves them out.
	Name         *string `json:"name,omitempty"         jsonschema:"The exact name of the packages to list, such as hello. Leave it out to list packages of every name."`
	Architecture *string `json:"architecture,omitempty" jsonschema:"The exact architecture of the packages to list, such as amd64 or noarch. Leave it out to list packages of every architecture."`
	Distribution *string `json:"distribution,omitempty" jsonschema:"The name of the distribution whose packages to list, such as stable. Leave it out to list the packages of the pool, published or not."`
}

func (in ListInput) toFilter() service.ListFilter {
	return service.ListFilter{Name: in.Name, Architecture: in.Architecture, Distribution: in.Distribution}
}

// GetInput is the input of package_get, package_list_dependencies and package_delete.
type GetInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	ID           uuid.UUID `json:"id"           jsonschema:"The ID of the package."`
}

// Validate reports no error: any IDs can be looked up.
func (GetInput) Validate() error {
	return nil
}

// OverviewInput is the input of package_overview, which takes no arguments.
type OverviewInput struct{}

// Validate reports no error: there's nothing to validate.
func (OverviewInput) Validate() error {
	return nil
}

// PublicationInput is the input of package_publish and package_unpublish.
type PublicationInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	ID           uuid.UUID `json:"id"           jsonschema:"The ID of the package."`
	Distribution string    `json:"distribution" jsonschema:"The name of the distribution of the repository, such as stable."`
}

// Validate reports no error: any IDs and distribution name can be looked up.
func (PublicationInput) Validate() error {
	return nil
}

// UpdatePublicationsInput is the input of package_update_publications.
type UpdatePublicationsInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	Distribution string    `json:"distribution" jsonschema:"The name of the distribution of the repository, such as stable."`
	// Publish and Unpublish are nil if the call leaves them out.
	Publish   []uuid.UUID `json:"publish,omitempty"   jsonschema:"The IDs of the packages of the repository to publish into the distribution. A package that it holds already stays. Leave it out to only unpublish. At least one ID in publish or unpublish, and none in both."`
	Unpublish []uuid.UUID `json:"unpublish,omitempty" jsonschema:"The IDs of the packages of the repository to take out of the distribution, each published there. Leave it out to only publish. At least one ID in publish or unpublish, and none in both."`
}

// Validate applies the service's rules of the IDs of a change.
func (in UpdatePublicationsInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.Publish, service.PublishRules(in.Unpublish)...),
		validation.Field(&in.Unpublish, service.UnpublishRules(in.Publish)...),
	)
}

func (in UpdatePublicationsInput) toChange() service.PublicationChange {
	return service.PublicationChange{Distribution: in.Distribution, Publish: in.Publish, Unpublish: in.Unpublish}
}

// PackageOutput is a package in the output of a tool, as PackageResponse is in the HTTP API. A field that the
// actor may not read is absent. The members' descriptions are part of the output schema, which describes them to
// agents.
type PackageOutput struct {
	ID             uuid.UUID                           `json:"id" jsonschema:"The package's ID."`
	Name           envelope.Field[string]              `json:"name,omitzero" jsonschema:"The name of the package, such as hello."`
	Version        envelope.Field[string]              `json:"version,omitzero" jsonschema:"The version in its format's canonical form, without an epoch of 0 unless a deb's upstream version holds a colon: [epoch:]upstream[-revision] for deb, [epoch:]version-release for rpm."`
	Architecture   envelope.Field[string]              `json:"architecture,omitzero" jsonschema:"The architecture that the package states, such as amd64, all, x86_64 or noarch."`
	Filename       envelope.Field[string]              `json:"filename,omitzero" jsonschema:"The name of the file, derived from the name, version and architecture."`
	Size           envelope.Field[int64]               `json:"size,omitzero" jsonschema:"The size of the file in bytes."`
	SHA256         envelope.Field[string]              `json:"sha256,omitzero" jsonschema:"The SHA-256 of the file, in lowercase hex."`
	Summary        envelope.Field[string]              `json:"summary,omitzero" jsonschema:"The one-line summary that the package states."`
	Description    envelope.Field[string]              `json:"description,omitzero" jsonschema:"The description that the package states, which may span lines."`
	Maintainer     envelope.Field[string]              `json:"maintainer,omitzero" jsonschema:"The maintainer that the package states. Empty if it states none."`
	Homepage       envelope.Field[string]              `json:"homepage,omitzero" jsonschema:"The homepage that the package states. Empty if it states none."`
	Distributions  envelope.Field[[]string]            `json:"distributions,omitzero" jsonschema:"The names of the distributions of the repository that the package is published in, in order."`
	Publications   envelope.Field[[]PublicationOutput] `json:"publications,omitzero" jsonschema:"Who published the package into each of its distributions and when, in the order of distributions. Absent too if you may not read distributions."`
	CreatedBy      envelope.Field[uuid.UUID]           `json:"createdBy,omitzero" jsonschema:"The identity that uploaded it."`
	CreatedAt      envelope.Field[time.Time]           `json:"createdAt,omitzero" jsonschema:"When it was uploaded. Packages never change."`
	AllowedActions envelope.Field[[]PackageAction]     `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow you to do to it, such as package:download to download its file over the HTTP API, or package:delete. package:publish is listed if you may publish it into at least one of the repository's distributions, and package:unpublish if you may take it out of at least one it is in."`
}

// PublicationOutput is the publication of a package in a distribution, in PackageOutput.
type PublicationOutput struct {
	Distribution string     `json:"distribution" jsonschema:"The name of the distribution."`
	CreatedBy    *uuid.UUID `json:"createdBy" jsonschema:"The identity that published the package into it, null if it was published before pkgsilo recorded that."`
	CreatedAt    *time.Time `json:"createdAt" jsonschema:"When the package was published into it, null if it was published before pkgsilo recorded that."`
}

func toPublicationOutputs(field authz.Field[[]service.Publication]) ([]PublicationOutput, bool) {
	publications := make([]PublicationOutput, len(field.Value))
	for i, p := range field.Value {
		publications[i] = PublicationOutput{Distribution: p.Distribution, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt}
	}

	return publications, field.Visible
}

// PackageAction is the name of an action that the actor may do to a package, as PackageOutput lists them: one of
// service.Actions().Allowable().
type PackageAction string

// EnumValues returns the names of the actions that PackageOutput can list, the enum of its schema.
func (PackageAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toPackageOutput(p service.Package) PackageOutput {
	return PackageOutput{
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
		Publications:   envelope.NewField(toPublicationOutputs(p.Publications)),
		CreatedBy:      envelope.NewField(p.CreatedBy.Get()),
		CreatedAt:      envelope.NewField(p.CreatedAt.Get()),
		AllowedActions: envelope.NewActions[PackageAction](p.AllowedActions),
	}
}

// PackageDependenciesOutput is the output of package_list_dependencies, as PackageDependenciesResponse is in the HTTP
// API. Its member is never hidden; it's an envelope.Field only because every member of an output is.
type PackageDependenciesOutput struct {
	Dependencies envelope.Field[[]DependencyGroupOutput] `json:"dependencies,omitzero" jsonschema:"The dependencies that the package states, grouped by kind: first what it needs, then what it doesn't go with, last what it provides. A kind that it states none of is left out, and so are an rpm's requirements on rpmlib, features of rpm itself. Empty if it states none."`
}

// DependencyGroupOutput holds the dependencies of one kind.
type DependencyGroupOutput struct {
	Kind  DependencyKind `json:"kind" jsonschema:"The kind, named after the deb field or the rpm tag that states it: preDepends, depends, breaks and replaces only for deb, requires, supplements and obsoletes only for rpm, the others for both. An rpm's Requires(missingok), which may be missing, is in recommends."`
	Items []string       `json:"items" jsonschema:"The dependencies as the package's format writes them, in the package's order: such as libc6 (>= 2.34) or default-mta | mail-transport-agent, whose alternatives | separates, for deb, and hello >= 1:2.10 for rpm. Never empty."`
}

// DependencyKind is the name of a kind of dependency, as DependencyGroupOutput names it: one of
// service.DependencyKinds().
type DependencyKind string

// EnumValues returns the names of the kinds, the enum of the schema.
func (DependencyKind) EnumValues() []string {
	return service.DependencyKinds()
}

func toPackageDependenciesOutput(groups []service.DependencyGroup) PackageDependenciesOutput {
	dependencies := make([]DependencyGroupOutput, len(groups))
	for i, group := range groups {
		dependencies[i] = DependencyGroupOutput{Kind: DependencyKind(group.Kind), Items: group.Items}
	}

	return PackageDependenciesOutput{Dependencies: envelope.Visible(dependencies)}
}

// PackageOverviewOutput is the output of package_overview, as PackageOverviewResponse is in the HTTP API. None of its
// own members is hidden; they are envelope.Fields only because every member of an output is.
type PackageOverviewOutput struct {
	Repositories envelope.Field[[]RepositoryOverviewOutput] `json:"repositories,omitzero" jsonschema:"The repositories that you may read, in the order of their creation, those without packages included."`
	Uploads      envelope.Field[[]UploadDayOutput]          `json:"uploads,omitzero" jsonschema:"The uploads per UTC day, oldest first, from the first day of the month 11 months ago until today, of the packages whose createdAt you may read. Days without uploads are left out. Only packages that still exist count, so this isn't the growth of the repositories."`
	Latest       envelope.Field[[]LatestPackageOutput]      `json:"latest,omitzero" jsonschema:"The 10 newest packages, newest first, out of those whose createdAt you may read."`
}

// RepositoryOverviewOutput is a repository in the output of package_overview.
type RepositoryOverviewOutput struct {
	RepositoryID uuid.UUID             `json:"repositoryId" jsonschema:"The ID of the repository."`
	Packages     int                   `json:"packages" jsonschema:"The number of packages that you may read."`
	Size         envelope.Field[int64] `json:"size,omitzero" jsonschema:"The size of the package files in bytes, of the packages whose size you may read. Absent if there are packages, but you may read the size of none."`
	Unpublished  envelope.Field[int]   `json:"unpublished,omitzero" jsonschema:"The number of packages in no distribution, of those whose distributions you may read. Absent if there are packages, but you may read the distributions of none."`
}

// UploadDayOutput is a day with uploads in the output of package_overview.
type UploadDayOutput struct {
	Date     string `json:"date" jsonschema:"The UTC day, as YYYY-MM-DD."`
	Packages int    `json:"packages" jsonschema:"The number of packages uploaded on the day that still exist."`
}

// LatestPackageOutput is one of the newest packages in the output of package_overview. A field that the actor may
// not read is absent.
type LatestPackageOutput struct {
	ID           uuid.UUID                 `json:"id" jsonschema:"The ID of the package."`
	RepositoryID uuid.UUID                 `json:"repositoryId" jsonschema:"The ID of the package's repository."`
	Name         envelope.Field[string]    `json:"name,omitzero" jsonschema:"The name of the package, such as hello."`
	Version      envelope.Field[string]    `json:"version,omitzero" jsonschema:"The version in its format's canonical form."`
	Architecture envelope.Field[string]    `json:"architecture,omitzero" jsonschema:"The architecture that the package states, such as amd64."`
	CreatedBy    envelope.Field[uuid.UUID] `json:"createdBy,omitzero" jsonschema:"The identity that uploaded the package."`
	CreatedAt    time.Time                 `json:"createdAt" jsonschema:"When the package was uploaded."`
}

func toPackageOverviewOutput(o service.Overview) PackageOverviewOutput {
	repositories := make([]RepositoryOverviewOutput, len(o.Repositories))
	for i, r := range o.Repositories {
		repositories[i] = RepositoryOverviewOutput{
			RepositoryID: r.RepositoryID,
			Packages:     r.Packages,
			Size:         envelope.NewField(r.Size.Get()),
			Unpublished:  envelope.NewField(r.Unpublished.Get()),
		}
	}
	uploads := make([]UploadDayOutput, len(o.Uploads))
	for i, d := range o.Uploads {
		uploads[i] = UploadDayOutput{Date: d.Date.Format(time.DateOnly), Packages: d.Packages}
	}
	latest := make([]LatestPackageOutput, len(o.Latest))
	for i, p := range o.Latest {
		latest[i] = LatestPackageOutput{
			ID:           p.ID,
			RepositoryID: p.RepositoryID,
			Name:         envelope.NewField(p.Name.Get()),
			Version:      envelope.NewField(p.Version.Get()),
			Architecture: envelope.NewField(p.Architecture.Get()),
			CreatedBy:    envelope.NewField(p.CreatedBy.Get()),
			CreatedAt:    p.CreatedAt,
		}
	}

	return PackageOverviewOutput{
		Repositories: envelope.Visible(repositories),
		Uploads:      envelope.Visible(uploads),
		Latest:       envelope.Visible(latest),
	}
}
