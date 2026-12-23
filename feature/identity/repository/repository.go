// Package repository persists identities.
package repository

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"pkgsilo/core/database"
)

// IdentityRepository stores identity records.
type IdentityRepository interface {
	// Insert stores a new record and returns it as stored.
	Insert(ctx context.Context, rec IdentityRecord) (IdentityRecord, error)
	// Get returns the record with the given ID.
	Get(ctx context.Context, id uuid.UUID) (IdentityRecord, error)
	// GetByUsername returns the record with the given username.
	GetByUsername(ctx context.Context, username string) (IdentityRecord, error)
	// ListAll returns all records, ordered by creation time.
	ListAll(ctx context.Context) ([]IdentityRecord, error)
	// ListMemberships returns the group memberships of the identities with the given IDs, in one query.
	ListMemberships(ctx context.Context, identityIDs []uuid.UUID) ([]MembershipRecord, error)
	// Update overwrites the username, display name, DisabledAt, UpdatedBy and UpdatedAt of the record with
	// rec.ID and returns it as stored, and whether that disabled or enabled the identity. A record that is
	// disabled already keeps its DisabledAt unless rec's is nil. CreatedBy and CreatedAt are immutable and
	// ignored.
	Update(ctx context.Context, rec IdentityRecord) (IdentityRecord, bool, error)
	// Patch overwrites the fields that patch sets, UpdatedBy and UpdatedAt of the record with patch.ID and
	// returns it as stored, and whether that disabled or enabled the identity. A record that is disabled
	// already keeps its DisabledAt unless the patch clears it. It writes no other column, so that concurrent
	// patches of other fields are kept.
	Patch(ctx context.Context, patch IdentityPatch) (IdentityRecord, bool, error)
	// Delete removes the record with the given ID.
	Delete(ctx context.Context, id uuid.UUID) error
}

const identityColumns = "id, username, display_name, disabled_at, created_by, updated_by, created_at, updated_at"

// PostgresIdentityRepository stores identity records in the identities table of PostgreSQL.
type PostgresIdentityRepository struct {
	db database.Querier
}

var _ IdentityRepository = (*PostgresIdentityRepository)(nil)

// NewPostgresIdentityRepository returns a PostgresIdentityRepository that stores records in db.
func NewPostgresIdentityRepository(db database.Querier) *PostgresIdentityRepository {
	return &PostgresIdentityRepository{db: db}
}

// Insert stores a new record and returns it as stored.
func (r *PostgresIdentityRepository) Insert(ctx context.Context, rec IdentityRecord) (IdentityRecord, error) {
	var stored IdentityRecord
	err := r.querier(ctx).GetContext(ctx, &stored, `
		INSERT INTO identities (`+identityColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING `+identityColumns,
		rec.ID, rec.Username, rec.DisplayName, rec.DisabledAt, rec.CreatedBy, rec.UpdatedBy, rec.CreatedAt,
		rec.UpdatedAt,
	)
	if err != nil {
		return IdentityRecord{}, fmt.Errorf("insert identity: %w", translateError(err))
	}

	return stored, nil
}

// Get returns the record with the given ID.
func (r *PostgresIdentityRepository) Get(ctx context.Context, id uuid.UUID) (IdentityRecord, error) {
	var rec IdentityRecord
	err := r.querier(ctx).GetContext(ctx, &rec, `SELECT `+identityColumns+` FROM identities WHERE id = $1`, id)
	if err != nil {
		return IdentityRecord{}, fmt.Errorf("get identity: %w", translateError(err))
	}

	return rec, nil
}

// GetByUsername returns the record with the given username.
func (r *PostgresIdentityRepository) GetByUsername(ctx context.Context, username string) (IdentityRecord, error) {
	var rec IdentityRecord
	err := r.querier(ctx).GetContext(ctx, &rec,
		`SELECT `+identityColumns+` FROM identities WHERE username = $1`, username)
	if err != nil {
		return IdentityRecord{}, fmt.Errorf("get identity by username: %w", translateError(err))
	}

	return rec, nil
}

// ListAll returns all records, ordered by creation time.
func (r *PostgresIdentityRepository) ListAll(ctx context.Context) ([]IdentityRecord, error) {
	var recs []IdentityRecord
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT `+identityColumns+` FROM identities
		ORDER BY created_at, id`,
	)
	if err != nil {
		return nil, fmt.Errorf("list all identities: %w", err)
	}

	return recs, nil
}

