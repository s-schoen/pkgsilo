// Package repository persists the repositories that pkgsilo hosts and their distributions.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"pkgsilo/core/database"
)

// Repository stores repository records and the distribution records of each repository.
type Repository interface {
	// Insert stores a new record and returns it as stored. It returns ErrSigningKeyNotFound for a signing key
	// that doesn't exist.
	Insert(ctx context.Context, rec Record) (Record, error)
	// Get returns the record with the given ID.
	Get(ctx context.Context, id uuid.UUID) (Record, error)
	// GetByName returns the record with the name.
	GetByName(ctx context.Context, name string) (Record, error)
	// ListAll returns all records, ordered by creation time.
	ListAll(ctx context.Context) ([]Record, error)
	// Update overwrites the description, the signing key, UpdatedBy and UpdatedAt of the record with update.ID
	// and returns it as stored, and whether its signing key changed, compared with the row that it overwrote.
	// It returns ErrSigningKeyNotFound for a signing key that doesn't exist.
	Update(ctx context.Context, update Update) (Record, bool, error)
	// Patch overwrites the fields that patch sets, UpdatedBy and UpdatedAt of the record with patch.ID and
	// returns it as stored, and whether its signing key changed, compared with the row that it overwrote. It
	// writes no other column, so that concurrent patches of other fields are kept. It returns
	// ErrSigningKeyNotFound for a signing key that doesn't exist.
	Patch(ctx context.Context, patch Patch) (Record, bool, error)
	// Lock locks the record with the given ID against the writes of other transactions until the transaction in
	// ctx ends, as Update and Patch do, without blocking the records that refer to it. It returns ErrNotFound for
	// a missing record.
	Lock(ctx context.Context, id uuid.UUID) error
	// Delete removes the record with the given ID and its distribution records.
	Delete(ctx context.Context, id uuid.UUID) error
	// InsertDistribution stores a new distribution record and returns it as stored.
	InsertDistribution(ctx context.Context, rec DistributionRecord) (DistributionRecord, error)
	// ListDistributions returns up to limit distribution records of the repository, skipping the first
	// offset, ordered by creation time.
	ListDistributions(ctx context.Context, repositoryID uuid.UUID, offset, limit int) ([]DistributionRecord, error)
	// ListDistributionNames returns the names of every distribution of the repository, in order.
	ListDistributionNames(ctx context.Context, repositoryID uuid.UUID) ([]string, error)
	// ListDistributionNamesOf returns the names of every distribution of each of the repositories with the given
	// IDs, in order, by repository ID. A repository without distributions has no entry.
	ListDistributionNamesOf(ctx context.Context, repositoryIDs []uuid.UUID) (map[uuid.UUID][]string, error)
	// ListVersionLimits returns the MaxVersions of those of the distributions with the given names of the repository
	// that have a limit, by name. It leaves out those without one, and names that the repository has no distribution
	// with.
	ListVersionLimits(ctx context.Context, repositoryID uuid.UUID, names []string) (map[string]int, error)
	// GetDistribution returns the distribution record with the name from the repository.
	GetDistribution(ctx context.Context, repositoryID uuid.UUID, name string) (DistributionRecord, error)
	// PatchDistribution overwrites the fields that patch sets, UpdatedBy and UpdatedAt of the distribution record
	// with patch.Name of the repository with patch.RepositoryID, and returns it as stored. It writes no other
	// column, so that concurrent patches of other fields are kept.
	PatchDistribution(ctx context.Context, patch DistributionPatch) (DistributionRecord, error)
	// DeleteDistribution removes the distribution record with the name from the repository.
	DeleteDistribution(ctx context.Context, repositoryID uuid.UUID, name string) error
}

const (
	repositoryColumns = "id, name, format, description, signing_key_id, created_by, updated_by, created_at, " +
		"updated_at"
	distributionColumns = "repository_id, name, max_versions, created_by, updated_by, created_at, updated_at"
)

// PostgresRepository stores repository records in the repositories table of PostgreSQL and their distribution
// records in the distributions table.
type PostgresRepository struct {
	db database.Querier
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository returns a PostgresRepository that stores records in db.
func NewPostgresRepository(db database.Querier) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// Insert stores a new record and returns it as stored.
func (r *PostgresRepository) Insert(ctx context.Context, rec Record) (Record, error) {
	var stored Record
	err := r.querier(ctx).GetContext(ctx, &stored, `
		INSERT INTO repositories (`+repositoryColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+repositoryColumns,
		rec.ID, rec.Name, rec.Format, rec.Description, rec.SigningKeyID, rec.CreatedBy, rec.UpdatedBy, rec.CreatedAt,
		rec.UpdatedAt,
	)
	if err != nil {
		return Record{}, fmt.Errorf("insert repository: %w", translateError(err))
	}

	return stored, nil
}

// Get returns the record with the given ID.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (Record, error) {
	var rec Record
	err := r.querier(ctx).GetContext(ctx, &rec, `SELECT `+repositoryColumns+` FROM repositories WHERE id = $1`, id)
	if err != nil {
		return Record{}, fmt.Errorf("get repository: %w", translateError(err))
	}

	return rec, nil
}

