package service

import (
	"bytes"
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
	dbmocks "pkgsilo/core/database/mocks"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/identity/repository"
	"pkgsilo/feature/identity/repository/mocks"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/servicetest"
)

var (
	now   = time.Date(2026, time.October, 24, 12, 0, 0, 0, time.UTC)
	actor = uuid.MustParse("6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	input = IdentityInput{Username: "ada", DisplayName: "Ada Lovelace"}
	// replacement keeps the identity enabled.
	replacement = IdentityReplacement{Username: "ada", DisplayName: "Ada Lovelace"}
	patch       = IdentityPatch{Username: new("ada"), DisplayName: new("Ada Lovelace")}

	// stored is a record as the repository returns it, with a distinct value in every field.
	stored = repository.IdentityRecord{
		ID:          uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Username:    "grace",
		DisplayName: "Grace Hopper",
		DisabledAt:  new(now.Add(-time.Second)),
		CreatedBy:   uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		UpdatedBy:   uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"),
		CreatedAt:   now.Add(-time.Hour),
		UpdatedAt:   now.Add(-time.Minute),
	}
	// storedIdentity is stored, translated to the domain model, with every field visible.
	storedIdentity = Identity{
		ID:             stored.ID,
		Username:       authz.Visible("grace"),
		DisplayName:    authz.Visible("Grace Hopper"),
		Disabled:       authz.Visible(true),
		DisabledAt:     authz.Visible(stored.DisabledAt),
		CreatedBy:      authz.Visible(stored.CreatedBy),
		UpdatedBy:      authz.Visible(stored.UpdatedBy),
		CreatedAt:      authz.Visible(stored.CreatedAt),
		UpdatedAt:      authz.Visible(stored.UpdatedAt),
		AllowedActions: authz.AllowedActions(actions.Allowable()),
	}

	// storedResource is stored as a resource of decisions, in no group.
	storedResource = authz.Resource{Type: "Identity", ID: stored.ID}

	maintainers = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")
	reviewers   = uuid.MustParse("4d5e6f7a-8b9c-4d0e-9f1a-2b3c4d5e6f7a")

	// readUsername is the action of reading the username of an identity, which the username filter of List checks.
	readUsername = authz.NewAction("identity:read:username", "read", "identity:readFields")

	errDB = errors.New("connection refused")
)

// newTestService returns a service that may do everything, on a mock repository.
func newTestService(t *testing.T) (*identityService, *mocks.MockIdentityRepository) {
	t.Helper()

	return newTestServiceWith(t, authz.AllowAll())
}

// newTestServiceWith returns a service that asks authorizer, on a mock repository.
func newTestServiceWith(
	t *testing.T, authorizer authz.Authorizer,
) (*identityService, *mocks.MockIdentityRepository) {
	t.Helper()

	svc, m := newTestServiceWithMocks(t, authorizer)

	return svc, m.repo
}

// txKey is the context key that marks the context of the mock transaction.
type txKey struct{}

// inTx matches a context of the mock transaction.
var inTx = mock.MatchedBy(func(ctx context.Context) bool { return ctx.Value(txKey{}) != nil })

// serviceMocks are the dependencies of a service of newTestServiceWithMocks.
type serviceMocks struct {
	repo       *mocks.MockIdentityRepository
	terminator *MockSessionTerminator
	// commitErr is what the transaction fails to commit with, nil if it commits.
	commitErr error
	// logs are what the service logged.
	logs *bytes.Buffer
}

// newTestServiceWithMocks returns a service that asks authorizer, on mocks, whose transaction runs its hooks once
// it's committed.
func newTestServiceWithMocks(t *testing.T, authorizer authz.Authorizer) (*identityService, *serviceMocks) {
	t.Helper()

	logger, logs := loggertest.NewJSON()
	m := &serviceMocks{
		repo: mocks.NewMockIdentityRepository(t), terminator: NewMockSessionTerminator(t), logs: logs,
	}
	var hooks []func(context.Context)
	tx := dbmocks.NewMockTransactor(t)
	tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error {
			if err := fn(context.WithValue(ctx, txKey{}, true)); err != nil {
				return err
			}
			assert.Empty(t, logs.String(), "nothing may be logged before the commit")
			if m.commitErr != nil {
				return m.commitErr
			}
			for _, hook := range hooks {
				hook(ctx)
			}
			return nil
		}).Maybe()
	tx.EXPECT().AfterCommit(inTx, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		hooks = append(hooks, fn)
	}).Maybe()

	return newIdentityService(m.repo, tx, m.terminator, authorizer, logger, func() time.Time { return now }), m
}

// newDeciding returns an authorizer that answers actor's requests with a mock decider.
func newDeciding(t *testing.T) (*authzmocks.MockAuthorizer, *authzmocks.MockDecider) {
	t.Helper()

	authorizer := authzmocks.NewMockAuthorizer(t)
	decider := authzmocks.NewMockDecider(t)
	authorizer.EXPECT().For(mock.Anything, actor).Return(decider, nil)

	return authorizer, decider
}

