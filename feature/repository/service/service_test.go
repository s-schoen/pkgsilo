package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	dbmocks "pkgsilo/core/database/mocks"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/repository/repository"
	"pkgsilo/feature/repository/repository/mocks"
	signingkeyservice "pkgsilo/feature/signingkey/service"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/servicetest"
)

var (
	now   = time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	actor = uuid.MustParse("6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	input = RepositoryInput{Name: "internal", Format: FormatDeb, Description: new("Team\npackages")}
	// replacement keeps the signing key of stored, so that it links no new key.
	replacement = RepositoryReplacement{Description: "Team\npackages", SigningKeyID: stored.SigningKeyID}
	patch       = RepositoryPatch{Description: new("Team\npackages")}

	// stored is a record as the repository returns it, with a distinct value in every field.
	stored = repository.Record{
		ID:           uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Name:         "public",
		Format:       FormatRPM,
		Description:  "Released\npackages",
		SigningKeyID: new(uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")),
		CreatedBy:    uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		UpdatedBy:    uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"),
		CreatedAt:    now.Add(-time.Hour),
		UpdatedAt:    now.Add(-time.Minute),
	}
	// storedRepository is stored, translated to the domain model, with every field visible.
	storedRepository = Repository{
		ID:             stored.ID,
		Name:           authz.Visible("public"),
		Format:         authz.Visible(FormatRPM),
		Description:    authz.Visible("Released\npackages"),
		SigningKeyID:   authz.Visible(stored.SigningKeyID),
		CreatedBy:      authz.Visible(stored.CreatedBy),
		UpdatedBy:      authz.Visible(stored.UpdatedBy),
		CreatedAt:      authz.Visible(stored.CreatedAt),
		UpdatedAt:      authz.Visible(stored.UpdatedAt),
		AllowedActions: authz.AllowedActions(actions.Allowable()),
	}
	// createdRepository is storedRepository as Create returns it: a new repository has no distribution to pull.
	createdRepository = withoutPull(storedRepository)
	// storedResource is stored as a resource of decisions.
	storedResource = authz.Resource{Type: "Repository", ID: stored.ID}

	// storedDistribution is a distribution record of stored as the repository returns it.
	storedDistribution = repository.DistributionRecord{
		RepositoryID: stored.ID,
		Name:         "bookworm",
		MaxVersions:  5,
		CreatedBy:    uuid.MustParse("4d5e6f7a-8b9c-4d0e-9f1a-2b3c4d5e6f7a"),
		UpdatedBy:    uuid.MustParse("7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d"),
		CreatedAt:    now.Add(-time.Minute),
		UpdatedAt:    now.Add(-time.Second),
	}
	// distribution is storedDistribution, translated to the domain model.
	distribution = Distribution{
		Name:        "bookworm",
		MaxVersions: 5,
		CreatedBy:   storedDistribution.CreatedBy,
		UpdatedBy:   storedDistribution.UpdatedBy,
		CreatedAt:   storedDistribution.CreatedAt,
		UpdatedAt:   storedDistribution.UpdatedAt,
	}
	distributionInput = DistributionInput{Name: "bookworm", MaxVersions: 3}
	distributionPatch = DistributionPatch{MaxVersions: new(3)}

	createName         = authz.NewAction("repository:create:name", "repository:create")
	createFormat       = authz.NewAction("repository:create:format", "repository:create")
	createDescription  = authz.NewAction("repository:create:description", "repository:create")
	createSigningKeyID = authz.NewAction("repository:create:signingKeyId", "repository:create")
	updateDescription  = authz.NewAction("repository:update:description", "repository:update")
	updateSigningKeyID = authz.NewAction("repository:update:signingKeyId", "repository:update")
	// otherKeyID is a signing key other than the one that stored links.
	otherKeyID = uuid.MustParse("5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b")
	readName   = authz.NewAction("repository:read:name", "read", "repository:readFields")

	errDB = errors.New("connection refused")
)

// newTestService returns a service that may do everything, on a mock repository.
func newTestService(t *testing.T) (*repositoryService, *mocks.MockRepository) {
	t.Helper()

	return newTestServiceWith(t, authz.AllowAll())
}

// newTestServiceWith returns a service that asks authorizer, on a mock repository.
func newTestServiceWith(
	t *testing.T, authorizer authz.Authorizer,
) (*repositoryService, *mocks.MockRepository) {
	t.Helper()

	svc, repo, _ := newTestServiceWithFiles(t, authorizer)

	return svc, repo
}

// newTestServiceWithFiles returns a service that asks authorizer, on a mock repository and a mock file
// remover, which fails a test that it isn't expected to be called in.
func newTestServiceWithFiles(
	t *testing.T, authorizer authz.Authorizer,
) (*repositoryService, *mocks.MockRepository, *MockFileRemover) {
	t.Helper()

	svc, m := newTestServiceWithMocks(t, authorizer)

	return svc, m.repo, m.files
}

// newTestServiceWithKeys returns a service that asks authorizer, on a mock repository and a mock of the signing
// keys, which fails a test that it isn't expected to be called in.
func newTestServiceWithKeys(
	t *testing.T, authorizer authz.Authorizer,
) (*repositoryService, *mocks.MockRepository, *MockSigningKeys) {
	t.Helper()

	svc, m := newTestServiceWithMocks(t, authorizer)

	return svc, m.repo, m.keys
}

// testMocks are the mocks that a service under test is built on.
type testMocks struct {
	repo    *mocks.MockRepository
	files   *MockFileRemover
	indexer *MockIndexer
	keys    *MockSigningKeys
	tx      *testTx
}

// testTx keeps the hooks that the service registered with the transactor.
type testTx struct {
	committed, rolledBack []func(context.Context)
}

// commit runs the hooks that the service registered to run after a commit.
func (tx *testTx) commit(ctx context.Context) {
	for _, fn := range tx.committed {
		fn(ctx)
	}
}

// txKey is the key of the value that the test transactor puts into the context of fn.
type txKey struct{}

// inTx matches the context of a call in the test transactor's transaction, and notInTx that of one outside.
var (
	inTx    = mock.MatchedBy(func(ctx context.Context) bool { return ctx.Value(txKey{}) != nil })
	notInTx = mock.MatchedBy(func(ctx context.Context) bool { return ctx.Value(txKey{}) == nil })
)

// defaultDistributions are the distributions of every repository of the mock repository that
// newTestServiceWithMocks returns, outside the transaction, unless a test expects others, for hinting
// repository:pull.
var defaultDistributions = []string{"bookworm"}

// newTestServiceWithMocks returns a service like newBareTestService, whose repository returns
// defaultDistributions as the distributions of every repository outside the transaction.
func newTestServiceWithMocks(t *testing.T, authorizer authz.Authorizer) (*repositoryService, testMocks) {
	t.Helper()

	svc, m := newBareTestService(t, authorizer)
	m.repo.EXPECT().ListDistributionNames(notInTx, mock.Anything).Return(defaultDistributions, nil).Maybe()
	m.repo.EXPECT().ListDistributionNamesOf(notInTx, mock.Anything).RunAndReturn(
		func(_ context.Context, ids []uuid.UUID) (map[uuid.UUID][]string, error) {
			names := make(map[uuid.UUID][]string, len(ids))
			for _, id := range ids {
				names[id] = defaultDistributions
			}
			return names, nil
		}).Maybe()

	return svc, m
}

// newBareTestService returns a service that asks authorizer, on a mock repository, file remover, indexer and
// signing keys, which fail a test that they aren't expected to be called in, and a transactor that runs fn with a
// context that inTx matches, and keeps the hooks.
func newBareTestService(t *testing.T, authorizer authz.Authorizer) (*repositoryService, testMocks) {
	t.Helper()

	m := testMocks{
		repo: mocks.NewMockRepository(t), files: NewMockFileRemover(t), indexer: NewMockIndexer(t),
		keys: NewMockSigningKeys(t), tx: &testTx{},
	}
	tx := dbmocks.NewMockTransactor(t)
	tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error {
			return fn(context.WithValue(ctx, txKey{}, true))
		}).Maybe()
	tx.EXPECT().AfterCommit(inTx, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		m.tx.committed = append(m.tx.committed, fn)
	}).Maybe()
	tx.EXPECT().AfterRollback(inTx, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		m.tx.rolledBack = append(m.tx.rolledBack, fn)
	}).Maybe()

	deps := Dependencies{Transactor: tx, Files: m.files, Indexer: m.indexer, SigningKeys: m.keys}

	return newRepositoryService(m.repo, deps, authorizer, loggertest.Discard(), func() time.Time { return now }), m
}

// newDeciding returns an authorizer that answers actor's requests with a mock decider.
func newDeciding(t *testing.T) (*authzmocks.MockAuthorizer, *authzmocks.MockDecider) {
	t.Helper()

	authorizer := authzmocks.NewMockAuthorizer(t)
	decider := authzmocks.NewMockDecider(t)
	authorizer.EXPECT().For(mock.Anything, actor).Return(decider, nil)

	return authorizer, decider
}

// expectReadable makes the repository return stored and the decider allow reading it.
func expectReadable(repo *mocks.MockRepository, decider *authzmocks.MockDecider) {
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
}

