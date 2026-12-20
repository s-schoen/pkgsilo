package authz

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/audit"
	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/telemetrytest"
)

// insertIdentity stores an identity row for memberships to refer to and returns its ID. The table belongs
// to the identity feature, so the row is written directly.
func insertIdentity(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()

	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO identities (id, username, display_name, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, 'Test', $1, $1, $3, $3)`,
		id, "identity-"+id.String(), time.Now(),
	)
	require.NoError(t, err)

	return id
}

// insertGroup stores a group row with the identities as members and returns its ID. The tables belong to
// the group feature, so the rows are written directly.
func insertGroup(t *testing.T, db *sqlx.DB, members ...uuid.UUID) uuid.UUID {
	t.Helper()

	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO groups (id, name, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $1, $1, $3, $3)`,
		id, "group-"+id.String(), time.Now(),
	)
	require.NoError(t, err)
	addMembers(t, db, id, members...)

	return id
}

// addMembers stores the membership rows of the identities in the group.
func addMembers(t *testing.T, db *sqlx.DB, group uuid.UUID, members ...uuid.UUID) {
	t.Helper()

	for _, member := range members {
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO group_members (group_id, identity_id, created_by, created_at) VALUES ($1, $2, $2, $3)`,
			group, member, time.Now(),
		)
		require.NoError(t, err)
	}
}

// insertPolicyRow stores a policy without announcing it, and returns its ID.
func insertPolicyRow(t *testing.T, db *sqlx.DB, source string) uuid.UUID {
	t.Helper()

	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $1, $1, $4, $4)`,
		id, "policy-"+id.String(), source, time.Now(),
	)
	require.NoError(t, err)

	return id
}

// bumpRevision announces a policy change, like every policy write does in its transaction.
func bumpRevision(t *testing.T, db *sqlx.DB) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), `UPDATE policy_revision SET revision = revision + 1`)
	require.NoError(t, err)
}

// addPolicy stores a policy and announces it, and returns its ID.
func addPolicy(t *testing.T, db *sqlx.DB, source string) uuid.UUID {
	t.Helper()

	id := insertPolicyRow(t, db, source)
	bumpRevision(t, db)

	return id
}

// removeSeededPolicies removes the seeded policies, so that a test's own policies are the only ones.
func removeSeededPolicies(t *testing.T, db *sqlx.DB) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), `DELETE FROM policies`)
	require.NoError(t, err)
	bumpRevision(t, db)
}

// newEngine returns an Engine on db that records neither metrics nor spans.
func newEngine(db database.Querier) *Engine {
	return New(db, noop.NewMeterProvider(), tracenoop.NewTracerProvider())
}

// assertCan asserts the decision of a new Decider for the actor about the identity resource.
func assertCan(t *testing.T, want bool, engine *Engine, actor uuid.UUID, action Action, resource Resource) {
	t.Helper()

	decider, err := engine.For(t.Context(), actor)
	require.NoError(t, err)

	can, err := decider.Can(action, resource)
	require.NoError(t, err)
	assert.Equal(t, want, can)
}

func identityResource(id uuid.UUID, groups ...uuid.UUID) Resource {
	return Resource{Type: IdentityType, ID: id, Groups: groups}
}

func TestEngine_SeededPolicies(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	engine := newEngine(db)
	ada := insertIdentity(t, db)
	grace := insertIdentity(t, db)
	otherAction := NewAction("identity:delete")
	readKey := NewAction("apikey:read", ActionGroupRead)
	deleteKey := NewAction("apikey:delete")
	createKeyName := NewAction("apikey:create:name", "apikey:create")

	tests := []struct {
		name     string
		actor    uuid.UUID
		action   Action
		resource Resource
		want     bool
	}{
		{"an identity reads itself", ada, testAction, identityResource(ada), true},
		{"an identity doesn't read others", ada, testAction, identityResource(grace), false},
		{"an identity does nothing else to itself", ada, otherAction, identityResource(ada), false},
		{"reading itself covers only identities", ada, testAction, Resource{Type: "Other", ID: ada}, false},
		// The commands get their access from AllowAll, so that this actor is nobody special at runtime.
		{"the system actor has no access", uuid.Nil(), testAction, identityResource(ada), false},
		{"the system actor reads itself only", uuid.Nil(), testAction, identityResource(uuid.Nil()), true},
		{"the system actor does nothing else", uuid.Nil(), otherAction, identityResource(uuid.Nil()), false},
		{"an identity reads its own api keys", ada, readKey, ownedResource(ada), true},
		{"an identity deletes its own api keys", ada, deleteKey, ownedResource(ada), true},
		{"an identity creates its own api keys", ada, createKeyName, ownedResource(ada), true},
		{"an identity doesn't read others' api keys", ada, readKey, ownedResource(grace), false},
		{"an identity doesn't delete others' api keys", ada, deleteKey, ownedResource(grace), false},
		{"an identity doesn't create others' api keys", ada, createKeyName, ownedResource(grace), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCan(t, tt.want, engine, tt.actor, tt.action, tt.resource)
		})
	}
}