// expectReadable makes the repository return stored, in no group, and the decider allow reading it.
func expectReadable(repo *mocks.MockIdentityRepository, decider *authzmocks.MockDecider) {
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
}

// expectFullAccess makes the decider allow reading every field of the resource and every action on it,
// once each.
func expectFullAccess(decider *authzmocks.MockDecider, resource authz.Resource) {
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), resource, actions.ReadFields().Fields()...)
	servicetest.ExpectAllowedActions(decider, actions, resource, actions.Allowable()...)
}

// isReadField reports whether the action is one of reading a field of an identity.
func isReadField(action authz.Action) bool {
	return slices.ContainsFunc(actions.ReadFields().Actions(), func(a authz.Action) bool {
		return assert.ObjectsAreEqual(a, action)
	})
}

// newRecords returns stored records with the given IDs' last bytes, in order.
func newRecords(lastBytes ...byte) []repository.IdentityRecord {
	recs := make([]repository.IdentityRecord, len(lastBytes))
	for i, lastByte := range lastBytes {
		recs[i] = stored
		recs[i].ID = uuid.UUID{15: lastByte}
		recs[i].Username = fmt.Sprintf("identity-%d", lastByte)
	}

	return recs
}

// idsOf returns the IDs' last bytes of the identities, in order.
func idsOf(identities []Identity) []byte {
	ids := make([]byte, len(identities))
	for i, identity := range identities {
		ids[i] = identity.ID[15]
	}

	return ids
}

func TestIdentityService_Create(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	var inserted repository.IdentityRecord
	repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)

	got, err := svc.Create(t.Context(), actor, input)
	require.NoError(t, err)

	assert.Equal(t, byte(4), inserted.ID[6]>>4, "ID must be a version 4 UUID")
	assert.Equal(t, repository.IdentityRecord{
		ID:          inserted.ID,
		Username:    "ada",
		DisplayName: "Ada Lovelace",
		CreatedBy:   actor,
		UpdatedBy:   actor,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, inserted)
	// The identity as stored is returned, not the one sent to the repository.
	assert.Equal(t, storedIdentity, got)
}

func TestIdentityService_Create_GeneratesUniqueIDs(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	ids := map[uuid.UUID]bool{}
	repo.EXPECT().Insert(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, rec repository.IdentityRecord) (repository.IdentityRecord, error) {
			ids[rec.ID] = true
			return rec, nil
		},
	).Times(2)

	for range 2 {
		_, err := svc.Create(t.Context(), actor, input)
		require.NoError(t, err)
	}

	assert.Len(t, ids, 2)
}

// TestIdentityService_Create_ChecksEveryField checks that creating needs the action of each field, on the
// identity to be created, and that a denial lists every denied field and creates nothing.
func TestIdentityService_Create_ChecksEveryField(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		allowed    []string
		wantDenied []string
	}{
		{name: "all allowed", allowed: []string{"username", "displayName"}},
		{name: "username denied", allowed: []string{"displayName"}, wantDenied: []string{"username"}},
		{name: "all denied", wantDenied: []string{"username", "displayName"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			var checked []authz.Resource
			decider.EXPECT().Can(mock.Anything, mock.Anything).RunAndReturn(
				func(action authz.Action, resource authz.Resource) (bool, error) {
					checked = append(checked, resource)
					for _, field := range []string{"username", "displayName"} {
						if assert.ObjectsAreEqual(authz.NewAction("identity:create:"+field, "identity:create"), action) {
							return slices.Contains(tt.allowed, field), nil
						}
					}

					// Reading the new identity.
					return true, nil
				},
			)
			decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(false, nil).Maybe()
			var inserted repository.IdentityRecord
			if tt.wantDenied == nil {
				repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)
			}

			_, err := svc.Create(t.Context(), actor, input)

			if tt.wantDenied == nil {
				require.NoError(t, err)
				want := authz.Resource{Type: "Identity", ID: inserted.ID}
				assert.Equal(t, slices.Repeat([]authz.Resource{want}, len(checked)), checked,
					"the checks must be on the identity to be created")
				return
			}
			// The mock fails the test if the repository is called.
			var denied *authz.FieldsDeniedError
			require.ErrorAs(t, err, &denied)
			assert.Equal(t, tt.wantDenied, denied.Fields)
		})
	}
}