// expectFullAccess makes the decider allow reading every field of the resource and every action on it,
// once each.
func expectFullAccess(decider *authzmocks.MockDecider, resource authz.Resource) {
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), resource, actions.ReadFields().Fields()...)
	servicetest.ExpectAllowedActions(decider, actions, resource, actions.Allowable()...)
}

// isReadField reports whether the action is one of reading a field of a repository.
func isReadField(action authz.Action) bool {
	return slices.ContainsFunc(actions.ReadFields().Actions(), func(a authz.Action) bool {
		return assert.ObjectsAreEqual(a, action)
	})
}

// expectAllowed makes the repository return stored and the decider allow reading it and the action on it.
func expectAllowed(repo *mocks.MockRepository, decider *authzmocks.MockDecider, action authz.Action) {
	expectReadable(repo, decider)
	decider.EXPECT().Can(action, storedResource).Return(true, nil)
}

// withoutPull returns the repository without repository:pull in its allowed actions.
func withoutPull(repo Repository) Repository {
	repo.AllowedActions = slices.DeleteFunc(slices.Clone(repo.AllowedActions), func(name string) bool {
		return name == actionPull.Name()
	})

	return repo
}

// newRecords returns stored records with the given IDs' last bytes, in order, each named after its byte.
func newRecords(lastBytes ...byte) []repository.Record {
	recs := make([]repository.Record, len(lastBytes))
	for i, lastByte := range lastBytes {
		recs[i] = stored
		recs[i].ID = uuid.UUID{15: lastByte}
		recs[i].Name = fmt.Sprintf("repo-%d", lastByte)
	}

	return recs
}

// idsOf returns the IDs' last bytes of the repositories, in order.
func idsOf(repositories []Repository) []byte {
	ids := make([]byte, len(repositories))
	for i, repo := range repositories {
		ids[i] = repo.ID[15]
	}

	return ids
}

func TestDescriptionRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		description string
		wantErr     bool
	}{
		{name: "empty", description: ""},
		{name: "Markdown over lines", description: "# Internal\r\n\n* Release builds\n\t* of `main`"},
		{name: "NUL", description: "Internal\x00", wantErr: true},
		{name: "escape", description: "\x1b[31mInternal", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validation.Validate(tt.description, DescriptionRules...)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestNameRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "one character", value: "a"},
		{name: "separators", value: "team-a.internal_v2"},
		{name: "longest", value: string(slices.Repeat([]byte("a"), MaxNameLength))},
		{name: "empty", value: "", wantErr: true},
		{name: "too long", value: string(slices.Repeat([]byte("a"), MaxNameLength+1)), wantErr: true},
		{name: "upper case", value: "Internal", wantErr: true},
		{name: "double separator", value: "team--a", wantErr: true},
		{name: "leading separator", value: "-team", wantErr: true},
		{name: "slash", value: "team/a", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validation.Validate(tt.value, NameRules...)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestFormatRules(t *testing.T) {
	t.Parallel()
	for _, format := range Formats {
		require.NoError(t, validation.Validate(format, FormatRules...), format)
	}
	for _, format := range []string{"", "apk", "DEB"} {
		assert.Error(t, validation.Validate(format, FormatRules...), format)
	}
}

func TestRepositoryService_Create(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		description     *string
		wantDescription string
	}{
		{name: "description", description: new("Team\npackages"), wantDescription: "Team\npackages"},
		{name: "no description", wantDescription: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo := newTestService(t)
			var inserted repository.Record
			repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)

			got, err := svc.Create(t.Context(), actor,
				RepositoryInput{Name: "internal", Format: FormatDeb, Description: tt.description})
			require.NoError(t, err)

			assert.Equal(t, byte(4), inserted.ID[6]>>4, "ID must be a version 4 UUID")
			assert.Equal(t, repository.Record{
				ID:          inserted.ID,
				Name:        "internal",
				Format:      FormatDeb,
				Description: tt.wantDescription,
				CreatedBy:   actor,
				UpdatedBy:   actor,
				CreatedAt:   now,
				UpdatedAt:   now,
			}, inserted)
			// The repository as stored is returned, not the one sent to the repository.
			assert.Equal(t, createdRepository, got)
		})
	}
}

func TestRepositoryService_Create_GeneratesUniqueIDs(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	ids := map[uuid.UUID]bool{}
	repo.EXPECT().Insert(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, rec repository.Record) (repository.Record, error) {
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

// TestRepositoryService_Create_ChecksFields checks that creating needs the action of each field that the
// input sets, on the repository to be created, and that a denial creates nothing.
func TestRepositoryService_Create_ChecksFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		in         RepositoryInput
		denied     []authz.Action
		wantChecks []authz.Action
		wantDenied []string
	}{
		{
			name: "all allowed", in: input,
			wantChecks: []authz.Action{createName, createFormat, createDescription},
		},
		{
			name: "no description", in: RepositoryInput{Name: "internal", Format: FormatDeb},
			denied:     []authz.Action{createDescription},
			wantChecks: []authz.Action{createName, createFormat},
		},
		{
			name: "name denied", in: input, denied: []authz.Action{createName},
			wantChecks: []authz.Action{createName, createFormat, createDescription},
			wantDenied: []string{"name"},
		},
		{
			name: "format denied", in: input, denied: []authz.Action{createFormat},
			wantChecks: []authz.Action{createName, createFormat, createDescription},
			wantDenied: []string{"format"},
		},
		{
			name: "description denied", in: input, denied: []authz.Action{createDescription},
			wantChecks: []authz.Action{createName, createFormat, createDescription},
			wantDenied: []string{"description"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			var checks []authz.Action
			var checked []authz.Resource
			for _, action := range []authz.Action{createName, createFormat, createDescription} {
				decider.EXPECT().Can(action, mock.Anything).RunAndReturn(
					func(action authz.Action, resource authz.Resource) (bool, error) {
						checks = append(checks, action)
						checked = append(checked, resource)
						return !slices.ContainsFunc(tt.denied, func(a authz.Action) bool {
							return assert.ObjectsAreEqual(a, action)
						}), nil
					},
				).Maybe()
			}
			var inserted repository.Record
			if tt.wantDenied == nil {
				decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil)
				decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(false, nil)
				repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)
			}

			_, err := svc.Create(t.Context(), actor, tt.in)

			assert.Equal(t, tt.wantChecks, checks)
			if tt.wantDenied == nil {
				require.NoError(t, err)
				for _, resource := range checked {
					assert.Equal(t, authz.Resource{Type: "Repository", ID: inserted.ID}, resource,
						"the checks must be on the repository to be created")
				}
				return
			}
			// The mock fails the test if the repository is called.
			var denied *authz.FieldsDeniedError
			require.ErrorAs(t, err, &denied)
			assert.Equal(t, tt.wantDenied, denied.Fields)
		})
	}
}

// TestRepositoryService_Create_ReadableFields checks that the new repository is returned with the fields that
// the actor may read and the actions that it may do, and with only its ID if it may not read the repository.
func TestRepositoryService_Create_ReadableFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		canRead  bool
		readable []string
		allowed  []string
		want     Repository
	}{
		{
			name: "all", canRead: true, readable: actions.ReadFields().Fields(), allowed: actions.Allowable(),
			want: createdRepository,
		},
		{
			name: "some", canRead: true, readable: []string{"name"}, allowed: []string{"repository:delete"},
			want: Repository{
				ID: stored.ID, Name: authz.Visible("public"), AllowedActions: authz.AllowedActions{"repository:delete"},
			},
		},
		{name: "unreadable repository", canRead: false, want: Repository{ID: stored.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			// The service generates the ID, so the checks match any resource. That they're on the new
			// repository is checked by TestRepositoryService_Create_ChecksFields.
			for _, action := range []authz.Action{createName, createFormat, createDescription} {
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

func TestRepositoryService_Get(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	expectFullAccess(decider, storedResource)

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, storedRepository, got)
}

// TestRepositoryService_Format checks that the format is returned to an actor that may read the repository,
// even if it may not read the format field.
func TestRepositoryService_Format(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock decider fails the test on a decision of a field.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)

	got, err := svc.Format(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, FormatRPM, got)
}

// TestRepositoryService_Get_HiddenFields checks that only the fields that the actor may read are visible, and
// the ID always, and that only the actions that it may do are allowed.
func TestRepositoryService_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "name", "format")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "repository:update:description")

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, Repository{
		ID:             stored.ID,
		Name:           authz.Visible("public"),
		Format:         authz.Visible(FormatRPM),
		AllowedActions: authz.AllowedActions{"repository:update:description"},
	}, got)
}

// TestRepositoryService_Get_NothingAllowed checks that a repository that the actor may read but do nothing to
// tells so with an empty list of allowed actions.
func TestRepositoryService_Get_NothingAllowed(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource)
	servicetest.ExpectAllowedActions(decider, actions, storedResource)

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, Repository{ID: stored.ID, AllowedActions: authz.AllowedActions{}}, got)
}

// TestRepositoryService_List_Pages cuts the pages out of what the actor may read, with hidden rows between
// them, so that only the last page can be short and HasMore counts readable rows only.
func TestRepositoryService_List_Pages(t *testing.T) {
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
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					assert.Equal(t, "Repository", resource.Type)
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

func TestRepositoryService_List_TranslatesRecords(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, pagination.Page[Repository]{Items: []Repository{storedRepository}}, got)
}