// ListMemberships returns the group memberships of the identities with the given IDs, in one query.
func (r *PostgresIdentityRepository) ListMemberships(
	ctx context.Context, identityIDs []uuid.UUID,
) ([]MembershipRecord, error) {
	var recs []MembershipRecord
	err := r.querier(ctx).SelectContext(ctx, &recs,
		`SELECT identity_id, group_id FROM group_members WHERE identity_id = ANY($1)`, identityIDs)
	if err != nil {
		return nil, fmt.Errorf("list identity memberships: %w", err)
	}

	return recs, nil
}

// Update overwrites the username, display name, DisabledAt, UpdatedBy and UpdatedAt of the record with rec.ID
// and returns it as stored, and whether that disabled or enabled the identity. A record that is disabled already
// keeps its DisabledAt unless rec's is nil. CreatedBy and CreatedAt are immutable and ignored.
func (r *PostgresIdentityRepository) Update(ctx context.Context, rec IdentityRecord) (IdentityRecord, bool, error) {
	var stored updatedRow
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE identities
		SET username = $2, display_name = $3, updated_by = $4, updated_at = $5,
			disabled_at = CASE WHEN $6::timestamptz IS NOT NULL THEN COALESCE(disabled_at, $6) END
		WHERE id = $1
		RETURNING `+updatedColumns,
		rec.ID, rec.Username, rec.DisplayName, rec.UpdatedBy, rec.UpdatedAt, rec.DisabledAt,
	)
	if err != nil {
		return IdentityRecord{}, false, fmt.Errorf("update identity: %w", translateError(err))
	}

	return stored.IdentityRecord, stored.DisabledChanged, nil
}

// Patch overwrites the fields that patch sets, UpdatedBy and UpdatedAt of the record with patch.ID and returns it
// as stored, and whether that disabled or enabled the identity. A record that is disabled already keeps its
// DisabledAt unless the patch clears it. It writes no other column, so that concurrent patches of other fields are
// kept.
func (r *PostgresIdentityRepository) Patch(ctx context.Context, patch IdentityPatch) (IdentityRecord, bool, error) {
	var stored updatedRow
	// COALESCE keeps a column whose field is nil, which only works for NOT NULL columns: the nullable
	// disabled_at tells "unchanged" from "set to NULL" with the parameter $6 of its own.
	var setDisabledAt bool
	var disabledAt *time.Time
	if patch.DisabledAt != nil {
		setDisabledAt, disabledAt = true, *patch.DisabledAt
	}
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE identities
		SET username = COALESCE($2::text, username),
			display_name = COALESCE($3::text, display_name),
			updated_by = $4, updated_at = $5,
			disabled_at = CASE
				WHEN NOT $6::boolean THEN disabled_at
				WHEN $7::timestamptz IS NOT NULL THEN COALESCE(disabled_at, $7)
			END
		WHERE id = $1
		RETURNING `+updatedColumns,
		patch.ID, patch.Username, patch.DisplayName, patch.UpdatedBy, patch.UpdatedAt, setDisabledAt, disabledAt,
	)
	if err != nil {
		return IdentityRecord{}, false, fmt.Errorf("patch identity: %w", translateError(err))
	}

	return stored.IdentityRecord, stored.DisabledChanged, nil
}

// updatedColumns are the columns of an update's RETURNING: the record, and whether the update disabled or enabled
// the identity, compared with the row that it overwrote, which the update locked. So of two updates that disable an
// identity at the same time, only one says that it did.
const updatedColumns = identityColumns + ", old.disabled_at IS DISTINCT FROM new.disabled_at AS disabled_changed"

// updatedRow is a record as an update returns it, with whether the update disabled or enabled the identity.
type updatedRow struct {
	IdentityRecord

	DisabledChanged bool `db:"disabled_changed"`
}

// Delete removes the record with the given ID.
func (r *PostgresIdentityRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res, err := r.querier(ctx).ExecContext(ctx, `DELETE FROM identities WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("delete identity: %w", ErrNotFound)
	}

	return nil
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresIdentityRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}
