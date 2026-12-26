package repository

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
)

// keep is the number of versions that the tests keep, as the service does.
const keep = 3

var baseTime = time.Date(2026, time.December, 12, 12, 0, 0, 123456000, time.UTC)

// fixture is a database with a repository, its distributions stable and testing, and a package in its pool.
type fixture struct {
	db           *sqlx.DB
	repo         *PostgresRepository
	repositoryID uuid.UUID
	packageID    uuid.UUID
}

// newFixture returns a repository on a new database with a fixture.
func newFixture(t *testing.T) fixture {
	t.Helper()
	db := databasetest.New(t)
	f := fixture{db: db, repo: NewPostgresRepository(db), repositoryID: uuid.NewV4()}
	exec(t, db, `
		INSERT INTO repositories (id, name, format, description, created_by, updated_by, created_at, updated_at)
		VALUES ($1, 'internal', 'deb', '', $2, $2, $3, $3)`, f.repositoryID, uuid.NewV4(), baseTime)
	for _, name := range []string{"stable", "testing"} {
		exec(t, db, `
			INSERT INTO distributions (repository_id, name, created_by, updated_by, created_at, updated_at)
			VALUES ($1, $2, $3, $3, $4, $4)`,
			f.repositoryID, name, uuid.NewV4(), baseTime)
	}
	f.packageID = f.insertPackage(t, "hello")

	return f
}

// insertPackage stores a package with the name in the fixture's repository and returns its ID.
func (f fixture) insertPackage(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV4()
	exec(t, f.db, `
		INSERT INTO packages (id, repository_id, name, version, architecture, filename, size, sha256, summary,
			description, maintainer, homepage, created_by, created_at)
		VALUES ($1, $2, $3, '1.0', 'amd64', $3 || '_1.0_amd64.deb', 1, 'aa', '', '', '', '', $4, $5)`,
		id, f.repositoryID, name, uuid.NewV4(), baseTime)

	return id
}

// exec runs a statement on db and fails the test if it fails.
func exec(t *testing.T, db *sqlx.DB, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

// newVersion returns the version with the number of the fixture's distribution, with a file whose hash names the
// number, listing the fixture's package. Times have microsecond precision, like PostgreSQL timestamps, so records
// survive a round trip unchanged.
func (f fixture) newVersion(distribution string, number int64) VersionRecord {
	hash := string(rune('a'+number)) + "0"
	return VersionRecord{
		ID:               uuid.NewV4(),
		RepositoryID:     f.repositoryID,
		Distribution:     distribution,
		Number:           number,
		GeneratorVersion: 1,
		ReleaseDate:      baseTime.Add(time.Duration(number) * time.Second).Truncate(time.Second),
		BuiltAt:          baseTime.Add(time.Duration(number) * time.Second),
		SigningKeyID:     new(uuid.NewV4()),
		Fingerprint:      new("0123456789ABCDEF0123456789ABCDEF01234567"),
		Files: []FileRecord{
			{Path: "InRelease", SHA256: hash + "1", Size: 30, ContentType: "text/plain; charset=utf-8"},
			{Path: "Release", SHA256: hash + "2", Size: 20, ContentType: "text/plain; charset=utf-8"},
			{Path: "main/binary-all/Packages.gz", SHA256: hash + "3", Size: 10, ContentType: "application/gzip"},
		},
		PackageIDs: []uuid.UUID{f.packageID},
	}
}

// insertVersions locks the distribution and stores versions with the numbers, each in a transaction of its own as
// a build does, and returns them.
func (f fixture) insertVersions(t *testing.T, distribution string, numbers ...int64) []VersionRecord {
	t.Helper()
	recs := make([]VersionRecord, len(numbers))
	for i, number := range numbers {
		recs[i] = f.newVersion(distribution, number)
		err := database.NewPostgresTransactor(f.db).Run(t.Context(), func(ctx context.Context) error {
			if _, err := f.repo.Lock(ctx, f.repositoryID, []string{distribution}); err != nil {
				return err
			}
			_, err := f.repo.InsertVersion(ctx, recs[i], keep)
			return err
		})
		require.NoError(t, err)
	}

	return recs
}

// withoutPackages returns rec as GetCurrent returns it: without its packages.
func withoutPackages(rec VersionRecord) VersionRecord {
	rec.PackageIDs = nil
	return rec
}

// currentOf returns what Lock returns as the current version of rec.
func currentOf(rec VersionRecord) *CurrentRecord {
	return &CurrentRecord{
		ID: rec.ID, Number: rec.Number, GeneratorVersion: rec.GeneratorVersion, ReleaseDate: rec.ReleaseDate,
	}
}

// TestPostgresRepository_Lock checks that locking creates the missing index records, in the order of their names,
// each once, without a current version.
func TestPostgresRepository_Lock(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	got, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"testing", "stable", "testing"})

	require.NoError(t, err)
	assert.Equal(t, []IndexRecord{
		{RepositoryID: f.repositoryID, Distribution: "stable"},
		{RepositoryID: f.repositoryID, Distribution: "testing"},
	}, got)
	again, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})
	require.NoError(t, err)
	assert.Equal(t, got[:1], again, "an existing record")
}

