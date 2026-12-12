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
	}
}

// insertDistributions stores distributions with the given names in the repository.
func insertDistributions(t *testing.T, db *sqlx.DB, repositoryID uuid.UUID, names ...string) {
	t.Helper()
	for _, name := range names {
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO distributions (repository_id, name, created_by, created_at) VALUES ($1, $2, $3, $4)`,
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

	published, err := repo.Publish(t.Context(), repositoryID, rec.ID, []string{"testing", "stable"})
	require.NoError(t, err)
	assert.Equal(t, []string{"stable"}, published, "only the distribution that didn't hold it yet")
	published, err = repo.Publish(t.Context(), repositoryID, rec.ID, []string{"stable"})
	require.NoError(t, err)
	assert.Empty(t, published)

	rec.Distributions = []string{"stable", "testing"}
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
			_, err := repo.Publish(t.Context(), tt.repositoryID, tt.id, tt.distributions)
			require.ErrorIs(t, err, tt.want)
			// Every publish fails, so none of them, running at the same time, may publish anything.
			assert.Zero(t, countPublications(t, db, rec.ID), "a failed publish must publish nothing")
		})
	}
}

func TestPostgresPackageRepository_Unpublish(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresPackageRepository(db)
	repositoryID := insertRepository(t, db, "internal")
	insertDistributions(t, db, repositoryID, "stable", "testing")
	rec := newRecord(repositoryID)
	rec.Distributions = []string{"stable", "testing"}
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	require.NoError(t, repo.Unpublish(t.Context(), repositoryID, rec.ID, "testing"))

	got, err := repo.Get(t.Context(), repositoryID, rec.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"stable"}, got.Distributions)
	require.ErrorIs(t, repo.Unpublish(t.Context(), repositoryID, rec.ID, "testing"), ErrNotPublished)
	require.ErrorIs(t, repo.Unpublish(t.Context(), repositoryID, uuid.NewV4(), "stable"), ErrNotPublished)
	assert.ErrorIs(t, repo.Unpublish(t.Context(), insertRepository(t, db, "external"), rec.ID, "stable"),
		ErrNotPublished)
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
