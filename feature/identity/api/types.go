package api

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/feature/identity/service"
)

// CreateIdentityRequest is the body of a request that creates an identity.
type CreateIdentityRequest struct {
	Username    string `json:"username"    jsonschema:"The unique name of the identity: 3 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-', such as ada.lovelace."`
	DisplayName string `json:"displayName" jsonschema:"The human-readable name of the identity, such as Ada Lovelace: 1 to 128 characters, without line breaks."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r CreateIdentityRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Username, service.UsernameRules...),
		validation.Field(&r.DisplayName, service.DisplayNameRules...),
	)
}

func (r CreateIdentityRequest) toInput() service.IdentityInput {
	return service.IdentityInput{Username: r.Username, DisplayName: r.DisplayName}
}

// ReplaceIdentityRequest is the body of a request that replaces all settable fields of an identity.
type ReplaceIdentityRequest struct {
	Username    string `json:"username"    jsonschema:"The unique name of the identity: 3 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-', such as ada.lovelace."`
	DisplayName string `json:"displayName" jsonschema:"The human-readable name of the identity, such as Ada Lovelace: 1 to 128 characters, without line breaks."`
	// Disabled is a pointer to tell a missing member from false: replacing an identity never enables it
	// unnoticed.
	Disabled *bool `json:"disabled" jsonschema:"Whether the identity is disabled, so that it can't authenticate in any way. Disabling it ends its sessions; its password, API keys and groups stay, and work again once it's enabled."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r ReplaceIdentityRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Username, service.UsernameRules...),
		validation.Field(&r.DisplayName, service.DisplayNameRules...),
		validation.Field(&r.Disabled, validation.NotNil),
	)
}

// toReplacement returns the replacement of r, which must be valid: Disabled must be set.
func (r ReplaceIdentityRequest) toReplacement() service.IdentityReplacement {
	return service.IdentityReplacement{Username: r.Username, DisplayName: r.DisplayName, Disabled: *r.Disabled}
}

// PatchIdentityRequest is the body of a request that changes some settable fields of an identity, a JSON
// Merge Patch: a member that it leaves out stays unchanged.
type PatchIdentityRequest struct {
	Username    request.Optional[string] `json:"username,omitzero"    jsonschema:"The new username, with the rules of the username of a new identity."`
	DisplayName request.Optional[string] `json:"displayName,omitzero" jsonschema:"The new display name, with the rules of the display name of a new identity."`
	Disabled    request.Optional[bool]   `json:"disabled,omitzero"    jsonschema:"true to disable the identity, so that it can't authenticate in any way, and false to enable it. Disabling it ends its sessions; its password, API keys and groups stay, and work again once it's enabled."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r PatchIdentityRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Username, request.IfSet(service.UsernameRules...)),
		validation.Field(&r.DisplayName, request.IfSet(service.DisplayNameRules...)),
		validation.Field(&r.Disabled, request.IfSet()),
	)
}

func (r PatchIdentityRequest) toPatch() service.IdentityPatch {
	return service.IdentityPatch{
		Username: r.Username.Pointer(), DisplayName: r.DisplayName.Pointer(), Disabled: r.Disabled.Pointer(),
	}
}

// IdentityResponse is the representation of an identity in responses. A field that the caller may not
// read is absent.
type IdentityResponse struct {
	ID             uuid.UUID                        `json:"id"                       jsonschema:"The identity's ID."`
	Username       envelope.Field[string]           `json:"username,omitzero"       jsonschema:"The unique name it is known by."`
	DisplayName    envelope.Field[string]           `json:"displayName,omitzero"    jsonschema:"Its human-readable name."`
	Disabled       envelope.Field[bool]             `json:"disabled,omitzero"       jsonschema:"Whether it is disabled, so that it can't authenticate in any way."`
	DisabledAt     envelope.Field[*time.Time]       `json:"disabledAt,omitzero"     jsonschema:"When it was disabled, null while it is enabled."`
	CreatedBy      envelope.Field[uuid.UUID]        `json:"createdBy,omitzero"      jsonschema:"The identity that created it, the nil UUID if pkgsilo did."`
	UpdatedBy      envelope.Field[uuid.UUID]        `json:"updatedBy,omitzero"      jsonschema:"The identity that last changed it, the nil UUID if pkgsilo did."`
	CreatedAt      envelope.Field[time.Time]        `json:"createdAt,omitzero"      jsonschema:"When it was created."`
	UpdatedAt      envelope.Field[time.Time]        `json:"updatedAt,omitzero"      jsonschema:"When it was last changed."`
	AllowedActions envelope.Field[[]IdentityAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow the caller to do to it, such as identity:delete. Absent only from a new identity that the caller may not read."`
}

// IdentityAction is the name of an action that the caller may do to an identity, as IdentityResponse lists
// them: one of service.Actions().Allowable().
type IdentityAction string

// EnumValues returns the names of the actions that IdentityResponse can list, the enum of its schema.
func (IdentityAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toIdentityResponse(i service.Identity) IdentityResponse {
	return IdentityResponse{
		ID:             i.ID,
		Username:       envelope.NewField(i.Username.Get()),
		DisplayName:    envelope.NewField(i.DisplayName.Get()),
		Disabled:       envelope.NewField(i.Disabled.Get()),
		DisabledAt:     envelope.NewField(i.DisabledAt.Get()),
		CreatedBy:      envelope.NewField(i.CreatedBy.Get()),
		UpdatedBy:      envelope.NewField(i.UpdatedBy.Get()),
		CreatedAt:      envelope.NewField(i.CreatedAt.Get()),
		UpdatedAt:      envelope.NewField(i.UpdatedAt.Get()),
		AllowedActions: envelope.NewActions[IdentityAction](i.AllowedActions),
	}
}
