package repository

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
)

var baseTime = time.Date(2026, time.December, 6, 12, 0, 0, 123456000, time.UTC)

// newTestRepo returns a repository on a new database, which holds one package repository, whose ID it returns
// too.
func newTestRepo(t *testing.T) (*PostgresPackageRepository, uuid.UUID) {
	t.Helper()
	db := databasetest.New(t)

	return NewPostgresPackageRepository(db), insertRepository(t, db, "internal")
}

// insertRepository stores a deb repository with the given name and returns its ID.
func insertRepository(t *testing.T, db *sqlx.DB, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO repositories (id, name, format, description, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, 'deb', '', $3, $3, $4, $4)`, id, name, uuid.NewV4(), baseTime)
	require.NoError(t, err)

	return id
}

// newRecord returns a record of the package hello 1.0-1 in the repository. Times have microsecond precision, like
// PostgreSQL timestamps, so records survive a round trip unchanged.
func newRecord(repositoryID uuid.UUID) Record {
	return Record{
		ID:           uuid.NewV4(),
		RepositoryID: repositoryID,
		Name:         "hello",
		Version:      "1.0-1",
		Architecture: "amd64",
		Filename:     "hello_1.0-1_amd64.deb",
		Size:         1234,
		SHA256:       "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		Summary:      "Says hello",
		Description:  "Says hello\nto the world.",
		Maintainer:   "Jane Doe <jane@example.com>",
		Homepage:     "https://example.com/hello",
		CreatedBy:    uuid.NewV4(),
		CreatedAt:    baseTime,
		// Stored records list no distribution as an empty list.
		Distributions: []string{},
		Publications:  []Publication{},
	}
}

// attribution attributes publications to an identity other than the uploader, later than the upload.
var attribution = Attribution{
	CreatedBy: uuid.MustParse("7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d"), CreatedAt: baseTime.Add(time.Hour),
}

// publication returns the publication in the distribution, attributed to by at the time.
func publication(distribution string, by uuid.UUID, at time.Time) Publication {
	return Publication{Distribution: distribution, CreatedBy: &by, CreatedAt: &at}
}

// insertDistributions stores distributions with the given names in the repository.
func insertDistributions(t *testing.T, db *sqlx.DB, repositoryID uuid.UUID, names ...string) {
	t.Helper()
	for _, name := range names {
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO distributions (repository_id, name, created_by, updated_by, created_at, updated_at)
			VALUES ($1, $2, $3, $3, $4, $4)`,
			repositoryID, name, uuid.NewV4(), baseTime)
		require.NoError(t, err)
	}
}

// countPublications returns the number of publications of the package with the given ID.
func countPublications(t *testing.T, db *sqlx.DB, id uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, db.GetContext(t.Context(), &n, `SELECT count(*) FROM publications WHERE package_id = $1`, id))

	return n
}

func TestPostgresPackageRepository_InsertAndGet(t *testing.T) {
	t.Parallel()
	repo, repositoryID := newTestRepo(t)
	rec := newRecord(repositoryID)

	stored, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)
	assert.Equal(t, rec, stored)

	got, err := repo.Get(t.Context(), repositoryID, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, rec, got)
}

func TestPostgresPackageRepository_Insert_Duplicate(t *testing.T) {
	t.Parallel()
	repo, repositoryID := newTestRepo(t)
	_, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	_, err = repo.Insert(t.Context(), newRecord(repositoryID))

	assert.ErrorIs(t, err, ErrDuplicate)
}

// TestPostgresPackageRepository_Insert_DuplicateInTransaction checks that a duplicate leaves the transaction that
// it runs in usable, for the caller to read the existing record.
func TestPostgresPackageRepository_Insert_DuplicateInTransaction(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	existing, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	err = database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		_, err := repo.Insert(ctx, newRecord(repositoryID))
		require.ErrorIs(t, err, ErrDuplicate)
		got, err := repo.GetByIdentity(ctx, repositoryID, existing.Name, existing.Version, existing.Architecture)
		require.NoError(t, err)
		assert.Equal(t, existing.ID, got.ID)
		return nil
	})

	require.NoError(t, err)
}