// TestIdentityService_Create_ReadableFields checks that the new identity is returned with the fields that
// the actor may read and the actions that it may do, and with only its ID if it may not read the identity.
func TestIdentityService_Create_ReadableFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		canRead  bool
		readable []string
		allowed  []string
		want     Identity
	}{
		{
			name: "all", canRead: true, readable: actions.ReadFields().Fields(), allowed: actions.Allowable(),
			want: storedIdentity,
		},
		{
			name: "some", canRead: true, readable: []string{"displayName", "createdAt"},
			allowed: []string{"identity:update:displayName"},
			want: Identity{
				ID:             stored.ID,
				DisplayName:    authz.Visible("Grace Hopper"),
				CreatedAt:      authz.Visible(stored.CreatedAt),
				AllowedActions: authz.AllowedActions{"identity:update:displayName"},
			},
		},
		{name: "unreadable identity", canRead: false, want: Identity{ID: stored.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			// The service generates the ID, so the checks match any resource. That they're on the new
			// identity is checked by TestIdentityService_Create_ChecksEveryField.
			for _, action := range actions.CreateFields().Actions() {
				decider.EXPECT().Can(action, mock.Anything).Return(true, nil).Once()
			}
			decider.EXPECT().Can(actions.Read(), mock.Anything).Return(tt.canRead, nil).Once()
			if tt.canRead {
				for i, action := range actions.ReadFields().Actions() {
					decider.EXPECT().Can(action, mock.Anything).
						Return(slices.Contains(tt.readable, actions.ReadFields().Fields()[i]), nil).Once()
				}
				servicetest.ExpectAllowedActions(decider, actions, mock.Anything, tt.allowed...)
			}
			repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, nil)

			got, err := svc.Create(t.Context(), actor, input)
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIdentityService_Get(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return([]repository.MembershipRecord{
		{IdentityID: stored.ID, GroupID: maintainers},
		{IdentityID: stored.ID, GroupID: reviewers},
	}, nil)
	resource := authz.Resource{Type: "Identity", ID: stored.ID, Groups: []uuid.UUID{maintainers, reviewers}}
	decider.EXPECT().Can(actions.Read(), resource).Return(true, nil)
	expectFullAccess(decider, resource)

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, storedIdentity, got)
}

// TestIdentityService_Get_HiddenFields checks that only the fields that the actor may read are visible,
// and the ID always, and that only the actions that it may do are allowed.
func TestIdentityService_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "displayName", "updatedBy")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "identity:update:displayName")

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, Identity{
		ID:             stored.ID,
		DisplayName:    authz.Visible("Grace Hopper"),
		UpdatedBy:      authz.Visible(stored.UpdatedBy),
		AllowedActions: authz.AllowedActions{"identity:update:displayName"},
	}, got)
}

// TestIdentityService_Get_NothingAllowed checks that an identity that the actor may read but do nothing to
// tells so with an empty list of allowed actions.
func TestIdentityService_Get_NothingAllowed(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource)
	servicetest.ExpectAllowedActions(decider, actions, storedResource)

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, Identity{ID: stored.ID, AllowedActions: authz.AllowedActions{}}, got)
}

func TestIdentityService_Get_Hidden(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), authz.Resource{Type: "Identity", ID: stored.ID}).Return(false, nil)

	got, err := svc.Get(t.Context(), actor, stored.ID)

	require.ErrorIs(t, err, ErrIdentityNotFound, "a hidden identity must look like a missing one")
	assert.Equal(t, Identity{}, got)
}

func TestIdentityService_GetByUsername(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().GetByUsername(mock.Anything, "grace").Return(stored, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return([]repository.MembershipRecord{
		{IdentityID: stored.ID, GroupID: maintainers},
	}, nil)
	resource := authz.Resource{Type: "Identity", ID: stored.ID, Groups: []uuid.UUID{maintainers}}
	decider.EXPECT().Can(actions.Read(), resource).Return(true, nil)
	expectFullAccess(decider, resource)

	got, err := svc.GetByUsername(t.Context(), actor, "grace")
	require.NoError(t, err)

	assert.Equal(t, storedIdentity, got)
}

func TestIdentityService_GetByUsername_Hidden(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().GetByUsername(mock.Anything, "grace").Return(stored, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(false, nil)

	got, err := svc.GetByUsername(t.Context(), actor, "grace")

	require.ErrorIs(t, err, ErrIdentityNotFound, "a hidden identity must look like a missing one")
	assert.Equal(t, Identity{}, got)
}

// TestIdentityService_GetByUsername_HiddenUsername checks that an actor that may read the identity but not its
// username can't find out the username by guessing it.
func TestIdentityService_GetByUsername_HiddenUsername(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().GetByUsername(mock.Anything, "grace").Return(stored, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "displayName")
	servicetest.ExpectAllowedActions(decider, actions, storedResource)

	got, err := svc.GetByUsername(t.Context(), actor, "grace")

	require.ErrorIs(t, err, ErrIdentityNotFound)
	assert.Equal(t, Identity{}, got)
}

// TestIdentityService_List_Pages cuts the pages out of what the actor may read, with hidden rows between
// them, so that only the last page can be short and HasMore counts readable rows only.
func TestIdentityService_List_Pages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		offset, limit int
		wantIDs       []byte
		wantHasMore   bool
	}{
		{name: "first page", offset: 0, limit: 2, wantIDs: []byte{2, 4}, wantHasMore: true},
		{name: "middle page", offset: 1, limit: 2, wantIDs: []byte{4, 6}, wantHasMore: true},
		{name: "full last page, with hidden rows after it", offset: 2, limit: 2, wantIDs: []byte{6, 8}},
		{name: "short last page", offset: 3, limit: 2, wantIDs: []byte{8}},
		{name: "all", offset: 0, limit: 50, wantIDs: []byte{2, 4, 6, 8}},
		{name: "past the end", offset: 4, limit: 2, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3, 4, 5, 6, 7, 8, 9), nil)
			repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					return resource.ID[15]%2 == 0, nil
				},
			).Times(9)
			fieldChecks := map[byte]int{}
			decider.EXPECT().Can(mock.MatchedBy(isReadField), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					fieldChecks[resource.ID[15]]++
					return true, nil
				},
			).Maybe()
			hints := map[byte]int{}
			decider.EXPECT().Hint(mock.Anything, mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					hints[resource.ID[15]]++
					return true, nil
				},
			).Maybe()

			got, err := svc.List(t.Context(), actor, ListFilter{}, tt.offset, tt.limit)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, idsOf(got.Items))
			assert.Equal(t, tt.wantHasMore, got.HasMore)
			wantFieldChecks, wantHints := map[byte]int{}, map[byte]int{}
			for _, id := range tt.wantIDs {
				wantFieldChecks[id] = len(actions.ReadFields().Fields())
				wantHints[id] = len(actions.Allowable())
			}
			assert.Equal(t, wantFieldChecks, fieldChecks, "the fields of the rows on the page must be checked, and only those")
			assert.Equal(t, wantHints, hints, "the actions of the rows on the page must be checked, and only those")
		})
	}
}

