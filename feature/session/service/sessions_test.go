package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	"pkgsilo/core/pagination"
	passwordmocks "pkgsilo/feature/password/service/mocks"
	"pkgsilo/feature/session/repository"
	"pkgsilo/feature/session/repository/mocks"
	"pkgsilo/test/servicetest"
)

var (
	actor = uuid.MustParse("6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	// owner is the identity of the sessions as their owner, with its groups.
	owner = &authz.Owner{
		ID: identityID, Groups: []uuid.UUID{uuid.MustParse("5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b")},
	}
	// stored is a record as the repository returns it, with a distinct value in every field.
	stored = repository.SessionRecord{
		ID:         sessionID,
		IdentityID: identityID,
		TokenHash:  hashOf(presentedToken),
		CreatedAt:  now.Add(-2 * time.Hour),
		LastSeenAt: now.Add(-time.Minute),
		ExpiresAt:  now.Add(22 * time.Hour),
		ClientIP:   new("192.0.2.1"),
		UserAgent:  "Mozilla/5.0",
	}
	// storedSession is stored, translated to the domain model, with every field visible.
	storedSession = Session{
		ID:             sessionID,
		IdentityID:     authz.Visible(identityID),
		CreatedAt:      authz.Visible(stored.CreatedAt),
		LastSeenAt:     authz.Visible(stored.LastSeenAt),
		ExpiresAt:      authz.Visible(stored.ExpiresAt),
		ClientIP:       authz.Visible(stored.ClientIP),
		UserAgent:      authz.Visible("Mozilla/5.0"),
		AllowedActions: authz.AllowedActions{"session:delete"},
	}
	// storedResource is stored as a resource of decisions.
	storedResource = authz.Resource{Type: "Session", ID: sessionID, Owner: owner}
)

// expiredRecords returns records that are still stored, but whose sessions have just reached a limit, by its name.
func expiredRecords() map[string]repository.SessionRecord {
	idle, tooOld := stored, stored
	idle.LastSeenAt = now.Add(-lifetimes.IdleTimeout)
	tooOld.ExpiresAt = now

	return map[string]repository.SessionRecord{"idle": idle, "too old": tooOld}
}

// newGovernedService returns a service that asks authorizer, on a mock repository, whose owner loader returns the
// sessions' identity, or ownerErr unless it's nil.
func newGovernedService(
	t *testing.T, authorizer authz.Authorizer, ownerErr error,
) (*sessionService, *mocks.MockSessionRepository) {
	t.Helper()

	repo := mocks.NewMockSessionRepository(t)
	owners := authzmocks.NewMockOwnerLoader(t)
	loaded := owner
	if ownerErr != nil {
		loaded = nil
	}
	owners.EXPECT().ReadableOwner(mock.Anything, mock.Anything, identityID).Return(loaded, ownerErr).Maybe()

	return newSessionService(repo, passwordmocks.NewMockVerifier(t), authorizer, owners, lifetimes,
		func() time.Time { return now }), repo
}

// newDeciding returns an authorizer that answers actor's requests with a mock decider.
func newDeciding(t *testing.T) (*authzmocks.MockAuthorizer, *authzmocks.MockDecider) {
	t.Helper()

	authorizer := authzmocks.NewMockAuthorizer(t)
	decider := authzmocks.NewMockDecider(t)
	authorizer.EXPECT().For(mock.Anything, actor).Return(decider, nil)

	return authorizer, decider
}

// expectReadable makes the repository return stored, and the decider allow reading it.
func expectReadable(repo *mocks.MockSessionRepository, decider *authzmocks.MockDecider) {
	repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(stored, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
}

// isReadField reports whether the action is one of reading a field of a session.
func isReadField(action authz.Action) bool {
	return slices.ContainsFunc(actions.ReadFields().Actions(), func(a authz.Action) bool {
		return assert.ObjectsAreEqual(a, action)
	})
}

// newRecords returns stored records with the given IDs' last bytes, in order.
func newRecords(lastBytes ...byte) []repository.SessionRecord {
	recs := make([]repository.SessionRecord, len(lastBytes))
	for i, lastByte := range lastBytes {
		recs[i] = stored
		recs[i].ID = uuid.UUID{15: lastByte}
	}

	return recs
}

// calls returns a call of each method that policies govern, on stored or its identity.
func calls(t *testing.T) map[string]func(*sessionService) error {
	t.Helper()

	return map[string]func(*sessionService) error{
		"list": func(svc *sessionService) error {
			_, err := svc.List(t.Context(), actor, identityID, 0, 5)
			return err
		},
		"get": func(svc *sessionService) error {
			_, err := svc.Get(t.Context(), actor, identityID, sessionID)
			return err
		},
		"delete": func(svc *sessionService) error {
			return svc.Delete(t.Context(), actor, identityID, sessionID)
		},
	}
}

func TestSessionService_Declaration(t *testing.T) {
	t.Parallel()

	declaration := Actions().Declaration()

	assert.Equal(t, "Session", declaration.Type)
	assert.True(t, declaration.Owned, "policies must be able to refer to the owner of a session")
	assert.Equal(t, []string{"session:delete"}, Actions().Allowable())
}

func TestSessionService_Get(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newGovernedService(t, authorizer, nil)
	expectReadable(repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, actions.ReadFields().Fields()...)
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "session:delete")

	got, err := svc.Get(t.Context(), actor, identityID, sessionID)
	require.NoError(t, err)

	assert.Equal(t, storedSession, got)
}

// TestSessionService_Get_HiddenFields checks that only the fields that the actor may read are visible, and the ID
// always: a hidden IP address differs from one that's visible and unknown.
func TestSessionService_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	rec := stored
	rec.ClientIP = nil
	tests := []struct {
		name     string
		readable string
		want     Session
	}{
		{
			name: "unknown IP address", readable: "clientIp",
			want: Session{
				ID: sessionID, ClientIP: authz.Visible[*string](nil), AllowedActions: authz.AllowedActions{},
			},
		},
		{
			name: "hidden IP address", readable: "userAgent",
			want: Session{
				ID: sessionID, UserAgent: authz.Visible("Mozilla/5.0"), AllowedActions: authz.AllowedActions{},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newGovernedService(t, authorizer, nil)
			repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(rec, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
			servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, tt.readable)
			servicetest.ExpectAllowedActions(decider, actions, storedResource)

			got, err := svc.Get(t.Context(), actor, identityID, sessionID)
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSessionService_List_Pages cuts the pages out of what the actor may read, with hidden sessions between them,
// so that only the last page can be short, and checks the fields and actions of the rows on the page only.
func TestSessionService_List_Pages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		offset, limit int
		wantIDs       []byte
		wantHasMore   bool
	}{
		{name: "first page", offset: 0, limit: 2, wantIDs: []byte{2, 4}, wantHasMore: true},
		{name: "full last page, with hidden rows after it", offset: 1, limit: 2, wantIDs: []byte{4, 6}},
		{name: "short last page", offset: 2, limit: 2, wantIDs: []byte{6}},
		{name: "past the end", offset: 3, limit: 2, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newGovernedService(t, authorizer, nil)
			repo.EXPECT().ListAll(mock.Anything, identityID).Return(newRecords(1, 2, 3, 4, 5, 6, 7), nil)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					assert.Equal(t, "Session", resource.Type)
					assert.Equal(t, owner, resource.Owner)
					return resource.ID[15]%2 == 0, nil
				},
			).Times(7)
			// The mock fails the test on a check of any other row.
			for _, id := range tt.wantIDs {
				resource := authz.Resource{Type: "Session", ID: uuid.UUID{15: id}, Owner: owner}
				servicetest.ExpectReadableFields(decider, actions.ReadFields(), resource, "userAgent")
				servicetest.ExpectAllowedActions(decider, actions, resource, "session:delete")
			}

			got, err := svc.List(t.Context(), actor, identityID, tt.offset, tt.limit)
			require.NoError(t, err)

			ids := make([]byte, len(got.Items))
			for i, session := range got.Items {
				ids[i] = session.ID[15]
			}
			assert.Equal(t, tt.wantIDs, ids)
			assert.Equal(t, tt.wantHasMore, got.HasMore)
		})
	}
}