// TestPostgresPackageRepository_Insert_NotDuplicate checks that a package differs from another by its
// repository, name, version or architecture.
func TestPostgresPackageRepository_Insert_NotDuplicate(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	_, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	tests := map[string]func(rec *Record){
		"repository":   func(rec *Record) { rec.RepositoryID = otherRepositoryID },
		"name":         func(rec *Record) { rec.Name = "goodbye" },
		"version":      func(rec *Record) { rec.Version = "1.0-2" },
		"architecture": func(rec *Record) { rec.Architecture = "arm64" },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := newRecord(repositoryID)
			change(&rec)

			_, err := repo.Insert(t.Context(), rec)

			assert.NoError(t, err)
		})
	}
}

func TestPostgresPackageRepository_Insert_RepositoryNotFound(t *testing.T) {
	t.Parallel()
	repo, _ := newTestRepo(t)

	_, err := repo.Insert(t.Context(), newRecord(uuid.NewV4()))

	assert.ErrorIs(t, err, ErrRepositoryNotFound)
}

func TestPostgresPackageRepository_Get_NotFound(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	t.Run("missing", func(t *testing.T) {
		t.Parallel()
		_, err := repo.Get(t.Context(), repositoryID, uuid.NewV4())
		assert.ErrorIs(t, err, ErrNotFound)
	})
	t.Run("in another repository", func(t *testing.T) {
		t.Parallel()
		_, err := repo.Get(t.Context(), otherRepositoryID, rec.ID)
		assert.ErrorIs(t, err, ErrNotFound)
	})
}

func TestPostgresPackageRepository_GetByIdentity(t *testing.T) {
	t.Parallel()
	repo, repositoryID := newTestRepo(t)
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	got, err := repo.GetByIdentity(t.Context(), repositoryID, "hello", "1.0-1", "amd64")
	require.NoError(t, err)
	assert.Equal(t, rec, got)

	_, err = repo.GetByIdentity(t.Context(), repositoryID, "hello", "1.0-2", "amd64")
	assert.ErrorIs(t, err, ErrNotFound)
}

// TestPostgresPackageRepository_RepositoryDeleted checks that deleting a repository deletes its packages.
func TestPostgresPackageRepository_RepositoryDeleted(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	_, err = db.ExecContext(t.Context(), `DELETE FROM repositories WHERE id = $1`, repositoryID)
	require.NoError(t, err)

	_, err = repo.Get(t.Context(), repositoryID, rec.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresPackageRepository_ListAll(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	first, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)
	rec := newRecord(repositoryID)
	rec.Version = "1.0-2"
	second, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)
	_, err = repo.Insert(t.Context(), newRecord(otherRepositoryID))
	require.NoError(t, err)

	got, err := repo.ListAll(t.Context(), repositoryID)

	require.NoError(t, err)
	assert.ElementsMatch(t, []Record{first, second}, got)
}