func TestEngine_NoPoliciesDeniesEverything(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	ada := insertIdentity(t, db)

	assertCan(t, false, newEngine(db), ada, testAction, identityResource(ada))
}

func TestEngine_ActionGroups(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `permit (principal, action in Action::"read", resource);`)
	engine := newEngine(db)
	ada := insertIdentity(t, db)
	grace := insertIdentity(t, db)

	assertCan(t, true, engine, ada, testAction, identityResource(grace))
	assertCan(t, false, engine, ada, NewAction("identity:delete"), identityResource(grace))
}

func TestEngine_ForbidOnActionGroupOverridesPermit(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `
		permit (principal, action, resource);
		forbid (principal, action in Action::"read", resource);
	`)
	ada := insertIdentity(t, db)

	assertCan(t, false, newEngine(db), ada, testAction, identityResource(ada))
}

func TestEngine_GroupsOfPrincipal(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	member := insertIdentity(t, db)
	outsider := insertIdentity(t, db)
	readers := insertGroup(t, db, member)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `permit (principal in Group::"`+readers.String()+`", action, resource);`)
	engine := newEngine(db)

	assertCan(t, true, engine, member, testAction, identityResource(outsider))
	assertCan(t, true, engine, member, NewAction("other:anything"), Resource{Type: "Other", ID: outsider})
	assertCan(t, false, engine, outsider, testAction, identityResource(member))
}

func TestEngine_GroupsOfResource(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	ada := insertIdentity(t, db)
	grace := insertIdentity(t, db)
	visible := insertGroup(t, db)
	secret := insertGroup(t, db)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `
		permit (principal, action, resource in Group::"`+visible.String()+`");
		forbid (principal, action, resource in Group::"`+secret.String()+`");
	`)
	engine := newEngine(db)

	assertCan(t, true, engine, ada, testAction, identityResource(grace, visible))
	assertCan(t, false, engine, ada, testAction, identityResource(grace))
	assertCan(t, false, engine, ada, testAction, identityResource(grace, visible, secret))
}

// TestEngine_PrincipalInGroupResource checks that a group as the resource is the entity that its members
// are in, so that a policy can let the members of a group read it.
func TestEngine_PrincipalInGroupResource(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	member := insertIdentity(t, db)
	outsider := insertIdentity(t, db)
	maintainers := insertGroup(t, db, member)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `permit (principal, action, resource is Group) when { principal in resource };`)
	engine := newEngine(db)
	resource := Resource{Type: GroupType, ID: maintainers}

	assertCan(t, true, engine, member, testAction, resource)
	assertCan(t, false, engine, outsider, testAction, resource)
}

// ownedResource returns a resource of an owned type that belongs to the identity with the given groups.
func ownedResource(owner uuid.UUID, ownerGroups ...uuid.UUID) Resource {
	return Resource{Type: "APIKey", ID: uuid.NewV4(), Owner: &Owner{ID: owner, Groups: ownerGroups}}
}

