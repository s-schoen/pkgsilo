package app

import (
	"testing"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/authz"
	identityservice "pkgsilo/feature/identity/service"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
)

var grace = identityservice.IdentityInput{Username: "grace", DisplayName: "Grace Hopper"}

// exec runs the statement, which must succeed.
func exec(t *testing.T, db *sqlx.DB, query string, args ...any) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

// countRows returns the number of rows of the table, whose name must be safe to format into a query.
func countRows(t *testing.T, db *sqlx.DB, table string) int {
	t.Helper()

	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, "SELECT count(*) FROM "+table))

	return count
}

// countAdministratorsPolicies returns the number of policies named administrators.
func countAdministratorsPolicies(t *testing.T, db *sqlx.DB) int {
	t.Helper()

	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, "SELECT count(*) FROM policies WHERE name = 'administrators'"))

	return count
}

// administratorsGroup returns the ID of the group named administrators.
func administratorsGroup(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	require.NoError(t, db.GetContext(t.Context(), &id, "SELECT id FROM groups WHERE name = 'administrators'"))

	return id
}

// groupMembers returns the identities that are members of the group, in no particular order.
func groupMembers(t *testing.T, db *sqlx.DB, group uuid.UUID) []uuid.UUID {
	t.Helper()

	var members []uuid.UUID
	require.NoError(t, db.SelectContext(t.Context(), &members,
		"SELECT identity_id FROM group_members WHERE group_id = $1", group))

	return members
}

// administratorsPolicy returns the source of the policy administrators.
func administratorsPolicy(t *testing.T, db *sqlx.DB) string {
	t.Helper()

	var source string
	require.NoError(t, db.GetContext(t.Context(), &source, "SELECT source FROM policies WHERE name = 'administrators'"))

	return source
}

// mayDoEverything reports whether the policies allow the identity an action that only the policy administrators grants.
func mayDoEverything(t *testing.T, db *sqlx.DB, identity uuid.UUID) bool {
	t.Helper()

	decider, err := authz.New(db, noop.NewMeterProvider(), tracenoop.NewTracerProvider()).For(t.Context(), identity)
	require.NoError(t, err)
	can, err := decider.Can(authz.NewAction("other:anything"), authz.Resource{Type: "Other", ID: uuid.New()})
	require.NoError(t, err)

	return can
}

// assertAdministrator asserts that the identity is the only member of the group administrators, which the
// policy administrators grants every action on every resource.
func assertAdministrator(t *testing.T, db *sqlx.DB, identity uuid.UUID) {
	t.Helper()

	group := administratorsGroup(t, db)
	assert.Equal(t, []uuid.UUID{identity}, groupMembers(t, db, group))
	assert.Equal(t, `permit (principal in Group::"`+group.String()+`", action, resource);`, administratorsPolicy(t, db))
	assert.True(t, mayDoEverything(t, db, identity), "the administrators policy must grant everything")
}

func TestCreateAdministrator_NewDatabase(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)

	created, err := CreateAdministrator(t.Context(), db, ada, "correct horse", false, loggertest.Discard())
	require.NoError(t, err)

	assert.Equal(t, CreatedAdministrator{GroupName: "administrators"}, created)
	id, err := FindIdentity(t.Context(), db, "ada")
	require.NoError(t, err)
	assertAdministrator(t, db, id)
	assert.Equal(t, 1, countRows(t, db, "passwords"))
}

// assertEditedPolicyRefused asserts that checkErr, which CheckAdministratorsPolicy returned, and creating the
// administrator grace without replaceEdited say that the policy was edited and names the groups, and that nothing of
// grace is left behind.
func assertEditedPolicyRefused(t *testing.T, db *sqlx.DB, checkErr error, groups []string) {
	t.Helper()

	want := &EditedPolicyError{Groups: groups}
	assert.Equal(t, want, checkErr)
	groupsBefore := countRows(t, db, "groups")

	_, err := CreateAdministrator(t.Context(), db, grace, "battery staple", false, loggertest.Discard())

	assert.Equal(t, want, err)
	_, err = FindIdentity(t.Context(), db, "grace")
	require.ErrorIs(t, err, identityservice.ErrIdentityNotFound)
	assert.Equal(t, groupsBefore, countRows(t, db, "groups"))
}

