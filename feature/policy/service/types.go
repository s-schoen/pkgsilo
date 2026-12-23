// Package service implements the policy domain: the Cedar policies that decide what identities may do, and
// the checks that keep a policy with a mistake from being saved.
package service

import (
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
	"pkgsilo/core/rules"
)

// MaxNameLength is the longest policy name, in characters, for the descriptions of the transports that name
// it.
const MaxNameLength = 128

// Rules of the policy fields, for the inputs of every transport that sets them: the request bodies of the
// HTTP API and the arguments of the MCP tools. Callers must not modify them.
var (
	// NameRules are the rules of a policy name: 1 to MaxNameLength characters, not all whitespace, and no
	// control characters.
	NameRules = []validation.Rule{
		validation.Required,
		rules.NotBlank,
		rules.NoControlCharacters,
		validation.RuneLength(1, MaxNameLength),
	}
	// SourceRules are the rules of a policy source: it's required. The service checks the source itself
	// when it saves it, and reports a mistake with an *InvalidPolicyError.
	SourceRules = []validation.Rule{
		validation.Required,
	}
)

// Policy is a named document of one or more Cedar statements, as an actor sees it: every field but the ID
// is hidden unless the actor may read it. The authz tag of a field names its action, such as
// policy:read:source.
type Policy struct {
	ID     uuid.UUID
	Name   authz.Field[string] `authz:"name"`
	Source authz.Field[string] `authz:"source"`
	// CreatedBy and UpdatedBy are the identities, or audit.SystemActor, that made the changes.
	CreatedBy authz.Field[uuid.UUID] `authz:"createdBy"`
	UpdatedBy authz.Field[uuid.UUID] `authz:"updatedBy"`
	CreatedAt authz.Field[time.Time] `authz:"createdAt"`
	UpdatedAt authz.Field[time.Time] `authz:"updatedAt"`
	// AllowedActions are the actions that the actor may do to the policy.
	AllowedActions authz.AllowedActions
}

// PolicyInput holds the policy fields set by callers when creating or replacing a policy. The authz tag of a
// field names its actions, such as policy:create:source and policy:update:source.
type PolicyInput struct {
	Name   string `authz:"name"`
	Source string `authz:"source"`
}

// PolicyPatch holds the policy fields that a caller changes when patching a policy. A nil field stays as it
// is. Its members are tagged like those of PolicyInput.
type PolicyPatch struct {
	Name   *string `authz:"name"`
	Source *string `authz:"source"`
}

// ListFilter narrows the policies that List returns. Its zero value lists every policy that the actor may read.
type ListFilter struct {
	// Name, if set, keeps only the policy with exactly this name, if the actor may read its name.
	Name *string
}
