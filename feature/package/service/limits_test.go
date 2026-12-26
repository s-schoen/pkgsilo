package service

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	"pkgsilo/core/packagefile"
	"pkgsilo/feature/package/repository"
	"pkgsilo/test/packagetest"
)

// published returns the records of newRecords, each published in the distributions.
func published(distributions []string, specs ...string) []repository.Record {
	recs := newRecords(specs...)
	for i := range recs {
		recs[i].Distributions = distributions
	}

	return recs
}

// limitLine returns the line that the service logs for a package that a limit removed when actor published.
func limitLine(msg string, rec repository.Record, key string, value any) map[string]any {
	line := logLine(msg, rec, key, value)
	line["reason"] = "max_versions"

	return line
}

// expectPublish makes the service allow everything, and the repository publish rec into the distribution.
func (s *testService) expectPublish(rec repository.Record, distribution string) *mock.Call {
	s.expectFormat(packagefile.FormatDeb)
	s.repo.EXPECT().Get(mock.Anything, repositoryID, rec.ID).Return(rec, nil)
	s.expectDistributions(distributions...)

	return s.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
		RepositoryID: repositoryID, Distribution: distribution, Publish: []uuid.UUID{rec.ID}, Unpublish: []uuid.UUID{},
		Attribution: attribution,
	}).Return(repository.ChangedPublications{Published: []uuid.UUID{rec.ID}}, nil).Call
}

// TestPackageService_Publish_Limit checks that publishing into a distribution with a limit locks every index first,
// takes the versions past the limit out of the distribution, deletes the one that no other distribution holds, and
// rebuilds the index once, and that the file goes only after the commit.
func TestPackageService_Publish_Limit(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.limits = map[string]int{"stable": 1}
	// 2.0 is the new one. Another architecture counts on its own.
	recs := published([]string{"stable"}, "hello 1.9 amd64", "hello 2.0 amd64", "hello 1.10 amd64", "hello 1.0 arm64")
	last, added, promoted := recs[0], recs[1], recs[2]
	recs[2].Distributions = []string{"stable", "testing"}
	promoted.Distributions = recs[2].Distributions
	publish := svc.expectPublish(added, "stable")
	mock.InOrder(
		svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil).Once(),
		svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil).Once(),
		publish,
		svc.repo.EXPECT().ListPublished(inTx, repositoryID, []string{"stable"}, []string{"hello"}).
			Return(recs, nil).Once(),
		svc.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
			RepositoryID: repositoryID, Distribution: "stable", Unpublish: []uuid.UUID{promoted.ID, last.ID},
		}).Return(repository.ChangedPublications{Unpublished: []uuid.UUID{promoted.ID, last.ID}}, nil).Once(),
		// Whether another distribution holds one is the repository's to decide.
		svc.repo.EXPECT().DeleteUnpublished(inTx, repositoryID, []uuid.UUID{promoted.ID, last.ID}).
			Return([]uuid.UUID{last.ID}, nil).Once(),
		svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(nil).Once(),
	)

	require.NoError(t, svc.Publish(t.Context(), actor, repositoryID, added.ID, "stable"))

	assert.Equal(t, []map[string]any{
		logLine("published package", added, "distribution", "stable"),
		limitLine("unpublished package", promoted, "distribution", "stable"),
		limitLine("unpublished package", last, "distribution", "stable"),
		limitLine("deleted package", last, "distributions", []any{"stable"}),
	}, svc.logged())
	// The mock fails the test on a file deleted before.
	svc.files.EXPECT().Delete(mock.Anything, repositoryID, last.ID).Return(nil).Once()
	svc.commit()
}

// TestPackageService_Publish_LimitAlready checks that publishing what the distribution holds already cleans up
// nothing, even if it holds more versions than its limit.
func TestPackageService_Publish_LimitAlready(t *testing.T) {
	t.Parallel()
	// The mocks fail the test on another read, a write or a rebuild.
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.limits = map[string]int{"testing": 1}
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
	svc.expectDistributions(distributions...)
	svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil)
	svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"testing"}).Return(nil)
	svc.repo.EXPECT().ChangePublications(inTx, mock.Anything).Return(repository.ChangedPublications{}, nil).Once()

	require.NoError(t, svc.Publish(t.Context(), actor, repositoryID, stored.ID, "testing"))
	assert.Empty(t, svc.logged())
}

// TestPackageService_Publish_LimitChanged checks that a limit that changes while a publish waits for the locks applies
// as it is once it has them: one that was turned off or raised cleans up nothing.
func TestPackageService_Publish_LimitChanged(t *testing.T) {
	t.Parallel()
	for name, limits := range map[string]map[string]int{"turned off": {}, "raised": {"stable": 2}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recs := published([]string{"stable"}, "hello 1.0 amd64", "hello 2.0 amd64")
			added := recs[1]
			// The mocks fail the test on unpublishing or deleting anything.
			svc := newTestServiceWith(t, authz.AllowAll())
			svc.limits = map[string]int{"stable": 1}
			svc.expectPublish(added, "stable")
			svc.indexer.EXPECT().LockAll(inTx, repositoryID).RunAndReturn(func(context.Context, uuid.UUID) error {
				svc.limits = limits
				return nil
			}).Once()
			svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil).Once()
			svc.repo.EXPECT().ListPublished(inTx, repositoryID, []string{"stable"}, []string{"hello"}).
				Return(recs, nil).Maybe()
			svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(nil).Once()

			require.NoError(t, svc.Publish(t.Context(), actor, repositoryID, added.ID, "stable"))

			assert.Equal(t, []map[string]any{
				logLine("published package", added, "distribution", "stable"),
			}, svc.logged())
		})
	}
}

