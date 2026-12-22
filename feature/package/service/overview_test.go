package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	"pkgsilo/feature/package/repository"
	repositoryservice "pkgsilo/feature/repository/service"
	"pkgsilo/test/servicetest"
)

var otherRepositoryID = uuid.MustParse("5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f")

// overviewRecord returns the overview record of an unpublished package of 100 bytes in the repository, whose ID ends
// in lastByte, uploaded lastByte minutes before now.
func overviewRecord(repositoryID uuid.UUID, lastByte byte) repository.OverviewRecord {
	return repository.OverviewRecord{
		ID: uuid.UUID{15: lastByte}, RepositoryID: repositoryID, Name: "hello", Version: "1.0", Architecture: "amd64",
		Size: 100, CreatedBy: stored.CreatedBy, CreatedAt: now.Add(-time.Duration(lastByte) * time.Minute),
	}
}

// expectOverview makes the repositories with the IDs the readable ones, and recs the packages of all repositories.
func (s *testService) expectOverview(repositoryIDs []uuid.UUID, recs ...repository.OverviewRecord) {
	s.repositories.EXPECT().ReadableIDs(mock.Anything, actor).Return(repositoryIDs, nil)
	s.repo.EXPECT().ListOverview(mock.Anything).Return(recs, nil)
}

// denying returns an authorizer that denies the actions with the names on the packages whose IDs end in the bytes,
// and allows everything else.
func denying(t *testing.T, denied map[string][]byte) *authzmocks.MockAuthorizer {
	t.Helper()
	authorizer, decider := newDeciding(t)
	decider.EXPECT().Can(mock.Anything, mock.Anything).RunAndReturn(
		func(action authz.Action, resource authz.Resource) (bool, error) {
			return !slices.Contains(denied[action.Name()], resource.ID[15]), nil
		}).Maybe()

	return authorizer
}

func TestPackageService_Overview(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	published := overviewRecord(repositoryID, 2)
	published.Published = true
	published.Size = 11
	// The other repository has no packages, and comes first, as the repositories list it.
	svc.expectOverview([]uuid.UUID{otherRepositoryID, repositoryID}, published, overviewRecord(repositoryID, 1))

	got, err := svc.Overview(t.Context(), actor)
	require.NoError(t, err)

	latest := func(lastByte byte) LatestPackage {
		return LatestPackage{
			ID: uuid.UUID{15: lastByte}, RepositoryID: repositoryID, Name: authz.Visible("hello"),
			Version: authz.Visible("1.0"), Architecture: authz.Visible("amd64"),
			CreatedBy: authz.Visible(stored.CreatedBy), CreatedAt: now.Add(-time.Duration(lastByte) * time.Minute),
		}
	}
	assert.Equal(t, Overview{
		Repositories: []RepositoryOverview{
			{RepositoryID: otherRepositoryID, Size: authz.Visible(int64(0)), Unpublished: authz.Visible(0)},
			{RepositoryID: repositoryID, Packages: 2, Size: authz.Visible(int64(111)), Unpublished: authz.Visible(1)},
		},
		Uploads: []UploadDay{{Date: time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC), Packages: 2}},
		Latest:  []LatestPackage{latest(1), latest(2)},
	}, got)
}

// TestPackageService_Overview_HiddenRepository checks that the packages of a repository that the actor may not read
// count nowhere, without a decision on them.
func TestPackageService_Overview_HiddenRepository(t *testing.T) {
	t.Parallel()
	authorizer := authzmocks.NewMockAuthorizer(t)
	// The mock decider fails the test on any decision.
	authorizer.EXPECT().For(mock.Anything, actor).Return(authzmocks.NewMockDecider(t), nil)
	svc := newTestServiceWith(t, authorizer)
	svc.expectOverview(nil, overviewRecord(repositoryID, 1))

	got, err := svc.Overview(t.Context(), actor)
	require.NoError(t, err)

	assert.Empty(t, got.Repositories)
	assert.Empty(t, got.Uploads)
	assert.Empty(t, got.Latest)
}