// TestSessionService_List_LeavesOutExpired checks that sessions that have expired, but whose records are still
// stored, neither show up nor count for the pages.
func TestSessionService_List_LeavesOutExpired(t *testing.T) {
	t.Parallel()
	svc, repo := newGovernedService(t, authz.AllowAll(), nil)
	expired := expiredRecords()
	repo.EXPECT().ListAll(mock.Anything, identityID).
		Return([]repository.SessionRecord{expired["idle"], stored, expired["too old"]}, nil)

	got, err := svc.List(t.Context(), actor, identityID, 0, 1)
	require.NoError(t, err)

	assert.Equal(t, pagination.Page[Session]{Items: []Session{storedSession}}, got)
}

// TestSessionService_Expired checks that a session that has expired, but whose record is still stored, is reported
// like a missing one, and not deleted.
func TestSessionService_Expired(t *testing.T) {
	t.Parallel()
	all := calls(t)
	for limit, rec := range expiredRecords() {
		for _, name := range []string{"get", "delete"} {
			t.Run(name+" "+limit, func(t *testing.T) {
				t.Parallel()
				// The mock fails the test on a write.
				svc, repo := newGovernedService(t, authz.AllowAll(), nil)
				repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(rec, nil)

				assert.ErrorIs(t, all[name](svc), ErrSessionNotFound)
			})
		}
	}
}

