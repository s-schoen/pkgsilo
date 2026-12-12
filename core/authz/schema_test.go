package authz

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSchema(t *testing.T) {
	t.Parallel()

	got := Schema(
		Declaration{
			Type:    IdentityType,
			Actions: []Action{NewAction("identity:read", ActionGroupRead), NewAction("identity:delete")},
			Fields:  []FieldActions{NewFieldActions("identity:update", "name")},
		},
		Declaration{
			Type:    "Policy",
			Actions: []Action{NewAction("policy:read", ActionGroupRead, "policy:all")},
		},
		// Declared twice, by declarations that each add actions to it.
		Declaration{Type: "Policy", Actions: []Action{NewAction("policy:delete", "policy:all")}},
		// The base types aren't declared again.
		Declaration{Type: "Group"},
	)

	const appliesToIdentity = ` appliesTo { principal: Identity, resource: Identity, context: {} };`
	const appliesToPolicy = ` appliesTo { principal: Identity, resource: Policy, context: {} };`
	assert.Equal(t, []string{
		`entity Group;`,
		`entity Identity in [Group];`,
		`entity Anonymous;`,
		`entity Policy;`,
		`action "read";`,
		`action "identity:update";`,
		`action "policy:all";`,
		`action "identity:read" in ["read"]` + appliesToIdentity,
		`action "identity:delete"` + appliesToIdentity,
		`action "identity:update:name" in ["identity:update"]` + appliesToIdentity,
		`action "policy:read" in ["policy:all", "read"]` + appliesToPolicy,
		`action "policy:delete" in ["policy:all"]` + appliesToPolicy,
		``,
	}, strings.Split(got, "\n"))
}

// TestSchema_ActionAsGroup checks that an action group that is a declared action too is declared once.
func TestSchema_ActionAsGroup(t *testing.T) {
	t.Parallel()

	got := Schema(Declaration{
		Type:    IdentityType,
		Actions: []Action{NewAction("identity:all"), NewAction("identity:read", "identity:all")},
	})

	assert.Equal(t, 1, strings.Count(got, `action "identity:all"`), got)
}

func TestSchema_None(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "entity Group;\nentity Identity in [Group];\nentity Anonymous;\n", Schema())
}

// TestSchema_Owned checks that the resources of an owned type have their owner as an attribute, whichever of
// the type's declarations says so.
func TestSchema_Owned(t *testing.T) {
	t.Parallel()

	got := Schema(
		Declaration{Type: "APIKey", Actions: []Action{NewAction("apikey:read")}},
		Declaration{Type: "APIKey", Owned: true},
		Declaration{Type: "Policy"},
	)

	assert.Equal(t, []string{
		`entity Group;`,
		`entity Identity in [Group];`,
		`entity Anonymous;`,
		`entity APIKey { owner: Identity };`,
		`entity Policy;`,
		`action "apikey:read" appliesTo { principal: Identity, resource: APIKey, context: {} };`,
		``,
	}, strings.Split(got, "\n"))
}

// packageDeclarations declare a type with a parent and attributes, and an action with a context.
var packageDeclarations = []Declaration{
	{Type: "Repository", Actions: []Action{NewAction("repository:read")}},
	{
		Type:       "Package",
		Parent:     "Repository",
		Attributes: []string{"name", "version"},
		Actions:    []Action{NewAction("package:read"), NewAction("package:publish").WithContext("distribution")},
	},
	// Declared again, with another attribute, which comes after the first ones.
	{Type: "Package", Parent: "Repository", Attributes: []string{"version", "architecture"}},
}

// TestSchema_ParentAttributesContext checks that the schema shows a type's parent and attributes, and an
// action's context.
func TestSchema_ParentAttributesContext(t *testing.T) {
	t.Parallel()

	got := Schema(packageDeclarations...)

	assert.Equal(t, []string{
		`entity Group;`,
		`entity Identity in [Group];`,
		`entity Anonymous;`,
		`entity Repository;`,
		`entity Package in [Repository] { name: String, version: String, architecture: String };`,
		`action "repository:read" appliesTo { principal: Identity, resource: Repository, context: {} };`,
		`action "package:read" appliesTo { principal: Identity, resource: Package, context: {} };`,
		`action "package:publish" appliesTo { principal: Identity, resource: Package, ` +
			`context: { distribution: String } };`,
		``,
	}, strings.Split(got, "\n"))
}

// TestSchema_OwnedWithAttributes checks that the owner comes before the declared attributes.
func TestSchema_OwnedWithAttributes(t *testing.T) {
	t.Parallel()

	got := Schema(Declaration{Type: "APIKey", Owned: true, Attributes: []string{"name"}})

	assert.Contains(t, got, "entity APIKey { owner: Identity, name: String };\n")
}

// TestSchema_Anonymous checks that an action declared WithAnonymous applies to the anonymous principal too, and
// others to identities only.
func TestSchema_Anonymous(t *testing.T) {
	t.Parallel()

	got := Schema(Declaration{Type: "Repository", Actions: []Action{
		NewAction("repository:read"),
		NewAction("repository:pull").WithContext("distribution").WithAnonymous(),
	}})

	assert.Contains(t, got, `action "repository:read" appliesTo { principal: Identity, resource: Repository, `+
		"context: {} };\n")
	assert.Contains(t, got, `action "repository:pull" appliesTo { principal: [Identity, Anonymous], `+
		"resource: Repository, context: { distribution: String } };\n")
}