func TestPostgresRepository_Lock_ReturnsCurrent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2)

	got, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})

	require.NoError(t, err)
	assert.Equal(t, []IndexRecord{
		{RepositoryID: f.repositoryID, Distribution: "stable", Current: currentOf(versions[1])},
	}, got)
}

// TestPostgresRepository_Lock_DistributionNotFound checks that a missing distribution fails the lock, and that the
// records created before it are rolled back with it.
func TestPostgresRepository_Lock_DistributionNotFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable", "unstable"})

	require.ErrorIs(t, err, ErrDistributionNotFound)
	var count int
	require.NoError(t, f.db.GetContext(t.Context(), &count, `SELECT count(*) FROM indexes`))
	assert.Zero(t, count)
	_, err = f.repo.Lock(t.Context(), uuid.NewV4(), []string{"stable"})
	assert.ErrorIs(t, err, ErrDistributionNotFound, "another repository")
}

// holdLock locks the distributions in a transaction of its own, and once release is called, runs then in it and
// commits. release returns the transaction's error.
func (f fixture) holdLock(
	t *testing.T, distributions []string, then func(ctx context.Context) error,
) (release func() error) {
	t.Helper()
	locked := make(chan error, 1)
	released := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- database.NewPostgresTransactor(f.db).Run(t.Context(), func(ctx context.Context) error {
			_, err := f.repo.Lock(ctx, f.repositoryID, distributions)
			locked <- err
			if err != nil {
				return err
			}
			<-released
			return then(ctx)
		})
	}()
	require.NoError(t, <-locked)

	return func() error {
		close(released)
		return <-done
	}
}

// lockWaiting runs lock in a transaction of its own and asserts that it waits. It returns a function that returns
// what lock returned, once the transaction ended, with the transaction's error if lock didn't fail.
func (f fixture) lockWaiting(
	t *testing.T, lock func(ctx context.Context) ([]IndexRecord, error),
) func() ([]IndexRecord, error) {
	t.Helper()
	type result struct {
		recs []IndexRecord
		err  error
	}
	locked := make(chan struct{})
	done := make(chan result, 1)
	go func() {
		var recs []IndexRecord
		err := database.NewPostgresTransactor(f.db).Run(t.Context(), func(ctx context.Context) error {
			var err error
			recs, err = lock(ctx)
			close(locked)
			return err
		})
		done <- result{recs, err}
	}()
	select {
	case <-locked:
		t.Fatal("the lock didn't wait for the transaction that holds it")
	case <-time.After(200 * time.Millisecond):
	}

	return func() ([]IndexRecord, error) {
		r := <-done
		return r.recs, r.err
	}
}