func TestIdentityService_List_TranslatesRecords(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	repo.EXPECT().ListAll(mock.Anything).Return([]repository.IdentityRecord{stored}, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return(nil, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, pagination.Page[Identity]{Items: []Identity{storedIdentity}}, got)
}

func TestIdentityService_List_NothingReadable(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2), nil)
	repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), mock.Anything).Return(false, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

func TestIdentityService_List_Empty(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	repo.EXPECT().ListAll(mock.Anything).Return(nil, nil)
	repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

// TestIdentityService_List_LoadsGroupsInBulk checks that one query serves all rows, each of which gets
// its own groups.
func TestIdentityService_List_LoadsGroupsInBulk(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	recs := newRecords(1, 2)
	repo.EXPECT().ListAll(mock.Anything).Return(recs, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{recs[0].ID, recs[1].ID}).
		Return([]repository.MembershipRecord{
			{IdentityID: recs[0].ID, GroupID: maintainers},
			{IdentityID: recs[0].ID, GroupID: reviewers},
		}, nil).
		Once()
	first := authz.Resource{Type: "Identity", ID: recs[0].ID, Groups: []uuid.UUID{maintainers, reviewers}}
	second := authz.Resource{Type: "Identity", ID: recs[1].ID}
	decider.EXPECT().Can(actions.Read(), first).Return(true, nil)
	decider.EXPECT().Can(actions.Read(), second).Return(true, nil)
	// The fields are checked with the groups too, so that a forbid on a group member's field applies.
	expectFullAccess(decider, first)
	expectFullAccess(decider, second)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
	require.NoError(t, err)

	assert.Len(t, got.Items, 2)
}

// TestIdentityService_List_Username checks that the username filter keeps only the identity with the username, and
// only if the actor may read both the identity and its username. It checks the username of every readable identity,
// so that the time it takes doesn't reveal whether the username exists.
func TestIdentityService_List_Username(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		filter   string
		readable []byte
		// hidden is the readable identity whose username is hidden, or 0 for none.
		hidden  byte
		wantIDs []byte
	}{
		{name: "match", filter: "identity-4", readable: []byte{2, 4, 6}, wantIDs: []byte{4}},
		{name: "no match", filter: "identity-9", readable: []byte{2, 4, 6}, wantIDs: []byte{}},
		{name: "other case", filter: "Identity-4", readable: []byte{2, 4, 6}, wantIDs: []byte{}},
		{name: "empty", filter: "", readable: []byte{2, 4, 6}, wantIDs: []byte{}},
		{name: "hidden identity", filter: "identity-3", readable: []byte{2, 4, 6}, wantIDs: []byte{}},
		{name: "hidden username", filter: "identity-4", readable: []byte{2, 4, 6}, hidden: 4, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3, 4, 5, 6, 7), nil)
			repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					return slices.Contains(tt.readable, resource.ID[15]), nil
				},
			).Times(7)
			var checks []byte
			decider.EXPECT().Can(readUsername, mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					checks = append(checks, resource.ID[15])
					return resource.ID[15] != tt.hidden, nil
				},
			)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
			decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			got, err := svc.List(t.Context(), actor, ListFilter{Username: &tt.filter}, 0, 5)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, idsOf(got.Items))
			assert.False(t, got.HasMore)
			// The filter checks the username of every readable identity once, and the row on the page is checked again.
			assert.Equal(t, slices.Concat(tt.readable, tt.wantIDs), checks)
		})
	}
}