func TestRepositoryService_List_NothingReadable(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2), nil)
	decider.EXPECT().Can(actions.Read(), mock.Anything).Return(false, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

func TestRepositoryService_List_Empty(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	repo.EXPECT().ListAll(mock.Anything).Return(nil, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

func TestRepositoryService_List_ChecksContextBetweenRows(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3), nil)
	decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
		func(authz.Action, authz.Resource) (bool, error) {
			cancel()
			return true, nil
		},
	).Once()

	_, err := svc.List(ctx, actor, ListFilter{}, 0, 5)

	assert.ErrorIs(t, err, context.Canceled)
}

// TestRepositoryService_List_Name checks that the name filter keeps only the repository with the name, and
// only if the actor may read both the repository and its name. It checks the name of every readable
// repository, so that the time it takes doesn't reveal whether the name exists.
func TestRepositoryService_List_Name(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// filter is the name to filter on: repo-<n> is the record whose ID ends in n.
		filter string
		// readable and nameReadable are the last bytes of the IDs whose repository and whose name the actor
		// may read.
		readable, nameReadable []byte
		wantIDs                []byte
	}{
		{name: "match", filter: "repo-4", readable: []byte{2, 4, 6}, nameReadable: []byte{2, 4, 6}, wantIDs: []byte{4}},
		{name: "no match", filter: "repo-9", readable: []byte{2, 4, 6}, nameReadable: []byte{2, 4, 6}, wantIDs: []byte{}},
		{
			name: "hidden repository", filter: "repo-3",
			readable: []byte{2, 4, 6}, nameReadable: []byte{2, 3, 4, 6}, wantIDs: []byte{},
		},
		{name: "hidden name", filter: "repo-4", readable: []byte{2, 4, 6}, nameReadable: []byte{2, 6}, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1, 2, 3, 4, 5, 6, 7), nil)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					return slices.Contains(tt.readable, resource.ID[15]), nil
				},
			).Times(7)
			var nameChecks []byte
			decider.EXPECT().Can(readName, mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					nameChecks = append(nameChecks, resource.ID[15])
					return slices.Contains(tt.nameReadable, resource.ID[15]), nil
				},
			)
			// The fields and actions of the rows on the page.
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
			decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			got, err := svc.List(t.Context(), actor, ListFilter{Name: &tt.filter}, 0, 5)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, idsOf(got.Items))
			assert.False(t, got.HasMore)
			// The name of every readable repository is checked once by the filter, and again for the row on the
			// page.
			wantNameChecks := slices.Concat(tt.readable, tt.wantIDs)
			assert.Equal(t, wantNameChecks, nameChecks)
		})
	}
}

// TestRepositoryService_List_NamePages checks that the page is cut out after the name filter.
func TestRepositoryService_List_NamePages(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	recs := newRecords(1, 2, 3)
	repo.EXPECT().ListAll(mock.Anything).Return(recs, nil)

	got, err := svc.List(t.Context(), actor, ListFilter{Name: new("repo-3")}, 0, 1)
	require.NoError(t, err)

	assert.Equal(t, []byte{3}, idsOf(got.Items))
	assert.False(t, got.HasMore)
}

func TestRepositoryService_Replace(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectAllowed(repo, decider, updateDescription)
	decider.EXPECT().Can(updateSigningKeyID, storedResource).Return(true, nil)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "name")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "repository:delete")
	// The mock of the signing keys fails the test if the key that stored links is checked again.
	repo.EXPECT().Update(mock.Anything, repository.Update{
		ID:           stored.ID,
		Description:  "Team\npackages",
		SigningKeyID: stored.SigningKeyID,
		UpdatedBy:    actor,
		UpdatedAt:    now,
	}).Return(stored, false, nil)

	got, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
	require.NoError(t, err)

	// The response to a write is masked like a read, with the actions as they were before it.
	assert.Equal(t, Repository{
		ID: stored.ID, Name: authz.Visible("public"), AllowedActions: authz.AllowedActions{"repository:delete"},
	}, got)
}

// TestRepositoryService_Replace_FieldsDenied checks that replacing checks every field, even one whose value
// doesn't change, and that a denial writes nothing.
func TestRepositoryService_Replace_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test if the repository updates anything.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	decider.EXPECT().Can(updateDescription, storedResource).Return(false, nil)
	decider.EXPECT().Can(updateSigningKeyID, storedResource).Return(false, nil)

	_, err := svc.Replace(t.Context(), actor, stored.ID,
		RepositoryReplacement{Description: stored.Description, SigningKeyID: stored.SigningKeyID})

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"description", "signingKeyId"}, denied.Fields)
}

func TestRepositoryService_Patch(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectAllowed(repo, decider, updateDescription)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "name")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "repository:delete")
	repo.EXPECT().Patch(mock.Anything, repository.Patch{
		ID:          stored.ID,
		Description: new("Team\npackages"),
		UpdatedBy:   actor,
		UpdatedAt:   now,
	}).Return(stored, false, nil)

	got, err := svc.Patch(t.Context(), actor, stored.ID, patch)
	require.NoError(t, err)

	// The response to a write is masked like a read, with the actions as they were before it.
	assert.Equal(t, Repository{
		ID: stored.ID, Name: authz.Visible("public"), AllowedActions: authz.AllowedActions{"repository:delete"},
	}, got)
}

// TestRepositoryService_Patch_Empty checks that a patch that sets no field returns the repository as it is,
// with no write and no write decision, so that its update time doesn't change.
func TestRepositoryService_Patch_Empty(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on a write decision or a write.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	expectFullAccess(decider, storedResource)

	got, err := svc.Patch(t.Context(), actor, stored.ID, RepositoryPatch{})
	require.NoError(t, err)

	assert.Equal(t, storedRepository, got)
}

func TestRepositoryService_Patch_FieldsDenied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test if the repository patches anything.
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	decider.EXPECT().Can(updateDescription, storedResource).Return(false, nil)

	_, err := svc.Patch(t.Context(), actor, stored.ID, patch)

	var denied *authz.FieldsDeniedError
	require.ErrorAs(t, err, &denied)
	assert.Equal(t, []string{"description"}, denied.Fields)
}

// TestRepositoryService_LinksSigningKey checks that a write that links a signing key other than the current one
// has the signing keys check it, and that one that keeps the current key or unlinks writes without a check.
func TestRepositoryService_LinksSigningKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// call writes the signing key ID through a method, fails the test on an error, and returns the key ID
		// that it wrote, captured from the repository mock.
		call linkCall
		// wantCheck is the key that the signing keys check, nil for none.
		wantCheck *uuid.UUID
		want      *uuid.UUID
	}{
		{
			name:      "create linked",
			call:      createSigningKey(&otherKeyID),
			wantCheck: &otherKeyID, want: &otherKeyID,
		},
		{
			name: "create unsigned",
			call: createSigningKey(nil),
		},
		{
			name:      "replace with another key",
			call:      replaceSigningKey(&otherKeyID),
			wantCheck: &otherKeyID, want: &otherKeyID,
		},
		{name: "replace with the same key", call: replaceSigningKey(new(*stored.SigningKeyID)), want: stored.SigningKeyID},
		{name: "replace unlinking", call: replaceSigningKey(nil)},
		{
			name:      "patch with another key",
			call:      patchSigningKey(&otherKeyID),
			wantCheck: &otherKeyID, want: &otherKeyID,
		},
		{name: "patch with the same key", call: patchSigningKey(new(*stored.SigningKeyID)), want: stored.SigningKeyID},
		{name: "patch unlinking", call: patchSigningKey(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock of the signing keys fails the test on a check that it doesn't expect.
			svc, repo, keys := newTestServiceWithKeys(t, authz.AllowAll())
			if tt.wantCheck != nil {
				keys.EXPECT().CheckUse(mock.Anything, actor, *tt.wantCheck).Return(nil)
			}

			got := tt.call(t, svc, repo)

			assert.Equal(t, tt.want, got)
		})
	}
}

// linkCall is a call of TestRepositoryService_LinksSigningKey: it writes a signing key ID through a method, fails
// the test on an error, and returns the key ID that it wrote, captured from the repository mock.
type linkCall func(t *testing.T, svc *repositoryService, repo *mocks.MockRepository) *uuid.UUID

// createSigningKey returns a linkCall that creates a repository with id as its signing key.
func createSigningKey(id *uuid.UUID) linkCall {
	return func(t *testing.T, svc *repositoryService, repo *mocks.MockRepository) *uuid.UUID {
		t.Helper()
		var inserted repository.Record
		repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).Return(stored, nil)
		_, err := svc.Create(t.Context(), actor, RepositoryInput{Name: "internal", Format: FormatDeb, SigningKeyID: id})
		require.NoError(t, err)

		return inserted.SigningKeyID
	}
}

// replaceSigningKey returns a linkCall that replaces stored with id as its signing key.
func replaceSigningKey(id *uuid.UUID) linkCall {
	return func(t *testing.T, svc *repositoryService, repo *mocks.MockRepository) *uuid.UUID {
		t.Helper()
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		var update repository.Update
		repo.EXPECT().Update(inTx, servicetest.Capture(&update)).Return(stored, false, nil)
		_, err := svc.Replace(t.Context(), actor, stored.ID, RepositoryReplacement{SigningKeyID: id})
		require.NoError(t, err)

		return update.SigningKeyID
	}
}

