package repository

import (
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/databasetest"
)

// newTestRepo returns a repository on a new, empty database.
func newTestRepo(t *testing.T) *PostgresIdentityRepository {
	t.Helper()

	return NewPostgresIdentityRepository(databasetest.New(t))
}

// newRecord returns a record created at the given time. Times have microsecond precision,
// like PostgreSQL timestamps, so records survive a round trip unchanged.
func newRecord(username string, createdAt time.Time) IdentityRecord {
	actor := uuid.NewV4()

	return IdentityRecord{
		ID:          uuid.NewV4(),
		Username:    username,
		DisplayName: "Display " + username,
		CreatedBy:   actor,
		UpdatedBy:   actor,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}
}

var baseTime = time.Date(2026, time.October, 24, 12, 0, 0, 123456000, time.UTC)

func TestPostgresIdentityRepository_InsertAndGet(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	rec.DisabledAt = new(baseTime.Add(time.Minute))

	stored, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)
	assert.Equal(t, rec, stored)

	got, err := repo.Get(t.Context(), rec.ID)
	require.NoError(t, err)
	assert.Equal(t, rec, got)
}

func TestPostgresIdentityRepository_Insert_DuplicateUsername(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	_, err := repo.Insert(t.Context(), newRecord("ada", baseTime))
	require.NoError(t, err)

	_, err = repo.Insert(t.Context(), newRecord("ada", baseTime))

	assert.ErrorIs(t, err, ErrDuplicateUsername)
}

func TestPostgresIdentityRepository_Get_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.Get(t.Context(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresIdentityRepository_GetByUsername(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	for _, r := range []IdentityRecord{newRecord("ada.lovelace", baseTime), rec} {
		_, err := repo.Insert(t.Context(), r)
		require.NoError(t, err)
	}

	got, err := repo.GetByUsername(t.Context(), "ada")
	require.NoError(t, err)
	assert.Equal(t, rec, got)
}

func TestPostgresIdentityRepository_GetByUsername_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, err := repo.GetByUsername(t.Context(), "ada")

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresIdentityRepository_ListAll(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	first := newRecord("first", baseTime)
	second := newRecord("second", baseTime.Add(time.Minute))
	third := newRecord("third", baseTime.Add(2*time.Minute))
	// Inserted out of order, so the result order can only come from the creation time.
	for _, rec := range []IdentityRecord{second, third, first} {
		_, err := repo.Insert(t.Context(), rec)
		require.NoError(t, err)
	}

	got, err := repo.ListAll(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []IdentityRecord{first, second, third}, got)
}

func TestPostgresIdentityRepository_ListAll_Empty(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	got, err := repo.ListAll(t.Context())
	require.NoError(t, err)

	assert.Empty(t, got)
}

func TestPostgresIdentityRepository_ListMemberships(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	repo := NewPostgresIdentityRepository(db)
	ada := newRecord("ada", baseTime)
	grace := newRecord("grace", baseTime)
	margaret := newRecord("margaret", baseTime)
	for _, rec := range []IdentityRecord{ada, grace, margaret} {
		_, err := repo.Insert(t.Context(), rec)
		require.NoError(t, err)
	}
	maintainers := insertGroup(t, db, "maintainers", ada.ID, grace.ID)
	reviewers := insertGroup(t, db, "reviewers", ada.ID, margaret.ID)

	got, err := repo.ListMemberships(t.Context(), []uuid.UUID{ada.ID, grace.ID})
	require.NoError(t, err)

	assert.ElementsMatch(t, []MembershipRecord{
		{IdentityID: ada.ID, GroupID: maintainers},
		{IdentityID: ada.ID, GroupID: reviewers},
		{IdentityID: grace.ID, GroupID: maintainers},
	}, got)
}

func TestPostgresIdentityRepository_ListMemberships_None(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	tests := []struct {
		name string
		ids  []uuid.UUID
	}{
		{name: "no IDs", ids: []uuid.UUID{}},
		{name: "nil", ids: nil},
		{name: "not a member", ids: []uuid.UUID{uuid.NewV4()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := repo.ListMemberships(t.Context(), tt.ids)
			require.NoError(t, err)

			assert.Empty(t, got)
		})
	}
}

// insertGroup stores a group with the identities as members and returns its ID. The tables belong to the
// group feature, so the rows are written directly.
func insertGroup(t *testing.T, db *sqlx.DB, name string, members ...uuid.UUID) uuid.UUID {
	t.Helper()

	id := uuid.NewV4()
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO groups (id, name, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, $1, $1, $3, $3)`,
		id, name, baseTime,
	)
	require.NoError(t, err)
	for _, member := range members {
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO group_members (group_id, identity_id, created_by, created_at) VALUES ($1, $2, $2, $3)`,
			id, member, baseTime,
		)
		require.NoError(t, err)
	}

	return id
}