// TestCreateAdministrator_Existing creates the administrator ada, changes the group or the policy, and checks what
// creating the administrator grace does.
func TestCreateAdministrator_Existing(t *testing.T) {
	t.Parallel()

	const edited = "permit (principal, action, resource) when { false };"
	// addComment edits the policy, which keeps granting ada's group everything.
	addComment := func(t *testing.T, db *sqlx.DB) {
		t.Helper()
		exec(t, db, `UPDATE policies SET source = E'// Full access.\n' || source WHERE name = 'administrators'`)
	}
	tests := map[string]struct {
		// change runs after ada was created, whose group has the ID group.
		change func(t *testing.T, db *sqlx.DB, group uuid.UUID)
		// wantGroupName is the name of the group that grace joins.
		wantGroupName string
		// wantNewGroup reports whether that is a new group, with grace alone, rather than ada's.
		wantNewGroup bool
		// wantGroups is the number of groups afterwards.
		wantGroups int
		// wantKept reports whether the policy stays as it is.
		wantKept bool
		// wantReplaced reports whether the source that change left is returned as replaced.
		wantReplaced bool
		// wantEdited reports whether that needs replaceEdited, and fails without it.
		wantEdited bool
		// wantReplacedGroups are the groups that only the replaced source named.
		wantReplacedGroups []string
	}{
		"original": {
			change:        func(*testing.T, *sqlx.DB, uuid.UUID) {},
			wantGroupName: "administrators", wantGroups: 1, wantKept: true,
		},
		"original with whitespace": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				exec(t, db, `UPDATE policies SET source = E'\n ' || source || E' \r\n' WHERE name = 'administrators'`)
			},
			wantGroupName: "administrators", wantGroups: 1, wantKept: true,
		},
		"renamed group": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				exec(t, db, `UPDATE groups SET name = 'admins'`)
			},
			wantGroupName: "admins", wantGroups: 1, wantKept: true,
		},
		"renamed group next to another administrators": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				exec(t, db, `UPDATE groups SET name = 'admins'`)
				exec(t, db, `
					INSERT INTO groups (id, name, created_by, updated_by, created_at, updated_at)
					VALUES ($1, 'administrators', $1, $1, now(), now())`, uuid.New())
			},
			wantGroupName: "admins", wantGroups: 2, wantKept: true,
		},
		"missing policy": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				exec(t, db, `DELETE FROM policies WHERE name = 'administrators'`)
			},
			wantGroupName: "administrators", wantGroups: 1,
		},
		"edited policy": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				exec(t, db, `UPDATE policies SET source = $1 WHERE name = 'administrators'`, edited)
			},
			wantGroupName: "administrators", wantGroups: 1, wantReplaced: true, wantEdited: true,
		},
		"edited policy that names the group administrators": {
			change:        func(t *testing.T, db *sqlx.DB, _ uuid.UUID) { t.Helper(); addComment(t, db) },
			wantGroupName: "administrators", wantGroups: 1, wantReplaced: true, wantEdited: true,
		},
		"edited policy that names a renamed group": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				addComment(t, db)
				exec(t, db, `UPDATE groups SET name = 'admins'`)
			},
			wantGroupName: "administrators", wantNewGroup: true, wantGroups: 2, wantReplaced: true, wantEdited: true,
			wantReplacedGroups: []string{"admins"},
		},
		"edited policy without the group administrators": {
			change: func(t *testing.T, db *sqlx.DB, _ uuid.UUID) {
				t.Helper()
				exec(t, db, `UPDATE policies SET source = $1 WHERE name = 'administrators'`, edited)
				exec(t, db, `UPDATE groups SET name = 'admins'`)
			},
			wantGroupName: "administrators", wantNewGroup: true, wantGroups: 2, wantReplaced: true, wantEdited: true,
		},
		"deleted group": {
			change: func(t *testing.T, db *sqlx.DB, group uuid.UUID) {
				t.Helper()
				exec(t, db, `DELETE FROM groups WHERE id = $1`, group)
			},
			wantGroupName: "administrators", wantNewGroup: true, wantGroups: 1, wantReplaced: true,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			_, err := CreateAdministrator(t.Context(), db, ada, "correct horse", false, loggertest.Discard())
			require.NoError(t, err)
			adaID, err := FindIdentity(t.Context(), db, "ada")
			require.NoError(t, err)
			adaGroup := administratorsGroup(t, db)
			tt.change(t, db, adaGroup)
			var changed *string
			require.NoError(t, db.GetContext(t.Context(), &changed,
				"SELECT max(source) FROM policies WHERE name = 'administrators'"))

			checkErr := CheckAdministratorsPolicy(t.Context(), db)
			if tt.wantEdited {
				assertEditedPolicyRefused(t, db, checkErr, tt.wantReplacedGroups)
				assert.Equal(t, *changed, administratorsPolicy(t, db))
			} else {
				require.NoError(t, checkErr)
			}

			created, err := CreateAdministrator(t.Context(), db, grace, "battery staple", tt.wantEdited, loggertest.Discard())
			require.NoError(t, err)

			want := CreatedAdministrator{GroupName: tt.wantGroupName, ReplacedGroups: tt.wantReplacedGroups}
			if tt.wantReplaced {
				want.ReplacedSource = changed
			}
			assert.Equal(t, want, created)
			assert.Equal(t, tt.wantGroups, countRows(t, db, "groups"))

			graceID, err := FindIdentity(t.Context(), db, "grace")
			require.NoError(t, err)
			group, members := adaGroup, []uuid.UUID{adaID, graceID}
			if tt.wantNewGroup {
				group, members = administratorsGroup(t, db), []uuid.UUID{graceID}
				assert.NotEqual(t, adaGroup, group)
			}
			assert.ElementsMatch(t, members, groupMembers(t, db, group))
			var memberships int
			require.NoError(t, db.GetContext(t.Context(), &memberships,
				"SELECT count(*) FROM group_members WHERE identity_id = $1", graceID))
			assert.Equal(t, 1, memberships, "grace must join no other group")

			if tt.wantKept {
				require.NotNil(t, changed)
				assert.Equal(t, *changed, administratorsPolicy(t, db))
			} else {
				assert.Equal(t, `permit (principal in Group::"`+group.String()+`", action, resource);`,
					administratorsPolicy(t, db))
			}
			assert.True(t, mayDoEverything(t, db, graceID))
			assert.Equal(t, !tt.wantNewGroup, mayDoEverything(t, db, adaID))
		})
	}
}