// TestEngine_Owner checks that policies can refer to the owner of a resource, and to the owner's groups,
// so that a forbid on them works.
func TestEngine_Owner(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	ada := insertIdentity(t, db)
	grace := insertIdentity(t, db)
	carol := insertIdentity(t, db)
	secret := insertGroup(t, db, grace)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `
		permit (principal, action, resource) when { resource has owner && resource.owner == principal };
		permit (principal == Identity::"`+ada.String()+`", action, resource is APIKey);
		forbid (principal, action, resource is APIKey) when { resource.owner in Group::"`+secret.String()+`" };
	`)
	engine := newEngine(db)

	assertCan(t, true, engine, carol, testAction, ownedResource(carol))
	assertCan(t, false, engine, carol, testAction, ownedResource(ada))
	assertCan(t, true, engine, ada, testAction, ownedResource(carol))
	assertCan(t, false, engine, ada, testAction, ownedResource(grace, secret))
	assertCan(t, false, engine, grace, testAction, ownedResource(grace, secret))
	// Without its groups, the owner doesn't match the forbid, which is why a resource must carry them.
	assertCan(t, true, engine, ada, testAction, ownedResource(grace))
}

// TestEngine_MissingOwner checks that a policy on the owner of a resource that lacks one fails the decision
// instead of skipping the policy.
func TestEngine_MissingOwner(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	ada := insertIdentity(t, db)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `
		permit (principal, action, resource);
		forbid (principal, action, resource is APIKey) when { resource.owner == principal };
	`)

	decider, err := newEngine(db).For(t.Context(), ada)
	require.NoError(t, err)

	can, err := decider.Can(testAction, Resource{Type: "APIKey", ID: uuid.NewV4()})

	assert.False(t, can)
	assert.Error(t, err)
}

// failingCondition is a condition that fails to evaluate, since the entity lacks the attribute.
const failingCondition = `when { resource.missing == principal };`

// TestEngine_FailingForbid checks that a forbid that fails to evaluate fails the decision, since Cedar skips
// it, so that the permit alone would decide.
func TestEngine_FailingForbid(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	policy := addPolicy(t, db, `
		permit (principal, action, resource);
		forbid (principal, action, resource) `+failingCondition)
	ada := insertIdentity(t, db)

	decider, err := newEngine(db).For(t.Context(), ada)
	require.NoError(t, err)

	can, err := decider.Can(testAction, identityResource(ada))

	assert.False(t, can, "a forbid that fails to evaluate must never result in access")
	require.Error(t, err)
	assert.Contains(t, err.Error(), policy.String()+"#1", "the error must name the policy and the statement")
}

// TestEngine_CountsDecisions checks that every decision is counted by its purpose and result only: enforce
// for Can and hint for Hint and CanSome, and allow, deny, or error for a forbid that fails to evaluate.
func TestEngine_CountsDecisions(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	ada, bob := insertIdentity(t, db), insertIdentity(t, db)
	addPolicy(t, db, `
		permit (principal, action, resource);
		forbid (principal, action, resource) when { principal == resource };
		forbid (principal, action, resource is `+GroupType+`) `+failingCondition)
	metrics := telemetrytest.New(t)

	decider, err := New(db, metrics.MeterProvider(), tracenoop.NewTracerProvider()).For(t.Context(), ada)
	require.NoError(t, err)
	for _, decide := range []func(Action, Resource) (bool, error){decider.Can, decider.Hint} {
		for range 2 {
			can, err := decide(testAction, identityResource(bob))
			require.NoError(t, err)
			require.True(t, can)
		}
		can, err := decide(testAction, identityResource(ada))
		require.NoError(t, err)
		require.False(t, can)
		_, err = decide(testAction, Resource{Type: GroupType, ID: uuid.NewV4()})
		require.Error(t, err)
	}
	can, err := decider.Hint(testAction, identityResource(bob))
	require.NoError(t, err)
	require.True(t, can)
	can, err = decider.CanSome(testAction, IdentityType)
	require.NoError(t, err)
	require.True(t, can)

	got := map[string]int64{}
	for _, point := range metrics.SumPoints[int64](t, "pkgsilo.authz.decisions") {
		require.Equal(t, 2, point.Attributes.Len(), "the purpose and the decision are the only attributes")
		purpose, _ := point.Attributes.Value("pkgsilo.authz.purpose")
		decision, _ := point.Attributes.Value("pkgsilo.authz.decision")
		got[purpose.AsString()+" "+decision.AsString()] = point.Value
	}
	assert.Equal(t, map[string]int64{
		"enforce allow": 2, "enforce deny": 1, "enforce error": 1,
		"hint allow": 4, "hint deny": 1, "hint error": 1,
	}, got)
}