// TestPostgresRepository_Lock_Serializes checks that a second lock of a distribution waits for the transaction that
// holds the first, and then sees the version that it stored as current, whether the first created the index record
// or found it.
func TestPostgresRepository_Lock_Serializes(t *testing.T) {
	t.Parallel()
	for name, before := range map[string][]int64{"new record": nil, "existing record": {1, 2}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.insertVersions(t, "stable", before...)
			next := f.newVersion("stable", int64(len(before))+1)
			release := f.holdLock(t, []string{"stable"}, func(ctx context.Context) error {
				_, err := f.repo.InsertVersion(ctx, next, keep)
				return err
			})

			second := f.lockWaiting(t, func(ctx context.Context) ([]IndexRecord, error) {
				return f.repo.Lock(ctx, f.repositoryID, []string{"testing", "stable"})
			})
			require.NoError(t, release())

			recs, err := second()
			require.NoError(t, err)
			require.Len(t, recs, 2)
			assert.Equal(t, currentOf(next), recs[0].Current, "the first build's version")
		})
	}
}

// TestPostgresRepository_Lock_DeletedWhileWaiting checks that a lock that waited for the transaction that deleted
// the distribution fails as for a missing one.
func TestPostgresRepository_Lock_DeletedWhileWaiting(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.insertVersions(t, "stable", 1)
	release := f.holdLock(t, []string{"stable"}, func(ctx context.Context) error {
		_, err := database.QuerierFrom(ctx, f.db).ExecContext(ctx,
			`DELETE FROM distributions WHERE repository_id = $1 AND name = 'stable'`, f.repositoryID)
		return err
	})

	second := f.lockWaiting(t, func(ctx context.Context) ([]IndexRecord, error) {
		return f.repo.Lock(ctx, f.repositoryID, []string{"stable"})
	})
	require.NoError(t, release())

	_, err := second()
	assert.ErrorIs(t, err, ErrDistributionNotFound)
}

// TestPostgresRepository_LockAll checks that every index record of the repository is locked, in the byte order of
// the names, with its current version, and that it creates none.
func TestPostgresRepository_LockAll(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2)
	exec(t, f.db, `
		INSERT INTO distributions (repository_id, name, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $3, $4, $4)`,
		f.repositoryID, "Zesty", uuid.NewV4(), baseTime)
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"testing", "Zesty"})
	require.NoError(t, err)

	got, err := f.repo.LockAll(t.Context(), f.repositoryID)

	require.NoError(t, err)
	assert.Equal(t, []IndexRecord{
		{RepositoryID: f.repositoryID, Distribution: "Zesty"},
		{RepositoryID: f.repositoryID, Distribution: "stable", Current: currentOf(versions[1])},
		{RepositoryID: f.repositoryID, Distribution: "testing"},
	}, got)
	none, err := f.repo.LockAll(t.Context(), uuid.NewV4())
	require.NoError(t, err)
	assert.Empty(t, none, "another repository")
}

// TestPostgresRepository_LockAll_Waits checks that locking every index record waits for a transaction that holds
// one, and then sees the version that it stored as current, without the distribution that it deleted.
func TestPostgresRepository_LockAll_Waits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.insertVersions(t, "stable", 1)
	f.insertVersions(t, "testing", 1)
	next := f.newVersion("testing", 2)
	release := f.holdLock(t, []string{"stable", "testing"}, func(ctx context.Context) error {
		if _, err := f.repo.InsertVersion(ctx, next, keep); err != nil {
			return err
		}
		_, err := database.QuerierFrom(ctx, f.db).ExecContext(ctx,
			`DELETE FROM distributions WHERE repository_id = $1 AND name = 'stable'`, f.repositoryID)
		return err
	})

	all := f.lockWaiting(t, func(ctx context.Context) ([]IndexRecord, error) {
		return f.repo.LockAll(ctx, f.repositoryID)
	})
	require.NoError(t, release())

	recs, err := all()
	require.NoError(t, err)
	assert.Equal(t, []IndexRecord{
		{RepositoryID: f.repositoryID, Distribution: "testing", Current: currentOf(next)},
	}, recs)
}