// TestIdentityService_List_UsernameGroups checks that the username filter decides with the identity's groups, so that
// a forbid on reading the usernames of a group's members applies to it.
func TestIdentityService_List_UsernameGroups(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	resource := authz.Resource{Type: "Identity", ID: stored.ID, Groups: []uuid.UUID{maintainers}}
	repo.EXPECT().ListAll(mock.Anything).Return([]repository.IdentityRecord{stored}, nil)
	repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).
		Return([]repository.MembershipRecord{{IdentityID: stored.ID, GroupID: maintainers}}, nil)
	decider.EXPECT().Can(actions.Read(), resource).Return(true, nil)
	decider.EXPECT().Can(readUsername, resource).Return(false, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{Username: new("grace")}, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
}

// TestIdentityService_List_UsernameFails checks that failing to decide on reading an identity's username is an error,
// never an empty list.
func TestIdentityService_List_UsernameFails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().ListAll(mock.Anything).Return([]repository.IdentityRecord{stored}, nil)
	repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
	decider.EXPECT().Can(readUsername, storedResource).Return(false, errDecision)

	_, err := svc.List(t.Context(), actor, ListFilter{Username: &stored.Username}, 0, 5)

	assert.ErrorIs(t, err, errDecision)
}

func TestIdentityService_List_ChecksContextBetweenRows(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3), nil)
	repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
	decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
		func(authz.Action, authz.Resource) (bool, error) {
			cancel()
			return true, nil
		},
	).Once()

	_, err := svc.List(ctx, actor, ListFilter{}, 0, 5)

	assert.ErrorIs(t, err, context.Canceled)
}

func TestIdentityService_Replace(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	for _, field := range []string{"username", "displayName", "disabled"} {
		decider.EXPECT().Can(authz.NewAction("identity:update:"+field, "identity:update"), storedResource).
			Return(true, nil).Once()
	}
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "username")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "identity:delete")
	repo.EXPECT().Update(inTx, repository.IdentityRecord{
		ID:          stored.ID,
		Username:    "ada",
		DisplayName: "Ada Lovelace",
		UpdatedBy:   actor,
		UpdatedAt:   now,
	}).Return(stored, false, nil)

	got, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
	require.NoError(t, err)

	// The response to a write is masked like a read, with the actions as they were before it.
	assert.Equal(t, Identity{
		ID: stored.ID, Username: authz.Visible("grace"), AllowedActions: authz.AllowedActions{"identity:delete"},
	}, got)
}

// TestIdentityService_Replace_FieldsDenied checks that replacing checks every field, even one whose value
// doesn't change, and that a denial lists every denied field and writes nothing.
func TestIdentityService_Replace_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test if the repository updates anything.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	decider.EXPECT().Can(authz.NewAction("identity:update:username", "identity:update"), storedResource).
		Return(false, nil)
	decider.EXPECT().Can(authz.NewAction("identity:update:displayName", "identity:update"), storedResource).
		Return(true, nil)
	decider.EXPECT().Can(authz.NewAction("identity:update:disabled", "identity:update"), storedResource).
		Return(false, nil)
	unchanged := IdentityReplacement{Username: stored.Username, DisplayName: "Rear Admiral Hopper", Disabled: true}

	_, err := svc.Replace(t.Context(), actor, stored.ID, unchanged)

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"username", "disabled"}, denied.Fields)
}

func TestIdentityService_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		patch IdentityPatch
		// fields are the fields that the patch sets, each of which must be checked.
		fields []string
		// disabledAt is what the patch sets in the repository.
		disabledAt **time.Time
	}{
		{
			name: "disable", patch: IdentityPatch{Disabled: new(true)}, fields: []string{"disabled"},
			disabledAt: new(new(now)),
		},
		{
			name: "enable", patch: IdentityPatch{Disabled: new(false)}, fields: []string{"disabled"},
			disabledAt: new((*time.Time)(nil)),
		},
		{name: "username", patch: IdentityPatch{Username: new("ada")}, fields: []string{"username"}},
		{name: "display name", patch: IdentityPatch{DisplayName: new("Ada")}, fields: []string{"displayName"}},
		{name: "both", patch: patch, fields: []string{"username", "displayName"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			expectReadable(repo, decider)
			// The mock fails the test if a field that the patch doesn't set is checked.
			for _, field := range tt.fields {
				decider.EXPECT().Can(authz.NewAction("identity:update:"+field, "identity:update"), storedResource).
					Return(true, nil).Once()
			}
			servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "username")
			servicetest.ExpectAllowedActions(decider, actions, storedResource, "identity:delete")
			repo.EXPECT().Patch(inTx, repository.IdentityPatch{
				ID:          stored.ID,
				Username:    tt.patch.Username,
				DisplayName: tt.patch.DisplayName,
				DisabledAt:  tt.disabledAt,
				UpdatedBy:   actor,
				UpdatedAt:   now,
			}).Return(stored, false, nil)

			got, err := svc.Patch(t.Context(), actor, stored.ID, tt.patch)
			require.NoError(t, err)

			// The response to a write is masked like a read, with the actions as they were before it.
			assert.Equal(t, Identity{
				ID: stored.ID, Username: authz.Visible("grace"), AllowedActions: authz.AllowedActions{"identity:delete"},
			}, got)
		})
	}
}

