package repository

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/databasetest"
)

// newTestRepo returns a repository on a new database, which holds no signing keys.
func newTestRepo(t *testing.T) *PostgresRepository {
	t.Helper()

	return NewPostgresRepository(databasetest.New(t))
}

var baseTime = time.Date(2026, time.December, 7, 12, 0, 0, 123456000, time.UTC)

// newRecord returns a record with the given name and a fingerprint of its own, created at the given time. Times
// have microsecond precision, like PostgreSQL timestamps, so records survive a round trip unchanged.
func newRecord(name string, createdAt time.Time) Record {
	actor := uuid.NewV4()

	return Record{
		ID:          uuid.NewV4(),
		Name:        name,
		Description: "Signs the\nreleases.",
		Fingerprint: strings.ToUpper(strings.ReplaceAll(uuid.NewV4().String(), "-", "")) + "01234567",
		Algorithm:   "rsa4096",
		UserIDs:     []string{"Releases <releases@example.org>", `Ops, "the team"`},
		ExpiresAt:   new(createdAt.Add(365 * 24 * time.Hour)),
		Origin:      "generated",
		PublicKey:   "-----BEGIN PGP PUBLIC KEY BLOCK-----\n...\n",
		// Not valid UTF-8, as a ciphertext isn't.
		SealedPrivateKey: []byte{0x00, 0xff, 0x80, 0x01},
		SecretID:         "0123456789abcdef",
		CreatedBy:        actor,
		UpdatedBy:        actor,
		CreatedAt:        createdAt,
		UpdatedAt:        createdAt,
	}
}

// insert stores rec and fails the test if it can't.
func insert(t *testing.T, repo *PostgresRepository, rec Record) Record {
	t.Helper()

	stored, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	return stored
}

func TestPostgresRepository_InsertAndGet(t *testing.T) {
	t.Parallel()
	never := newRecord("never", baseTime)
	never.ExpiresAt = nil
	never.Origin = "imported"
	single := newRecord("single", baseTime)
	single.UserIDs = []string{"Releases"}
	tests := map[string]Record{"expiring": newRecord("expiring", baseTime), "never": never, "single": single}
	for name, rec := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)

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
	insert(t, repo, newRecord("releases", baseTime))

	_, err := repo.Insert(t.Context(), newRecord("releases", baseTime))

	assert.ErrorIs(t, err, ErrDuplicateName)
}

func TestPostgresRepository_Insert_DuplicateFingerprint(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	first := insert(t, repo, newRecord("releases", baseTime))
	rec := newRecord("other", baseTime)
	rec.Fingerprint = first.Fingerprint

	_, err := repo.Insert(t.Context(), rec)

	assert.ErrorIs(t, err, ErrDuplicateFingerprint)
}