func TestPostgresRepository_InsertVersion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	versions := f.insertVersions(t, "stable", 1)

	got, err := f.repo.GetCurrent(t.Context(), f.repositoryID, "stable")
	require.NoError(t, err)
	assert.Equal(t, withoutPackages(versions[0]), got)
	distributions, err := f.repo.ListPackageDistributions(t.Context(), f.repositoryID, f.packageID)
	require.NoError(t, err)
	assert.Equal(t, []string{"stable"}, distributions)
}

// TestPostgresRepository_InsertVersion_Unsigned checks that an unsigned version without packages, as an empty
// distribution has, round-trips.
func TestPostgresRepository_InsertVersion_Unsigned(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	rec := f.newVersion("stable", 1)
	rec.SigningKeyID, rec.Fingerprint, rec.PackageIDs = nil, nil, nil
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})
	require.NoError(t, err)

	_, err = f.repo.InsertVersion(t.Context(), rec, keep)

	require.NoError(t, err)
	got, err := f.repo.GetCurrent(t.Context(), f.repositoryID, "stable")
	require.NoError(t, err)
	assert.Equal(t, rec, got)
}

// TestPostgresRepository_InsertVersion_KeepsTwoPrevious checks that a new version deletes those older than the
// two before it, and returns their IDs.
func TestPostgresRepository_InsertVersion_KeepsTwoPrevious(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2, 3)
	other := f.insertVersions(t, "testing", 1)
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})
	require.NoError(t, err)
	fourth := f.newVersion("stable", 4)

	deleted, err := f.repo.InsertVersion(t.Context(), fourth, keep)

	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{versions[0].ID}, deleted)
	_, err = f.repo.GetFileByHash(t.Context(), f.repositoryID, "stable", versions[0].Files[0].SHA256)
	require.ErrorIs(t, err, ErrNotFound, "the deleted version's file")
	for _, kept := range append(versions[1:], fourth) {
		_, err := f.repo.GetFileByHash(t.Context(), f.repositoryID, "stable", kept.Files[0].SHA256)
		require.NoError(t, err, "version %d", kept.Number)
	}
	got, err := f.repo.GetCurrent(t.Context(), f.repositoryID, "testing")
	require.NoError(t, err)
	assert.Equal(t, withoutPackages(other[0]), got, "another distribution's")
}

func TestPostgresRepository_InsertVersion_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		change  func(f fixture, rec *VersionRecord)
		wantErr error
	}{
		"no index record": {
			change:  func(_ fixture, rec *VersionRecord) { rec.Distribution = "testing" },
			wantErr: ErrDistributionNotFound,
		},
		"missing package": {
			change:  func(_ fixture, rec *VersionRecord) { rec.PackageIDs = []uuid.UUID{uuid.NewV4()} },
			wantErr: ErrPackageNotFound,
		},
		"duplicate number": {
			change:  func(_ fixture, rec *VersionRecord) { rec.Number = 1 },
			wantErr: ErrDuplicateVersion,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			versions := f.insertVersions(t, "stable", 1)
			rec := f.newVersion("stable", 2)
			tt.change(f, &rec)

			_, err := f.repo.InsertVersion(t.Context(), rec, keep)

			require.ErrorIs(t, err, tt.wantErr)
			got, err := f.repo.GetCurrent(t.Context(), f.repositoryID, "stable")
			require.NoError(t, err)
			assert.Equal(t, versions[0].ID, got.ID, "the current version stays")
		})
	}
}

// TestPostgresRepository_InsertVersion_RollsBack checks that a build whose transaction rolls back leaves the
// current version as it was.
func TestPostgresRepository_InsertVersion_RollsBack(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2, 3)
	errFailed := errors.New("failed")

	err := database.NewPostgresTransactor(f.db).Run(t.Context(), func(ctx context.Context) error {
		if _, err := f.repo.Lock(ctx, f.repositoryID, []string{"stable"}); err != nil {
			return err
		}
		if _, err := f.repo.InsertVersion(ctx, f.newVersion("stable", 4), keep); err != nil {
			return err
		}
		return errFailed
	})

	require.ErrorIs(t, err, errFailed)
	got, err := f.repo.GetCurrent(t.Context(), f.repositoryID, "stable")
	require.NoError(t, err)
	assert.Equal(t, withoutPackages(versions[2]), got)
	_, err = f.repo.GetFileByHash(t.Context(), f.repositoryID, "stable", versions[0].Files[0].SHA256)
	assert.NoError(t, err, "the oldest version is kept")
}