// TestIdentityService_Disable checks that a write that disabled the identity ends its sessions in the write's
// transaction, that one that enabled it doesn't, that both are logged once committed, in a line besides that of the
// change, and that a write that left the state as it was logs only the change.
func TestIdentityService_Disable(t *testing.T) {
	t.Parallel()
	disabled, enabled := stored, stored
	enabled.DisabledAt = nil
	tests := []struct {
		name    string
		rec     repository.IdentityRecord
		changed bool
		// wantLogs are the messages of the lines that the write logs.
		wantLogs []string
	}{
		{
			name: "disabled", rec: disabled, changed: true,
			wantLogs: []string{"changed identity", "disabled identity"},
		},
		{
			name: "enabled", rec: enabled, changed: true,
			wantLogs: []string{"changed identity", "enabled identity"},
		},
		{name: "still disabled", rec: disabled, wantLogs: []string{"changed identity"}},
		{name: "still enabled", rec: enabled, wantLogs: []string{"changed identity"}},
	}
	for _, tt := range tests {
		isDisabled := tt.rec.DisabledAt != nil
		writes := map[string]func(*identityService, *serviceMocks) (Identity, error){
			"replace": func(svc *identityService, m *serviceMocks) (Identity, error) {
				var update repository.IdentityRecord
				m.repo.EXPECT().Update(inTx, servicetest.Capture(&update)).Return(tt.rec, tt.changed, nil)
				got, err := svc.Replace(t.Context(), actor, stored.ID,
					IdentityReplacement{Username: "ada", DisplayName: "Ada", Disabled: isDisabled})
				assert.Equal(t, disabledAt(isDisabled, now), update.DisabledAt)
				return got, err
			},
			"patch": func(svc *identityService, m *serviceMocks) (Identity, error) {
				m.repo.EXPECT().Patch(inTx, mock.Anything).Return(tt.rec, tt.changed, nil)
				return svc.Patch(t.Context(), actor, stored.ID, IdentityPatch{Disabled: &isDisabled})
			},
		}
		for name, write := range writes {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				svc, m := newTestServiceWithMocks(t, authz.AllowAll())
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
				// The mock fails the test if sessions are ended in any other case.
				if tt.changed && isDisabled {
					m.terminator.EXPECT().EndSessions(inTx, stored.ID).Return(nil).Once()
				}

				got, err := write(svc, m)
				require.NoError(t, err)

				assert.Equal(t, authz.Visible(isDisabled), got.Disabled)
				assert.Equal(t, authz.Visible(tt.rec.DisabledAt), got.DisabledAt)
				wantLogs := make([]map[string]any, len(tt.wantLogs))
				for i, msg := range tt.wantLogs {
					wantLogs[i] = map[string]any{
						"level": "INFO", "msg": msg, "identity_id": actor.String(),
						"target_identity_id": stored.ID.String(), "username": stored.Username,
					}
				}
				assert.Equal(t, wantLogs, loggertest.Untimed(t, m.logs))
			})
		}
	}
}

// TestIdentityService_Disable_Fails checks that disabling fails, and logs nothing, if the sessions can't be ended
// or the transaction can't be committed. That the first rolls back is up to the transaction, which gets the error.
func TestIdentityService_Disable_Fails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		endErr, commitErr error
	}{
		{name: "end sessions", endErr: errDB},
		{name: "commit", commitErr: errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, m := newTestServiceWithMocks(t, authz.AllowAll())
			m.commitErr = tt.commitErr
			m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
			m.repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
			m.repo.EXPECT().Patch(inTx, mock.Anything).Return(stored, true, nil)
			m.terminator.EXPECT().EndSessions(inTx, stored.ID).Return(tt.endErr)

			got, err := svc.Patch(t.Context(), actor, stored.ID, IdentityPatch{Disabled: new(true)})

			require.ErrorIs(t, err, errDB)
			assert.Equal(t, Identity{}, got)
			assert.Empty(t, m.logs.String())
		})
	}
}

// TestIdentityService_Patch_Empty checks that a patch that sets no field returns the identity as it is,
// with no write and no write decision, so that its update time doesn't change.
func TestIdentityService_Patch_Empty(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on a write decision or a write.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	expectFullAccess(decider, storedResource)

	got, err := svc.Patch(t.Context(), actor, stored.ID, IdentityPatch{})
	require.NoError(t, err)

	assert.Equal(t, storedIdentity, got)
}

