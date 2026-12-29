package api

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/envelope"
	"pkgsilo/core/request"
	"pkgsilo/feature/signingkey/service"
)

// Origin tells whether a signing key existed outside pkgsilo before: one of service.Origins.
type Origin string

// EnumValues returns the origins of a signing key, the enum of its schema.
func (Origin) EnumValues() []string {
	return service.Origins
}

// GenerateSigningKeyRequest is the body of a request that generates a signing key.
type GenerateSigningKeyRequest struct {
	Name string `json:"name" jsonschema:"The unique name of the key, such as releases: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'."`
	// Description is absent for a key without one.
	Description *string `json:"description,omitzero" jsonschema:"The description of the key, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, without control characters other than tabs and line breaks. Empty when absent."`
	UserName    string  `json:"userName" jsonschema:"The name in the key's user ID, such as Example Releases, which clients show and which can't be changed later: 1 to 128 characters, without control characters and without '<', '>', '(' and ')'. With userEmail, it sets the field userIds, whose action the policies check."`
	// UserEmail is absent for a user ID without an email address.
	UserEmail *string `json:"userEmail,omitzero" jsonschema:"The email address in the key's user ID, such as releases@example.org, which can't be changed later. The user ID is 'userName <userEmail>', or userName alone when absent."`
	// ExpiresAt is absent for a key that never expires.
	ExpiresAt *time.Time `json:"expiresAt,omitzero" jsonschema:"When the key expires and can no longer sign, in the future. Absent for a key that never expires."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r GenerateSigningKeyRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name, service.NameRules...),
		validation.Field(&r.Description, service.DescriptionRules...),
		validation.Field(&r.UserName, service.UserNameRules...),
		validation.Field(&r.UserEmail, validation.When(r.UserEmail != nil, service.UserEmailRules...)),
		validation.Field(&r.ExpiresAt, service.ExpiresAtRules...),
	)
}

func (r GenerateSigningKeyRequest) toInput() service.GenerateInput {
	return service.GenerateInput{
		Name:        r.Name,
		Description: r.Description,
		UserID:      service.UserIDInput{Name: r.UserName, Email: r.UserEmail},
		ExpiresAt:   r.ExpiresAt,
	}
}

// ImportSigningKeyRequest is the body of a request that imports a signing key.
type ImportSigningKeyRequest struct {
	Name string `json:"name" jsonschema:"The unique name of the key, such as releases: 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-'."`
	// Description is absent for a key without one.
	Description *string `json:"description,omitzero" jsonschema:"The description of the key, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, without control characters other than tabs and line breaks. Empty when absent."`
	PrivateKey  string  `json:"privateKey" jsonschema:"The armored private key, as gpg --armor --export-secret-keys writes it: exactly one v4 key, not revoked, with the secret key material of a primary key or subkey that signs, by RSA of at least 2048 bits or Ed25519. An expired key is accepted, so that its expiry can be extended. It's stored as it is, with all its user IDs and subkeys, but unprotected by its passphrase."`
	// Passphrase is absent for a key that no passphrase protects.
	Passphrase *string `json:"passphrase,omitzero" jsonschema:"The passphrase that protects the private key, which decrypts it once and is never stored. Absent for a key without one."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r ImportSigningKeyRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name, service.NameRules...),
		validation.Field(&r.Description, service.DescriptionRules...),
		validation.Field(&r.PrivateKey, validation.Required),
	)
}

func (r ImportSigningKeyRequest) toInput() service.ImportInput {
	in := service.ImportInput{Name: r.Name, Description: r.Description, PrivateKey: []byte(r.PrivateKey)}
	if r.Passphrase != nil {
		in.Passphrase = []byte(*r.Passphrase)
	}

	return in
}

