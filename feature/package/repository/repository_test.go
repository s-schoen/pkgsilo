package repository

import (
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	}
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
