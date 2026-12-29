// Package tools offers the repository tools of the MCP endpoint, which let an agent find, create and describe
// the repositories that pkgsilo hosts, and manage their distributions.
package tools

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/repository/service"
)

// Format is the package format of a repository: one of service.Formats.
type Format string

// EnumValues returns the formats of a repository, the enum of its schema.
func (Format) EnumValues() []string {
	return service.Formats
}

// formatRules applies the service's rules of a format to a Format.
var formatRules = validation.By(func(value any) error {
	format, _ := value.(Format)
	return validation.Validate(string(format), service.FormatRules...)
})

// GetInput is the input of repository_get.
type GetInput struct {
	ID uuid.UUID `json:"id" jsonschema:"The ID of the repository."`
}

// Validate reports no error: any ID can be looked up.
func (GetInput) Validate() error {
	return nil
}

// CreateInput is the input of repository_create. Its members are named like the members of
// CreateRepositoryRequest in the HTTP API and the fields of the repository:create actions.
type CreateInput struct {
	Name   string `json:"name" jsonschema:"The unique name of the new repository, such as internal, which clients use to find it and which can't be changed later: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'."`
	Format Format `json:"format" jsonschema:"The package format that the repository holds, which can't be changed later: deb for APT (Debian, Ubuntu), rpm for dnf, yum, zypper and microdnf (Fedora, RHEL, openSUSE)."`
	// Description is nil if the call leaves it out.
	Description *string `json:"description,omitempty" jsonschema:"What the repository holds and who it is for, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, but must not contain control characters other than tabs and line breaks. Leave it out for none."`
	// SigningKeyID is nil if the call leaves it out.
	SigningKeyID *uuid.UUID `json:"signingKeyId,omitempty" jsonschema:"The ID of the signing key that signs the repository, as signingkey_list returns it. It needs signingkey:use on the key, which must not have expired. Leave it out for an unsigned repository."`
}

// Validate reports the invalid members of in as validation.Errors, with the rules of the service.
func (in CreateInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.Name, service.NameRules...),
		validation.Field(&in.Format, formatRules),
		validation.Field(&in.Description, validation.When(in.Description != nil, service.DescriptionRules...)),
	)
}

func (in CreateInput) toInput() service.RepositoryInput {
	return service.RepositoryInput{
		Name: in.Name, Format: string(in.Format), Description: in.Description, SigningKeyID: in.SigningKeyID,
	}
}

// UpdateInput is the input of repository_update, which changes the members that it sets and keeps the others.
// Its members are named like the members of PatchRepositoryRequest in the HTTP API and the fields of the
// repository:update actions. Like a member of the patch, a member can't be null.
type UpdateInput struct {
	ID          uuid.UUID `json:"id"                    jsonschema:"The ID of the repository to change."`
	Description *string   `json:"description,omitempty" jsonschema:"The new description, in GitHub Flavored Markdown, with the rules of repository_create. An empty one removes it. Leave it out to keep the current one."`
	// SigningKeyID can't unlink the key, since a member can't be null.
	SigningKeyID *uuid.UUID `json:"signingKeyId,omitempty" jsonschema:"The ID of the signing key to sign the repository with, as signingkey_list returns it. Another key than the current one needs signingkey:use on it, and must not have expired. Clients need the new key's public key before the repository is signed with it. Leave it out to keep the current one. To unlink the key, use the REST API's PATCH /api/v1/repositories/{id} with signingKeyId null."`
}

// Validate reports the invalid members of in that it sets as validation.Errors, with the rules of the
// service.
func (in UpdateInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.Description, validation.When(in.Description != nil, service.DescriptionRules...)),
	)
}

func (in UpdateInput) toPatch() service.RepositoryPatch {
	patch := service.RepositoryPatch{Description: in.Description}
	if in.SigningKeyID != nil {
		patch.SigningKeyID = new(in.SigningKeyID)
	}

	return patch
}

// ListInput is the input of repository_list: the page, and an optional name. Its Validate is
// mcpserver.ListInput's, since any name can be looked up.
type ListInput struct {
	mcpserver.ListInput

	// Name is nil if the call leaves it out.
	Name *string `json:"name,omitempty" jsonschema:"The exact name of a repository, to list only that one. Leave it out to list every repository."`
}

func (in ListInput) toFilter() service.ListFilter {
	return service.ListFilter{Name: in.Name}
}