// TestEngine_FailingPermit checks that a permit that fails to evaluate grants nothing, without failing the
// decision, so that the other statements still decide.
func TestEngine_FailingPermit(t *testing.T) {
	t.Parallel()
	const failingPermit = `permit (principal, action, resource) ` + failingCondition

	tests := []struct {
		name    string
		source  string
		wantCan bool
	}{
		{name: "alone", source: failingPermit, wantCan: false},
		{name: "beside a permit", source: `permit (principal, action, resource);` + failingPermit, wantCan: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			removeSeededPolicies(t, db)
			addPolicy(t, db, tt.source)
			ada := insertIdentity(t, db)

			assertCan(t, tt.wantCan, newEngine(db), ada, testAction, identityResource(ada))
		})
	}
}

// TestEngine_Revision checks that the policies are parsed once per revision and that a new revision
// applies on the next request of every instance. A policy that was stored without a new revision shows
// which policies an instance uses.
func TestEngine_Revision(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	ada := insertIdentity(t, db)
	grace := insertIdentity(t, db)
	meterProvider, tracerProvider := noop.NewMeterProvider(), tracenoop.NewTracerProvider()
	first, second := New(db, meterProvider, tracerProvider), New(db, meterProvider, tracerProvider)
	assertCan(t, false, first, ada, testAction, identityResource(grace))
	assertCan(t, false, second, ada, testAction, identityResource(grace))

	insertPolicyRow(t, db, `permit (principal, action, resource);`)
	assertCan(t, false, first, ada, testAction, identityResource(grace))
	assertCan(t, false, second, ada, testAction, identityResource(grace))

	bumpRevision(t, db)
	assertCan(t, true, first, ada, testAction, identityResource(grace))
	assertCan(t, true, second, ada, testAction, identityResource(grace))

	// A removal applies the same way, so that access is revoked at once.
	_, err := db.ExecContext(t.Context(), `DELETE FROM policies WHERE source = 'permit (principal, action, resource);'`)
	require.NoError(t, err)
	bumpRevision(t, db)
	assertCan(t, false, first, ada, testAction, identityResource(grace))
	assertCan(t, false, second, ada, testAction, identityResource(grace))
}

func TestEngine_GroupsAreReadPerRequest(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	engine := newEngine(db)
	ada := insertIdentity(t, db)
	grace := insertIdentity(t, db)
	readers := insertGroup(t, db)
	addPolicy(t, db, `permit (principal in Group::"`+readers.String()+`", action, resource);`)
	assertCan(t, false, engine, ada, testAction, identityResource(grace))

	addMembers(t, db, readers, ada)

	assertCan(t, true, engine, ada, testAction, identityResource(grace))
}

func TestEngine_UnparsablePolicy(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	policy := addPolicy(t, db, `permit (`)

	_, err := newEngine(db).For(t.Context(), uuid.NewV4())

	require.Error(t, err)
	assert.Contains(t, err.Error(), policy.String(), "the error must name the policy")
}

func TestEngine_DatabaseFails(t *testing.T) {
	t.Parallel()
	for _, table := range []string{"policy_revision", "policies", "group_members"} {
		t.Run(table, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			_, err := db.ExecContext(t.Context(), `DROP TABLE `+table)
			require.NoError(t, err)

			_, err = newEngine(db).For(t.Context(), uuid.NewV4())

			assert.Error(t, err)
		})
	}
}