// TestPackageService_Overview_Hidden checks what's left of a repository's three packages of 100 bytes, none of them
// published, when the actor may not read some of them, or some of their fields.
func TestPackageService_Overview_Hidden(t *testing.T) {
	t.Parallel()
	all := []byte{1, 2, 3}
	hidden := RepositoryOverview{RepositoryID: repositoryID}
	overview := func(packages int, size authz.Field[int64], unpublished authz.Field[int]) RepositoryOverview {
		return RepositoryOverview{RepositoryID: repositoryID, Packages: packages, Size: size, Unpublished: unpublished}
	}
	tests := []struct {
		name   string
		denied map[string][]byte
		want   RepositoryOverview
		// wantDated are the last bytes of the IDs of the latest packages, which are those counted in the uploads.
		wantDated []byte
	}{
		{
			name: "one package", denied: map[string][]byte{"package:read": {2}},
			want: overview(2, authz.Visible(int64(200)), authz.Visible(2)), wantDated: []byte{1, 3},
		},
		{
			name: "every package", denied: map[string][]byte{"package:read": all},
			want: overview(0, authz.Visible(int64(0)), authz.Visible(0)), wantDated: []byte{},
		},
		{
			name: "some sizes", denied: map[string][]byte{"package:read:size": {1, 3}},
			want: overview(3, authz.Visible(int64(100)), authz.Visible(3)), wantDated: all,
		},
		{
			name: "every size", denied: map[string][]byte{"package:read:size": all},
			want: overview(3, hidden.Size, authz.Visible(3)), wantDated: all,
		},
		{
			name: "some distributions", denied: map[string][]byte{"package:read:distributions": {1}},
			want: overview(3, authz.Visible(int64(300)), authz.Visible(2)), wantDated: all,
		},
		{
			name: "every distributions", denied: map[string][]byte{"package:read:distributions": all},
			want: overview(3, authz.Visible(int64(300)), hidden.Unpublished), wantDated: all,
		},
		{
			name: "some upload times", denied: map[string][]byte{"package:read:createdAt": {1}},
			want: overview(3, authz.Visible(int64(300)), authz.Visible(3)), wantDated: []byte{2, 3},
		},
		{
			name: "every upload time", denied: map[string][]byte{"package:read:createdAt": all},
			want: overview(3, authz.Visible(int64(300)), authz.Visible(3)), wantDated: []byte{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := newTestServiceWith(t, denying(t, tt.denied))
			svc.expectOverview([]uuid.UUID{repositoryID}, overviewRecord(repositoryID, 3),
				overviewRecord(repositoryID, 1), overviewRecord(repositoryID, 2))

			got, err := svc.Overview(t.Context(), actor)
			require.NoError(t, err)

			assert.Equal(t, []RepositoryOverview{tt.want}, got.Repositories)
			assert.Equal(t, tt.wantDated, latestBytes(got.Latest))
			uploads := 0
			for _, day := range got.Uploads {
				uploads += day.Packages
			}
			assert.Equal(t, len(tt.wantDated), uploads)
		})
	}
}

// TestPackageService_Overview_HiddenDistributionsOfUnpublished checks that a number stays visible as 0 when the only
// packages that it may count are published.
func TestPackageService_Overview_HiddenDistributionsOfUnpublished(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, denying(t, map[string][]byte{"package:read:distributions": {1}}))
	published := overviewRecord(repositoryID, 2)
	published.Published = true
	svc.expectOverview([]uuid.UUID{repositoryID}, overviewRecord(repositoryID, 1), published)

	got, err := svc.Overview(t.Context(), actor)
	require.NoError(t, err)

	assert.Equal(t, authz.Visible(0), got.Repositories[0].Unpublished)
}

// TestPackageService_Overview_LatestFields checks that the fields of a latest package that the actor may not read are
// hidden.
func TestPackageService_Overview_LatestFields(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, denying(t, map[string][]byte{
		"package:read:name": {1}, "package:read:version": {1}, "package:read:architecture": {1},
		"package:read:createdBy": {1},
	}))
	rec := overviewRecord(repositoryID, 1)
	svc.expectOverview([]uuid.UUID{repositoryID}, rec)

	got, err := svc.Overview(t.Context(), actor)
	require.NoError(t, err)

	assert.Equal(t, []LatestPackage{{ID: rec.ID, RepositoryID: repositoryID, CreatedAt: rec.CreatedAt}}, got.Latest)
}

// TestPackageService_Overview_LatestLimit checks that only the 10 newest packages of all repositories are listed,
// those uploaded at the same time by their ID.
func TestPackageService_Overview_LatestLimit(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	var recs []repository.OverviewRecord
	for lastByte := byte(12); lastByte > 0; lastByte-- {
		id := repositoryID
		if lastByte%2 == 0 {
			id = otherRepositoryID
		}
		recs = append(recs, overviewRecord(id, lastByte))
	}
	// 1 and 2 at the same time.
	recs[11].CreatedAt = recs[10].CreatedAt
	svc.expectOverview([]uuid.UUID{repositoryID, otherRepositoryID}, recs...)

	got, err := svc.Overview(t.Context(), actor)
	require.NoError(t, err)

	assert.Equal(t, []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, latestBytes(got.Latest))
}