// RepositoryOutput is a repository in the output of a tool, as RepositoryResponse is in the HTTP API. A field
// that the actor may not read is absent. The members' descriptions are part of the output schema, which
// describes them to agents.
type RepositoryOutput struct {
	ID             uuid.UUID                          `json:"id" jsonschema:"The repository's ID."`
	Name           envelope.Field[string]             `json:"name,omitzero" jsonschema:"The unique name it is known by, which can't be changed."`
	Format         envelope.Field[Format]             `json:"format,omitzero" jsonschema:"The package format that it holds, which can't be changed."`
	Description    envelope.Field[string]             `json:"description,omitzero" jsonschema:"What it holds and who it is for, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines. Empty if it has none."`
	SigningKeyID   envelope.Field[*uuid.UUID]         `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key that signs it, which signingkey_get describes, or null if it is unsigned."`
	CreatedBy      envelope.Field[uuid.UUID]          `json:"createdBy,omitzero" jsonschema:"The identity that created it."`
	UpdatedBy      envelope.Field[uuid.UUID]          `json:"updatedBy,omitzero" jsonschema:"The identity that last changed it."`
	CreatedAt      envelope.Field[time.Time]          `json:"createdAt,omitzero" jsonschema:"When it was created."`
	UpdatedAt      envelope.Field[time.Time]          `json:"updatedAt,omitzero" jsonschema:"When it was last changed."`
	AllowedActions envelope.Field[[]RepositoryAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow you to do to it, such as repository:update:description to change its description with repository_update, repository:createDistribution, or repository:delete. Absent only from a new repository that you may not read."`
}

// RepositoryAction is the name of an action that the actor may do to a repository, as RepositoryOutput lists
// them: one of service.Actions().Allowable().
type RepositoryAction string

// EnumValues returns the names of the actions that RepositoryOutput can list, the enum of its schema.
func (RepositoryAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toRepositoryOutput(r service.Repository) RepositoryOutput {
	format, formatVisible := r.Format.Get()

	return RepositoryOutput{
		ID:             r.ID,
		Name:           envelope.NewField(r.Name.Get()),
		Format:         envelope.NewField(Format(format), formatVisible),
		Description:    envelope.NewField(r.Description.Get()),
		SigningKeyID:   envelope.NewField(r.SigningKeyID.Get()),
		CreatedBy:      envelope.NewField(r.CreatedBy.Get()),
		UpdatedBy:      envelope.NewField(r.UpdatedBy.Get()),
		CreatedAt:      envelope.NewField(r.CreatedAt.Get()),
		UpdatedAt:      envelope.NewField(r.UpdatedAt.Get()),
		AllowedActions: envelope.NewActions[RepositoryAction](r.AllowedActions),
	}
}

// ListDistributionsInput is the input of repository_list_distributions: the repository, and the page of its
// distributions. Its Validate is mcpserver.ListInput's, since any repository ID can be looked up.
type ListDistributionsInput struct {
	mcpserver.ListInput

	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository whose distributions to list."`
}

// DistributionInput is the input of repository_create_distribution: a repository, and the name and the
// limit of versions of its new distribution.
type DistributionInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	Name         string    `json:"name"         jsonschema:"The name of the new distribution, unique within its repository and which can't be changed later, such as bookworm or stable: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'."`
	// MaxVersions is 0 if the call leaves it out, which means unlimited as well.
	MaxVersions int `json:"maxVersions,omitempty" jsonschema:"How many versions of each package the distribution holds at most, counted per name and architecture: 0 to 2147483647. 0, the default, means unlimited. Older versions past it are deleted for good at the next publish of their package."`
}

// Validate reports the invalid members of in as validation.Errors, with the rules of the service.
func (in DistributionInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.Name, service.DistributionNameRules...),
		validation.Field(&in.MaxVersions, service.MaxVersionsRules...),
	)
}

func (in DistributionInput) toInput() service.DistributionInput {
	return service.DistributionInput{Name: in.Name, MaxVersions: in.MaxVersions}
}

// UpdateDistributionInput is the input of repository_update_distribution, which changes the members that it sets
// of one of a repository's distributions and keeps the others. Like a member of the patch, a member can't be
// null.
type UpdateDistributionInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	Name         string    `json:"name"         jsonschema:"The name of the distribution to change."`
	// MaxVersions is nil if the call leaves it out.
	MaxVersions *int `json:"maxVersions,omitempty" jsonschema:"The new limit of versions of each package, counted per name and architecture: 0 to 2147483647. 0 turns the limit off. Older versions past it are deleted for good at the next publish of their package. Leave it out to keep the current one."`
}

// Validate reports the invalid members of in that it sets as validation.Errors, with the rules of the service.
// Any name can be looked up.
func (in UpdateDistributionInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.MaxVersions, validation.When(in.MaxVersions != nil, service.MaxVersionsRules...)),
	)
}

func (in UpdateDistributionInput) toPatch() service.DistributionPatch {
	return service.DistributionPatch{MaxVersions: in.MaxVersions}
}

// DeleteDistributionInput is the input of repository_delete_distribution: a repository and the name of one of
// its distributions.
type DeleteDistributionInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	Name         string    `json:"name"         jsonschema:"The name of the distribution to delete."`
}

// Validate reports no error: any name can be looked up.
func (DeleteDistributionInput) Validate() error {
	return nil
}

// DistributionOutput is a distribution of a repository in the output of a tool, as DistributionResponse is in
// the HTTP API: its name, its limit of versions, and who created and last changed it when. Reading the distributions
// of a repository is one action for the whole list, so no member of it is hidden; they are envelope.Fields only
// because every member of an output is.
type DistributionOutput struct {
	Name        envelope.Field[string]    `json:"name,omitzero"        jsonschema:"The name, unique within the repository, which can't be changed."`
	MaxVersions envelope.Field[int]       `json:"maxVersions,omitzero" jsonschema:"How many versions of each package it holds at most, counted per name and architecture; 0 means unlimited."`
	CreatedBy   envelope.Field[uuid.UUID] `json:"createdBy,omitzero"   jsonschema:"The identity that created it."`
	UpdatedBy   envelope.Field[uuid.UUID] `json:"updatedBy,omitzero"   jsonschema:"The identity that last changed it."`
	CreatedAt   envelope.Field[time.Time] `json:"createdAt,omitzero"   jsonschema:"When it was created."`
	UpdatedAt   envelope.Field[time.Time] `json:"updatedAt,omitzero"   jsonschema:"When it was last changed."`
}

func toDistributionOutput(d service.Distribution) DistributionOutput {
	return DistributionOutput{
		Name:        envelope.Visible(d.Name),
		MaxVersions: envelope.Visible(d.MaxVersions),
		CreatedBy:   envelope.Visible(d.CreatedBy),
		UpdatedBy:   envelope.Visible(d.UpdatedBy),
		CreatedAt:   envelope.Visible(d.CreatedAt),
		UpdatedAt:   envelope.Visible(d.UpdatedAt),
	}
}