func TestPostgresRepository_GetCurrent_NotFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})
	require.NoError(t, err)

	_, err = f.repo.GetCurrent(t.Context(), f.repositoryID, "stable")
	require.ErrorIs(t, err, ErrNotFound, "before the first build")
	_, err = f.repo.GetCurrent(t.Context(), f.repositoryID, "testing")
	assert.ErrorIs(t, err, ErrNotFound, "without an index record")
}

func TestPostgresRepository_GetCurrentFile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2)

	got, err := f.repo.GetCurrentFile(t.Context(), f.repositoryID, "stable", "Release")

	require.NoError(t, err)
	assert.Equal(t, StoredFile{
		FileRecord: versions[1].Files[1], VersionID: versions[1].ID,
		BuiltAt: versions[1].BuiltAt,
	}, got)
	_, err = f.repo.GetCurrentFile(t.Context(), f.repositoryID, "stable", "Packages")
	require.ErrorIs(t, err, ErrNotFound, "a missing path")
	_, err = f.repo.GetCurrentFile(t.Context(), f.repositoryID, "testing", "Release")
	assert.ErrorIs(t, err, ErrNotFound, "another distribution")
}

// TestPostgresRepository_GetFileByHash checks that a file is found by its hash in every kept version, the newest
// one's if several hold it, and only in its own distribution and repository.
func TestPostgresRepository_GetFileByHash(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2)
	// The same content in both versions, as an unchanged Packages file has.
	shared := versions[0].Files[2]
	rec := f.newVersion("stable", 3)
	rec.Files[2] = shared
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})
	require.NoError(t, err)
	_, err = f.repo.InsertVersion(t.Context(), rec, keep)
	require.NoError(t, err)

	got, err := f.repo.GetFileByHash(t.Context(), f.repositoryID, "stable", versions[1].Files[0].SHA256)
	require.NoError(t, err)
	assert.Equal(t, StoredFile{
		FileRecord: versions[1].Files[0], VersionID: versions[1].ID,
		BuiltAt: versions[1].BuiltAt,
	}, got, "a previous version's")

	got, err = f.repo.GetFileByHash(t.Context(), f.repositoryID, "stable", shared.SHA256)
	require.NoError(t, err)
	assert.Equal(t, rec.ID, got.VersionID, "the newest version's")

	_, err = f.repo.GetFileByHash(t.Context(), f.repositoryID, "testing", shared.SHA256)
	require.ErrorIs(t, err, ErrNotFound, "another distribution")
	_, err = f.repo.GetFileByHash(t.Context(), uuid.NewV4(), "stable", shared.SHA256)
	assert.ErrorIs(t, err, ErrNotFound, "another repository")
}

// TestPostgresRepository_ListPackageDistributions checks that the distributions whose kept versions list a
// package are listed, also when only a previous version does, and that a deleted package goes from the versions.
func TestPostgresRepository_ListPackageDistributions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.insertVersions(t, "testing", 1)
	f.insertVersions(t, "stable", 1)
	rec := f.newVersion("stable", 2)
	rec.PackageIDs = nil
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"stable"})
	require.NoError(t, err)
	_, err = f.repo.InsertVersion(t.Context(), rec, keep)
	require.NoError(t, err)

	got, err := f.repo.ListPackageDistributions(t.Context(), f.repositoryID, f.packageID)
	require.NoError(t, err)
	assert.Equal(t, []string{"stable", "testing"}, got)

	got, err = f.repo.ListPackageDistributions(t.Context(), uuid.NewV4(), f.packageID)
	require.NoError(t, err)
	assert.Empty(t, got, "another repository")

	exec(t, f.db, `DELETE FROM packages WHERE id = $1`, f.packageID)
	got, err = f.repo.ListPackageDistributions(t.Context(), f.repositoryID, f.packageID)
	require.NoError(t, err)
	assert.Empty(t, got, "a deleted package")
}