// patchSigningKey returns a linkCall that patches stored with id as its signing key.
func patchSigningKey(id *uuid.UUID) linkCall {
	return func(t *testing.T, svc *repositoryService, repo *mocks.MockRepository) *uuid.UUID {
		t.Helper()
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		var patch repository.Patch
		repo.EXPECT().Patch(inTx, servicetest.Capture(&patch)).Return(stored, false, nil)
		_, err := svc.Patch(t.Context(), actor, stored.ID, RepositoryPatch{SigningKeyID: &id})
		require.NoError(t, err)
		require.NotNil(t, patch.SigningKeyID, "the patch must set the signing key")

		return *patch.SigningKeyID
	}
}

// signingKeyCalls returns a call of each method that links stored to otherKeyID, by name.
func signingKeyCalls(t *testing.T) map[string]func(svc *repositoryService, repo *mocks.MockRepository) error {
	t.Helper()

	return map[string]func(svc *repositoryService, repo *mocks.MockRepository) error{
		"create": func(svc *repositoryService, _ *mocks.MockRepository) error {
			_, err := svc.Create(t.Context(), actor,
				RepositoryInput{Name: "internal", Format: FormatDeb, SigningKeyID: &otherKeyID})
			return err
		},
		"replace": func(svc *repositoryService, repo *mocks.MockRepository) error {
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
			_, err := svc.Replace(t.Context(), actor, stored.ID, RepositoryReplacement{SigningKeyID: &otherKeyID})
			return err
		},
		"patch": func(svc *repositoryService, repo *mocks.MockRepository) error {
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
			_, err := svc.Patch(t.Context(), actor, stored.ID, RepositoryPatch{SigningKeyID: new(&otherKeyID)})
			return err
		},
	}
}

// TestRepositoryService_SigningKeyRejected checks that each method answers a signing key that the signing keys
// reject with its own error, or the denial, without writing anything.
func TestRepositoryService_SigningKeyRejected(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		keysErr error
		wantErr error
	}{
		{name: "not found", keysErr: signingkeyservice.ErrSigningKeyNotFound, wantErr: ErrSigningKeyNotFound},
		{name: "expired", keysErr: signingkeyservice.ErrSigningKeyExpired, wantErr: ErrSigningKeyExpired},
		{name: "unexpected", keysErr: errDB, wantErr: errDB},
	}
	for method, call := range signingKeyCalls(t) {
		for _, tt := range tests {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				// The repository mock fails the test on a write.
				svc, repo, keys := newTestServiceWithKeys(t, authz.AllowAll())
				// The signing key service wraps its errors with context.
				keys.EXPECT().CheckUse(mock.Anything, actor, otherKeyID).
					Return(fmt.Errorf("check signing key use: %w", tt.keysErr))

				err := call(svc, repo)

				servicetest.AssertTranslated(t, err, tt.wantErr, tt.keysErr)
			})
		}
		t.Run(method+" denied", func(t *testing.T) {
			t.Parallel()
			svc, repo, keys := newTestServiceWithKeys(t, authz.AllowAll())
			keys.EXPECT().CheckUse(mock.Anything, actor, otherKeyID).
				Return(fmt.Errorf("check signing key use: %w", authz.ErrDenied))

			err := call(svc, repo)

			require.ErrorIs(t, err, authz.ErrDenied)
			assert.NotErrorIs(t, err, ErrSigningKeyNotFound)
		})
	}
}

// TestRepositoryService_SigningKeyFieldDenied checks that a write whose signing key field is denied doesn't have
// the key checked, so that the answer is the field's and reveals nothing about the key.
func TestRepositoryService_SigningKeyFieldDenied(t *testing.T) {
	t.Parallel()
	for method, call := range signingKeyCalls(t) {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on a check of the key or a write.
			svc, repo, _ := newTestServiceWithKeys(t, authorizer)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil).Maybe()
			decider.EXPECT().Can(createSigningKeyID, mock.Anything).Return(false, nil).Maybe()
			decider.EXPECT().Can(updateSigningKeyID, storedResource).Return(false, nil).Maybe()
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			err := call(svc, repo)

			var denied *authz.FieldsDeniedError
			require.ErrorAs(t, err, &denied)
			assert.Equal(t, []string{"signingKeyId"}, denied.Fields)
		})
	}
}

// TestRepositoryService_Delete checks that the repository's row and then the indexes are locked before its records
// are deleted, in one transaction, and that its files are removed only once the transaction committed.
func TestRepositoryService_Delete(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newTestServiceWithMocks(t, authorizer)
	expectAllowed(m.repo, decider, actions.Delete())
	locked := m.repo.EXPECT().Lock(inTx, stored.ID).Return(nil).Call
	indexesLocked := m.indexer.EXPECT().LockAll(inTx, stored.ID).Return(nil).NotBefore(locked)
	m.repo.EXPECT().Delete(inTx, stored.ID).Return(nil).NotBefore(indexesLocked)

	require.NoError(t, svc.Delete(t.Context(), actor, stored.ID))

	// The mock fails the test on files removed before.
	m.files.EXPECT().RemoveRepositoryFiles(mock.Anything, stored.ID).Return(nil).Once()
	m.tx.commit(t.Context())
}

// TestRepositoryService_Delete_RemoveFilesFails checks that files that can't be removed are logged and don't
// fail the delete.
func TestRepositoryService_Delete_RemoveFilesFails(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newTestServiceWithMocks(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	expectAllowed(m.repo, decider, actions.Delete())
	m.repo.EXPECT().Lock(inTx, stored.ID).Return(nil)
	m.indexer.EXPECT().LockAll(inTx, stored.ID).Return(nil)
	m.repo.EXPECT().Delete(inTx, stored.ID).Return(nil)
	errDisk := errors.New("read-only file system")
	m.files.EXPECT().RemoveRepositoryFiles(mock.Anything, stored.ID).Return(errDisk)

	require.NoError(t, svc.Delete(t.Context(), actor, stored.ID))
	m.tx.commit(t.Context())

	entries := loggertest.Entries(t, logs)
	require.Len(t, entries, 2)
	assert.Equal(t, "deleted repository", entries[0]["msg"])
	assert.Equal(t, "ERROR", entries[1]["level"])
	assert.Equal(t, stored.ID.String(), entries[1]["repository_id"])
	assert.Equal(t, errDisk.Error(), entries[1]["error"])
}

// TestRepositoryService_Delete_Fails checks that nothing is deleted when a lock fails, and that the files stay when
// the record can't be deleted.
func TestRepositoryService_Delete_Fails(t *testing.T) {
	t.Parallel()
	tests := map[string]func(m testMocks){
		"lock": func(m testMocks) {
			m.repo.EXPECT().Lock(inTx, stored.ID).Return(errDB)
		},
		"lock indexes": func(m testMocks) {
			m.repo.EXPECT().Lock(inTx, stored.ID).Return(nil)
			m.indexer.EXPECT().LockAll(inTx, stored.ID).Return(errDB)
		},
		"delete": func(m testMocks) {
			m.repo.EXPECT().Lock(inTx, stored.ID).Return(nil)
			m.indexer.EXPECT().LockAll(inTx, stored.ID).Return(nil)
			m.repo.EXPECT().Delete(inTx, stored.ID).Return(errDB)
		},
	}
	for name, expect := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on a call that they don't expect.
			svc, m := newTestServiceWithMocks(t, authorizer)
			expectAllowed(m.repo, decider, actions.Delete())
			expect(m)

			require.ErrorIs(t, svc.Delete(t.Context(), actor, stored.ID), errDB)
			assert.Empty(t, m.tx.committed)
		})
	}
}

// TestRepositoryService_Get_DistributionActions checks that allowedActions holds the actions on the
// distributions of the repository that the actor may do, read ones too.
func TestRepositoryService_Get_DistributionActions(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	expectReadable(repo, decider)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource)
	servicetest.ExpectAllowedActions(decider, actions, storedResource,
		"repository:readDistributions", "repository:createDistribution", "repository:updateDistribution",
		"repository:deleteDistribution")

	got, err := svc.Get(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, authz.AllowedActions{
		"repository:readDistributions", "repository:createDistribution", "repository:updateDistribution",
		"repository:deleteDistribution",
	}, got.AllowedActions)
}

// pullIn returns repository:pull with the distribution as its context.
func pullIn(distribution string) authz.Action {
	return authz.NewAction("repository:pull").WithContext("distribution").WithAnonymous().
		With(authz.Context{"distribution": distribution})
}