// TestPostgresPackageRepository_ListPublished checks that only the packages with one of the names that one of the
// distributions holds are listed, with every distribution that holds them.
func TestPostgresPackageRepository_ListPublished(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	insertDistributions(t, db, repositoryID, "stable", "testing", "unstable")
	insertDistributions(t, db, otherRepositoryID, "stable")
	insert := func(repositoryID uuid.UUID, name, version string, distributions ...string) Record {
		t.Helper()
		rec := newRecord(repositoryID)
		rec.Name, rec.Version, rec.Distributions = name, version, distributions
		stored, err := repo.Insert(t.Context(), rec)
		require.NoError(t, err)
		return stored
	}
	both := insert(repositoryID, "hello", "1.0", "stable", "unstable")
	inTesting := insert(repositoryID, "hello", "1.1", "testing")
	bye := insert(repositoryID, "bye", "1.0", "stable")
	insert(repositoryID, "hello", "1.2", "unstable")
	insert(repositoryID, "hello", "1.3")
	insert(repositoryID, "other", "1.0", "stable")
	insert(otherRepositoryID, "hello", "1.0", "stable")

	got, err := repo.ListPublished(t.Context(), repositoryID, []string{"stable", "testing"}, []string{"hello", "bye"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []Record{both, inTesting, bye}, got)

	got, err = repo.ListPublished(t.Context(), repositoryID, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestPostgresPackageRepository_ListAll_Empty(t *testing.T) {
	t.Parallel()
	repo, repositoryID := newTestRepo(t)

	got, err := repo.ListAll(t.Context(), repositoryID)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestPostgresPackageRepository_Delete(t *testing.T) {
	t.Parallel()
	repo, repositoryID := newTestRepo(t)
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	require.NoError(t, repo.Delete(t.Context(), repositoryID, rec.ID))

	_, err = repo.Get(t.Context(), repositoryID, rec.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresPackageRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	t.Run("missing", func(t *testing.T) {
		t.Parallel()
		assert.ErrorIs(t, repo.Delete(t.Context(), repositoryID, uuid.NewV4()), ErrNotFound)
	})
	t.Run("in another repository", func(t *testing.T) {
		t.Parallel()
		assert.ErrorIs(t, repo.Delete(t.Context(), otherRepositoryID, rec.ID), ErrNotFound)
	})
}

// TestPostgresPackageRepository_Insert_Published checks that Insert publishes the record into the distributions
// that it names, each once and in order.
func TestPostgresPackageRepository_Insert_Published(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable", "testing", "unstable")
	rec := newRecord(repositoryID)
	rec.Distributions = []string{"testing", "stable", "testing"}

	stored, err := repo.Insert(t.Context(), rec)

	require.NoError(t, err)
	want := rec
	want.Distributions = []string{"stable", "testing"}
	want.Publications = []Publication{
		publication("stable", rec.CreatedBy, rec.CreatedAt), publication("testing", rec.CreatedBy, rec.CreatedAt),
	}
	assert.Equal(t, want, stored)
	got, err := repo.Get(t.Context(), repositoryID, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// TestPostgresPackageRepository_Insert_DistributionNotFound checks that a distribution that the repository
// doesn't have stores nothing, also when another repository has it.
func TestPostgresPackageRepository_Insert_DistributionNotFound(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable")
	insertDistributions(t, db, insertRepository(t, db, "external"), "testing")
	rec := newRecord(repositoryID)
	rec.Distributions = []string{"stable", "testing"}

	_, err := repo.Insert(t.Context(), rec)

	require.ErrorIs(t, err, ErrDistributionNotFound)
	_, err = repo.Get(t.Context(), repositoryID, rec.ID)
	require.ErrorIs(t, err, ErrNotFound)
	assert.Zero(t, countPublications(t, db, rec.ID))
}

// TestPostgresPackageRepository_Publish checks that publishing adds the distributions, keeps those that already
// hold the package, and shows in every read.
func TestPostgresPackageRepository_Publish(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable", "testing")
	rec := newRecord(repositoryID)
	rec.Distributions = []string{"testing"}
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	published, err := repo.Publish(t.Context(), repositoryID, rec.ID, []string{"testing", "stable"}, attribution)
	require.NoError(t, err)
	assert.Equal(t, []Publication{publication("stable", attribution.CreatedBy, attribution.CreatedAt)}, published,
		"only the distribution that didn't hold it yet")
	again := Attribution{CreatedBy: uuid.NewV4(), CreatedAt: baseTime.Add(2 * time.Hour)}
	published, err = repo.Publish(t.Context(), repositoryID, rec.ID, []string{"stable"}, again)
	require.NoError(t, err)
	assert.Empty(t, published)

	rec.Distributions = []string{"stable", "testing"}
	// Each distribution keeps its first publisher.
	rec.Publications = []Publication{
		publication("stable", attribution.CreatedBy, attribution.CreatedAt),
		publication("testing", rec.CreatedBy, rec.CreatedAt),
	}
	got, err := repo.Get(t.Context(), repositoryID, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, rec, got)
	got, err = repo.GetByIdentity(t.Context(), repositoryID, rec.Name, rec.Version, rec.Architecture)
	require.NoError(t, err)
	assert.Equal(t, rec, got)
	all, err := repo.ListAll(t.Context(), repositoryID)
	require.NoError(t, err)
	assert.Equal(t, []Record{rec}, all)
}

// TestPostgresPackageRepository_UnknownPublisher checks that a publication from before publishers were recorded is
// read without one, and stays so when it's published again.
func TestPostgresPackageRepository_UnknownPublisher(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable")
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO publications (repository_id, package_id, distribution) VALUES ($1, $2, 'stable')`,
		repositoryID, rec.ID)
	require.NoError(t, err)

	published, err := repo.Publish(t.Context(), repositoryID, rec.ID, []string{"stable"}, attribution)
	require.NoError(t, err)
	assert.Empty(t, published)

	got, err := repo.Get(t.Context(), repositoryID, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, []Publication{{Distribution: "stable"}}, got.Publications)
}

func TestPostgresPackageRepository_Publish_NotFound(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	insertDistributions(t, db, repositoryID, "stable")
	insertDistributions(t, db, otherRepositoryID, "stable", "testing")
	rec, err := repo.Insert(t.Context(), newRecord(repositoryID))
	require.NoError(t, err)

	tests := []struct {
		name          string
		repositoryID  uuid.UUID
		id            uuid.UUID
		distributions []string
		want          error
	}{
		{"missing distribution", repositoryID, rec.ID, []string{"stable", "testing"}, ErrDistributionNotFound},
		{"missing package", repositoryID, uuid.NewV4(), []string{"stable"}, ErrNotFound},
		{"package in another repository", otherRepositoryID, rec.ID, []string{"stable"}, ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := repo.Publish(t.Context(), tt.repositoryID, tt.id, tt.distributions, attribution)
			require.ErrorIs(t, err, tt.want)
			// Every publish fails, so none of them, running at the same time, may publish anything.
			assert.Zero(t, countPublications(t, db, rec.ID), "a failed publish must publish nothing")
		})
	}
}

// TestPostgresPackageRepository_ChangePublications checks that a change publishes and unpublishes packages of a
// distribution together, keeps a package that the distribution already holds, and returns what it
// changed.
func TestPostgresPackageRepository_ChangePublications(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable", "testing")
	ids := insertVersions(t, repo, repositoryID, "1.0-1", "1.0-2", "1.0-3")
	a, b, c := ids[0], ids[1], ids[2]
	_, err := repo.Publish(t.Context(), repositoryID, a, []string{"stable", "testing"}, attribution)
	require.NoError(t, err)
	_, err = repo.Publish(t.Context(), repositoryID, b, []string{"stable"}, attribution)
	require.NoError(t, err)

	later := Attribution{CreatedBy: uuid.NewV4(), CreatedAt: baseTime.Add(2 * time.Hour)}
	change := func(publish, unpublish []uuid.UUID) ChangedPublications {
		changed, err := repo.ChangePublications(t.Context(), PublicationChange{
			RepositoryID: repositoryID, Distribution: "stable", Publish: publish, Unpublish: unpublish,
			Attribution: later,
		})
		require.NoError(t, err)
		return changed
	}

	changed := change([]uuid.UUID{b, c, c}, []uuid.UUID{a, a})
	assert.Equal(t, ChangedPublications{Published: []uuid.UUID{c}, Unpublished: []uuid.UUID{a}}, changed)

	assertDistributions(t, repo, repositoryID, map[uuid.UUID][]string{
		a: {"testing"}, b: {"stable"}, c: {"stable"},
	})

	kept, err := repo.Get(t.Context(), repositoryID, b)
	require.NoError(t, err)
	assert.Equal(t, []Publication{publication("stable", attribution.CreatedBy, attribution.CreatedAt)},
		kept.Publications, "a package that the distribution holds already keeps its publisher")
	added, err := repo.Get(t.Context(), repositoryID, c)
	require.NoError(t, err)
	assert.Equal(t, []Publication{publication("stable", later.CreatedBy, later.CreatedAt)}, added.Publications)

	changed = change([]uuid.UUID{b, c}, nil)
	assert.Equal(t, ChangedPublications{Published: []uuid.UUID{}, Unpublished: []uuid.UUID{}}, changed,
		"the distribution holds them already")
	changed = change(nil, []uuid.UUID{b})
	assert.Equal(t, ChangedPublications{Published: []uuid.UUID{}, Unpublished: []uuid.UUID{b}}, changed)
	assertDistributions(t, repo, repositoryID, map[uuid.UUID][]string{a: {"testing"}, b: {}, c: {"stable"}})
}

// TestPostgresPackageRepository_ChangePublications_Fails checks that a change that fails for one package changes
// none.
func TestPostgresPackageRepository_ChangePublications_Fails(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	otherRepositoryID := insertRepository(t, db, "external")
	insertDistributions(t, db, repositoryID, "stable", "testing")
	insertDistributions(t, db, otherRepositoryID, "stable")
	ids := insertVersions(t, repo, repositoryID, "1.0-1", "1.0-2")
	published, unpublished := ids[0], ids[1]
	_, err := repo.Publish(t.Context(), repositoryID, published, []string{"stable"}, attribution)
	require.NoError(t, err)
	_, err = repo.Publish(t.Context(), repositoryID, unpublished, []string{"testing"}, attribution)
	require.NoError(t, err)
	want := map[uuid.UUID][]string{published: {"stable"}, unpublished: {"testing"}}

	tests := []struct {
		name               string
		repositoryID       uuid.UUID
		distribution       string
		publish, unpublish []uuid.UUID
		want               error
	}{
		{
			"not published", repositoryID, "stable",
			[]uuid.UUID{unpublished},
			[]uuid.UUID{published, unpublished},
			ErrNotPublished,
		},
		{"missing package", repositoryID, "stable", []uuid.UUID{uuid.NewV4()}, []uuid.UUID{published}, ErrNotFound},
		{"package in another repository", otherRepositoryID, "stable", []uuid.UUID{unpublished}, nil, ErrNotFound},
		{"missing distribution", repositoryID, "unstable", []uuid.UUID{unpublished}, nil, ErrDistributionNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			changed, err := repo.ChangePublications(t.Context(), PublicationChange{
				RepositoryID: tt.repositoryID, Distribution: tt.distribution, Publish: tt.publish,
				Unpublish: tt.unpublish, Attribution: attribution,
			})
			require.ErrorIs(t, err, tt.want)
			assert.Zero(t, changed)
			// Every change fails, so none of them, running at the same time, may change anything.
			assertDistributions(t, repo, repositoryID, want)
		})
	}
}

// insertVersions inserts a package hello of each of the versions into the repository, published nowhere, and
// returns their IDs.
func insertVersions(
	t *testing.T, repo *PostgresPackageRepository, repositoryID uuid.UUID, versions ...string,
) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, len(versions))
	for i, version := range versions {
		rec := newRecord(repositoryID)
		rec.Version = version
		_, err := repo.Insert(t.Context(), rec)
		require.NoError(t, err)
		ids[i] = rec.ID
	}

	return ids
}

// assertDistributions checks the distributions of the packages of the repository, by ID.
func assertDistributions(
	t *testing.T, repo *PostgresPackageRepository, repositoryID uuid.UUID, want map[uuid.UUID][]string,
) {
	t.Helper()
	for id, distributions := range want {
		got, err := repo.Get(t.Context(), repositoryID, id)
		require.NoError(t, err)
		assert.Equal(t, distributions, got.Distributions, "the distributions of %s", id)
	}
}

// TestPostgresPackageRepository_DistributionDeleted checks that deleting a distribution takes its packages out of
// it, but keeps them in the pool.
func TestPostgresPackageRepository_DistributionDeleted(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable", "testing")
	rec := newRecord(repositoryID)
	rec.Distributions = []string{"stable", "testing"}
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	_, err = db.ExecContext(t.Context(),
		`DELETE FROM distributions WHERE repository_id = $1 AND name = 'testing'`, repositoryID)
	require.NoError(t, err)

	got, err := repo.Get(t.Context(), repositoryID, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"stable"}, got.Distributions)
}

// TestPostgresPackageRepository_Delete_Published checks that deleting a package deletes its publications.
func TestPostgresPackageRepository_Delete_Published(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable")
	rec := newRecord(repositoryID)
	rec.Distributions = []string{"stable"}
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	require.NoError(t, repo.Delete(t.Context(), repositoryID, rec.ID))

	assert.Zero(t, countPublications(t, db, rec.ID))
}

// TestPostgresPackageRepository_DeleteUnpublished checks that only those of the packages go that the repository has
// and that no distribution holds.
func TestPostgresPackageRepository_DeleteUnpublished(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable")
	ids := insertVersions(t, repo, repositoryID, "1.0", "1.1", "1.2", "1.3")
	otherIDs := insertVersions(t, repo, insertRepository(t, db, "external"), "1.0")
	_, err := repo.Publish(t.Context(), repositoryID, ids[1], []string{"stable"}, Attribution{CreatedBy: uuid.NewV4()})
	require.NoError(t, err)

	deleted, err := repo.DeleteUnpublished(t.Context(), repositoryID,
		[]uuid.UUID{ids[0], ids[1], ids[2], otherIDs[0], uuid.NewV4()})

	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{ids[0], ids[2]}, deleted)
	left, err := repo.ListAll(t.Context(), repositoryID)
	require.NoError(t, err)
	leftIDs := make([]uuid.UUID, len(left))
	for i, rec := range left {
		leftIDs[i] = rec.ID
	}
	assert.ElementsMatch(t, []uuid.UUID{ids[1], ids[3]}, leftIDs)

	deleted, err = repo.DeleteUnpublished(t.Context(), repositoryID, nil)
	require.NoError(t, err)
	assert.Empty(t, deleted)
}

// TestPostgresPackageRepository_InTransactorRun checks that the repository takes part in the transaction of
// database.Transactor.Run: a failure after Insert rolls the package back with it.
func TestPostgresPackageRepository_InTransactorRun(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	rec := newRecord(repositoryID)
	errFailed := errors.New("failed")

	err := database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		_, err := repo.Insert(ctx, rec)
		require.NoError(t, err)
		_, err = repo.Get(ctx, repositoryID, rec.ID)
		require.NoError(t, err, "the transaction must see the package")
		return errFailed
	})

	require.ErrorIs(t, err, errFailed)
	_, err = repo.Get(t.Context(), repositoryID, rec.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

// TestPostgresPackageRepository_ListOverview checks that the overview holds the packages of every repository once
// each, and whether any distribution holds them.
func TestPostgresPackageRepository_ListOverview(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	internalID := insertRepository(t, db, "internal")
	externalID := insertRepository(t, db, "external")
	insertDistributions(t, db, internalID, "stable", "testing")
	published := newRecord(internalID)
	published.Distributions = []string{"stable", "testing"}
	unpublished := newRecord(externalID)
	unpublished.Size = 99
	for _, rec := range []Record{published, unpublished} {
		_, err := repo.Insert(t.Context(), rec)
		require.NoError(t, err)
	}

	got, err := repo.ListOverview(t.Context())
	require.NoError(t, err)

	assert.ElementsMatch(t, []OverviewRecord{
		{
			ID: published.ID, RepositoryID: internalID, Name: "hello", Version: "1.0-1", Architecture: "amd64",
			Size: 1234, CreatedBy: published.CreatedBy, CreatedAt: baseTime, Published: true,
		},
		{
			ID: unpublished.ID, RepositoryID: externalID, Name: "hello", Version: "1.0-1", Architecture: "amd64",
			Size: 99, CreatedBy: unpublished.CreatedBy, CreatedAt: baseTime,
		},
	}, got)
}

func TestPostgresPackageRepository_ListOverview_Empty(t *testing.T) {
	t.Parallel()
	repo, _ := newTestRepo(t)

	got, err := repo.ListOverview(t.Context())

	require.NoError(t, err)
	assert.Empty(t, got)
}