// GetByName returns the record with the name.
func (r *PostgresRepository) GetByName(ctx context.Context, name string) (Record, error) {
	var rec Record
	err := r.querier(ctx).GetContext(ctx, &rec, `SELECT `+repositoryColumns+` FROM repositories WHERE name = $1`,
		name)
	if err != nil {
		return Record{}, fmt.Errorf("get repository by name: %w", translateError(err))
	}

	return rec, nil
}

// ListAll returns all records, ordered by creation time.
func (r *PostgresRepository) ListAll(ctx context.Context) ([]Record, error) {
	var recs []Record
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT `+repositoryColumns+` FROM repositories
		ORDER BY created_at, id`,
	)
	if err != nil {
		return nil, fmt.Errorf("list all repositories: %w", err)
	}

	return recs, nil
}

// Update overwrites the description, the signing key, UpdatedBy and UpdatedAt of the record with update.ID and
// returns it as stored, and whether its signing key changed. It returns ErrSigningKeyNotFound for a signing key
// that doesn't exist.
func (r *PostgresRepository) Update(
	ctx context.Context, update Update,
) (Record, bool, error) {
	var stored updatedRow
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE repositories
		SET description = $2, signing_key_id = $3, updated_by = $4, updated_at = $5
		WHERE id = $1
		RETURNING `+repositoryColumns+`, `+signingKeyChanged,
		update.ID, update.Description, update.SigningKeyID, update.UpdatedBy, update.UpdatedAt,
	)
	if err != nil {
		return Record{}, false, fmt.Errorf("update repository: %w", translateError(err))
	}

	return stored.Record, stored.SigningKeyChanged, nil
}

// Patch overwrites the fields that patch sets, UpdatedBy and UpdatedAt of the record with patch.ID and
// returns it as stored, and whether its signing key changed. It writes no other column, so that concurrent
// patches of other fields are kept.
func (r *PostgresRepository) Patch(ctx context.Context, patch Patch) (Record, bool, error) {
	var stored updatedRow
	// COALESCE keeps a column whose field is nil, which only works for NOT NULL columns: the nullable
	// signing_key_id tells "unchanged" from "set to NULL" with the parameter $5 of its own.
	var setSigningKey bool
	var signingKeyID *uuid.UUID
	if patch.SigningKeyID != nil {
		setSigningKey, signingKeyID = true, *patch.SigningKeyID
	}
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE repositories
		SET description = COALESCE($2::text, description), updated_by = $3, updated_at = $4,
			signing_key_id = CASE WHEN $5::boolean THEN $6::uuid ELSE signing_key_id END
		WHERE id = $1
		RETURNING `+repositoryColumns+`, `+signingKeyChanged,
		patch.ID, patch.Description, patch.UpdatedBy, patch.UpdatedAt, setSigningKey, signingKeyID,
	)
	if err != nil {
		return Record{}, false, fmt.Errorf("patch repository: %w", translateError(err))
	}

	return stored.Record, stored.SigningKeyChanged, nil
}

// signingKeyChanged is the column of an update's RETURNING that tells whether the update changed the signing key,
// compared with the row that it overwrote, which the update locked: so it's exact, even when another update of the
// key ran just before.
const signingKeyChanged = "old.signing_key_id IS DISTINCT FROM new.signing_key_id AS signing_key_changed"

// updatedRow is a record as an update returns it, with whether the update changed its signing key.
type updatedRow struct {
	Record

	SigningKeyChanged bool `db:"signing_key_changed"`
}

// Lock locks the record with the given ID with the lock that an update of a column other than its key takes.
func (r *PostgresRepository) Lock(ctx context.Context, id uuid.UUID) error {
	var locked bool
	err := r.querier(ctx).GetContext(ctx, &locked, `SELECT true FROM repositories WHERE id = $1 FOR NO KEY UPDATE`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("lock repository: %w", ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("lock repository: %w", err)
	}

	return nil
}

// Delete removes the record with the given ID and, by the foreign key's cascade, its distribution records.
func (r *PostgresRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res, err := r.querier(ctx).ExecContext(ctx, `DELETE FROM repositories WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("delete repository: %w", ErrNotFound)
	}

	return nil
}

// InsertDistribution stores a new distribution record and returns it as stored.
func (r *PostgresRepository) InsertDistribution(
	ctx context.Context, rec DistributionRecord,
) (DistributionRecord, error) {
	var stored DistributionRecord
	err := r.querier(ctx).GetContext(ctx, &stored, `
		INSERT INTO distributions (`+distributionColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+distributionColumns,
		rec.RepositoryID, rec.Name, rec.MaxVersions, rec.CreatedBy, rec.UpdatedBy, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return DistributionRecord{}, fmt.Errorf("insert distribution: %w", translateError(err))
	}

	return stored, nil
}