func TestPostgresRepository_ListGeneratorVersions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.insertVersions(t, "stable", 1)
	// An index record without a version yet.
	_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"testing"})
	require.NoError(t, err)

	got, err := f.repo.ListGeneratorVersions(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []GeneratorRecord{{RepositoryID: f.repositoryID, Distribution: "stable", GeneratorVersion: 1}},
		got)
}

func TestPostgresRepository_ListVersionIDs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2)

	got, err := f.repo.ListVersionIDs(t.Context(), f.repositoryID, "stable")

	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{versions[0].ID, versions[1].ID}, got)
	got, err = f.repo.ListVersionIDs(t.Context(), f.repositoryID, "testing")
	require.NoError(t, err)
	assert.Empty(t, got, "a distribution without versions")
}

// TestPostgresRepository_DeleteDistribution checks that deleting a distribution deletes its index with its
// versions.
func TestPostgresRepository_DeleteDistribution(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	versions := f.insertVersions(t, "stable", 1, 2)

	exec(t, f.db, `DELETE FROM distributions WHERE repository_id = $1 AND name = 'stable'`, f.repositoryID)

	_, err := f.repo.GetCurrent(t.Context(), f.repositoryID, "stable")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = f.repo.GetFileByHash(t.Context(), f.repositoryID, "stable", versions[0].Files[0].SHA256)
	require.ErrorIs(t, err, ErrNotFound)
	var count int
	require.NoError(t, f.db.GetContext(t.Context(), &count, `SELECT count(*) FROM index_version_packages`))
	assert.Zero(t, count)
}

// TestPostgresRepository_Constraints checks the constraints that the repository's methods can't violate.
func TestPostgresRepository_Constraints(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		query      func(f fixture, rec VersionRecord) (string, []any)
		constraint string
	}{
		"fingerprint without key": {
			query: func(f fixture, _ VersionRecord) (string, []any) {
				return `INSERT INTO index_versions (` + versionColumns + `) VALUES ($1, $2, 'stable', 9, 1, $3, $3,
					NULL, 'ABCD')`, []any{uuid.NewV4(), f.repositoryID, baseTime}
			},
			constraint: "index_versions_signed_check",
		},
		"number zero": {
			query: func(f fixture, _ VersionRecord) (string, []any) {
				return `INSERT INTO index_versions (` + versionColumns + `) VALUES ($1, $2, 'stable', 0, 1, $3, $3,
					NULL, NULL)`, []any{uuid.NewV4(), f.repositoryID, baseTime}
			},
			constraint: "index_versions_number_check",
		},
		"current of another distribution": {
			query: func(f fixture, rec VersionRecord) (string, []any) {
				return `UPDATE indexes SET current_version_id = $2 WHERE repository_id = $1 AND distribution = 'testing'`,
					[]any{f.repositoryID, rec.ID}
			},
			constraint: "indexes_current_version_fkey",
		},
		"duplicate path": {
			query: func(_ fixture, rec VersionRecord) (string, []any) {
				return `INSERT INTO index_files (version_id, ` + fileColumns + `) VALUES ($1, 'Release', 'ff', 1, 'x')`,
					[]any{rec.ID}
			},
			constraint: "index_files_pkey",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			versions := f.insertVersions(t, "stable", 1)
			_, err := f.repo.Lock(t.Context(), f.repositoryID, []string{"testing"})
			require.NoError(t, err)
			query, args := tt.query(f, versions[0])

			_, err = f.db.ExecContext(t.Context(), query, args...)

			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			require.True(t, ok, "%v", err)
			assert.Equal(t, tt.constraint, pgErr.ConstraintName)
		})
	}
}