// TestRepositoryService_Get_PullHints checks that repository:pull is hinted with each of the repository's
// distributions until one allows it, and isn't allowed for a repository without distributions.
func TestRepositoryService_Get_PullHints(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		distributions []string
		allowed       []authz.Action
		wantHinted    []authz.Action
		wantAllowed   authz.AllowedActions
	}{
		{
			name:          "pull from one",
			distributions: []string{"bookworm", "trixie", "unstable"},
			allowed:       []authz.Action{pullIn("trixie")},
			wantHinted:    []authz.Action{pullIn("bookworm"), pullIn("trixie")},
			wantAllowed:   authz.AllowedActions{"repository:pull"},
		},
		{
			name:          "pull from none",
			distributions: []string{"bookworm", "trixie"},
			wantHinted:    []authz.Action{pullIn("bookworm"), pullIn("trixie")},
			wantAllowed:   authz.AllowedActions{},
		},
		{name: "no distributions", distributions: []string{}, wantAllowed: authz.AllowedActions{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, m := newBareTestService(t, authorizer)
			expectReadable(m.repo, decider)
			m.repo.EXPECT().ListDistributionNames(mock.Anything, stored.ID).Return(tt.distributions, nil)
			servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource)
			var hinted []authz.Action
			decider.EXPECT().Hint(mock.Anything, storedResource).RunAndReturn(
				func(action authz.Action, _ authz.Resource) (bool, error) {
					if len(action.ContextMembers()) == 0 {
						return false, nil
					}
					hinted = append(hinted, action)
					return slices.ContainsFunc(tt.allowed, func(a authz.Action) bool {
						return assert.ObjectsAreEqual(a, action)
					}), nil
				})

			got, err := svc.Get(t.Context(), actor, stored.ID)
			require.NoError(t, err)

			assert.Equal(t, tt.wantAllowed, got.AllowedActions)
			assert.Equal(t, tt.wantHinted, hinted)
		})
	}
}

// TestRepositoryService_List_PullHints checks that a list loads the distributions of the rows on its page in one
// call, and hints repository:pull of each row with its own.
func TestRepositoryService_List_PullHints(t *testing.T) {
	t.Parallel()
	recs := newRecords(1, 2, 3)
	authorizer := authzmocks.NewMockAuthorizer(t)
	decider := authzmocks.NewMockDecider(t)
	authorizer.EXPECT().For(mock.Anything, actor).Return(decider, nil)
	svc, m := newBareTestService(t, authorizer)
	m.repo.EXPECT().ListAll(mock.Anything).Return(recs, nil)
	decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil)
	// The page holds the first two rows only.
	m.repo.EXPECT().ListDistributionNamesOf(mock.Anything, []uuid.UUID{recs[0].ID, recs[1].ID}).
		Return(map[uuid.UUID][]string{recs[1].ID: {"trixie"}}, nil).Once()
	decider.EXPECT().Hint(mock.Anything, mock.Anything).RunAndReturn(
		func(action authz.Action, resource authz.Resource) (bool, error) {
			return assert.ObjectsAreEqual(pullIn("trixie"), action) && resource.ID == recs[1].ID, nil
		})

	got, err := svc.List(t.Context(), actor, ListFilter{}, 0, 2)
	require.NoError(t, err)

	require.Len(t, got.Items, 2)
	assert.Empty(t, got.Items[0].AllowedActions)
	assert.Equal(t, authz.AllowedActions{"repository:pull"}, got.Items[1].AllowedActions)
}

// TestRepositoryService_Pullable checks that a repository is found by its name, with the distributions that the
// actor may pull, without checking that it may read the repository.
func TestRepositoryService_Pullable(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newBareTestService(t, authorizer)
	m.repo.EXPECT().GetByName(mock.Anything, "public").Return(stored, nil)
	m.repo.EXPECT().ListDistributionNames(mock.Anything, stored.ID).
		Return([]string{"bookworm", "trixie", "unstable"}, nil)
	decider.EXPECT().Can(pullIn("bookworm"), storedResource).Return(true, nil).Once()
	decider.EXPECT().Can(pullIn("trixie"), storedResource).Return(false, nil).Once()
	decider.EXPECT().Can(pullIn("unstable"), storedResource).Return(true, nil).Once()

	got, err := svc.Pullable(t.Context(), actor, "public")
	require.NoError(t, err)

	assert.Equal(t, Pullable{
		ID: stored.ID, Format: FormatRPM, SigningKeyID: stored.SigningKeyID, UpdatedAt: stored.UpdatedAt,
		Distributions: []string{"bookworm", "unstable"},
	}, got)
}

// TestRepositoryService_Pullable_NotFound checks that a repository that the actor may pull no distribution of is
// reported like a missing one.
func TestRepositoryService_Pullable_NotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		getErr        error
		distributions []string
	}{
		{name: "missing", getErr: repository.ErrNotFound},
		{name: "denied", distributions: []string{"bookworm", "trixie"}},
		{name: "no distributions", distributions: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, m := newBareTestService(t, authorizer)
			m.repo.EXPECT().GetByName(mock.Anything, "public").Return(stored, tt.getErr)
			if tt.getErr == nil {
				m.repo.EXPECT().ListDistributionNames(mock.Anything, stored.ID).Return(tt.distributions, nil)
				decider.EXPECT().Can(mock.Anything, storedResource).Return(false, nil).Maybe()
			}

			_, err := svc.Pullable(t.Context(), actor, "public")

			assert.ErrorIs(t, err, ErrRepositoryNotFound)
		})
	}
}

// TestRepositoryService_Pullable_Fails checks that a failed load or decision fails the call, rather than counting
// as a denial.
func TestRepositoryService_Pullable_Fails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		namesErr, decideErr error
	}{
		{name: "names", namesErr: errDB},
		{name: "decision", decideErr: errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, m := newBareTestService(t, authorizer)
			m.repo.EXPECT().GetByName(mock.Anything, "public").Return(stored, nil)
			m.repo.EXPECT().ListDistributionNames(mock.Anything, stored.ID).Return([]string{"bookworm"}, tt.namesErr)
			decider.EXPECT().Can(mock.Anything, storedResource).Return(false, tt.decideErr).Maybe()

			_, err := svc.Pullable(t.Context(), actor, "public")

			require.ErrorIs(t, err, errDB)
			assert.NotErrorIs(t, err, ErrRepositoryNotFound)
		})
	}
}

// TestRepositoryService_CreateDistribution checks that a new distribution is stored with an index, built in the
// same transaction.
func TestRepositoryService_CreateDistribution(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newTestServiceWithMocks(t, authorizer)
	repo := m.repo
	expectAllowed(repo, decider, actionCreateDistribution)
	// Setting a limit needs what changing it needs.
	decider.EXPECT().Can(actionUpdateDistribution, storedResource).Return(true, nil)
	repo.EXPECT().InsertDistribution(inTx, repository.DistributionRecord{
		RepositoryID: stored.ID,
		Name:         "bookworm",
		MaxVersions:  3,
		CreatedBy:    actor,
		UpdatedBy:    actor,
		CreatedAt:    now,
		UpdatedAt:    now,
	}).Return(storedDistribution, nil)
	m.indexer.EXPECT().Rebuild(inTx, stored.ID, []string{"bookworm"}).Return(nil)

	got, err := svc.CreateDistribution(t.Context(), actor, stored.ID, distributionInput)
	require.NoError(t, err)

	// The distribution as stored is returned, not the one sent to the repository.
	assert.Equal(t, distribution, got)
}

// TestRepositoryService_CreateDistribution_LimitDenied checks that an actor that may create distributions, but not
// update them, can't create one with a limit of versions, and can create one without.
func TestRepositoryService_CreateDistribution_LimitDenied(t *testing.T) {
	t.Parallel()
	t.Run("with a limit", func(t *testing.T) {
		t.Parallel()
		authorizer, decider := newDeciding(t)
		// The mocks fail the test on a write.
		svc, repo := newTestServiceWith(t, authorizer)
		expectAllowed(repo, decider, actionCreateDistribution)
		decider.EXPECT().Can(actionUpdateDistribution, storedResource).Return(false, nil)

		_, err := svc.CreateDistribution(t.Context(), actor, stored.ID, distributionInput)

		assert.ErrorIs(t, err, authz.ErrDenied)
	})
	t.Run("without one", func(t *testing.T) {
		t.Parallel()
		authorizer, decider := newDeciding(t)
		// The mock fails the test on another decision.
		svc, m := newTestServiceWithMocks(t, authorizer)
		expectAllowed(m.repo, decider, actionCreateDistribution)
		m.repo.EXPECT().InsertDistribution(inTx, mock.Anything).Return(storedDistribution, nil)
		m.indexer.EXPECT().Rebuild(inTx, stored.ID, []string{"bookworm"}).Return(nil)

		_, err := svc.CreateDistribution(t.Context(), actor, stored.ID, DistributionInput{Name: "bookworm"})

		assert.NoError(t, err)
	})
}

func TestRepositoryService_ListDistributions(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	// The distributions aren't checked one by one: reading the distributions covers them all.
	expectAllowed(repo, decider, actionReadDistributions)
	// The repository is asked for one more record than the page holds.
	repo.EXPECT().ListDistributions(mock.Anything, stored.ID, 10, 3).
		Return([]repository.DistributionRecord{storedDistribution, storedDistribution}, nil)

	got, err := svc.ListDistributions(t.Context(), actor, stored.ID, 10, 2)
	require.NoError(t, err)

	assert.Equal(t, pagination.Page[Distribution]{Items: []Distribution{distribution, distribution}}, got)
}