func TestPostgresIdentityRepository_Update(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	update := IdentityRecord{
		ID:          rec.ID,
		Username:    "ada-lovelace",
		DisplayName: "Ada Lovelace",
		UpdatedBy:   uuid.NewV4(),
		UpdatedAt:   baseTime.Add(time.Hour),
		// Immutable: must not overwrite the stored values.
		CreatedBy: uuid.NewV4(),
		CreatedAt: baseTime.Add(time.Hour),
	}
	want := update
	want.CreatedBy, want.CreatedAt = rec.CreatedBy, rec.CreatedAt

	stored, changed, err := repo.Update(t.Context(), update)
	require.NoError(t, err)
	assert.False(t, changed, "the identity stays enabled")
	assert.Equal(t, want, stored)

	got, err := repo.Get(t.Context(), rec.ID)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestPostgresIdentityRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, _, err := repo.Update(t.Context(), newRecord("ada", baseTime))

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresIdentityRepository_Update_DuplicateUsername(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	_, err := repo.Insert(t.Context(), newRecord("ada", baseTime))
	require.NoError(t, err)
	grace := newRecord("grace", baseTime)
	_, err = repo.Insert(t.Context(), grace)
	require.NoError(t, err)

	grace.Username = "ada"
	_, _, err = repo.Update(t.Context(), grace)

	assert.ErrorIs(t, err, ErrDuplicateUsername)
}

func TestPostgresIdentityRepository_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		patch func(p *IdentityPatch)
		want  func(rec *IdentityRecord)
	}{
		{
			name:  "username",
			patch: func(p *IdentityPatch) { p.Username = new("ada-lovelace") },
			want:  func(rec *IdentityRecord) { rec.Username = "ada-lovelace" },
		},
		{
			name:  "display name",
			patch: func(p *IdentityPatch) { p.DisplayName = new("Ada Lovelace") },
			want:  func(rec *IdentityRecord) { rec.DisplayName = "Ada Lovelace" },
		},
		{
			name: "both",
			patch: func(p *IdentityPatch) {
				p.Username, p.DisplayName = new("ada-lovelace"), new("Ada Lovelace")
			},
			want: func(rec *IdentityRecord) { rec.Username, rec.DisplayName = "ada-lovelace", "Ada Lovelace" },
		},
		{name: "none", patch: func(*IdentityPatch) {}, want: func(*IdentityRecord) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			rec := newRecord("ada", baseTime)
			_, err := repo.Insert(t.Context(), rec)
			require.NoError(t, err)

			patch := IdentityPatch{ID: rec.ID, UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime.Add(time.Hour)}
			tt.patch(&patch)
			want := rec
			want.UpdatedBy, want.UpdatedAt = patch.UpdatedBy, patch.UpdatedAt
			tt.want(&want)

			stored, changed, err := repo.Patch(t.Context(), patch)
			require.NoError(t, err)
			assert.False(t, changed, "the identity stays enabled")
			assert.Equal(t, want, stored)

			got, err := repo.Get(t.Context(), rec.ID)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

// TestPostgresIdentityRepository_Disable checks what an update and a patch do to DisabledAt, and that they report
// whether they disabled or enabled the identity: disabling a disabled one keeps its time.
func TestPostgresIdentityRepository_Disable(t *testing.T) {
	t.Parallel()
	earlier, later := new(baseTime.Add(time.Minute)), new(baseTime.Add(time.Hour))
	tests := []struct {
		name        string
		before      *time.Time
		set         *time.Time
		want        *time.Time
		wantChanged bool
	}{
		{name: "disable", set: later, want: later, wantChanged: true},
		{name: "disable a disabled one", before: earlier, set: later, want: earlier},
		{name: "enable", before: earlier, wantChanged: true},
		{name: "enable an enabled one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			updated, patched := newRecord("updated", baseTime), newRecord("patched", baseTime)
			for _, rec := range []*IdentityRecord{&updated, &patched} {
				rec.DisabledAt = tt.before
				_, err := repo.Insert(t.Context(), *rec)
				require.NoError(t, err)
			}

			updated.DisabledAt = tt.set
			got, changed, err := repo.Update(t.Context(), updated)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.DisabledAt, "update")
			assert.Equal(t, tt.wantChanged, changed, "update")

			got, changed, err = repo.Patch(t.Context(), IdentityPatch{ID: patched.ID, DisabledAt: &tt.set})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.DisabledAt, "patch")
			assert.Equal(t, tt.wantChanged, changed, "patch")
		})
	}
}