// TestIdentityService_Patch_FieldsDenied checks that a denial lists every denied field of the patch and
// writes nothing.
func TestIdentityService_Patch_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test if the repository patches anything.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	decider.EXPECT().Can(authz.NewAction("identity:update:username", "identity:update"), storedResource).
		Return(false, nil)
	decider.EXPECT().Can(authz.NewAction("identity:update:displayName", "identity:update"), storedResource).
		Return(true, nil)

	_, err := svc.Patch(t.Context(), actor, stored.ID, patch)

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"username"}, denied.Fields)
}

func TestIdentityService_Delete(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(true, nil)
	repo.EXPECT().Delete(mock.Anything, stored.ID).Return(nil)

	assert.NoError(t, svc.Delete(t.Context(), actor, stored.ID))
}

func TestIdentityService_Delete_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test if the repository deletes anything.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(false, nil)

	err := svc.Delete(t.Context(), actor, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.NotErrorIs(t, err, ErrIdentityNotFound)
}

// TestIdentityService_Writes_Hidden checks that a write to an identity that the actor may not read is
// reported like a missing identity, before any write is checked: whether the actor may write it would
// otherwise reveal that it exists.
func TestIdentityService_Writes_Hidden(t *testing.T) {
	t.Parallel()
	calls := map[string]func(*identityService) error{
		"replace": func(svc *identityService) error {
			_, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
			return err
		},
		"patch": func(svc *identityService) error {
			_, err := svc.Patch(t.Context(), actor, stored.ID, patch)
			return err
		},
		"delete": func(svc *identityService) error {
			return svc.Delete(t.Context(), actor, stored.ID)
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision or on a write.
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
			repo.EXPECT().ListMemberships(mock.Anything, []uuid.UUID{stored.ID}).Return(nil, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(false, nil)

			err := call(svc)

			require.ErrorIs(t, err, ErrIdentityNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
	}
}

func TestIdentityService_TranslatesRepositoryErrors(t *testing.T) {
	t.Parallel()
	type call func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error

	create := func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
		repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.IdentityRecord{}, repoErr)
		_, err := svc.Create(ctx, actor, input)
		return err
	}
	get := func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.IdentityRecord{}, repoErr)
		_, err := svc.Get(ctx, actor, stored.ID)
		return err
	}
	getGroups := func(
		ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, repoErr)
		_, err := svc.Get(ctx, actor, stored.ID)
		return err
	}
	getByUsername := func(
		ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error,
	) error {
		repo.EXPECT().GetByUsername(mock.Anything, "grace").Return(repository.IdentityRecord{}, repoErr)
		_, err := svc.GetByUsername(ctx, actor, "grace")
		return err
	}
	list := func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
		repo.EXPECT().ListAll(mock.Anything).Return(nil, repoErr)
		_, err := svc.List(ctx, actor, ListFilter{}, 0, 5)
		return err
	}
	listGroups := func(
		ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error,
	) error {
		repo.EXPECT().ListAll(mock.Anything).Return([]repository.IdentityRecord{stored}, nil)
		repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, repoErr)
		_, err := svc.List(ctx, actor, ListFilter{}, 0, 5)
		return err
	}
	replaceGet := func(
		ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.IdentityRecord{}, repoErr)
		_, err := svc.Replace(ctx, actor, stored.ID, replacement)
		return err
	}
	replace := func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
		repo.EXPECT().Update(mock.Anything, mock.Anything).Return(repository.IdentityRecord{}, false, repoErr)
		_, err := svc.Replace(ctx, actor, stored.ID, replacement)
		return err
	}
	patchGet := func(
		ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.IdentityRecord{}, repoErr)
		_, err := svc.Patch(ctx, actor, stored.ID, patch)
		return err
	}
	patchCall := func(
		ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
		repo.EXPECT().Patch(mock.Anything, mock.Anything).Return(repository.IdentityRecord{}, false, repoErr)
		_, err := svc.Patch(ctx, actor, stored.ID, patch)
		return err
	}
	delGet := func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.IdentityRecord{}, repoErr)
		return svc.Delete(ctx, actor, stored.ID)
	}
	del := func(ctx context.Context, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil)
		repo.EXPECT().Delete(mock.Anything, stored.ID).Return(repoErr)
		return svc.Delete(ctx, actor, stored.ID)
	}

	tests := []struct {
		name    string
		call    call
		repoErr error
		wantErr error
	}{
		{name: "create username taken", call: create, repoErr: repository.ErrDuplicateUsername, wantErr: ErrUsernameTaken},
		{name: "create unexpected", call: create, repoErr: errDB, wantErr: errDB},
		{name: "get not found", call: get, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "get unexpected", call: get, repoErr: errDB, wantErr: errDB},
		{name: "get groups unexpected", call: getGroups, repoErr: errDB, wantErr: errDB},
		{
			name: "get by username not found", call: getByUsername, repoErr: repository.ErrNotFound,
			wantErr: ErrIdentityNotFound,
		},
		{name: "get by username unexpected", call: getByUsername, repoErr: errDB, wantErr: errDB},
		{name: "list unexpected", call: list, repoErr: errDB, wantErr: errDB},
		{name: "list groups unexpected", call: listGroups, repoErr: errDB, wantErr: errDB},
		{name: "replace get not found", call: replaceGet, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "replace get unexpected", call: replaceGet, repoErr: errDB, wantErr: errDB},
		{name: "replace not found", call: replace, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "replace username taken", call: replace, repoErr: repository.ErrDuplicateUsername, wantErr: ErrUsernameTaken},
		{name: "replace unexpected", call: replace, repoErr: errDB, wantErr: errDB},
		{name: "patch get not found", call: patchGet, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "patch get unexpected", call: patchGet, repoErr: errDB, wantErr: errDB},
		{name: "patch not found", call: patchCall, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "patch username taken", call: patchCall, repoErr: repository.ErrDuplicateUsername, wantErr: ErrUsernameTaken},
		{name: "patch unexpected", call: patchCall, repoErr: errDB, wantErr: errDB},
		{name: "delete get not found", call: delGet, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "delete get unexpected", call: delGet, repoErr: errDB, wantErr: errDB},
		{name: "delete not found", call: del, repoErr: repository.ErrNotFound, wantErr: ErrIdentityNotFound},
		{name: "delete unexpected", call: del, repoErr: errDB, wantErr: errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo := newTestService(t)
			// The repository wraps its errors with context.
			err := tt.call(t.Context(), svc, repo, fmt.Errorf("query: %w", tt.repoErr))

			servicetest.AssertTranslated(t, err, tt.wantErr, tt.repoErr)
		})
	}
}