// ReplaceSigningKeyRequest is the body of a request that replaces all settable fields of a signing key. Everything
// else comes from the key.
type ReplaceSigningKeyRequest struct {
	Name        string `json:"name" jsonschema:"The unique name of the key, with the rules of the name of a new key."`
	Description string `json:"description,omitzero" jsonschema:"The description of the key, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, without control characters other than tabs and line breaks. Absent sets the empty description."`
	// ExpiresAt is absent or null for a key that never expires. The service checks it against the current one.
	ExpiresAt *time.Time `json:"expiresAt,omitzero" jsonschema:"When the key expires and can no longer sign. Absent or null makes it never expire. A new expiry must be in the future; the current one, even a past one, changes nothing. Changing it re-issues the key's self-signatures under the same fingerprint, so clients need the refreshed public key afterwards."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r ReplaceSigningKeyRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name, service.NameRules...),
		validation.Field(&r.Description, service.DescriptionRules...),
	)
}

func (r ReplaceSigningKeyRequest) toInput() service.SigningKeyReplacement {
	return service.SigningKeyReplacement{Name: r.Name, Description: r.Description, ExpiresAt: r.ExpiresAt}
}

// PatchSigningKeyRequest is the body of a request that changes some settable fields of a signing key, a JSON
// Merge Patch: a member that it leaves out stays unchanged.
type PatchSigningKeyRequest struct {
	Name        request.Optional[string] `json:"name,omitzero" jsonschema:"The new name, with the rules of the name of a new key."`
	Description request.Optional[string] `json:"description,omitzero" jsonschema:"The new description, in GitHub Flavored Markdown, with the rules of the description of a new key."`
	// ExpiresAt may be null, which makes the key never expire. The service checks it against the current one.
	ExpiresAt request.Optional[*time.Time] `json:"expiresAt,omitzero" jsonschema:"The new expiry, when the key can no longer sign; null makes it never expire. A new expiry must be in the future; the current one, even a past one, changes nothing. Changing it re-issues the key's self-signatures under the same fingerprint, so clients need the refreshed public key afterwards."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r PatchSigningKeyRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name, request.IfSet(service.NameRules...)),
		validation.Field(&r.Description, request.IfSet(service.DescriptionRules...)),
	)
}

func (r PatchSigningKeyRequest) toPatch() service.SigningKeyPatch {
	return service.SigningKeyPatch{
		Name: r.Name.Pointer(), Description: r.Description.Pointer(), ExpiresAt: r.ExpiresAt.Nullable(),
	}
}

// SigningKeyResponse is the representation of a signing key in responses. A field that the caller may not read is
// absent. It never holds the private key.
type SigningKeyResponse struct {
	ID          uuid.UUID              `json:"id"`
	Name        envelope.Field[string] `json:"name,omitzero"`
	Description envelope.Field[string] `json:"description,omitzero" jsonschema:"The description, in GitHub Flavored Markdown, which the web UI renders with single line breaks kept. It may span lines, and is empty when not set."`
	Fingerprint envelope.Field[string] `json:"fingerprint,omitzero" jsonschema:"The primary key's fingerprint, 40 uppercase hex digits, as apt's Signed-By takes it."`
	Algorithm   envelope.Field[string] `json:"algorithm,omitzero" jsonschema:"The algorithm of the key that signs, such as rsa4096, rsa2048 or ed25519."`
	// UserIDs are the key's OpenPGP user IDs.
	UserIDs envelope.Field[[]string] `json:"userIds,omitzero" jsonschema:"The key's OpenPGP user IDs, such as 'Example Releases <releases@example.org>', which can't be changed."` //nolint:tagliatelle // Camel cased like identityId.
	// ExpiresAt is null for a key that never expires, and absent if it's hidden.
	ExpiresAt envelope.Field[*time.Time] `json:"expiresAt,omitzero" jsonschema:"When the key can no longer sign, null for never. Clients need the refreshed public key after it changes."`
	Origin    envelope.Field[Origin]     `json:"origin,omitzero" jsonschema:"Whether pkgsilo generated the key or it was imported, and so existed outside pkgsilo before."`
	PublicKey envelope.Field[string]     `json:"publicKey,omitzero" jsonschema:"The armored public key, as clients import it, such as into /etc/apt/keyrings."`
	CreatedBy envelope.Field[uuid.UUID]  `json:"createdBy,omitzero"`
	UpdatedBy envelope.Field[uuid.UUID]  `json:"updatedBy,omitzero"`
	CreatedAt envelope.Field[time.Time]  `json:"createdAt,omitzero"`
	UpdatedAt envelope.Field[time.Time]  `json:"updatedAt,omitzero"`
	// AllowedActions lists what the caller may do to the key.
	AllowedActions envelope.Field[[]SigningKeyAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow the caller to do to it, such as signingkey:delete, signingkey:export or signingkey:use. Absent only from a new key that the caller may not read."`
}

// ExportedSigningKeyResponse is the representation of an exported signing key: its private key, which is never
// hidden, but an envelope.Field because every member of a representation is.
type ExportedSigningKeyResponse struct {
	PrivateKey envelope.Field[string] `json:"privateKey,omitzero" jsonschema:"The armored private key, unprotected by any passphrase, with all its user IDs and subkeys, as gpg --import reads it. Anyone who has it can sign as the key."`
}

// SigningKeyAction is the name of an action that the caller may do to a signing key, as SigningKeyResponse lists
// them: one of service.Actions().Allowable().
type SigningKeyAction string

// EnumValues returns the names of the actions that SigningKeyResponse can list, the enum of its schema.
func (SigningKeyAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toSigningKeyResponse(k service.SigningKey) SigningKeyResponse {
	origin, originVisible := k.Origin.Get()

	return SigningKeyResponse{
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
