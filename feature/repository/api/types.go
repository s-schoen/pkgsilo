package api

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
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

// CreateRepositoryRequest is the body of a request that creates a repository.
type CreateRepositoryRequest struct {
	Name   string `json:"name" jsonschema:"The unique name of the repository, such as internal, fixed at creation: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'."`
	Format Format `json:"format" jsonschema:"The package format that the repository holds, fixed at creation: deb for APT, rpm for dnf, yum, zypper and microdnf."`
	// Description is absent for a repository without one.
	Description *string `json:"description,omitzero" jsonschema:"The description of the repository, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, without control characters other than tabs and line breaks. Empty when absent."`
	// SigningKeyID is absent or null for an unsigned repository.
	SigningKeyID *uuid.UUID `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key that signs the repository. Absent or null for an unsigned repository."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r CreateRepositoryRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name, service.NameRules...),
		validation.Field(&r.Format, formatRules),
		validation.Field(&r.Description, service.DescriptionRules...),
	)
}

func (r CreateRepositoryRequest) toInput() service.RepositoryInput {
	return service.RepositoryInput{
		Name: r.Name, Format: string(r.Format), Description: r.Description, SigningKeyID: r.SigningKeyID,
	}
}

// ReplaceRepositoryRequest is the body of a request that replaces all settable fields of a repository. The
// name and the format are fixed at creation.
type ReplaceRepositoryRequest struct {
	Description string `json:"description,omitzero" jsonschema:"The description of the repository, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, without control characters other than tabs and line breaks. Absent sets the empty description."`
	// SigningKeyID is absent or null to unlink the signing key.
	SigningKeyID *uuid.UUID `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key that signs the repository. Absent or null unlinks it."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r ReplaceRepositoryRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Description, service.DescriptionRules...),
	)
}

func (r ReplaceRepositoryRequest) toInput() service.RepositoryReplacement {
	return service.RepositoryReplacement{Description: r.Description, SigningKeyID: r.SigningKeyID}
}

// PatchRepositoryRequest is the body of a request that changes some settable fields of a repository, a JSON
// Merge Patch: a member that it leaves out stays unchanged.
type PatchRepositoryRequest struct {
	Description request.Optional[string] `json:"description,omitzero" jsonschema:"The new description, in GitHub Flavored Markdown, with the rules of the description of a new repository."`
	// SigningKeyID may be null, which unlinks the signing key.
	SigningKeyID request.Optional[*uuid.UUID] `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key to sign the repository with; null unlinks it."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r PatchRepositoryRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Description, request.IfSet(service.DescriptionRules...)),
	)
}

func (r PatchRepositoryRequest) toPatch() service.RepositoryPatch {
	return service.RepositoryPatch{Description: r.Description.Pointer(), SigningKeyID: r.SigningKeyID.Nullable()}
}

// RepositoryResponse is the representation of a repository in responses. A field that the caller may not read
// is absent.
type RepositoryResponse struct {
	ID             uuid.UUID                          `json:"id"`
	Name           envelope.Field[string]             `json:"name,omitzero"`
	Format         envelope.Field[Format]             `json:"format,omitzero"`
	Description    envelope.Field[string]             `json:"description,omitzero" jsonschema:"The description, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, and is empty when not set."`
	SigningKeyID   envelope.Field[*uuid.UUID]         `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key that signs the repository, null for an unsigned one. Clients need the key's public key after it changes."`
	CreatedBy      envelope.Field[uuid.UUID]          `json:"createdBy,omitzero"`
	UpdatedBy      envelope.Field[uuid.UUID]          `json:"updatedBy,omitzero"`
	CreatedAt      envelope.Field[time.Time]          `json:"createdAt,omitzero"`
	UpdatedAt      envelope.Field[time.Time]          `json:"updatedAt,omitzero"`
	AllowedActions envelope.Field[[]RepositoryAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow the caller to do to it, such as repository:delete or repository:createDistribution. Absent only from a new repository that the caller may not read."`
}

// RepositoryAction is the name of an action that the caller may do to a repository, as RepositoryResponse
// lists them: one of service.Actions().Allowable().
type RepositoryAction string

// EnumValues returns the names of the actions that RepositoryResponse can list, the enum of its schema.
func (RepositoryAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toRepositoryResponse(r service.Repository) RepositoryResponse {
	format, formatVisible := r.Format.Get()

	return RepositoryResponse{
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

// CreateDistributionRequest is the body of a request that creates a distribution of a repository.
type CreateDistributionRequest struct {
	Name string `json:"name" jsonschema:"The name of the distribution, unique within its repository and fixed at creation, such as bookworm or stable: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'."`
	// MaxVersions is absent for a distribution without a limit. It's an Optional so that null is rejected.
	MaxVersions request.Optional[int] `json:"maxVersions,omitzero" jsonschema:"How many versions of each package the distribution holds at most, counted per name and architecture: 0 to 2147483647. 0, the default when absent, means unlimited."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r CreateDistributionRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name, service.DistributionNameRules...),
		validation.Field(&r.MaxVersions, request.IfSet(service.MaxVersionsRules...)),
	)
}

func (r CreateDistributionRequest) toInput() service.DistributionInput {
	return service.DistributionInput{Name: r.Name, MaxVersions: r.MaxVersions.Value}
}

// PatchDistributionRequest is the body of a request that changes some settable fields of a distribution, a JSON
// Merge Patch: a member that it leaves out stays unchanged. The name is fixed at creation.
type PatchDistributionRequest struct {
	MaxVersions request.Optional[int] `json:"maxVersions,omitzero" jsonschema:"The new limit of versions, with the rules of the maxVersions of a new distribution; 0 turns the limit off."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r PatchDistributionRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.MaxVersions, request.IfSet(service.MaxVersionsRules...)),
	)
}

func (r PatchDistributionRequest) toPatch() service.DistributionPatch {
	return service.DistributionPatch{MaxVersions: r.MaxVersions.Pointer()}
}

// DistributionResponse is the representation of a distribution of a repository in responses: its name, its limit
// of versions, and who created and last changed it when. Reading the distributions of a repository is one action for
// the whole list, so no member of it is hidden; they are envelope.Fields only because every member of a
// representation is.
type DistributionResponse struct {
	Name        envelope.Field[string]    `json:"name,omitzero" jsonschema:"The name, unique within the repository."`
	MaxVersions envelope.Field[int]       `json:"maxVersions,omitzero" jsonschema:"How many versions of each package the distribution holds at most, counted per name and architecture; 0 means unlimited."`
	CreatedBy   envelope.Field[uuid.UUID] `json:"createdBy,omitzero"`
	UpdatedBy   envelope.Field[uuid.UUID] `json:"updatedBy,omitzero"`
	CreatedAt   envelope.Field[time.Time] `json:"createdAt,omitzero"`
	UpdatedAt   envelope.Field[time.Time] `json:"updatedAt,omitzero"`
}

func toDistributionResponse(d service.Distribution) DistributionResponse {
	return DistributionResponse{
		Name:        envelope.Visible(d.Name),
		MaxVersions: envelope.Visible(d.MaxVersions),
		CreatedBy:   envelope.Visible(d.CreatedBy),
		UpdatedBy:   envelope.Visible(d.UpdatedBy),
		CreatedAt:   envelope.Visible(d.CreatedAt),
		UpdatedAt:   envelope.Visible(d.UpdatedAt),
	}
}