func TestRepositoryService_ListDistributions_HasMore(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	repo.EXPECT().ListDistributions(mock.Anything, stored.ID, 10, 3).
		Return([]repository.DistributionRecord{storedDistribution, storedDistribution, storedDistribution}, nil)

	got, err := svc.ListDistributions(t.Context(), actor, stored.ID, 10, 2)
	require.NoError(t, err)

	assert.Equal(t,
		pagination.Page[Distribution]{Items: []Distribution{distribution, distribution}, HasMore: true}, got)
}

func TestRepositoryService_ListDistributions_Empty(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	repo.EXPECT().ListDistributions(mock.Anything, stored.ID, 0, 6).Return(nil, nil)

	got, err := svc.ListDistributions(t.Context(), actor, stored.ID, 0, 5)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

func TestRepositoryService_GetDistribution(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	// Reading the distributions covers each of them.
	expectAllowed(repo, decider, actionReadDistributions)
	repo.EXPECT().GetDistribution(mock.Anything, stored.ID, "bookworm").Return(storedDistribution, nil)

	got, err := svc.GetDistribution(t.Context(), actor, stored.ID, "bookworm")
	require.NoError(t, err)

	assert.Equal(t, distribution, got)
}

// TestRepositoryService_CreateDistribution_RebuildFails checks that a distribution whose index can't be built,
// such as for an expired key, isn't created, and that the error names the key.
func TestRepositoryService_CreateDistribution_RebuildFails(t *testing.T) {
	t.Parallel()
	svc, m := newTestServiceWithMocks(t, authz.AllowAll())
	m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	m.repo.EXPECT().InsertDistribution(inTx, mock.Anything).Return(storedDistribution, nil)
	m.indexer.EXPECT().Rebuild(inTx, stored.ID, []string{"bookworm"}).
		Return(&SigningKeyExpiredError{SigningKeyID: *stored.SigningKeyID})

	_, err := svc.CreateDistribution(t.Context(), actor, stored.ID, distributionInput)

	expired, ok := errors.AsType[*SigningKeyExpiredError](err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, *stored.SigningKeyID, expired.SigningKeyID)
	assert.ErrorIs(t, err, ErrSigningKeyExpired)
}

// TestRepositoryService_ChangesSigningKey checks that a write that changes the repository's signing key rebuilds
// the index of every distribution in its transaction, so that they're signed with the new key, and that one whose
// rebuild fails fails.
func TestRepositoryService_ChangesSigningKey(t *testing.T) {
	t.Parallel()
	writes := map[string]func(svc *repositoryService, m testMocks, changed bool) error{
		"replace": func(svc *repositoryService, m testMocks, changed bool) error {
			m.repo.EXPECT().Update(inTx, mock.Anything).Return(stored, changed, nil)
			_, err := svc.Replace(t.Context(), actor, stored.ID, RepositoryReplacement{SigningKeyID: &otherKeyID})
			return err
		},
		"patch": func(svc *repositoryService, m testMocks, changed bool) error {
			m.repo.EXPECT().Patch(inTx, mock.Anything).Return(stored, changed, nil)
			_, err := svc.Patch(t.Context(), actor, stored.ID, RepositoryPatch{SigningKeyID: new(&otherKeyID)})
			return err
		},
	}
	tests := []struct {
		name     string
		changed  bool
		buildErr error
	}{
		{name: "changed", changed: true},
		// Another write linked the key in the meantime: the repository tells.
		{name: "unchanged"},
		{name: "rebuild fails", changed: true, buildErr: &SigningKeyExpiredError{SigningKeyID: otherKeyID}},
	}
	for method, write := range writes {
		for _, tt := range tests {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				// The mocks fail the test on a rebuild that they don't expect.
				svc, m := newTestServiceWithMocks(t, authz.AllowAll())
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.keys.EXPECT().CheckUse(mock.Anything, actor, otherKeyID).Return(nil)
				if tt.changed {
					m.indexer.EXPECT().RebuildAll(inTx, stored.ID).Return(tt.buildErr)
				}

				err := write(svc, m, tt.changed)

				if tt.buildErr != nil {
					require.ErrorIs(t, err, ErrSigningKeyExpired)
					return
				}
				require.NoError(t, err)
			})
		}
	}
}

// TestRepositoryService_PatchDistribution checks that a patch needs reading the distributions and its own action, and
// touches no index: the mocks fail the test on any other call.
func TestRepositoryService_PatchDistribution(t *testing.T) {
	t.Parallel()
	for _, maxVersions := range []int{3, 0} {
		t.Run(strconv.Itoa(maxVersions), func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			expectAllowed(repo, decider, actionReadDistributions)
			decider.EXPECT().Can(actionUpdateDistribution, storedResource).Return(true, nil)
			repo.EXPECT().PatchDistribution(mock.Anything, repository.DistributionPatch{
				RepositoryID: stored.ID, Name: "bookworm", MaxVersions: &maxVersions, UpdatedBy: actor, UpdatedAt: now,
			}).Return(storedDistribution, nil)

			got, err := svc.PatchDistribution(
				t.Context(), actor, stored.ID, "bookworm", DistributionPatch{MaxVersions: &maxVersions})
			require.NoError(t, err)

			assert.Equal(t, distribution, got)
		})
	}
}

// TestRepositoryService_PatchDistribution_Empty checks that a patch that sets nothing returns the distribution
// without writing or logging anything.
func TestRepositoryService_PatchDistribution_Empty(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	expectAllowed(repo, decider, actionReadDistributions)
	decider.EXPECT().Can(actionUpdateDistribution, storedResource).Return(true, nil)
	repo.EXPECT().GetDistribution(mock.Anything, stored.ID, "bookworm").Return(storedDistribution, nil)

	got, err := svc.PatchDistribution(t.Context(), actor, stored.ID, "bookworm", DistributionPatch{})
	require.NoError(t, err)

	assert.Equal(t, distribution, got)
	assert.Empty(t, logs.String())
}