// TestPackageService_Overview_Uploads checks which uploads count, and for which UTC day, on 2026-12-06 in UTC: those
// from 2026-01-01 until today.
func TestPackageService_Overview_Uploads(t *testing.T) {
	t.Parallel()
	berlin := time.FixedZone("CET", 60*60)
	uploads := []time.Time{
		time.Date(2025, time.December, 31, 23, 59, 59, 0, time.UTC), // The day before the first.
		time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),      // The first day.
		time.Date(2026, time.December, 6, 0, 30, 0, 0, berlin),      // The day before today in UTC.
		time.Date(2026, time.December, 5, 23, 59, 59, 0, time.UTC),
		time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC), // Today.
		time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC), // After today, as from a clock that's ahead.
	}
	recs := make([]repository.OverviewRecord, len(uploads))
	for i, createdAt := range uploads {
		recs[i] = overviewRecord(repositoryID, byte(i+1))
		recs[i].CreatedAt = createdAt
	}
	svc := newTestServiceWith(t, authz.AllowAll())
	// 2026-12-06 in UTC, though the clock's zone is already on the next day.
	svc.now = func() time.Time { return time.Date(2026, time.December, 7, 0, 30, 0, 0, berlin) }
	svc.expectOverview([]uuid.UUID{repositoryID}, recs...)

	got, err := svc.Overview(t.Context(), actor)
	require.NoError(t, err)

	assert.Equal(t, []UploadDay{
		{Date: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC), Packages: 1},
		{Date: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC), Packages: 2},
		{Date: time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC), Packages: 1},
	}, got.Uploads)
}

// TestPackageService_Overview_Fails checks that an unexpected error of anything that the overview needs fails it.
func TestPackageService_Overview_Fails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")

	t.Run("no decider", func(t *testing.T) {
		t.Parallel()
		authorizer := authzmocks.NewMockAuthorizer(t)
		authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
		svc := newTestServiceWith(t, authorizer)

		_, err := svc.Overview(t.Context(), actor)

		assert.ErrorIs(t, err, errDecision)
	})
	t.Run("repositories", func(t *testing.T) {
		t.Parallel()
		svc := newTestServiceWith(t, authz.AllowAll())
		svc.repositories.EXPECT().ReadableIDs(mock.Anything, actor).Return(nil, repositoryservice.ErrRepositoryNotFound)

		_, err := svc.Overview(t.Context(), actor)

		servicetest.AssertTranslated(t, err, ErrRepositoryNotFound, repositoryservice.ErrRepositoryNotFound)
	})
	t.Run("packages", func(t *testing.T) {
		t.Parallel()
		svc := newTestServiceWith(t, authz.AllowAll())
		svc.repositories.EXPECT().ReadableIDs(mock.Anything, actor).Return([]uuid.UUID{repositoryID}, nil)
		svc.repo.EXPECT().ListOverview(mock.Anything).Return(nil, errDB)

		_, err := svc.Overview(t.Context(), actor)

		assert.ErrorIs(t, err, errDB)
	})
	for _, action := range []string{"package:read", "package:read:size", "package:read:name"} {
		t.Run("no decision of "+action, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.Anything, mock.Anything).RunAndReturn(
				func(a authz.Action, _ authz.Resource) (bool, error) {
					if a.Name() == action {
						return false, errDecision
					}
					return true, nil
				})
			svc := newTestServiceWith(t, authorizer)
			svc.expectOverview([]uuid.UUID{repositoryID}, overviewRecord(repositoryID, 1))

			_, err := svc.Overview(t.Context(), actor)

			assert.ErrorIs(t, err, errDecision)
		})
	}
	t.Run("canceled between the fields of two packages", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		authorizer, decider := newDeciding(t)
		decider.EXPECT().Can(actions.Read(), mock.Anything).Return(true, nil)
		decider.EXPECT().Can(mock.Anything, mock.Anything).RunAndReturn(
			func(authz.Action, authz.Resource) (bool, error) {
				cancel()
				return true, nil
			}).Times(3)
		svc := newTestServiceWith(t, authorizer)
		svc.expectOverview([]uuid.UUID{repositoryID}, overviewRecord(repositoryID, 1), overviewRecord(repositoryID, 2))

		_, err := svc.Overview(ctx, actor)

		assert.ErrorIs(t, err, context.Canceled)
	})
}

// latestBytes returns the last bytes of the IDs of the packages, in order.
func latestBytes(packages []LatestPackage) []byte {
	last := make([]byte, len(packages))
	for i, p := range packages {
		last[i] = p.ID[15]
	}

	return last
}