// TestEngine_CanSome checks which policies allow an action on some resource of a type. A forbid scoped to
// some resources must not deny them all, so that the answer errs only toward yes, while the principal's
// scope and conditions are evaluated exactly. It pins the behavior of cedar-go's experimental batch package,
// so that an upgrade that changes it fails here. In the sources, $group is a group that the member is in,
// and $identity is another identity.
func TestEngine_CanSome(t *testing.T) {
	t.Parallel()
	const permitAll = `permit (principal, action, resource);`

	tests := []struct {
		name        string
		source      string
		wantMember  bool
		wantOutside bool
	}{
		{
			"no policy",
			``,
			false, false,
		},
		{
			"a plain permit",
			permitAll,
			true, true,
		},
		{
			"a permit on another type",
			`permit (principal, action, resource is Group);`,
			true, true,
		},
		{
			"a permit on another action",
			`permit (principal, action == Action::"identity:delete", resource);`,
			false, false,
		},
		{
			"a permit in an action group",
			`permit (principal, action in Action::"read", resource);`,
			true, true,
		},
		{
			"a permit on the owner",
			`permit (principal, action, resource) when { resource.owner == principal };`,
			true, true,
		},
		{
			"a permit on the resource itself",
			`permit (principal, action, resource) when { resource == principal };`,
			true, true,
		},
		{
			"a permit scoped to a group of the principal",
			`permit (principal in Group::"$group", action, resource);`,
			true, false,
		},
		{
			"a permit on a group of the principal",
			`permit (principal, action, resource) when { principal in Group::"$group" };`,
			true, false,
		},
		{
			"a forbid on one resource",
			permitAll + `forbid (principal, action, resource == Identity::"$identity");`,
			true, true,
		},
		{
			"a forbid on a group's resources",
			permitAll + `forbid (principal, action, resource in Group::"$group");`,
			true, true,
		},
		{
			"a forbid on another type",
			permitAll + `forbid (principal, action, resource is Group);`,
			true, true,
		},
		{
			"a forbid on the type",
			permitAll + `forbid (principal, action, resource is Identity);`,
			false, false,
		},
		{
			"an unscoped forbid",
			permitAll + `forbid (principal, action, resource);`,
			false, false,
		},
		{
			"a forbid in an action group",
			permitAll + `forbid (principal, action in Action::"read", resource);`,
			false, false,
		},
		{
			"a forbid on the resource itself",
			permitAll + `forbid (principal, action, resource) when { resource == principal };`,
			true, true,
		},
		{
			"a forbid on a group of the principal",
			permitAll + `forbid (principal, action, resource) when { principal in Group::"$group" };`,
			false, true,
		},
		{
			"a permit that fails to evaluate",
			`permit (principal, action, resource) when { principal.missing };`,
			false, false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			removeSeededPolicies(t, db)
			member, outsider := insertIdentity(t, db), insertIdentity(t, db)
			group := insertGroup(t, db, member)
			if tt.source != "" {
				addPolicy(t, db, strings.NewReplacer("$group", group.String(), "$identity", member.String()).
					Replace(tt.source))
			}
			engine := newEngine(db)

			assertCanSome(t, tt.wantMember, engine, member)
			assertCanSome(t, tt.wantOutside, engine, outsider)
		})
	}
}

// assertCanSome asserts the decision of a new Decider for the actor about testAction on some identity.
func assertCanSome(t *testing.T, want bool, engine *Engine, actor uuid.UUID) {
	t.Helper()

	decider, err := engine.For(t.Context(), actor)
	require.NoError(t, err)

	can, err := decider.CanSome(testAction, IdentityType)
	require.NoError(t, err)
	assert.Equal(t, want, can)
}

// TestEngine_CanSomeFailingForbid checks that a forbid that fails to evaluate fails the decision, as in Can.
func TestEngine_CanSomeFailingForbid(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	policy := addPolicy(t, db, `
		permit (principal, action, resource);
		forbid (principal, action, resource) when { principal.missing };`)
	ada := insertIdentity(t, db)

	decider, err := newEngine(db).For(t.Context(), ada)
	require.NoError(t, err)

	can, err := decider.CanSome(testAction, IdentityType)

	assert.False(t, can, "a forbid that fails to evaluate must never result in access")
	require.Error(t, err)
	assert.Contains(t, err.Error(), policy.String()+"#1", "the error must name the policy and the statement")
}

// publishAction is an action with a context, like package:publish.
var publishAction = NewAction("package:publish").WithContext("distribution")

// packageResource returns a resource in the repository with a parent and attributes, like a package.
func packageResource(repository uuid.UUID, version string) Resource {
	return Resource{
		Type:       "Package",
		ID:         uuid.NewV4(),
		Parent:     &Parent{Type: "Repository", ID: repository},
		Attributes: map[string]string{"name": "foo", "version": version},
	}
}