// TestRepositoryService_PatchDistribution_Hidden checks that a patch by an actor that may not read the distributions
// answers like one of a missing distribution, before anything else is decided, loaded or written.
func TestRepositoryService_PatchDistribution_Hidden(t *testing.T) {
	t.Parallel()
	for name, patch := range map[string]DistributionPatch{"limit": distributionPatch, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other call.
			svc, repo := newTestServiceWith(t, authorizer)
			expectReadable(repo, decider)
			decider.EXPECT().Can(actionReadDistributions, storedResource).Return(false, nil)

			_, err := svc.PatchDistribution(t.Context(), actor, stored.ID, "bookworm", patch)

			require.ErrorIs(t, err, ErrDistributionNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
	}
}

// TestRepositoryService_DeleteDistribution checks that the index is readied for the deletion, which locks it,
// before the distribution's record is deleted, in one transaction.
func TestRepositoryService_DeleteDistribution(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newTestServiceWithMocks(t, authorizer)
	expectAllowed(m.repo, decider, actionDeleteDistribution)
	removed := m.indexer.EXPECT().RemoveDistribution(inTx, stored.ID, "bookworm").Return(nil).Call
	m.repo.EXPECT().DeleteDistribution(inTx, stored.ID, "bookworm").Return(nil).NotBefore(removed)

	require.NoError(t, svc.DeleteDistribution(t.Context(), actor, stored.ID, "bookworm"))
}

// TestRepositoryService_DeleteDistribution_RemoveFails checks that a distribution whose index can't be readied
// for the deletion, such as a missing one, isn't deleted.
func TestRepositoryService_DeleteDistribution_RemoveFails(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test on a deletion.
	svc, m := newTestServiceWithMocks(t, authorizer)
	expectAllowed(m.repo, decider, actionDeleteDistribution)
	m.indexer.EXPECT().RemoveDistribution(inTx, stored.ID, "bookworm").Return(ErrDistributionNotFound)

	err := svc.DeleteDistribution(t.Context(), actor, stored.ID, "bookworm")

	assert.ErrorIs(t, err, ErrDistributionNotFound)
}

func TestRepositoryService_DistributionNames(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newBareTestService(t, authorizer)
	repo := m.repo
	expectAllowed(repo, decider, actionReadDistributions)
	repo.EXPECT().ListDistributionNames(mock.Anything, stored.ID).Return([]string{"bookworm", "trixie"}, nil)

	got, err := svc.DistributionNames(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, []string{"bookworm", "trixie"}, got)
}

// TestRepositoryService_DistributionNames_Hidden checks that an actor that may read the repository but not its
// distributions gets none, without an error, so that each one is reported like a missing one.
func TestRepositoryService_DistributionNames_Hidden(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The repository mock fails the test on loading the names.
	svc, m := newBareTestService(t, authorizer)
	repo := m.repo
	expectReadable(repo, decider)
	decider.EXPECT().Can(actionReadDistributions, storedResource).Return(false, nil)

	got, err := svc.DistributionNames(t.Context(), actor, stored.ID)
	require.NoError(t, err)

	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestRepositoryService_DistributionNames_Error(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, m := newBareTestService(t, authorizer)
	repo := m.repo
	expectAllowed(repo, decider, actionReadDistributions)
	repo.EXPECT().ListDistributionNames(mock.Anything, stored.ID).Return(nil, assert.AnError)

	_, err := svc.DistributionNames(t.Context(), actor, stored.ID)

	assert.ErrorIs(t, err, assert.AnError)
}

// calls returns a call of each method on stored that checks reading it first, by name.
func calls(t *testing.T) map[string]func(*repositoryService) error {
	t.Helper()

	return map[string]func(*repositoryService) error{
		"get": func(svc *repositoryService) error {
			_, err := svc.Get(t.Context(), actor, stored.ID)
			return err
		},
		"format": func(svc *repositoryService) error {
			_, err := svc.Format(t.Context(), actor, stored.ID)
			return err
		},
		"replace": func(svc *repositoryService) error {
			_, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
			return err
		},
		"patch": func(svc *repositoryService) error {
			_, err := svc.Patch(t.Context(), actor, stored.ID, patch)
			return err
		},
		"delete": func(svc *repositoryService) error {
			return svc.Delete(t.Context(), actor, stored.ID)
		},
		"create distribution": func(svc *repositoryService) error {
			_, err := svc.CreateDistribution(t.Context(), actor, stored.ID, distributionInput)
			return err
		},
		"list distributions": func(svc *repositoryService) error {
			_, err := svc.ListDistributions(t.Context(), actor, stored.ID, 0, 5)
			return err
		},
		"get distribution": func(svc *repositoryService) error {
			_, err := svc.GetDistribution(t.Context(), actor, stored.ID, "bookworm")
			return err
		},
		"patch distribution": func(svc *repositoryService) error {
			_, err := svc.PatchDistribution(t.Context(), actor, stored.ID, "bookworm", distributionPatch)
			return err
		},
		"empty patch distribution": func(svc *repositoryService) error {
			_, err := svc.PatchDistribution(t.Context(), actor, stored.ID, "bookworm", DistributionPatch{})
			return err
		},
		"delete distribution": func(svc *repositoryService) error {
			return svc.DeleteDistribution(t.Context(), actor, stored.ID, "bookworm")
		},
		"distribution names": func(svc *repositoryService) error {
			_, err := svc.DistributionNames(t.Context(), actor, stored.ID)
			return err
		},
	}
}

// TestRepositoryService_Hidden checks that every method on a repository that the actor may not read reports
// it like a missing repository, before anything else is checked: whether the actor may do the action would
// otherwise reveal that the repository exists.
func TestRepositoryService_Hidden(t *testing.T) {
	t.Parallel()
	for name, call := range calls(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision or on a write.
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(false, nil)

			err := call(svc)

			require.ErrorIs(t, err, ErrRepositoryNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
	}
}

// TestRepositoryService_ActionDenied checks that an action on a readable repository that the actor may not do
// is denied, without anything else being checked or written.
func TestRepositoryService_ActionDenied(t *testing.T) {
	t.Parallel()
	actions := map[string]authz.Action{
		"delete":                   actions.Delete(),
		"create distribution":      actionCreateDistribution,
		"list distributions":       actionReadDistributions,
		"get distribution":         actionReadDistributions,
		"patch distribution":       actionUpdateDistribution,
		"empty patch distribution": actionUpdateDistribution,
		"delete distribution":      actionDeleteDistribution,
	}
	for name, call := range calls(t) {
		action, ok := actions[name]
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision or on a write.
			svc, repo := newTestServiceWith(t, authorizer)
			expectReadable(repo, decider)
			if action.Name() == actionUpdateDistribution.Name() {
				// A patch checks that the actor may read the distributions first.
				decider.EXPECT().Can(actionReadDistributions, storedResource).Return(true, nil)
			}
			decider.EXPECT().Can(action, storedResource).Return(false, nil)

			err := call(svc)

			require.ErrorIs(t, err, authz.ErrDenied)
			assert.NotErrorIs(t, err, ErrRepositoryNotFound)
		})
	}
}

func TestRepositoryService_TranslatesRepositoryErrors(t *testing.T) {
	t.Parallel()
	type call func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error

	create := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repoErr)
		_, err := svc.Create(ctx, actor, input)
		return err
	}
	get := func(ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.Get(ctx, actor, stored.ID)
		return err
	}
	format := func(ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.Format(ctx, actor, stored.ID)
		return err
	}
	list := func(ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error) error {
		repo.EXPECT().ListAll(mock.Anything).Return(nil, repoErr)
		_, err := svc.List(ctx, actor, ListFilter{}, 0, 5)
		return err
	}
	replaceGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.Replace(ctx, actor, stored.ID, replacement)
		return err
	}
	replace := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().Update(mock.Anything, mock.Anything).Return(repository.Record{}, false, repoErr)
		_, err := svc.Replace(ctx, actor, stored.ID, replacement)
		return err
	}
	patchGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.Patch(ctx, actor, stored.ID, patch)
		return err
	}
	patchCall := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().Patch(mock.Anything, mock.Anything).Return(repository.Record{}, false, repoErr)
		_, err := svc.Patch(ctx, actor, stored.ID, patch)
		return err
	}
	delGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		return svc.Delete(ctx, actor, stored.ID)
	}
	delLock := func(ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().Lock(mock.Anything, stored.ID).Return(repoErr)
		return svc.Delete(ctx, actor, stored.ID)
	}
	del := func(ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().Lock(mock.Anything, stored.ID).Return(nil)
		repo.EXPECT().Delete(mock.Anything, stored.ID).Return(repoErr)
		return svc.Delete(ctx, actor, stored.ID)
	}

	createDistributionGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.CreateDistribution(ctx, actor, stored.ID, distributionInput)
		return err
	}
	createDistribution := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().InsertDistribution(mock.Anything, mock.Anything).
			Return(repository.DistributionRecord{}, repoErr)
		_, err := svc.CreateDistribution(ctx, actor, stored.ID, distributionInput)
		return err
	}
	listDistributionsGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.ListDistributions(ctx, actor, stored.ID, 0, 5)
		return err
	}
	listDistributions := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().ListDistributions(mock.Anything, stored.ID, 0, 6).Return(nil, repoErr)
		_, err := svc.ListDistributions(ctx, actor, stored.ID, 0, 5)
		return err
	}
	getDistributionGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.GetDistribution(ctx, actor, stored.ID, "bookworm")
		return err
	}
	getDistribution := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().GetDistribution(mock.Anything, stored.ID, "bookworm").
			Return(repository.DistributionRecord{}, repoErr)
		_, err := svc.GetDistribution(ctx, actor, stored.ID, "bookworm")
		return err
	}
	patchDistributionGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.PatchDistribution(ctx, actor, stored.ID, "bookworm", distributionPatch)
		return err
	}
	patchDistribution := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().PatchDistribution(mock.Anything, mock.Anything).
			Return(repository.DistributionRecord{}, repoErr)
		_, err := svc.PatchDistribution(ctx, actor, stored.ID, "bookworm", distributionPatch)
		return err
	}
	emptyPatchDistribution := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().GetDistribution(mock.Anything, stored.ID, "bookworm").
			Return(repository.DistributionRecord{}, repoErr)
		_, err := svc.PatchDistribution(ctx, actor, stored.ID, "bookworm", DistributionPatch{})
		return err
	}
	deleteDistributionGet := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(repository.Record{}, repoErr)
		return svc.DeleteDistribution(ctx, actor, stored.ID, "bookworm")
	}
	deleteDistribution := func(
		ctx context.Context, svc *repositoryService, repo *mocks.MockRepository, repoErr error,
	) error {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().DeleteDistribution(mock.Anything, stored.ID, "bookworm").Return(repoErr)
		return svc.DeleteDistribution(ctx, actor, stored.ID, "bookworm")
	}

	tests := []struct {
		name    string
		call    call
		repoErr error
		wantErr error
	}{
		{
			name: "create name taken", call: create,
			repoErr: repository.ErrDuplicateName, wantErr: ErrRepositoryNameTaken,
		},
		// The transports validate the format, so an invalid one is a bug, answered like an unexpected error.
		{
			name: "create invalid format", call: create,
			repoErr: repository.ErrInvalidFormat, wantErr: repository.ErrInvalidFormat,
		},
		{name: "create unexpected", call: create, repoErr: errDB, wantErr: errDB},
		{name: "get not found", call: get, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "get unexpected", call: get, repoErr: errDB, wantErr: errDB},
		{name: "format not found", call: format, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "format unexpected", call: format, repoErr: errDB, wantErr: errDB},
		{name: "list unexpected", call: list, repoErr: errDB, wantErr: errDB},
		{
			name: "replace get not found", call: replaceGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "replace get unexpected", call: replaceGet, repoErr: errDB, wantErr: errDB},
		{name: "replace not found", call: replace, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "replace unexpected", call: replace, repoErr: errDB, wantErr: errDB},
		{
			name: "patch get not found", call: patchGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "patch get unexpected", call: patchGet, repoErr: errDB, wantErr: errDB},
		{name: "patch not found", call: patchCall, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "patch unexpected", call: patchCall, repoErr: errDB, wantErr: errDB},
		{name: "delete get not found", call: delGet, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "delete get unexpected", call: delGet, repoErr: errDB, wantErr: errDB},
		// Deleted after it was read.
		{name: "delete lock not found", call: delLock, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "delete lock unexpected", call: delLock, repoErr: errDB, wantErr: errDB},
		{name: "delete not found", call: del, repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound},
		{name: "delete unexpected", call: del, repoErr: errDB, wantErr: errDB},
		{
			name: "create distribution get not found", call: createDistributionGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "create distribution get unexpected", call: createDistributionGet, repoErr: errDB, wantErr: errDB},
		{
			name: "create distribution name taken", call: createDistribution,
			repoErr: repository.ErrDuplicateDistributionName, wantErr: ErrDistributionNameTaken,
		},
		// The repository was deleted after it was read.
		{
			name: "create distribution repository not found", call: createDistribution,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "create distribution unexpected", call: createDistribution, repoErr: errDB, wantErr: errDB},
		{
			name: "list distributions get not found", call: listDistributionsGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "list distributions get unexpected", call: listDistributionsGet, repoErr: errDB, wantErr: errDB},
		{name: "list distributions unexpected", call: listDistributions, repoErr: errDB, wantErr: errDB},
		{
			name: "get distribution get not found", call: getDistributionGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "get distribution get unexpected", call: getDistributionGet, repoErr: errDB, wantErr: errDB},
		{
			name: "get distribution not found", call: getDistribution,
			repoErr: repository.ErrDistributionNotFound, wantErr: ErrDistributionNotFound,
		},
		{name: "get distribution unexpected", call: getDistribution, repoErr: errDB, wantErr: errDB},
		{
			name: "patch distribution get not found", call: patchDistributionGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "patch distribution get unexpected", call: patchDistributionGet, repoErr: errDB, wantErr: errDB},
		{
			name: "patch distribution not found", call: patchDistribution,
			repoErr: repository.ErrDistributionNotFound, wantErr: ErrDistributionNotFound,
		},
		{name: "patch distribution unexpected", call: patchDistribution, repoErr: errDB, wantErr: errDB},
		{
			name: "empty patch distribution not found", call: emptyPatchDistribution,
			repoErr: repository.ErrDistributionNotFound, wantErr: ErrDistributionNotFound,
		},
		{name: "empty patch distribution unexpected", call: emptyPatchDistribution, repoErr: errDB, wantErr: errDB},
		{
			name: "delete distribution get not found", call: deleteDistributionGet,
			repoErr: repository.ErrNotFound, wantErr: ErrRepositoryNotFound,
		},
		{name: "delete distribution get unexpected", call: deleteDistributionGet, repoErr: errDB, wantErr: errDB},
		{
			name: "delete distribution not found", call: deleteDistribution,
			repoErr: repository.ErrDistributionNotFound, wantErr: ErrDistributionNotFound,
		},
		{name: "delete distribution unexpected", call: deleteDistribution, repoErr: errDB, wantErr: errDB},
		// The signing key was deleted after it was checked.
		{
			name: "create signing key not found", call: create,
			repoErr: repository.ErrSigningKeyNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{
			name: "replace signing key not found", call: replace,
			repoErr: repository.ErrSigningKeyNotFound, wantErr: ErrSigningKeyNotFound,
		},
		{
			name: "patch signing key not found", call: patchCall,
			repoErr: repository.ErrSigningKeyNotFound, wantErr: ErrSigningKeyNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, m := newTestServiceWithMocks(t, authz.AllowAll())
			m.indexer.EXPECT().LockAll(inTx, stored.ID).Return(nil).Maybe()
			m.indexer.EXPECT().RemoveDistribution(inTx, stored.ID, "bookworm").Return(nil).Maybe()
			// The repository wraps its errors with context.
			err := tt.call(t.Context(), svc, m.repo, fmt.Errorf("query: %w", tt.repoErr))

			servicetest.AssertTranslated(t, err, tt.wantErr, tt.repoErr)
		})
	}
}