func TestSessionService_Delete(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newGovernedService(t, authorizer, nil)
	expectReadable(repo, decider)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(true, nil)
	repo.EXPECT().Delete(mock.Anything, identityID, sessionID).Return(nil)

	assert.NoError(t, svc.Delete(t.Context(), actor, identityID, sessionID))
}

// TestSessionService_Delete_Denied checks that ending a readable session that the actor may not end is denied,
// without anything being written.
func TestSessionService_Delete_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test on a write.
	svc, repo := newGovernedService(t, authorizer, nil)
	expectReadable(repo, decider)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(false, nil)

	err := svc.Delete(t.Context(), actor, identityID, sessionID)

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.NotErrorIs(t, err, ErrSessionNotFound)
}

// TestSessionService_IdentityNotFound checks that an identity that the owner loader doesn't find, since it doesn't
// exist or the actor may not read it, is reported before anything else is checked or loaded.
func TestSessionService_IdentityNotFound(t *testing.T) {
	t.Parallel()
	for name, call := range calls(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, _ := newDeciding(t)
			// The mocks fail the test on any decision or repository call.
			svc, _ := newGovernedService(t, authorizer, authz.ErrOwnerNotFound)

			servicetest.AssertTranslated(t, call(svc), ErrIdentityNotFound, authz.ErrOwnerNotFound)
		})
	}
}

