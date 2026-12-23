// Package service implements the identity domain: the users of pkgsilo and the rules for managing them.
package service

import (
	"regexp"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
	"pkgsilo/core/rules"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

// The limits of the identity fields, for the descriptions of the transports that name them.
const (
	// MinUsernameLength and MaxUsernameLength are the shortest and the longest username.
	MinUsernameLength = 3
	MaxUsernameLength = 64
	// MaxDisplayNameLength is the longest display name, in characters.
	MaxDisplayNameLength = 128
)

// The rules of the identity fields that callers set, for the inputs of every transport that sets them: the
// request bodies of the HTTP API and the arguments of the MCP tools. Callers must not modify them.
var (
	// UsernameRules are the rules of a username: MinUsernameLength to MaxUsernameLength lowercase letters and
	// digits, optionally separated by single '.', '_' or '-'.
	UsernameRules = []validation.Rule{
		validation.Required,
		validation.Length(MinUsernameLength, MaxUsernameLength),
		validation.Match(usernamePattern).
			Error("must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'"),
	}
	// DisplayNameRules are the rules of a display name: 1 to MaxDisplayNameLength characters, not all
	// whitespace, and no control characters.
	DisplayNameRules = []validation.Rule{
		validation.Required,
		rules.NotBlank,
		rules.NoControlCharacters,
		validation.RuneLength(1, MaxDisplayNameLength),
	}
)

// Identity is a user of pkgsilo, as an actor sees it: every field but the ID is hidden unless the actor may
// read it. The authz tag of a field names its action, such as identity:read:username.
type Identity struct {
	ID          uuid.UUID
	Username    authz.Field[string] `authz:"username"`
	DisplayName authz.Field[string] `authz:"displayName"`
	// Disabled reports whether the identity is disabled, so that it can't authenticate in any way, and
	// DisabledAt is since when, nil while it's enabled.
	Disabled   authz.Field[bool]       `authz:"disabled"`
	DisabledAt authz.Field[*time.Time] `authz:"disabledAt"`
	// CreatedBy and UpdatedBy are the identities, or audit.SystemActor, that made the changes.
	CreatedBy authz.Field[uuid.UUID] `authz:"createdBy"`
	UpdatedBy authz.Field[uuid.UUID] `authz:"updatedBy"`
	CreatedAt authz.Field[time.Time] `authz:"createdAt"`
	UpdatedAt authz.Field[time.Time] `authz:"updatedAt"`
	// AllowedActions are the actions that the actor may do to the identity.
	AllowedActions authz.AllowedActions
}

// IdentityInput holds the identity fields set by callers when creating an identity, which is enabled. The authz
// tag of a field names its action, such as identity:create:username.
type IdentityInput struct {
	Username    string `authz:"username"`
	DisplayName string `authz:"displayName"`
}

// IdentityReplacement holds the identity fields set by callers when replacing an identity. The authz tag of a
// field names its action, such as identity:update:username.
type IdentityReplacement struct {
	Username    string `authz:"username"`
	DisplayName string `authz:"displayName"`
	Disabled    bool   `authz:"disabled"`
}

// IdentityPatch holds the identity fields that a caller changes when patching an identity. A nil field
// stays as it is. Its members are tagged like those of IdentityReplacement.
type IdentityPatch struct {
	Username    *string `authz:"username"`
	DisplayName *string `authz:"displayName"`
	Disabled    *bool   `authz:"disabled"`
}

// ListFilter narrows the identities that List returns. Its zero value lists every identity that the actor may
// read.
type ListFilter struct {
	// Username, if set, keeps only the identity with exactly this username, if the actor may read its username.
	Username *string
}
