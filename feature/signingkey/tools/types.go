// Package tools offers the signing key tools of the MCP endpoint, which let an agent find, generate, describe and
// delete the OpenPGP keys that sign repositories. Importing and exporting a key, which pass its private key, are
// REST only.
package tools

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/signingkey/service"
)

// Origin tells whether a signing key existed outside pkgsilo before: one of service.Origins.
type Origin string

// EnumValues returns the origins of a signing key, the enum of its schema.
func (Origin) EnumValues() []string {
	return service.Origins
}

// GetInput is the input of signingkey_get and signingkey_delete.
type GetInput struct {
	ID uuid.UUID `json:"id" jsonschema:"The ID of the signing key."`
}

// Validate reports no error: any ID can be looked up.
func (GetInput) Validate() error {
	return nil
}

// GenerateInput is the input of signingkey_generate. Its members are named like the members of
// GenerateSigningKeyRequest in the HTTP API; userName and userEmail make the user ID, the field of the
// signingkey:create:userIds action.
type GenerateInput struct {
	Name string `json:"name" jsonschema:"The unique name of the new key, such as releases: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'. It can be changed later."`
	// Description is nil if the call leaves it out.
	Description *string `json:"description,omitempty" jsonschema:"What the key signs and who it is for, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, but must not contain control characters other than tabs and line breaks. Leave it out for none."`
	UserName    string  `json:"userName" jsonschema:"The name in the key's user ID, such as Example Releases, which clients show and which can't be changed later: 1 to 128 characters, without control characters and without '<', '>', '(' and ')'. With userEmail, it sets the field userIds, whose action the policies check."`
	// UserEmail is nil if the call leaves it out.
	UserEmail *string `json:"userEmail,omitempty" jsonschema:"The email address in the key's user ID, such as releases@example.org, which can't be changed later. The user ID is 'userName <userEmail>', or userName alone if you leave it out."`
	// ExpiresAt is nil if the call leaves it out.
	ExpiresAt *time.Time `json:"expiresAt,omitempty" jsonschema:"When the key expires and can no longer sign, in RFC 3339 and in the future. Leave it out for a key that never expires."`
}

// Validate reports the invalid members of in as validation.Errors, with the rules of the service.
func (in GenerateInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.Name, service.NameRules...),
		validation.Field(&in.Description, validation.When(in.Description != nil, service.DescriptionRules...)),
		validation.Field(&in.UserName, service.UserNameRules...),
		validation.Field(&in.UserEmail, validation.When(in.UserEmail != nil, service.UserEmailRules...)),
		validation.Field(&in.ExpiresAt, service.ExpiresAtRules...),
	)
}

func (in GenerateInput) toInput() service.GenerateInput {
	return service.GenerateInput{
		Name:        in.Name,
		Description: in.Description,
		UserID:      service.UserIDInput{Name: in.UserName, Email: in.UserEmail},
		ExpiresAt:   in.ExpiresAt,
	}
}

// UpdateInput is the input of signingkey_update, which changes the members that it sets and keeps the others. Its
// members are named like the members of PatchSigningKeyRequest in the HTTP API and the fields of the
// signingkey:update actions. Unlike a member of the patch, a member can't be null, so the tool can't make a key
// never expire.
type UpdateInput struct {
	ID          uuid.UUID `json:"id"                    jsonschema:"The ID of the signing key to change."`
	Name        *string   `json:"name,omitempty"        jsonschema:"The new name, with the rules of signingkey_generate. Leave it out to keep the current one."`
	Description *string   `json:"description,omitempty" jsonschema:"The new description, in GitHub Flavored Markdown, with the rules of signingkey_generate. An empty one removes it. Leave it out to keep the current one."`
	// ExpiresAt is checked by the service against the current expiry, which it keeps even if it has passed.
	ExpiresAt *time.Time `json:"expiresAt,omitempty" jsonschema:"The new expiry, when the key can no longer sign, in RFC 3339 and in the future, such as to extend an expired key. It re-issues the key's self-signatures under the same fingerprint, so clients need the refreshed public key afterwards. The current expiry changes nothing. Leave it out to keep the current one. To make a key never expire, use the REST API's PATCH /api/v1/signing-keys/{id} with expiresAt null."`
}

// Validate reports the invalid members of in that it sets as validation.Errors, with the rules of the service.
func (in UpdateInput) Validate() error {
	return validation.ValidateStruct(&in,
		validation.Field(&in.Name, validation.When(in.Name != nil, service.NameRules...)),
		validation.Field(&in.Description, validation.When(in.Description != nil, service.DescriptionRules...)),
	)
}