// TestSessionService_Hidden checks that a session that the actor may not read is reported like a missing one,
// before its action is checked.
func TestSessionService_Hidden(t *testing.T) {
	t.Parallel()
	all := calls(t)
	for _, name := range []string{"get", "delete"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision or on a write.
			svc, repo := newGovernedService(t, authorizer, nil)
			repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(stored, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(false, nil)

			err := all[name](svc)

			require.ErrorIs(t, err, ErrSessionNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
	}
}

func TestSessionService_TranslatesRepositoryErrors(t *testing.T) {
	t.Parallel()
	all := calls(t)
	missing := func(repo *mocks.MockSessionRepository, err error) {
		repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(repository.SessionRecord{}, err)
	}
	// Ended by another request between reading and deleting it.
	gone := func(repo *mocks.MockSessionRepository, err error) {
		repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(stored, nil)
		repo.EXPECT().Delete(mock.Anything, identityID, sessionID).Return(err)
	}
	unlisted := func(repo *mocks.MockSessionRepository, err error) {
		repo.EXPECT().ListAll(mock.Anything, identityID).Return(nil, err)
	}
	tests := []struct {
		name    string
		call    string
		expect  func(repo *mocks.MockSessionRepository, err error)
		repoErr error
		wantErr error
	}{
		{"list unexpected", "list", unlisted, errDB, errDB},
		{"get not found", "get", missing, repository.ErrNotFound, ErrSessionNotFound},
		{"get unexpected", "get", missing, errDB, errDB},
		{"delete not found", "delete", missing, repository.ErrNotFound, ErrSessionNotFound},
		{"delete gone", "delete", gone, repository.ErrNotFound, ErrSessionNotFound},
		{"delete unexpected", "delete", gone, errDB, errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo := newGovernedService(t, authz.AllowAll(), nil)
			tt.expect(repo, fmt.Errorf("query: %w", tt.repoErr))

			servicetest.AssertTranslated(t, all[tt.call](svc), tt.wantErr, tt.repoErr)
		})
	}
}

// TestSessionService_AuthorizationFails checks that failing to decide is an error and never an answer: not access,
// and not a missing identity or session, which would hide a broken policy from the logs.
func TestSessionService_AuthorizationFails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")
	assertFailed := func(t *testing.T, err error) {
		t.Helper()
		require.ErrorIs(t, err, errDecision)
		require.NotErrorIs(t, err, ErrIdentityNotFound)
		require.NotErrorIs(t, err, ErrSessionNotFound)
		assert.NotErrorIs(t, err, authz.ErrDenied)
	}
	// load lets the repository return stored. It fails the test on a write.
	load := func(repo *mocks.MockSessionRepository) {
		repo.EXPECT().Get(mock.Anything, identityID, sessionID).Return(stored, nil).Maybe()
		repo.EXPECT().ListAll(mock.Anything, identityID).Return([]repository.SessionRecord{stored}, nil).Maybe()
	}

	for name, call := range calls(t) {
		t.Run(name+" no decider", func(t *testing.T) {
			t.Parallel()
			authorizer := authzmocks.NewMockAuthorizer(t)
			authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
			svc, _ := newGovernedService(t, authorizer, nil)

			assertFailed(t, call(svc))
		})
		t.Run(name+" no identity decision", func(t *testing.T) {
			t.Parallel()
			authorizer, _ := newDeciding(t)
			svc, _ := newGovernedService(t, authorizer, fmt.Errorf("check owner read: %w", errDecision))

			assertFailed(t, call(svc))
		})
		t.Run(name+" no read decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newGovernedService(t, authorizer, nil)
			load(repo)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(false, errDecision)

			assertFailed(t, call(svc))
		})
		t.Run(name+" no field or action decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newGovernedService(t, authorizer, nil)
			load(repo)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
			decider.EXPECT().Can(mock.MatchedBy(func(action authz.Action) bool {
				return isReadField(action) || action.Name() == "session:delete"
			}), storedResource).Return(false, errDecision)

			assertFailed(t, call(svc))
		})
	}
}

func TestSessionService_List_ChecksContextBetweenRows(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newGovernedService(t, authorizer, nil)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	repo.EXPECT().ListAll(mock.Anything, identityID).Return(newRecords(1, 2, 3), nil)
	decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
		func(authz.Action, authz.Resource) (bool, error) {
			cancel()
			return true, nil
		},
	).Once()

	_, err := svc.List(ctx, actor, identityID, 0, 5)

	assert.ErrorIs(t, err, context.Canceled)
}
