package repository

import (
	"context"
	"math"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
)

// newTestRepo returns a repository on a new database, which holds no repositories.
func newTestRepo(t *testing.T) *PostgresRepository {
	t.Helper()

	return NewPostgresRepository(databasetest.New(t))
}

// insertSigningKey stores a signing key row, which the signing key feature owns, and returns its ID.
func insertSigningKey(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()

	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO signing_keys (id, name, description, fingerprint, algorithm, user_ids, origin, public_key,
			sealed_private_key, secret_id, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, '', $3, 'rsa4096', '{}', 'generated', '', '\x00', 'secret', $1, $1, now(), now())`,
		id, id.String(), id.String())
	require.NoError(t, err)

	return id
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

func TestPostgresRepository_Insert_SigningKey(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresRepository(db)
	rec := newRecord("internal", baseTime)
	rec.SigningKeyID = new(insertSigningKey(t, db))

	stored, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)
	assert.Equal(t, rec, stored)

	got, err := repo.Get(t.Context(), rec.ID)
	require.NoError(t, err)
	assert.Equal(t, rec, got)
}

func TestPostgresRepository_Insert_SigningKeyNotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("internal", baseTime)
	rec.SigningKeyID = new(uuid.NewV4())

	_, err := repo.Insert(t.Context(), rec)

	assert.ErrorIs(t, err, ErrSigningKeyNotFound)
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

func TestPostgresRepository_GetByName(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	want := insertRepository(t, repo, "internal")
	insertRepository(t, repo, "public")

	got, err := repo.GetByName(t.Context(), "internal")
	require.NoError(t, err)

	assert.Equal(t, want, got)
}

func TestPostgresRepository_GetByName_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	insertRepository(t, repo, "internal")

	_, err := repo.GetByName(t.Context(), "Internal")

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
	tests := []struct {
		name string
		// linked and link say whether the repository links a key before and after the update, and same that it
		// links the same key after it.
		linked, link, same bool
		wantChanged        bool
	}{
		{name: "keep unlinked"},
		{name: "link", link: true, wantChanged: true},
		{name: "unlink", linked: true, wantChanged: true},
		{name: "relink", linked: true, link: true, wantChanged: true},
		{name: "keep linked", linked: true, link: true, same: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			repo := NewPostgresRepository(db)
			rec := newRecord("internal", baseTime)
			if tt.linked {
				rec.SigningKeyID = new(insertSigningKey(t, db))
			}
			rec, err := repo.Insert(t.Context(), rec)
			require.NoError(t, err)

			update := Update{
				ID:          rec.ID,
				Description: "",
				UpdatedBy:   uuid.NewV4(),
				UpdatedAt:   baseTime.Add(time.Hour),
			}
			switch {
			case tt.same:
				update.SigningKeyID = new(*rec.SigningKeyID)
			case tt.link:
				update.SigningKeyID = new(insertSigningKey(t, db))
			}
			want := rec
			want.Description, want.SigningKeyID = update.Description, update.SigningKeyID
			want.UpdatedBy, want.UpdatedAt = update.UpdatedBy, update.UpdatedAt

			stored, changed, err := repo.Update(t.Context(), update)
			require.NoError(t, err)
			assert.Equal(t, want, stored)
			assert.Equal(t, tt.wantChanged, changed)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestPostgresRepository_Update_SigningKeyNotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insertRepository(t, repo, "internal")

	_, _, err := repo.Update(t.Context(), Update{ID: rec.ID, SigningKeyID: new(uuid.NewV4())})

	assert.ErrorIs(t, err, ErrSigningKeyNotFound)
}

func TestPostgresRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, _, err := repo.Update(t.Context(), Update{ID: uuid.NewV4()})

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

			stored, changed, err := repo.Patch(t.Context(), patch)
			require.NoError(t, err)
			assert.Equal(t, want, stored)
			assert.False(t, changed, "the signing key changed")

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestPostgresRepository_Patch_SigningKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// patch returns the patch's SigningKeyID for the repository's key and another one.
		patch func(linked, other uuid.UUID) **uuid.UUID
		// want returns the key that the repository links afterwards.
		want        func(linked, other uuid.UUID) *uuid.UUID
		wantChanged bool
	}{
		{
			name:  "keep",
			patch: func(uuid.UUID, uuid.UUID) **uuid.UUID { return nil },
			want:  func(linked, _ uuid.UUID) *uuid.UUID { return &linked },
		},
		{
			name:  "same",
			patch: func(linked, _ uuid.UUID) **uuid.UUID { return new(&linked) },
			want:  func(linked, _ uuid.UUID) *uuid.UUID { return &linked },
		},
		{
			name:        "unlink",
			patch:       func(uuid.UUID, uuid.UUID) **uuid.UUID { return new((*uuid.UUID)(nil)) },
			want:        func(uuid.UUID, uuid.UUID) *uuid.UUID { return nil },
			wantChanged: true,
		},
		{
			name:        "relink",
			patch:       func(_, other uuid.UUID) **uuid.UUID { return new(&other) },
			want:        func(_, other uuid.UUID) *uuid.UUID { return &other },
			wantChanged: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			repo := NewPostgresRepository(db)
			linked, other := insertSigningKey(t, db), insertSigningKey(t, db)
			rec := newRecord("internal", baseTime)
			rec.SigningKeyID = &linked
			rec, err := repo.Insert(t.Context(), rec)
			require.NoError(t, err)

			patch := Patch{
				ID: rec.ID, SigningKeyID: tt.patch(linked, other), UpdatedBy: uuid.NewV4(),
				UpdatedAt: baseTime.Add(time.Hour),
			}
			want := rec
			want.SigningKeyID, want.UpdatedBy, want.UpdatedAt = tt.want(linked, other), patch.UpdatedBy, patch.UpdatedAt

			stored, changed, err := repo.Patch(t.Context(), patch)
			require.NoError(t, err)
			assert.Equal(t, want, stored)
			assert.Equal(t, tt.wantChanged, changed)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestPostgresRepository_Patch_SigningKeyNotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insertRepository(t, repo, "internal")

	_, _, err := repo.Patch(t.Context(), Patch{ID: rec.ID, SigningKeyID: new(new(uuid.NewV4()))})

	assert.ErrorIs(t, err, ErrSigningKeyNotFound)
}

func TestPostgresRepository_Patch_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, _, err := repo.Patch(t.Context(), Patch{ID: uuid.NewV4(), Description: new("Release builds")})

	assert.ErrorIs(t, err, ErrNotFound)
}

// TestPostgresRepository_Lock checks that a locked repository holds off a patch until the lock's transaction ends,
// but not a distribution that refers to it.
func TestPostgresRepository_Lock(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresRepository(db)
	rec := insertRepository(t, repo, "internal")
	locked := make(chan error, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
			locked <- repo.Lock(ctx, rec.ID)
			<-release
			return nil
		})
	}()
	require.NoError(t, <-locked)

	insertDistribution(t, repo, newDistribution(rec.ID, "stable", baseTime))
	patched := make(chan error, 1)
	go func() {
		_, _, err := repo.Patch(t.Context(), Patch{ID: rec.ID, Description: new("Patched."), UpdatedAt: baseTime})
		patched <- err
	}()
	select {
	case err := <-patched:
		t.Fatalf("the patch didn't wait for the lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)

	require.NoError(t, <-done)
	require.NoError(t, <-patched)
}

func TestPostgresRepository_Lock_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	assert.ErrorIs(t, repo.Lock(t.Context(), uuid.NewV4()), ErrNotFound)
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

func TestPostgresRepository_Delete_KeepsSigningKey(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresRepository(db)
	keyID := insertSigningKey(t, db)
	rec := newRecord("internal", baseTime)
	rec.SigningKeyID = &keyID
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	require.NoError(t, repo.Delete(t.Context(), rec.ID))

	var keys int
	require.NoError(t, db.GetContext(t.Context(), &keys, `SELECT count(*) FROM signing_keys WHERE id = $1`, keyID))
	assert.Equal(t, 1, keys, "deleting a repository must keep its signing key")
}

func TestPostgresRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	err := repo.Delete(t.Context(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrNotFound)
}

// newDistribution returns a distribution record of the repository with the given name, created at the given
// time.
func newDistribution(repositoryID uuid.UUID, name string, createdAt time.Time) DistributionRecord {
	actor := uuid.NewV4()

	return DistributionRecord{
		RepositoryID: repositoryID, Name: name, MaxVersions: 3,
		CreatedBy: actor, UpdatedBy: actor, CreatedAt: createdAt, UpdatedAt: createdAt,
	}
}

// insertDistribution stores a new distribution record and fails the test if it can't.
func insertDistribution(t *testing.T, repo *PostgresRepository, rec DistributionRecord) {
	t.Helper()

	_, err := repo.InsertDistribution(t.Context(), rec)
	require.NoError(t, err)
}

func TestPostgresRepository_Delete_RemovesDistributions(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insertRepository(t, repo, "internal")
	insertDistribution(t, repo, newDistribution(rec.ID, "stable", baseTime))
	other := insertRepository(t, repo, "public")
	kept := newDistribution(other.ID, "stable", baseTime)
	insertDistribution(t, repo, kept)

	require.NoError(t, repo.Delete(t.Context(), rec.ID))

	got, err := repo.ListDistributions(t.Context(), rec.ID, 0, 10)
	require.NoError(t, err)
	assert.Empty(t, got, "the repository's distribution records must be deleted with it")
	got, err = repo.ListDistributions(t.Context(), other.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, []DistributionRecord{kept}, got, "the distributions of other repositories must be kept")
}

func TestPostgresRepository_InsertDistribution(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newDistribution(insertRepository(t, repo, "internal").ID, "stable", baseTime)

	stored, err := repo.InsertDistribution(t.Context(), rec)
	require.NoError(t, err)

	assert.Equal(t, rec, stored)
}

func TestPostgresRepository_InsertDistribution_DuplicateName(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")
	first := newDistribution(repository.ID, "stable", baseTime)
	insertDistribution(t, repo, first)

	_, err := repo.InsertDistribution(t.Context(), newDistribution(repository.ID, "stable", baseTime.Add(time.Hour)))

	require.ErrorIs(t, err, ErrDuplicateDistributionName)
	got, err := repo.ListDistributions(t.Context(), repository.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, []DistributionRecord{first}, got, "the existing distribution record must be kept unchanged")
}

// TestPostgresRepository_InsertDistribution_SameNameInTwoRepositories checks that a distribution name is
// unique only within its repository.
func TestPostgresRepository_InsertDistribution_SameNameInTwoRepositories(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	first := newDistribution(insertRepository(t, repo, "internal").ID, "stable", baseTime)
	second := newDistribution(insertRepository(t, repo, "public").ID, "stable", baseTime)

	insertDistribution(t, repo, first)
	_, err := repo.InsertDistribution(t.Context(), second)

	assert.NoError(t, err)
}

func TestPostgresRepository_InsertDistribution_RepositoryNotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.InsertDistribution(t.Context(), newDistribution(uuid.NewV4(), "stable", baseTime))

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_ListDistributions(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")
	// Named against their creation order, so the result order can only come from the creation time.
	first := newDistribution(repository.ID, "c", baseTime)
	second := newDistribution(repository.ID, "b", baseTime.Add(time.Minute))
	third := newDistribution(repository.ID, "a", baseTime.Add(2*time.Minute))
	// Inserted out of order too.
	for _, rec := range []DistributionRecord{second, third, first} {
		insertDistribution(t, repo, rec)
	}
	// A distribution of another repository, which must not be listed.
	insertDistribution(t, repo, newDistribution(insertRepository(t, repo, "public").ID, "c", baseTime))

	tests := []struct {
		name   string
		offset int
		limit  int
		want   []DistributionRecord
	}{
		{name: "all", offset: 0, limit: 10, want: []DistributionRecord{first, second, third}},
		{name: "limited", offset: 0, limit: 2, want: []DistributionRecord{first, second}},
		{name: "offset", offset: 1, limit: 1, want: []DistributionRecord{second}},
		{name: "past the end", offset: 3, limit: 10, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := repo.ListDistributions(t.Context(), repository.ID, tt.offset, tt.limit)
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPostgresRepository_ListDistributions_SameTime checks that distributions created at the same time are
// ordered by name, so that pages don't overlap.
func TestPostgresRepository_ListDistributions_SameTime(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")
	b := newDistribution(repository.ID, "b", baseTime)
	a := newDistribution(repository.ID, "a", baseTime)
	insertDistribution(t, repo, b)
	insertDistribution(t, repo, a)

	got, err := repo.ListDistributions(t.Context(), repository.ID, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, []DistributionRecord{a, b}, got)
}

func TestPostgresRepository_ListDistributions_Empty(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")

	got, err := repo.ListDistributions(t.Context(), repository.ID, 0, 10)
	require.NoError(t, err)

	assert.Empty(t, got)
}

func TestPostgresRepository_GetDistribution(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")
	want := newDistribution(repository.ID, "stable", baseTime)
	insertDistribution(t, repo, want)
	insertDistribution(t, repo, newDistribution(repository.ID, "testing", baseTime))
	// The same name in another repository, which must not be returned.
	other := insertRepository(t, repo, "public")
	insertDistribution(t, repo, newDistribution(other.ID, "stable", baseTime.Add(time.Hour)))

	got, err := repo.GetDistribution(t.Context(), repository.ID, "stable")
	require.NoError(t, err)

	assert.Equal(t, want, got)
}

func TestPostgresRepository_GetDistribution_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")

	_, err := repo.GetDistribution(t.Context(), repository.ID, "stable")

	assert.ErrorIs(t, err, ErrDistributionNotFound)
}

func TestPostgresRepository_PatchDistribution(t *testing.T) {
	t.Parallel()
	updatedBy := uuid.NewV4()
	updatedAt := baseTime.Add(time.Hour)
	tests := []struct {
		name        string
		maxVersions *int
		want        int
	}{
		{name: "limit", maxVersions: new(math.MaxInt32), want: math.MaxInt32},
		{name: "no limit", maxVersions: new(0), want: 0},
		{name: "unset", maxVersions: nil, want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			repository := insertRepository(t, repo, "internal")
			want := newDistribution(repository.ID, "stable", baseTime)
			insertDistribution(t, repo, want)
			// Another name, and the same name in another repository, which must be kept.
			kept := newDistribution(repository.ID, "testing", baseTime)
			insertDistribution(t, repo, kept)
			otherKept := newDistribution(insertRepository(t, repo, "public").ID, "stable", baseTime)
			insertDistribution(t, repo, otherKept)

			got, err := repo.PatchDistribution(t.Context(), DistributionPatch{
				RepositoryID: repository.ID, Name: "stable", MaxVersions: tt.maxVersions,
				UpdatedBy: updatedBy, UpdatedAt: updatedAt,
			})
			require.NoError(t, err)

			want.MaxVersions, want.UpdatedBy, want.UpdatedAt = tt.want, updatedBy, updatedAt
			assert.Equal(t, want, got)
			for _, want := range []DistributionRecord{want, kept, otherKept} {
				got, err := repo.GetDistribution(t.Context(), want.RepositoryID, want.Name)
				require.NoError(t, err)
				assert.Equal(t, want, got)
			}
		})
	}
}

func TestPostgresRepository_PatchDistribution_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")

	_, err := repo.PatchDistribution(t.Context(), DistributionPatch{
		RepositoryID: repository.ID, Name: "stable", MaxVersions: new(1), UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime,
	})

	assert.ErrorIs(t, err, ErrDistributionNotFound)
}

func TestPostgresRepository_DeleteDistribution(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")
	insertDistribution(t, repo, newDistribution(repository.ID, "testing", baseTime))
	kept := newDistribution(repository.ID, "stable", baseTime)
	insertDistribution(t, repo, kept)
	// The same name in another repository, which must be kept.
	other := insertRepository(t, repo, "public")
	otherKept := newDistribution(other.ID, "testing", baseTime)
	insertDistribution(t, repo, otherKept)

	require.NoError(t, repo.DeleteDistribution(t.Context(), repository.ID, "testing"))

	got, err := repo.ListDistributions(t.Context(), repository.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, []DistributionRecord{kept}, got)
	got, err = repo.ListDistributions(t.Context(), other.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, []DistributionRecord{otherKept}, got)
}

func TestPostgresRepository_DeleteDistribution_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")

	err := repo.DeleteDistribution(t.Context(), repository.ID, "stable")

	assert.ErrorIs(t, err, ErrDistributionNotFound)
}

func TestPostgresRepository_ListDistributionNames(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repository := insertRepository(t, repo, "internal")
	insertDistribution(t, repo, newDistribution(repository.ID, "testing", baseTime))
	insertDistribution(t, repo, newDistribution(repository.ID, "stable", baseTime.Add(time.Hour)))
	insertDistribution(t, repo, newDistribution(insertRepository(t, repo, "public").ID, "unstable", baseTime))

	got, err := repo.ListDistributionNames(t.Context(), repository.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"stable", "testing"}, got)

	got, err = repo.ListDistributionNames(t.Context(), insertRepository(t, repo, "empty").ID)
	require.NoError(t, err)
	assert.Empty(t, got)
}

// TestPostgresRepository_ListVersionLimits checks that only the limits of the distributions asked for are listed,
// without those that are unlimited, missing or in another repository.
func TestPostgresRepository_ListVersionLimits(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	limited := func(repositoryID uuid.UUID, name string, limit int) DistributionRecord {
		rec := newDistribution(repositoryID, name, baseTime)
		rec.MaxVersions = limit
		return rec
	}
	internal := insertRepository(t, repo, "internal")
	insertDistribution(t, repo, limited(internal.ID, "stable", 3))
	insertDistribution(t, repo, limited(internal.ID, "testing", 1))
	insertDistribution(t, repo, limited(internal.ID, "unstable", 0))
	insertDistribution(t, repo, limited(internal.ID, "nightly", 5))
	insertDistribution(t, repo, limited(insertRepository(t, repo, "public").ID, "missing", 7))

	got, err := repo.ListVersionLimits(t.Context(), internal.ID, []string{"stable", "testing", "unstable", "missing"})
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"stable": 3, "testing": 1}, got)

	got, err = repo.ListVersionLimits(t.Context(), internal.ID, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestPostgresRepository_ListDistributionNamesOf(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	internal := insertRepository(t, repo, "internal")
	insertDistribution(t, repo, newDistribution(internal.ID, "testing", baseTime))
	insertDistribution(t, repo, newDistribution(internal.ID, "stable", baseTime.Add(time.Hour)))
	public := insertRepository(t, repo, "public")
	insertDistribution(t, repo, newDistribution(public.ID, "unstable", baseTime))
	// Neither listed nor asked for.
	insertDistribution(t, repo, newDistribution(insertRepository(t, repo, "other").ID, "stable", baseTime))
	empty := insertRepository(t, repo, "empty")

	got, err := repo.ListDistributionNamesOf(t.Context(), []uuid.UUID{internal.ID, public.ID, empty.ID})
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID][]string{
		internal.ID: {"stable", "testing"},
		public.ID:   {"unstable"},
	}, got)

	got, err = repo.ListDistributionNamesOf(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

// TestPostgresRepository_InTransactorRun checks that the repository takes part in the transaction of
// database.Transactor.Run: a failing distribution rolls the repository back with it.
func TestPostgresRepository_InTransactorRun(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresRepository(db)
	rec := newRecord("internal", baseTime)

	err := database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		_, err := repo.Insert(ctx, rec)
		require.NoError(t, err)
		_, err = repo.InsertDistribution(ctx, newDistribution(rec.ID, "stable", baseTime))
		require.NoError(t, err)
		_, err = repo.InsertDistribution(ctx, newDistribution(rec.ID, "stable", baseTime))
		return err
	})

	require.ErrorIs(t, err, ErrDuplicateDistributionName)
	_, err = repo.Get(t.Context(), rec.ID)
	require.ErrorIs(t, err, ErrNotFound)
}