// TestEngine_ParentAttributesContext checks that policies can refer to a resource's parent and attributes,
// and to an action's context, and that CanSome ignores attributes and context, so that it errs only toward
// yes.
func TestEngine_ParentAttributesContext(t *testing.T) {
	t.Parallel()
	const permitAll = `permit (principal, action, resource);`
	toTesting, toStable := Context{"distribution": "testing"}, Context{"distribution": "stable"}

	tests := []struct {
		name string
		// source holds the policies, with $repository for the repository of the resources.
		source string
		action Action
		// wantInside and wantOutside are the decisions on a resource in the repository and one in another.
		wantInside, wantOutside bool
		// wantRC is the decision on a resource in the repository with a release candidate's version.
		wantRC   bool
		wantSome bool
	}{
		{
			name:       "a permit in the parent",
			source:     `permit (principal, action, resource in Repository::"$repository");`,
			action:     testAction,
			wantInside: true, wantRC: true, wantSome: true,
		},
		{
			name:        "a forbid in the parent",
			source:      permitAll + `forbid (principal, action, resource in Repository::"$repository");`,
			action:      testAction,
			wantOutside: true, wantSome: true,
		},
		{
			name:       "a permit on an attribute",
			source:     `permit (principal, action, resource is Package) when { resource.version like "1.0" };`,
			action:     testAction,
			wantInside: true, wantOutside: true, wantSome: true,
		},
		{
			name:       "a forbid on an attribute",
			source:     permitAll + `forbid (principal, action, resource) when { resource.version like "*~rc*" };`,
			action:     testAction,
			wantInside: true, wantOutside: true, wantSome: true,
		},
		{
			name: "a permit on the context",
			source: `permit (principal, action == Action::"package:publish", resource in Repository::"$repository")
				when { context.distribution == "testing" };`,
			action:     publishAction.With(toTesting),
			wantInside: true, wantRC: true, wantSome: true,
		},
		{
			name: "a permit on another context",
			source: `permit (principal, action == Action::"package:publish", resource)
				when { context.distribution == "testing" };`,
			action:   publishAction.With(toStable),
			wantSome: true,
		},
		{
			name:       "a forbid on the context",
			source:     permitAll + `forbid (principal, action, resource) when { context.distribution == "stable" };`,
			action:     publishAction.With(toTesting),
			wantInside: true, wantOutside: true, wantRC: true, wantSome: true,
		},
		{
			name:     "a forbid on another context",
			source:   permitAll + `forbid (principal, action, resource) when { context.distribution == "stable" };`,
			action:   publishAction.With(toStable),
			wantSome: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			removeSeededPolicies(t, db)
			ada := insertIdentity(t, db)
			repository := uuid.NewV4()
			addPolicy(t, db, strings.ReplaceAll(tt.source, "$repository", repository.String()))
			engine := newEngine(db)

			assertCan(t, tt.wantInside, engine, ada, tt.action, packageResource(repository, "1.0"))
			assertCan(t, tt.wantOutside, engine, ada, tt.action, packageResource(uuid.NewV4(), "1.0"))
			assertCan(t, tt.wantRC, engine, ada, tt.action, packageResource(repository, "1.0~rc1"))

			decider, err := engine.For(t.Context(), ada)
			require.NoError(t, err)
			can, err := decider.CanSome(tt.action, "Package")
			require.NoError(t, err)
			assert.Equal(t, tt.wantSome, can, "CanSome")
		})
	}
}

// TestEngine_MissingContext checks that a decision on an action with a context fails without it, rather
// than failing on every policy that reads it.
func TestEngine_MissingContext(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `permit (principal, action, resource);`)
	ada := insertIdentity(t, db)

	decider, err := newEngine(db).For(t.Context(), ada)
	require.NoError(t, err)

	can, err := decider.Can(publishAction, packageResource(uuid.NewV4(), "1.0"))

	assert.False(t, can)
	assert.ErrorContains(t, err, "declares the context [distribution]")
}

// pullAction is an action that the anonymous principal may be permitted, like repository:pull.
var pullAction = NewAction("repository:pull").WithContext("distribution").WithAnonymous()

