package repository

import (
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/databasetest"
)

// newTestRepo returns a repository on a new database, which holds no repositories.
func newTestRepo(t *testing.T) *PostgresRepository {
	t.Helper()

	return NewPostgresRepository(databasetest.New(t))
}

// newRecord returns a deb record created at the given time. Times have microsecond precision,
// like PostgreSQL timestamps, so records survive a round trip unchanged.
func newRecord(name string, createdAt time.Time) Record {
	actor := uuid.NewV4()

	return Record{
		ID:          uuid.NewV4(),
		Name:        name,
		Format:      "deb",
		Description: "Packages of\nthe team.",
		CreatedBy:   actor,
		UpdatedBy:   actor,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}
}

// insertRepository stores a new repository record created at baseTime and returns it.
func insertRepository(t *testing.T, repo *PostgresRepository, name string) Record {
	t.Helper()

	rec, err := repo.Insert(t.Context(), newRecord(name, baseTime))
	require.NoError(t, err)

	return rec
}

var baseTime = time.Date(2026, time.December, 3, 12, 0, 0, 123456000, time.UTC)

func TestPostgresRepository_InsertAndGet(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"deb", "rpm"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := newRecord("internal", baseTime)
			rec.Format = format

			stored, err := repo.Insert(t.Context(), rec)
			require.NoError(t, err)
			assert.Equal(t, rec, stored)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, rec, got)
		})
	}
}

func TestPostgresRepository_Insert_DuplicateName(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	insertRepository(t, repo, "internal")

	// The name is unique across both formats.
	rec := newRecord("internal", baseTime)
	rec.Format = "rpm"
	_, err := repo.Insert(t.Context(), rec)

	assert.ErrorIs(t, err, ErrDuplicateName)
}

func TestPostgresRepository_Insert_InvalidFormat(t *testing.T) {
	t.Parallel()
	tests := []string{"", "apk", "DEB"}
	for _, format := range tests {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := newRecord("internal", baseTime)
			rec.Format = format

			_, err := repo.Insert(t.Context(), rec)

			assert.ErrorIs(t, err, ErrInvalidFormat)
		})
	}
}

func TestPostgresRepository_Get_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.Get(t.Context(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_ListAll(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	first := newRecord("first", baseTime)
	second := newRecord("second", baseTime.Add(time.Minute))
	third := newRecord("third", baseTime.Add(2*time.Minute))
	// Inserted out of order, so the result order can only come from the creation time.
	for _, rec := range []Record{second, third, first} {
		_, err := repo.Insert(t.Context(), rec)
		require.NoError(t, err)
	}

	got, err := repo.ListAll(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []Record{first, second, third}, got)
}

func TestPostgresRepository_ListAll_Empty(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	got, err := repo.ListAll(t.Context())
	require.NoError(t, err)

	assert.Empty(t, got)
}

func TestPostgresRepository_Update(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insertRepository(t, repo, "internal")

	update := Update{
		ID:          rec.ID,
		Description: "",
		UpdatedBy:   uuid.NewV4(),
		UpdatedAt:   baseTime.Add(time.Hour),
	}
	want := rec
	want.Description, want.UpdatedBy, want.UpdatedAt = update.Description, update.UpdatedBy, update.UpdatedAt

	stored, err := repo.Update(t.Context(), update)
	require.NoError(t, err)
	assert.Equal(t, want, stored)

	got, err := repo.Get(t.Context(), rec.ID)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestPostgresRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.Update(t.Context(), Update{ID: uuid.NewV4()})

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		patch           *string
		wantDescription string
	}{
		{name: "description", patch: new("Release\tbuilds\r\n"), wantDescription: "Release\tbuilds\r\n"},
		{name: "empty description", patch: new(""), wantDescription: ""},
		{name: "none", wantDescription: "Packages of\nthe team."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := insertRepository(t, repo, "internal")

			patch := Patch{
				ID: rec.ID, Description: tt.patch, UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime.Add(time.Hour),
			}
			want := rec
			want.Description, want.UpdatedBy, want.UpdatedAt = tt.wantDescription, patch.UpdatedBy, patch.UpdatedAt

			stored, err := repo.Patch(t.Context(), patch)
			require.NoError(t, err)
			assert.Equal(t, want, stored)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestPostgresRepository_Patch_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.Patch(t.Context(), Patch{ID: uuid.NewV4(), Description: new("Release builds")})

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_Delete(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insertRepository(t, repo, "internal")
	other := insertRepository(t, repo, "public")

	require.NoError(t, repo.Delete(t.Context(), rec.ID))

	_, err := repo.Get(t.Context(), rec.ID)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = repo.Get(t.Context(), other.ID)
	assert.NoError(t, err, "other repositories must be kept")
}

func TestPostgresRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	err := repo.Delete(t.Context(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrNotFound)
}