func TestPostgresRepository_Insert_InvalidOrigin(t *testing.T) {
	t.Parallel()
	for _, origin := range []string{"", "uploaded", "Generated"} {
		t.Run(origin, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := newRecord("releases", baseTime)
			rec.Origin = origin

			_, err := repo.Insert(t.Context(), rec)

			assert.ErrorIs(t, err, ErrInvalidOrigin)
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
		insert(t, repo, rec)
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

// replacing returns rec as a write that replaced the name and the description of old returns it.
func replacing(rec, old Record) Written {
	return Written{Record: rec, OldName: old.Name, OldDescription: old.Description}
}

func TestPostgresRepository_Update(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insert(t, repo, newRecord("releases", baseTime))
	update := Update{
		ID: rec.ID, Name: "nightly", Description: "", UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime.Add(time.Hour),
	}
	want := rec
	want.Name, want.Description = update.Name, update.Description
	want.UpdatedBy, want.UpdatedAt = update.UpdatedBy, update.UpdatedAt

	stored, err := repo.Update(t.Context(), update)
	require.NoError(t, err)
	assert.Equal(t, replacing(want, rec), stored)

	got, err := repo.Get(t.Context(), rec.ID)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// newKeyMaterial returns key material that differs from that of newRecord in every column, expiring at
// expiresAt.
func newKeyMaterial(expiresAt *time.Time) *KeyMaterial {
	return &KeyMaterial{
		ExpiresAt:        expiresAt,
		PublicKey:        "-----BEGIN PGP PUBLIC KEY BLOCK-----\nre-signed\n",
		SealedPrivateKey: []byte{0x80, 0x00, 0xfe},
		SecretID:         "fedcba9876543210",
	}
}

// withKey returns rec with the key material of key.
func withKey(rec Record, key *KeyMaterial) Record {
	rec.ExpiresAt, rec.PublicKey = key.ExpiresAt, key.PublicKey
	rec.SealedPrivateKey, rec.SecretID = key.SealedPrivateKey, key.SecretID

	return rec
}

// TestPostgresRepository_Update_Key checks that an update with key material rewrites it with the other columns,
// an expiry of never included.
func TestPostgresRepository_Update_Key(t *testing.T) {
	t.Parallel()
	for name, expiresAt := range map[string]*time.Time{"expiry": new(baseTime.Add(time.Hour)), "never": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := insert(t, repo, newRecord("releases", baseTime))
			update := Update{
				ID: rec.ID, Name: "nightly", Description: "Nightly", Key: newKeyMaterial(expiresAt),
				UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime.Add(time.Hour),
			}
			want := withKey(rec, update.Key)
			want.Name, want.Description = update.Name, update.Description
			want.UpdatedBy, want.UpdatedAt = update.UpdatedBy, update.UpdatedAt

			stored, err := repo.Update(t.Context(), update)
			require.NoError(t, err)
			assert.Equal(t, replacing(want, rec), stored)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestPostgresRepository_Update_DuplicateName(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	insert(t, repo, newRecord("nightly", baseTime))
	rec := insert(t, repo, newRecord("releases", baseTime))

	_, err := repo.Update(t.Context(), Update{ID: rec.ID, Name: "nightly"})

	assert.ErrorIs(t, err, ErrDuplicateName)
}

func TestPostgresRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.Update(t.Context(), Update{ID: uuid.NewV4(), Name: "releases"})

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		patchName       *string
		description     *string
		wantName        string
		wantDescription string
	}{
		{name: "name", patchName: new("nightly"), wantName: "nightly", wantDescription: "Signs the\nreleases."},
		{
			name: "description", description: new("Release\tbuilds\r\n"),
			wantName: "releases", wantDescription: "Release\tbuilds\r\n",
		},
		{name: "empty description", description: new(""), wantName: "releases", wantDescription: ""},
		{
			name: "both", patchName: new("nightly"), description: new("Nightly"),
			wantName: "nightly", wantDescription: "Nightly",
		},
		{name: "none", wantName: "releases", wantDescription: "Signs the\nreleases."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := insert(t, repo, newRecord("releases", baseTime))
			patch := Patch{
				ID: rec.ID, Name: tt.patchName, Description: tt.description,
				UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime.Add(time.Hour),
			}
			want := rec
			want.Name, want.Description = tt.wantName, tt.wantDescription
			want.UpdatedBy, want.UpdatedAt = patch.UpdatedBy, patch.UpdatedAt

			stored, err := repo.Patch(t.Context(), patch)
			require.NoError(t, err)
			assert.Equal(t, replacing(want, rec), stored)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

// TestPostgresRepository_Patch_Key checks that a patch with key material rewrites it and keeps the fields that it
// leaves out, and that one without keeps the key material, an expiry of never included.
func TestPostgresRepository_Patch_Key(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		expiresAt *time.Time
		key       *KeyMaterial
	}{
		{name: "expiry", expiresAt: new(baseTime), key: newKeyMaterial(new(baseTime.Add(time.Hour)))},
		{name: "never", expiresAt: new(baseTime), key: newKeyMaterial(nil)},
		{name: "from never", key: newKeyMaterial(new(baseTime.Add(time.Hour)))},
		{name: "kept never"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := newRecord("releases", baseTime)
			rec.ExpiresAt = tt.expiresAt
			rec = insert(t, repo, rec)
			patch := Patch{ID: rec.ID, Key: tt.key, UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime.Add(time.Hour)}
			want := rec
			if tt.key != nil {
				want = withKey(rec, tt.key)
			}
			want.UpdatedBy, want.UpdatedAt = patch.UpdatedBy, patch.UpdatedAt

			stored, err := repo.Patch(t.Context(), patch)
			require.NoError(t, err)
			assert.Equal(t, replacing(want, rec), stored)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

// TestPostgresRepository_ConcurrentWrites checks that a write that waits for another one returns what that one stored
// as the values that it replaced, and not those from before both.
func TestPostgresRepository_ConcurrentWrites(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		write func(ctx context.Context, repo *PostgresRepository, id uuid.UUID) (Written, error)
		// wantName and wantDescription are the values after both writes.
		wantName        string
		wantDescription string
	}{
		{
			name: "update",
			write: func(ctx context.Context, repo *PostgresRepository, id uuid.UUID) (Written, error) {
				return repo.Update(ctx, Update{ID: id, Name: "releases", Description: "Mine"})
			},
			wantName: "releases", wantDescription: "Mine",
		},
		{
			name: "patch of the same field",
			write: func(ctx context.Context, repo *PostgresRepository, id uuid.UUID) (Written, error) {
				return repo.Patch(ctx, Patch{ID: id, Name: new("releases")})
			},
			wantName: "releases", wantDescription: "Theirs",
		},
		{
			name: "patch of another field",
			write: func(ctx context.Context, repo *PostgresRepository, id uuid.UUID) (Written, error) {
				return repo.Patch(ctx, Patch{ID: id, Key: newKeyMaterial(nil)})
			},
			wantName: "nightly", wantDescription: "Theirs",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			repo := NewPostgresRepository(db)
			rec := insert(t, repo, newRecord("releases", baseTime))
			tx, err := db.BeginTxx(t.Context(), nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			_, err = NewPostgresRepository(tx).Update(t.Context(),
				Update{ID: rec.ID, Name: "nightly", Description: "Theirs"})
			require.NoError(t, err)

			var written Written
			var writeErr error
			var wg sync.WaitGroup
			wg.Go(func() { written, writeErr = tt.write(t.Context(), repo, rec.ID) })
			waitForBlocked(t, tx)
			require.NoError(t, tx.Commit())
			wg.Wait()

			require.NoError(t, writeErr)
			assert.Equal(t, "nightly", written.OldName)
			assert.Equal(t, "Theirs", written.OldDescription)
			assert.Equal(t, tt.wantName, written.Name)
			assert.Equal(t, tt.wantDescription, written.Description)
		})
	}
}

// waitForBlocked waits until a query on another connection waits for a lock that tx holds. It asks on tx, since the
// test's pool has no third connection.
func waitForBlocked(t *testing.T, tx *sqlx.Tx) {
	t.Helper()

	require.Eventually(t, func() bool {
		var blocked bool
		err := tx.GetContext(t.Context(), &blocked, `
			SELECT EXISTS (SELECT FROM pg_locks
			WHERE NOT granted AND pg_backend_pid() = ANY (pg_blocking_pids(pid)))`)

		return err == nil && blocked
	}, 10*time.Second, 20*time.Millisecond)
}

func TestPostgresRepository_Patch_DuplicateName(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	insert(t, repo, newRecord("nightly", baseTime))
	rec := insert(t, repo, newRecord("releases", baseTime))

	_, err := repo.Patch(t.Context(), Patch{ID: rec.ID, Name: new("nightly")})

	assert.ErrorIs(t, err, ErrDuplicateName)
}

func TestPostgresRepository_Patch_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.Patch(t.Context(), Patch{ID: uuid.NewV4(), Description: new("Releases")})

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_Delete(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := insert(t, repo, newRecord("releases", baseTime))
	other := insert(t, repo, newRecord("nightly", baseTime))

	require.NoError(t, repo.Delete(t.Context(), rec.ID))

	_, err := repo.Get(t.Context(), rec.ID)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = repo.Get(t.Context(), other.ID)
	assert.NoError(t, err, "other signing keys must be kept")
}

func TestPostgresRepository_Delete_InUse(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresRepository(db)
	rec := insert(t, repo, newRecord("releases", baseTime))
	// A repository row, which the repository feature owns, linking the key.
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO repositories (id, name, format, description, signing_key_id, created_by, updated_by, created_at,
			updated_at)
		VALUES ($1, 'internal', 'deb', '', $2, $1, $1, now(), now())`,
		uuid.NewV4(), rec.ID)
	require.NoError(t, err)

	err = repo.Delete(t.Context(), rec.ID)
	require.ErrorIs(t, err, ErrInUse)

	_, err = repo.Get(t.Context(), rec.ID)
	assert.NoError(t, err, "a linked signing key must be kept")
}

func TestPostgresRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	err := repo.Delete(t.Context(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresRepository_ListSecretIDs(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	got, err := repo.ListSecretIDs(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got)

	for i, secretID := range []string{"bbbbbbbbbbbbbbbb", "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"} {
		rec := newRecord(string(rune('a'+i)), baseTime)
		rec.SecretID = secretID
		insert(t, repo, rec)
	}

	got, err = repo.ListSecretIDs(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"}, got)
}