// TestEngine_Anonymous checks the rail of the anonymous principal: only the permits that name it apply, every
// forbid does, and it's denied every action that isn't declared WithAnonymous.
func TestEngine_Anonymous(t *testing.T) {
	t.Parallel()
	const permitAnonymous = `permit (principal is Anonymous, action, resource);`
	toStable := Context{"distribution": "stable"}

	tests := []struct {
		name string
		// source holds the policies, with $repository for the repository of the resource.
		source string
		action Action
		// wantStable, wantTesting and wantOther are the anonymous decisions on the repository with the
		// distributions stable and testing, and on another repository with stable.
		wantStable, wantTesting, wantOther bool
		wantSome                           bool
	}{
		{
			name:   "an unconstrained permit",
			source: `permit (principal, action, resource);`,
			action: pullAction,
		},
		{
			name: "a permit for an identity",
			source: `permit (principal == Identity::"00000000-0000-0000-0000-000000000001", action,
				resource);`,
			action: pullAction,
		},
		{
			name:       "a permit is Anonymous",
			source:     permitAnonymous,
			action:     pullAction,
			wantStable: true, wantTesting: true, wantOther: true, wantSome: true,
		},
		{
			name: "a permit == Anonymous on one distribution",
			source: `permit (principal == Anonymous::"anonymous", action == Action::"repository:pull",
				resource == Repository::"$repository") when { context.distribution == "stable" };`,
			action:     pullAction,
			wantStable: true, wantSome: true,
		},
		{
			name:       "a permit in Anonymous",
			source:     `permit (principal in Anonymous::"anonymous", action, resource);`,
			action:     pullAction,
			wantStable: true, wantTesting: true, wantOther: true, wantSome: true,
		},
		{
			name:       "a permit is Anonymous in Anonymous",
			source:     `permit (principal is Anonymous in Anonymous::"anonymous", action, resource);`,
			action:     pullAction,
			wantStable: true, wantTesting: true, wantOther: true, wantSome: true,
		},
		{
			name:        "an unconstrained forbid",
			source:      permitAnonymous + `forbid (principal, action, resource) when { context.distribution == "stable" };`,
			action:      pullAction,
			wantTesting: true, wantSome: true,
		},
		{
			name:      "a forbid on the resource",
			source:    permitAnonymous + `forbid (principal, action, resource == Repository::"$repository");`,
			action:    pullAction,
			wantOther: true, wantSome: true,
		},
		{
			name:   "a forbid on the groups of identities",
			source: permitAnonymous + `forbid (principal, action, resource) unless { principal is Identity };`,
			action: pullAction,
		},
		{
			name:   "an action not declared for it",
			source: permitAnonymous,
			action: NewAction("repository:read").WithContext("distribution"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			removeSeededPolicies(t, db)
			repository := uuid.NewV4()
			addPolicy(t, db, strings.ReplaceAll(tt.source, "$repository", repository.String()))
			engine := newEngine(db)
			anonymous := audit.AnonymousActor()

			assertCan(t, tt.wantStable, engine, anonymous, tt.action.With(toStable), repositoryResource(repository))
			assertCan(t, tt.wantTesting, engine, anonymous, tt.action.With(Context{"distribution": "testing"}),
				repositoryResource(repository))
			assertCan(t, tt.wantOther, engine, anonymous, tt.action.With(toStable), repositoryResource(uuid.NewV4()))

			decider, err := engine.For(t.Context(), anonymous)
			require.NoError(t, err)
			can, err := decider.CanSome(tt.action, "Repository")
			require.NoError(t, err)
			assert.Equal(t, tt.wantSome, can, "CanSome")
		})
	}
}

// TestEngine_AnonymousRailSparesIdentities checks that the rail of the anonymous principal leaves the decisions
// of identities as they are.
func TestEngine_AnonymousRailSparesIdentities(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	removeSeededPolicies(t, db)
	addPolicy(t, db, `permit (principal, action, resource);`)
	engine := newEngine(db)
	repository := repositoryResource(uuid.NewV4())
	pull := pullAction.With(Context{"distribution": "stable"})

	assertCan(t, true, engine, insertIdentity(t, db), pull, repository)
	assertCan(t, false, engine, audit.AnonymousActor(), pull, repository)
}

// repositoryResource returns a resource without parent or attributes, like a repository.
func repositoryResource(id uuid.UUID) Resource {
	return Resource{Type: "Repository", ID: id}
}