func (in UpdateInput) toPatch() service.SigningKeyPatch {
	patch := service.SigningKeyPatch{Name: in.Name, Description: in.Description}
	if in.ExpiresAt != nil {
		patch.ExpiresAt = new(in.ExpiresAt)
	}

	return patch
}

// ListInput is the input of signingkey_list: the page, and an optional name. Its Validate is
// mcpserver.ListInput's, since any name can be looked up.
type ListInput struct {
	mcpserver.ListInput

	// Name is nil if the call leaves it out.
	Name *string `json:"name,omitempty" jsonschema:"The exact name of a signing key, to list only that one. Leave it out to list every signing key."`
}

func (in ListInput) toFilter() service.ListFilter {
	return service.ListFilter{Name: in.Name}
}

// SigningKeyOutput is a signing key in the output of a tool, as SigningKeyResponse is in the HTTP API. A field that
// the actor may not read is absent. It never holds the private key.
type SigningKeyOutput struct {
	ID          uuid.UUID              `json:"id" jsonschema:"The signing key's ID."`
	Name        envelope.Field[string] `json:"name,omitzero" jsonschema:"The unique name it is known by."`
	Description envelope.Field[string] `json:"description,omitzero" jsonschema:"What it signs and who it is for, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines. Empty if it has none."`
	Fingerprint envelope.Field[string] `json:"fingerprint,omitzero" jsonschema:"The primary key's fingerprint, 40 uppercase hex digits, which apt's Signed-By takes."`
	Algorithm   envelope.Field[string] `json:"algorithm,omitzero" jsonschema:"The algorithm of the key that signs, such as rsa4096, rsa2048 or ed25519."`
	// UserIDs are the key's OpenPGP user IDs.
	UserIDs envelope.Field[[]string] `json:"userIds,omitzero" jsonschema:"The key's OpenPGP user IDs, such as 'Example Releases <releases@example.org>', which can't be changed."` //nolint:tagliatelle // Camel cased like identityId.
	// ExpiresAt is null for a key that never expires.
	ExpiresAt envelope.Field[*time.Time] `json:"expiresAt,omitzero" jsonschema:"When it can no longer sign, null for never."`
	Origin    envelope.Field[Origin]     `json:"origin,omitzero" jsonschema:"generated if pkgsilo generated it, imported if it existed outside pkgsilo before."`
	PublicKey envelope.Field[string]     `json:"publicKey,omitzero" jsonschema:"The armored public key, which clients import to verify what it signs."`
	CreatedBy envelope.Field[uuid.UUID]  `json:"createdBy,omitzero" jsonschema:"The identity that created it."`
	UpdatedBy envelope.Field[uuid.UUID]  `json:"updatedBy,omitzero" jsonschema:"The identity that last changed it."`
	CreatedAt envelope.Field[time.Time]  `json:"createdAt,omitzero" jsonschema:"When it was created."`
	UpdatedAt envelope.Field[time.Time]  `json:"updatedAt,omitzero" jsonschema:"When it was last changed."`
	// AllowedActions lists what the actor may do to the key.
	AllowedActions envelope.Field[[]SigningKeyAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow you to do to it, such as signingkey:update:name to rename it with signingkey_update, signingkey:delete, or signingkey:use to make a repository sign with it. Absent only from a new key that you may not read."`
}

// SigningKeyAction is the name of an action that the actor may do to a signing key, as SigningKeyOutput lists
// them: one of service.Actions().Allowable().
type SigningKeyAction string

// EnumValues returns the names of the actions that SigningKeyOutput can list, the enum of its schema.
func (SigningKeyAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toSigningKeyOutput(k service.SigningKey) SigningKeyOutput {
	origin, originVisible := k.Origin.Get()

	return SigningKeyOutput{
		ID:             k.ID,
		Name:           envelope.NewField(k.Name.Get()),
		Description:    envelope.NewField(k.Description.Get()),
		Fingerprint:    envelope.NewField(k.Fingerprint.Get()),
		Algorithm:      envelope.NewField(k.Algorithm.Get()),
		UserIDs:        envelope.NewField(k.UserIDs.Get()),
		ExpiresAt:      envelope.NewField(k.ExpiresAt.Get()),
		Origin:         envelope.NewField(Origin(origin), originVisible),
		PublicKey:      envelope.NewField(k.PublicKey.Get()),
		CreatedBy:      envelope.NewField(k.CreatedBy.Get()),
		UpdatedBy:      envelope.NewField(k.UpdatedBy.Get()),
		CreatedAt:      envelope.NewField(k.CreatedAt.Get()),
		UpdatedAt:      envelope.NewField(k.UpdatedAt.Get()),
		AllowedActions: envelope.NewActions[SigningKeyAction](k.AllowedActions),
	}
}