// TestPackageService_Unpublish_Limit checks that unpublishing takes only the lock of the distribution, and applies
// no limit.
func TestPackageService_Unpublish_Limit(t *testing.T) {
	t.Parallel()
	// The mocks fail the test on another lock, read or write.
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.limits = map[string]int{"testing": 1}
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
	svc.expectDistributions(distributions...)
	svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"testing"}).Return(nil)
	svc.repo.EXPECT().ChangePublications(inTx, mock.Anything).
		Return(repository.ChangedPublications{Unpublished: []uuid.UUID{stored.ID}}, nil).Once()
	svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"testing"}).Return(nil)

	require.NoError(t, svc.Unpublish(t.Context(), actor, repositoryID, stored.ID, "testing"))
}

// TestPackageService_Publish_LimitFails checks that a cleanup that fails at any step fails the publish, logs nothing
// and deletes no file.
func TestPackageService_Publish_LimitFails(t *testing.T) {
	t.Parallel()
	for failing, name := range []string{"lock", "list", "unpublish", "delete", "rebuild"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recs := published([]string{"stable"}, "hello 1.0 amd64", "hello 2.0 amd64")
			old, added := recs[0], recs[1]
			svc := newTestServiceWith(t, authz.AllowAll())
			svc.limits = map[string]int{"stable": 1}
			errAt := func(step int) error {
				if step == failing {
					return errDB
				}
				return nil
			}
			svc.expectPublish(added, "stable").Maybe()
			svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(errAt(0))
			svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil).Maybe()
			svc.repo.EXPECT().ListPublished(inTx, repositoryID, mock.Anything, mock.Anything).
				Return(recs, errAt(1)).Maybe()
			svc.repo.EXPECT().ChangePublications(inTx, mock.Anything).
				Return(repository.ChangedPublications{}, errAt(2)).Maybe()
			svc.repo.EXPECT().DeleteUnpublished(inTx, repositoryID, []uuid.UUID{old.ID}).
				Return([]uuid.UUID{old.ID}, errAt(3)).Maybe()
			svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(errAt(4)).Maybe()

			err := svc.Publish(t.Context(), actor, repositoryID, added.ID, "stable")

			require.ErrorIs(t, err, errDB)
			assert.Empty(t, svc.logged())
			// The mock fails the test on a file deleted.
			svc.rollback()
		})
	}
}

// expectInsert makes the repository store the upload, and return it from ListPublished together with held.
func (s *testService) expectInsert(held ...repository.Record) {
	var inserted repository.Record
	s.repo.EXPECT().Insert(inTx, mock.Anything).RunAndReturn(
		func(_ context.Context, rec repository.Record) (repository.Record, error) {
			inserted = rec
			return rec, nil
		})
	s.repo.EXPECT().ListPublished(inTx, repositoryID, mock.Anything, []string{"hello"}).RunAndReturn(
		func(context.Context, uuid.UUID, []string, []string) ([]repository.Record, error) {
			return append([]repository.Record{inserted}, held...), nil
		})
}

// TestPackageService_Upload_Limit checks that an upload that cleans up a version in both distributions that hold it
// deletes it, once, and leaves the distribution without a limit alone.
func TestPackageService_Upload_Limit(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.limits = map[string]int{"stable": 1, "testing": 1}
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	svc.expectDistributions("stable", "testing", "unstable")
	old := published([]string{"stable", "testing"}, "hello 1.0 amd64")[0]
	svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil).Once()
	svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable", "testing", "unstable"}).Return(nil).Once()
	svc.expectInsert(old)
	for _, distribution := range []string{"stable", "testing"} {
		svc.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
			RepositoryID: repositoryID, Distribution: distribution, Unpublish: []uuid.UUID{old.ID},
		}).Return(repository.ChangedPublications{Unpublished: []uuid.UUID{old.ID}}, nil).Once()
	}
	svc.repo.EXPECT().DeleteUnpublished(inTx, repositoryID, []uuid.UUID{old.ID}).
		Return([]uuid.UUID{old.ID}, nil).Once()
	svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable", "testing", "unstable"}).Return(nil).Once()

	_, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "2.0", "amd64").Build(t)), []string{"stable", "testing", "unstable"})
	require.NoError(t, err)

	assert.Equal(t, []map[string]any{
		limitLine("unpublished package", old, "distribution", "stable"),
		limitLine("unpublished package", old, "distribution", "testing"),
		limitLine("deleted package", old, "distributions", []any{"stable", "testing"}),
	}, svc.logged()[4:], "after the upload and its three publications")
	assertUploads(t, svc, packagefile.FormatDeb, outcomeCreated)
	svc.files.EXPECT().Delete(mock.Anything, repositoryID, old.ID).Return(nil).Once()
	svc.commit()
	assert.False(t, received.discarded)
}

