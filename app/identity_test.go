package app

import (
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	identityservice "pkgsilo/feature/identity/service"
	passwordrepo "pkgsilo/feature/password/repository"
	passwordservice "pkgsilo/feature/password/service"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
)

var ada = identityservice.IdentityInput{Username: "ada", DisplayName: "Ada Lovelace"}

func TestHasIdentities(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)

	has, err := HasIdentities(t.Context(), db)
	require.NoError(t, err)
	assert.False(t, has)

	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))
	has, err = HasIdentities(t.Context(), db)
	require.NoError(t, err)
	assert.True(t, has)
}

func TestCreateIdentity(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	require.NoError(t, CheckUsernameFree(t.Context(), db, "ada"))

	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))

	require.ErrorIs(t, CheckUsernameFree(t.Context(), db, "ada"), identityservice.ErrUsernameTaken)
	identities := newSystemIdentityService(db)
	identity, err := identities.GetByUsername(t.Context(), audit.SystemActor(), "ada")
	require.NoError(t, err)
	assert.Equal(t, authz.Visible("Ada Lovelace"), identity.DisplayName)
	assert.Equal(t, authz.Visible(audit.SystemActor()), identity.CreatedBy)

	verifier := passwordservice.NewVerifier(passwordrepo.NewPostgresPasswordRepository(db))
	verified, err := verifier.Verify(t.Context(), "ada", "correct horse")
	require.NoError(t, err)
	assert.Equal(t, identity.ID, verified.IdentityID)
}

// TestCreateIdentity_UsernameTaken checks that a username that is taken after the check keeps its identity and
// password.
func TestCreateIdentity_UsernameTaken(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))

	err := CreateIdentity(t.Context(), db, ada, "battery staple", loggertest.Discard())

	require.ErrorIs(t, err, identityservice.ErrUsernameTaken)
	assert.Equal(t, 1, countRows(t, db, "identities"))
	assert.Equal(t, 1, countRows(t, db, "passwords"))
	verifier := passwordservice.NewVerifier(passwordrepo.NewPostgresPasswordRepository(db))
	_, err = verifier.Verify(t.Context(), "ada", "correct horse")
	require.NoError(t, err)
}

func TestCreateIdentity_FailureLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	// Setting the password fails, after the identity was created.
	_, err := db.ExecContext(t.Context(), "DROP TABLE passwords")
	require.NoError(t, err)

	require.Error(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))

	assert.Equal(t, 0, countRows(t, db, "identities"), "the identity must not survive without its password")
}

func TestSetPassword_UnknownIdentity(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)

	_, err := FindIdentity(t.Context(), db, "ada")
	require.ErrorIs(t, err, identityservice.ErrIdentityNotFound)

	// As if the identity was deleted after it was found.
	_, err = SetPassword(t.Context(), db, uuid.New(), "correct horse", loggertest.Discard())
	require.ErrorIs(t, err, passwordservice.ErrIdentityNotFound)
}

// TestSetPassword_ReportsDisabled checks that setting a password tells whether the identity is disabled, and keeps it
// so.
func TestSetPassword_ReportsDisabled(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))
	id, err := FindIdentity(t.Context(), db, "ada")
	require.NoError(t, err)

	disabled, err := SetPassword(t.Context(), db, id, "battery staple", loggertest.Discard())
	require.NoError(t, err)
	assert.False(t, disabled)

	changed, err := SetDisabled(t.Context(), db, "ada", true, loggertest.Discard())
	require.NoError(t, err)
	assert.True(t, changed)
	disabled, err = SetPassword(t.Context(), db, id, "correct horse", loggertest.Discard())
	require.NoError(t, err)
	assert.True(t, disabled)
	changed, err = SetDisabled(t.Context(), db, "ada", true, loggertest.Discard())
	require.NoError(t, err)
	assert.False(t, changed, "the identity must stay disabled")
}

func TestSetPassword_FailureChangesNothing(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))
	id, err := FindIdentity(t.Context(), db, "ada")
	require.NoError(t, err)
	// Ending the sessions fails, after the password was set.
	_, err = db.ExecContext(t.Context(), "DROP TABLE sessions")
	require.NoError(t, err)

	_, err = SetPassword(t.Context(), db, id, "battery staple", loggertest.Discard())
	require.Error(t, err)

	verifier := passwordservice.NewVerifier(passwordrepo.NewPostgresPasswordRepository(db))
	_, err = verifier.Verify(t.Context(), "ada", "correct horse")
	require.NoError(t, err, "the old password must survive if the sessions do")
}

// TestSetDisabled_FailureChangesNothing checks that an identity whose sessions can't be ended stays enabled.
func TestSetDisabled_FailureChangesNothing(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	require.NoError(t, CreateIdentity(t.Context(), db, ada, "correct horse", loggertest.Discard()))
	_, err := db.ExecContext(t.Context(), "DROP TABLE sessions")
	require.NoError(t, err)

	_, err = SetDisabled(t.Context(), db, "ada", true, loggertest.Discard())
	require.Error(t, err)

	identity, err := newSystemIdentityService(db).GetByUsername(t.Context(), audit.SystemActor(), "ada")
	require.NoError(t, err)
	assert.Equal(t, authz.Visible(false), identity.Disabled)
}
