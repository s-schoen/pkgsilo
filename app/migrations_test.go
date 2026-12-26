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
	"pkgsilo/core/migration"
	"pkgsilo/migrations"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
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

// TestSeededPolicies_ManageOwnSessions checks that the seeded policies let every identity read and end its own
// sessions and nobody else's.
func TestSeededPolicies_ManageOwnSessions(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	engine := authz.New(db, noop.NewMeterProvider(), tracenoop.NewTracerProvider())
	ada := insertIdentityRow(t, db, "ada", uuid.NewV4())
	grace := insertIdentityRow(t, db, "grace", uuid.NewV4())
	decider, err := engine.For(t.Context(), ada)
	require.NoError(t, err)

	for _, action := range []authz.Action{
		authz.NewAction("session:read", "read"),
		authz.NewAction("session:read:clientIp", "read", "session:readFields"),
		authz.NewAction("session:delete"),
	} {
		for owner, want := range map[uuid.UUID]bool{ada: true, grace: false} {
			can, err := decider.Can(action,
				authz.Resource{Type: "Session", ID: uuid.NewV4(), Owner: &authz.Owner{ID: owner}})
			require.NoError(t, err)
			assert.Equal(t, want, can, action.Name())
		}
	}
}

// TestMigration_ManageOwnSessions reverts and applies the migration that adds the policy manage-own-sessions, on a
// database whose operator has a policy with that name or not: only the policy that the migration added is removed,
// one with the name is kept, and each direction changes the policy revision, so that running instances load the
// policies again.
func TestMigration_ManageOwnSessions(t *testing.T) {
	t.Parallel()
	const (
		// before is the version of the migration before the one under test.
		before = 20261223113703
		name   = "manage-own-sessions"
		own    = "permit (principal, action, resource is Session);"
	)
	db := databasetest.New(t)
	migrator, err := migration.New(db, migrations.FS, loggertest.Discard())
	require.NoError(t, err)
	revision := func() (revision int64) {
		require.NoError(t, db.GetContext(t.Context(), &revision, `SELECT revision FROM policy_revision`))
		return revision
	}
	sources := func() (sources []string) {
		require.NoError(t, db.SelectContext(t.Context(), &sources, `SELECT source FROM policies WHERE name = $1`, name))
		return sources
	}
	seeded := sources()
	require.Len(t, seeded, 1)

	// Revert: the seeded policy goes.
	last := revision()
	require.NoError(t, migrator.Down(t.Context(), before))
	assert.Empty(t, sources())
	assert.Greater(t, revision(), last)

	// Apply again: it's back.
	last = revision()
	require.NoError(t, migrator.Up(t.Context()))
	assert.Equal(t, seeded, sources())
	assert.Greater(t, revision(), last)

	// Apply with a policy of the operator that has the name, then revert: it stays both times.
	require.NoError(t, migrator.Down(t.Context(), before))
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $1, $1, now(), now())`,
		uuid.NewV4(), name, own,
	)
	require.NoError(t, err)
	require.NoError(t, migrator.Up(t.Context()))
	assert.Equal(t, []string{own}, sources())
	require.NoError(t, migrator.Down(t.Context(), before))
	assert.Equal(t, []string{own}, sources())
}

// TestMigration_DistributionsMaxVersions reverts and applies the migration that adds the limit of versions to
// distributions, on a database that holds one: it gets no limit, and its creation as its last change.
func TestMigration_DistributionsMaxVersions(t *testing.T) {
	t.Parallel()
	// before is the version of the migration before the one under test.
	const before = 20261223130251
	db := databasetest.New(t)
	migrator, err := migration.New(db, migrations.FS, loggertest.Discard())
	require.NoError(t, err)
	require.NoError(t, migrator.Down(t.Context(), before))
	repositoryID, creator := uuid.NewV4(), uuid.NewV4()
	createdAt := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO repositories (id, name, format, description, created_by, updated_by, created_at, updated_at)
		VALUES ($1, 'internal', 'deb', '', $1, $1, now(), now())`, repositoryID)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO distributions (repository_id, name, created_by, created_at) VALUES ($1, 'stable', $2, $3)`,
		repositoryID, creator, createdAt)
	require.NoError(t, err)

	require.NoError(t, migrator.Up(t.Context()))

	var got struct {
		MaxVersions int       `db:"max_versions"`
		UpdatedBy   uuid.UUID `db:"updated_by"`
		UpdatedAt   time.Time `db:"updated_at"`
	}
	require.NoError(t, db.GetContext(t.Context(), &got, `SELECT max_versions, updated_by, updated_at FROM distributions`))
	assert.Zero(t, got.MaxVersions)
	assert.Equal(t, creator, got.UpdatedBy)
	assert.True(t, createdAt.Equal(got.UpdatedAt))
	_, err = db.ExecContext(t.Context(), `UPDATE distributions SET max_versions = -1`)
	require.ErrorContains(t, err, "distributions_max_versions_check")
}