// TestCreateAdministrator_UsernameTaken checks that an existing identity isn't promoted, and that the group and the
// policy, which the command would otherwise create, stay missing.
func TestCreateAdministrator_UsernameTaken(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))

	_, err := CreateAdministrator(t.Context(), db, ada, "battery staple", false, loggertest.Discard())

	require.ErrorIs(t, err, identityservice.ErrUsernameTaken)
	assert.Equal(t, 1, countRows(t, db, "identities"))
	assert.Equal(t, 0, countRows(t, db, "groups"))
	assert.Equal(t, 0, countAdministratorsPolicies(t, db))
}

func TestEditedPolicyError(t *testing.T) {
	t.Parallel()

	require.EqualError(t, &EditedPolicyError{}, "the policy administrators was edited")
	require.EqualError(t, &EditedPolicyError{Groups: []string{"ops", "a\x1b[2Kb"}},
		`the policy administrators was edited, and replacing it may take rights from the members of "ops", "a\x1b[2Kb"`)
}

func TestCreateAdministrator_FailureLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	// Adding the member fails, after everything else was written.
	exec(t, db, "ALTER TABLE group_members ADD CHECK (false)")

	_, err := CreateAdministrator(t.Context(), db, ada, "correct horse", false, loggertest.Discard())

	require.Error(t, err)
	assert.Equal(t, 0, countRows(t, db, "identities"))
	assert.Equal(t, 0, countRows(t, db, "passwords"))
	assert.Equal(t, 0, countRows(t, db, "groups"))
	assert.Equal(t, 0, countAdministratorsPolicies(t, db))
}