// ListDistributions returns up to limit distribution records of the repository, skipping the first offset,
// ordered by creation time.
func (r *PostgresRepository) ListDistributions(
	ctx context.Context, repositoryID uuid.UUID, offset, limit int,
) ([]DistributionRecord, error) {
	var recs []DistributionRecord
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT `+distributionColumns+` FROM distributions
		WHERE repository_id = $1
		ORDER BY created_at, name
		LIMIT $2 OFFSET $3`,
		repositoryID, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list distributions: %w", err)
	}

	return recs, nil
}

// ListDistributionNames returns the names of every distribution of the repository, in order.
func (r *PostgresRepository) ListDistributionNames(ctx context.Context, repositoryID uuid.UUID) ([]string, error) {
	names := []string{}
	err := r.querier(ctx).SelectContext(ctx, &names,
		`SELECT name FROM distributions WHERE repository_id = $1 ORDER BY name`, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("list distribution names: %w", err)
	}

	return names, nil
}

// distributionNameRow is a distribution's name with its repository's ID.
type distributionNameRow struct {
	RepositoryID uuid.UUID `db:"repository_id"`
	Name         string    `db:"name"`
}

// ListDistributionNamesOf returns the names of the distributions of each of the repositories, in one query.
func (r *PostgresRepository) ListDistributionNamesOf(
	ctx context.Context, repositoryIDs []uuid.UUID,
) (map[uuid.UUID][]string, error) {
	var rows []distributionNameRow
	err := r.querier(ctx).SelectContext(ctx, &rows, `
		SELECT repository_id, name FROM distributions WHERE repository_id = ANY($1)
		ORDER BY repository_id, name`, nonNil(repositoryIDs))
	if err != nil {
		return nil, fmt.Errorf("list distribution names of repositories: %w", err)
	}

	names := make(map[uuid.UUID][]string)
	for _, row := range rows {
		names[row.RepositoryID] = append(names[row.RepositoryID], row.Name)
	}

	return names, nil
}

// ListVersionLimits returns the MaxVersions of those of the distributions with the given names that have a limit.
func (r *PostgresRepository) ListVersionLimits(
	ctx context.Context, repositoryID uuid.UUID, names []string,
) (map[string]int, error) {
	var recs []DistributionRecord
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT `+distributionColumns+` FROM distributions
		WHERE repository_id = $1 AND name = ANY($2) AND max_versions > 0`,
		repositoryID, names)
	if err != nil {
		return nil, fmt.Errorf("list version limits: %w", err)
	}

	limits := make(map[string]int, len(recs))
	for _, rec := range recs {
		limits[rec.Name] = rec.MaxVersions
	}

	return limits, nil
}

// GetDistribution returns the distribution record with the name from the repository.
func (r *PostgresRepository) GetDistribution(
	ctx context.Context, repositoryID uuid.UUID, name string,
) (DistributionRecord, error) {
	var rec DistributionRecord
	err := r.querier(ctx).GetContext(ctx, &rec, `
		SELECT `+distributionColumns+` FROM distributions
		WHERE repository_id = $1 AND name = $2`,
		repositoryID, name,
	)
	// Not through translateError, which would report a missing repository record.
	if errors.Is(err, sql.ErrNoRows) {
		return DistributionRecord{}, fmt.Errorf("get distribution: %w", ErrDistributionNotFound)
	}
	if err != nil {
		return DistributionRecord{}, fmt.Errorf("get distribution: %w", err)
	}

	return rec, nil
}

// PatchDistribution overwrites the fields that patch sets, UpdatedBy and UpdatedAt of the distribution record and
// returns it as stored. It writes no other column, so that concurrent patches of other fields are kept.
func (r *PostgresRepository) PatchDistribution(
	ctx context.Context, patch DistributionPatch,
) (DistributionRecord, error) {
	var stored DistributionRecord
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE distributions
		SET max_versions = COALESCE($3::integer, max_versions), updated_by = $4, updated_at = $5
		WHERE repository_id = $1 AND name = $2
		RETURNING `+distributionColumns,
		patch.RepositoryID, patch.Name, patch.MaxVersions, patch.UpdatedBy, patch.UpdatedAt,
	)
	// Not through translateError, which would report a missing repository record.
	if errors.Is(err, sql.ErrNoRows) {
		return DistributionRecord{}, fmt.Errorf("patch distribution: %w", ErrDistributionNotFound)
	}
	if err != nil {
		return DistributionRecord{}, fmt.Errorf("patch distribution: %w", err)
	}

	return stored, nil
}

// DeleteDistribution removes the distribution record with the name from the repository.
func (r *PostgresRepository) DeleteDistribution(ctx context.Context, repositoryID uuid.UUID, name string) error {
	res, err := r.querier(ctx).ExecContext(ctx,
		`DELETE FROM distributions WHERE repository_id = $1 AND name = $2`, repositoryID, name)
	if err != nil {
		return fmt.Errorf("delete distribution: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete distribution: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("delete distribution: %w", ErrDistributionNotFound)
	}

	return nil
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}

// nonNil returns ids, or an empty slice for nil, which the driver would send as NULL.
func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}

	return ids
}