// TestIdentityService_AuthorizationFails checks that failing to decide is an error and never an answer:
// not access, and not a missing identity, which would hide a broken policy from the logs.
func TestIdentityService_AuthorizationFails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")

	calls := map[string]func(*identityService) error{
		"create": func(svc *identityService) error {
			_, err := svc.Create(t.Context(), actor, input)
			return err
		},
		"get": func(svc *identityService) error {
			_, err := svc.Get(t.Context(), actor, stored.ID)
			return err
		},
		"get by username": func(svc *identityService) error {
			_, err := svc.GetByUsername(t.Context(), actor, "grace")
			return err
		},
		"list": func(svc *identityService) error {
			_, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
			return err
		},
		"replace": func(svc *identityService) error {
			_, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
			return err
		},
		"patch": func(svc *identityService) error {
			_, err := svc.Patch(t.Context(), actor, stored.ID, patch)
			return err
		},
		"delete": func(svc *identityService) error {
			return svc.Delete(t.Context(), actor, stored.ID)
		},
	}
	for name, call := range calls {
		t.Run(name+" no decider", func(t *testing.T) {
			t.Parallel()
			authorizer := authzmocks.NewMockAuthorizer(t)
			authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
			// The mock fails the test if the repository is called.
			svc, _ := newTestServiceWith(t, authorizer)

			err := call(svc)

			require.ErrorIs(t, err, errDecision)
			require.NotErrorIs(t, err, ErrIdentityNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
		t.Run(name+" no decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(false, errDecision)
			// The mock fails the test if the repository writes anything.
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()
			repo.EXPECT().GetByUsername(mock.Anything, "grace").Return(stored, nil).Maybe()
			repo.EXPECT().ListAll(mock.Anything).Return([]repository.IdentityRecord{stored}, nil).Maybe()
			repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil).Maybe()

			err := call(svc)

			require.ErrorIs(t, err, errDecision)
			require.NotErrorIs(t, err, ErrIdentityNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
		// The field read decisions, after every other decision allowed the request. They come before any
		// write, so that a failed one can't fail a request whose write succeeded.
		if name != "delete" {
			t.Run(name+" no field decision", func(t *testing.T) {
				t.Parallel()
				authorizer, decider := newDeciding(t)
				decider.EXPECT().Can(mock.MatchedBy(isReadField), mock.Anything).Return(false, errDecision)
				decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
				// The mock fails the test if the repository writes anything.
				svc, repo := newTestServiceWith(t, authorizer)
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()
				repo.EXPECT().GetByUsername(mock.Anything, "grace").Return(stored, nil).Maybe()
				repo.EXPECT().ListAll(mock.Anything).Return([]repository.IdentityRecord{stored}, nil).Maybe()
				repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return(nil, nil).Maybe()

				err := call(svc)

				require.ErrorIs(t, err, errDecision)
				assert.NotErrorIs(t, err, authz.ErrDenied)
			})
		}
		// The write decisions, after the actor was allowed to read the identity.
		if name == "replace" || name == "patch" || name == "delete" {
			t.Run(name+" no write decision", func(t *testing.T) {
				t.Parallel()
				authorizer, decider := newDeciding(t)
				svc, repo := newTestServiceWith(t, authorizer)
				expectReadable(repo, decider)
				decider.EXPECT().Can(mock.Anything, storedResource).Return(false, errDecision)

				err := call(svc)

				require.ErrorIs(t, err, errDecision)
				assert.NotErrorIs(t, err, authz.ErrDenied)
			})
		}
	}
}