// TestRepositoryService_AuthorizationFails checks that failing to decide is an error and never an answer: not
// access, and not a missing repository, which would hide a broken policy from the logs.
func TestRepositoryService_AuthorizationFails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")

	all := calls(t)
	all["create"] = func(svc *repositoryService) error {
		_, err := svc.Create(t.Context(), actor, input)
		return err
	}
	all["list"] = func(svc *repositoryService) error {
		_, err := svc.List(t.Context(), actor, ListFilter{}, 0, 5)
		return err
	}
	all["list by name"] = func(svc *repositoryService) error {
		_, err := svc.List(t.Context(), actor, ListFilter{Name: new("public")}, 0, 5)
		return err
	}
	assertFailed := func(t *testing.T, err error) {
		t.Helper()
		require.ErrorIs(t, err, errDecision)
		require.NotErrorIs(t, err, ErrRepositoryNotFound)
		assert.NotErrorIs(t, err, authz.ErrDenied)
	}

	for name, call := range all {
		t.Run(name+" no decider", func(t *testing.T) {
			t.Parallel()
			authorizer := authzmocks.NewMockAuthorizer(t)
			authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
			// The mock fails the test if the repository is called.
			svc, _ := newTestServiceWith(t, authorizer)

			assertFailed(t, call(svc))
		})
		t.Run(name+" no decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(false, errDecision)
			// The mock fails the test if the repository writes anything.
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()
			repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil).Maybe()

			assertFailed(t, call(svc))
		})
	}

	// The decisions after the actor was allowed to read the repository.
	for name, call := range calls(t) {
		// Format decides nothing after the read, and get only the field reads, below.
		if name == "get" || name == "format" {
			continue
		}
		t.Run(name+" no action decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc, repo := newTestServiceWith(t, authorizer)
			expectReadable(repo, decider)
			decider.EXPECT().Can(mock.Anything, storedResource).Return(false, errDecision)

			assertFailed(t, call(svc))
		})
	}

	// The decision on the name of the name filter, after the actor was allowed to read the repository.
	t.Run("list by name no name decision", func(t *testing.T) {
		t.Parallel()
		authorizer, decider := newDeciding(t)
		svc, repo := newTestServiceWith(t, authorizer)
		repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil)
		decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
		decider.EXPECT().Can(readName, storedResource).Return(false, errDecision)

		assertFailed(t, all["list by name"](svc))
	})

	// The field read decisions, after every other decision allowed the request. They come before any write,
	// so that a failed one can't fail a request whose write succeeded.
	for _, name := range []string{"create", "get", "list", "replace", "patch"} {
		t.Run(name+" no field decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.MatchedBy(isReadField), mock.Anything).Return(false, errDecision)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
			// The mock fails the test if the repository writes anything.
			svc, repo := newTestServiceWith(t, authorizer)
			repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()
			repo.EXPECT().ListAll(mock.Anything).Return([]repository.Record{stored}, nil).Maybe()

			assertFailed(t, all[name](svc))
		})
	}
}

// TestRepositoryService_ReadableIDs checks that only the IDs of the repositories that the actor may read are
// returned, in the order of the repositories, without deciding on any field.
func TestRepositoryService_ReadableIDs(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc, repo := newTestServiceWith(t, authorizer)
	repo.EXPECT().ListAll(mock.Anything).Return(newRecords(4, 1, 2), nil)
	// The mock decider fails the test on any other decision.
	decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
		func(_ authz.Action, resource authz.Resource) (bool, error) { return resource.ID[15]%2 == 0, nil },
	).Times(3)

	got, err := svc.ReadableIDs(t.Context(), actor)
	require.NoError(t, err)

	assert.Equal(t, []uuid.UUID{{15: 4}, {15: 2}}, got)
}

func TestRepositoryService_ReadableIDs_Fails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")

	t.Run("no decider", func(t *testing.T) {
		t.Parallel()
		authorizer := authzmocks.NewMockAuthorizer(t)
		authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
		svc, _ := newTestServiceWith(t, authorizer)

		_, err := svc.ReadableIDs(t.Context(), actor)

		assert.ErrorIs(t, err, errDecision)
	})
	t.Run("no decision", func(t *testing.T) {
		t.Parallel()
		authorizer, decider := newDeciding(t)
		svc, repo := newTestServiceWith(t, authorizer)
		repo.EXPECT().ListAll(mock.Anything).Return(newRecords(1), nil)
		decider.EXPECT().Can(actions.Read(), mock.Anything).Return(false, errDecision)

		_, err := svc.ReadableIDs(t.Context(), actor)

		assert.ErrorIs(t, err, errDecision)
	})
}

// TestRepositoryService_VersionLimits checks that the limits are answered without asking the authorizer, whose
// queries would need a second connection inside the caller's transaction.
func TestRepositoryService_VersionLimits(t *testing.T) {
	t.Parallel()
	names := []string{"stable", "testing"}
	limits := map[string]int{"stable": 3}
	// The mock fails the test if it's asked for a decider.
	svc, m := newBareTestService(t, authzmocks.NewMockAuthorizer(t))
	m.repo.EXPECT().ListVersionLimits(mock.Anything, stored.ID, names).Return(limits, nil).Once()

	got, err := svc.VersionLimits(t.Context(), stored.ID, names)
	require.NoError(t, err)
	assert.Equal(t, limits, got)

	m.repo.EXPECT().ListVersionLimits(mock.Anything, stored.ID, names).Return(nil, errDB).Once()
	_, err = svc.VersionLimits(t.Context(), stored.ID, names)
	assert.ErrorIs(t, err, errDB)
}