// TestPackageService_Upload_TooOld checks that an upload that one of its distributions wouldn't keep fails, names the
// distribution and its limit, counts as a conflict, and discards the file once the transaction rolled back.
func TestPackageService_Upload_TooOld(t *testing.T) {
	t.Parallel()
	// The mocks fail the test on a rebuild.
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.limits = map[string]int{"testing": 2}
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	svc.expectDistributions(distributions...)
	svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil)
	svc.indexer.EXPECT().Lock(inTx, repositoryID, distributions).Return(nil)
	svc.expectInsert(published([]string{"testing"}, "hello 1.10 amd64", "hello 1.11 amd64")...)

	_, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.9", "amd64").Build(t)), distributions)

	require.ErrorIs(t, err, ErrVersionTooOld)
	tooOld, ok := errors.AsType[*VersionTooOldError](err)
	require.True(t, ok)
	assert.Equal(t, &VersionTooOldError{
		Name: authz.Visible("hello"), Version: authz.Visible("1.9"), Distribution: "testing", MaxVersions: 2,
	}, tooOld)
	assert.Empty(t, svc.logged())
	assertUploads(t, svc, packagefile.FormatDeb, outcomeConflict)
	svc.rollback()
	assert.True(t, received.discarded)
}

// TestPackageService_Publish_TooOldHidden checks that the error for a package that the distribution wouldn't keep
// names only the fields that the actor may read, and none of a package that it may not read at all.
func TestPackageService_Publish_TooOldHidden(t *testing.T) {
	t.Parallel()
	recs := published([]string{"stable"}, "hello 1.0 amd64", "hello 2.0 amd64")
	old, resource := recs[0], toResource(recs[0])
	readName, readVersion := readIdentity.Actions()[0], readIdentity.Actions()[1]
	tests := map[string]struct {
		read, name, version bool
		want                VersionTooOldError
	}{
		"version": {
			read: true, name: true,
			want: VersionTooOldError{Name: authz.Visible("hello"), Distribution: "stable", MaxVersions: 1},
		},
		"name": {
			read: true, version: true,
			want: VersionTooOldError{Version: authz.Visible("1.0"), Distribution: "stable", MaxVersions: 1},
		},
		"package": {
			name: true, version: true, want: VersionTooOldError{Distribution: "stable", MaxVersions: 1},
		},
	}
	for name, tt := range tests {
		t.Run(name+" hidden", func(t *testing.T) {
			t.Parallel()
			decider := authzmocks.NewMockDecider(t)
			decider.EXPECT().Can(actions.Read(), resource).Return(tt.read, nil)
			decider.EXPECT().Can(readName, resource).Return(tt.name, nil).Maybe()
			decider.EXPECT().Can(readVersion, resource).Return(tt.version, nil).Maybe()

			err := checkKept(newPublications{
				decider: decider, limits: map[string]int{"stable": 1}, requested: []repository.Record{old},
			}, []repository.Record{old}, "stable")

			tooOld, ok := errors.AsType[*VersionTooOldError](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, tt.want, *tooOld)
		})
	}
}

// TestVersionsPast checks which versions are past a limit, for both formats.
func TestVersionsPast(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		format string
		specs  []string
		limit  int
		want   []string
	}{
		"as dpkg compares": {
			format: packagefile.FormatDeb, limit: 2,
			specs: []string{"hello 1.9 all", "hello 1:0.1 all", "hello 1.10 all", "hello 1.10~rc1 all"},
			want:  []string{"1.10~rc1", "1.9"},
		},
		"as rpm compares": {
			format: packagefile.FormatRPM, limit: 1,
			specs: []string{"hello 1.9-1 noarch", "hello 1.10-1 noarch", "hello 1.10-2 noarch"},
			want:  []string{"1.10-1", "1.9-1"},
		},
		"per name and architecture": {
			format: packagefile.FormatDeb, limit: 1,
			specs: []string{"bye 1.0 amd64", "hello 1.0 amd64", "hello 2.0 arm64", "hello 1.0 arm64"},
			want:  []string{"1.0"},
		},
		"equal versions count each, by their text": {
			format: packagefile.FormatDeb, limit: 1,
			specs: []string{"hello 1.00 all", "hello 1.0 all"},
			want:  []string{"1.00"},
		},
		"within the limit": {
			format: packagefile.FormatDeb, limit: 2, specs: []string{"hello 1.0 all", "hello 2.0 all"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			held := published([]string{"stable"}, tt.specs...)
			// In another distribution only, so it doesn't count.
			held = append(held, published([]string{"testing"}, "hello 9:9-9 all")...)
			require.NoError(t, sortPackages(tt.format, held))

			var got []string
			for _, rec := range versionsPast(held, "stable", tt.limit) {
				got = append(got, rec.Version)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}