// TestPostgresIdentityRepository_Patch_KeepsDisabledAt checks that a patch of another field neither enables a
// disabled identity nor reports a change.
func TestPostgresIdentityRepository_Patch_KeepsDisabledAt(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	rec.DisabledAt = new(baseTime)
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	got, changed, err := repo.Patch(t.Context(), IdentityPatch{ID: rec.ID, DisplayName: new("Ada")})
	require.NoError(t, err)

	assert.Equal(t, rec.DisabledAt, got.DisabledAt)
	assert.False(t, changed)
}

// TestPostgresIdentityRepository_Disable_Concurrent checks that of several patches that disable an identity at the
// same time, exactly one reports that it did, and that all return its time.
func TestPostgresIdentityRepository_Disable_Concurrent(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	const patches = 5
	var (
		wg      sync.WaitGroup
		stored  [patches]IdentityRecord
		changed [patches]bool
		errs    [patches]error
	)
	for i := range patches {
		at := new(baseTime.Add(time.Duration(i) * time.Minute))
		wg.Go(func() {
			stored[i], changed[i], errs[i] = repo.Patch(t.Context(), IdentityPatch{ID: rec.ID, DisabledAt: &at})
		})
	}
	wg.Wait()

	disablings := 0
	for i := range patches {
		require.NoError(t, errs[i])
		assert.Equal(t, stored[0].DisabledAt, stored[i].DisabledAt)
		if changed[i] {
			disablings++
		}
	}
	assert.Equal(t, 1, disablings)
}

// TestPostgresIdentityRepository_Patch_Concurrent checks that concurrent patches of different fields both
// survive, which reading the record, changing it and writing it back wouldn't guarantee.
func TestPostgresIdentityRepository_Patch_Concurrent(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	patches := []IdentityPatch{
		{ID: rec.ID, Username: new("ada-lovelace"), UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime},
		{ID: rec.ID, DisplayName: new("Ada Lovelace"), UpdatedBy: uuid.NewV4(), UpdatedAt: baseTime},
	}
	var wg sync.WaitGroup
	errs := make([]error, len(patches))
	for i, patch := range patches {
		wg.Go(func() { _, _, errs[i] = repo.Patch(t.Context(), patch) })
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	got, err := repo.Get(t.Context(), rec.ID)
	require.NoError(t, err)
	assert.Equal(t, "ada-lovelace", got.Username)
	assert.Equal(t, "Ada Lovelace", got.DisplayName)
}

func TestPostgresIdentityRepository_Patch_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	_, _, err := repo.Patch(t.Context(), IdentityPatch{ID: uuid.NewV4(), DisplayName: new("Ada")})

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresIdentityRepository_Patch_DuplicateUsername(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	_, err := repo.Insert(t.Context(), newRecord("ada", baseTime))
	require.NoError(t, err)
	grace := newRecord("grace", baseTime)
	_, err = repo.Insert(t.Context(), grace)
	require.NoError(t, err)

	_, _, err = repo.Patch(t.Context(), IdentityPatch{ID: grace.ID, Username: new("ada")})

	assert.ErrorIs(t, err, ErrDuplicateUsername)
}

func TestPostgresIdentityRepository_Delete(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	rec := newRecord("ada", baseTime)
	_, err := repo.Insert(t.Context(), rec)
	require.NoError(t, err)

	require.NoError(t, repo.Delete(t.Context(), rec.ID))

	_, err = repo.Get(t.Context(), rec.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestPostgresIdentityRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)

	err := repo.Delete(t.Context(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrNotFound)
}
