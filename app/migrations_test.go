package app

import (
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/authz"
	"pkgsilo/test/databasetest"
)

// insertIdentityRow stores an identity created by the given actor and returns its ID.
func insertIdentityRow(t *testing.T, db *sqlx.DB, username string, createdBy uuid.UUID) uuid.UUID {
	t.Helper()

	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO identities (id, username, display_name, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, 'Test', $3, $3, $4, $4)`,
		id, username, createdBy, time.Now(),
	)
	require.NoError(t, err)

	return id
}

// TestSeededPolicies_ManageOwnAPIKeys checks that the seeded policies let every identity manage its own API keys
// and nobody else's.
func TestSeededPolicies_ManageOwnAPIKeys(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	engine := authz.New(db, noop.NewMeterProvider(), tracenoop.NewTracerProvider())
	ada := insertIdentityRow(t, db, "ada", uuid.NewV4())
	grace := insertIdentityRow(t, db, "grace", uuid.NewV4())
	deleteKey := authz.NewAction("apikey:delete")
	keyOf := func(owner uuid.UUID) authz.Resource {
		return authz.Resource{Type: "APIKey", ID: uuid.NewV4(), Owner: &authz.Owner{ID: owner}}
	}
	assertCanDelete := func(want bool, resource authz.Resource) {
		t.Helper()
		decider, err := engine.For(t.Context(), ada)
		require.NoError(t, err)
		can, err := decider.Can(deleteKey, resource)
		require.NoError(t, err)
		assert.Equal(t, want, can)
	}

	assertCanDelete(true, keyOf(ada))
	assertCanDelete(false, keyOf(grace))
}

// TestSeededPolicies_ReadOwnFields checks that the seeded policies let every identity read the fields of its own
// identity and API keys and nobody else's.
func TestSeededPolicies_ReadOwnFields(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	engine := authz.New(db, noop.NewMeterProvider(), tracenoop.NewTracerProvider())
	ada := insertIdentityRow(t, db, "ada", uuid.NewV4())
	grace := insertIdentityRow(t, db, "grace", uuid.NewV4())
	readUsername := authz.NewAction("identity:read:username", "read", "identity:readFields")
	readKeyName := authz.NewAction("apikey:read:name", "read", "apikey:readFields")
	keyOf := func(owner uuid.UUID) authz.Resource {
		return authz.Resource{Type: "APIKey", ID: uuid.NewV4(), Owner: &authz.Owner{ID: owner}}
	}
	assertCan := func(want bool, action authz.Action, resource authz.Resource) {
		t.Helper()
		decider, err := engine.For(t.Context(), ada)
		require.NoError(t, err)
		can, err := decider.Can(action, resource)
		require.NoError(t, err)
		assert.Equal(t, want, can)
	}
	identity := func(id uuid.UUID) authz.Resource { return authz.Resource{Type: authz.IdentityType, ID: id} }

	assertCan(true, readUsername, identity(ada))
	assertCan(false, readUsername, identity(grace))
	assertCan(true, readKeyName, keyOf(ada))
	assertCan(false, readKeyName, keyOf(grace))
}

// TestSeededPolicies_ManageOwnPassword checks that the seeded policies let every identity read and change its own
// password and nobody else's, and never reset one.
func TestSeededPolicies_ManageOwnPassword(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	engine := authz.New(db, noop.NewMeterProvider(), tracenoop.NewTracerProvider())
	ada := insertIdentityRow(t, db, "ada", uuid.NewV4())
	grace := insertIdentityRow(t, db, "grace", uuid.NewV4())
	readSetAt := authz.NewAction("password:read:setAt", "read", "password:readFields")
	change := authz.NewAction("password:change")
	reset := authz.NewAction("password:reset")
	passwordOf := func(owner uuid.UUID) authz.Resource {
		return authz.Resource{Type: "Password", ID: owner, Owner: &authz.Owner{ID: owner}}
	}
	assertCan := func(want bool, action authz.Action, resource authz.Resource) {
		t.Helper()
		decider, err := engine.For(t.Context(), ada)
		require.NoError(t, err)
		can, err := decider.Can(action, resource)
		require.NoError(t, err)
		assert.Equal(t, want, can)
	}

	assertCan(true, readSetAt, passwordOf(ada))
	assertCan(true, change, passwordOf(ada))
	assertCan(false, reset, passwordOf(ada))
	assertCan(false, readSetAt, passwordOf(grace))
	assertCan(false, change, passwordOf(grace))
}
