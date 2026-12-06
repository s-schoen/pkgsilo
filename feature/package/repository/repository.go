// Package repository persists the packages of the repositories: their records in PostgreSQL and their files in
// the blob store.
package repository

import (
	"context"
	"fmt"
	"uuid"

	"pkgsilo/core/database"
)

// PackageRepository stores package records.
type PackageRepository interface {
	// Insert stores a new record and returns it as stored.
	Insert(ctx context.Context, rec Record) (Record, error)
	// Get returns the record with the given ID from the repository.
	Get(ctx context.Context, repositoryID, id uuid.UUID) (Record, error)
	// GetByIdentity returns the record of the repository with the given name, version and architecture.
	GetByIdentity(ctx context.Context, repositoryID uuid.UUID, name, version, architecture string) (Record, error)
	// ListAll returns every record of the repository, in no particular order, for the service to filter and
	// sort per row.
	ListAll(ctx context.Context, repositoryID uuid.UUID) ([]Record, error)
	// Delete deletes the record with the given ID from the repository.
	Delete(ctx context.Context, repositoryID, id uuid.UUID) error
}

const packageColumns = "id, repository_id, name, version, architecture, filename, size, sha256, summary, " +
	"description, maintainer, homepage, created_by, created_at"

// PostgresPackageRepository stores package records in the packages table of PostgreSQL.
type PostgresPackageRepository struct {
	db database.Querier
}

var _ PackageRepository = (*PostgresPackageRepository)(nil)

// NewPostgresPackageRepository returns a PostgresPackageRepository that stores records in db.
func NewPostgresPackageRepository(db database.Querier) *PostgresPackageRepository {
	return &PostgresPackageRepository{db: db}
}

// Insert stores a new record and returns it as stored.
func (r *PostgresPackageRepository) Insert(ctx context.Context, rec Record) (Record, error) {
	var stored Record
	err := r.db.GetContext(ctx, &stored, `
		INSERT INTO packages (`+packageColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING `+packageColumns,
		rec.ID, rec.RepositoryID, rec.Name, rec.Version, rec.Architecture, rec.Filename, rec.Size, rec.SHA256,
		rec.Summary, rec.Description, rec.Maintainer, rec.Homepage, rec.CreatedBy, rec.CreatedAt,
	)
	if err != nil {
		return Record{}, fmt.Errorf("insert package: %w", translateError(err))
	}

	return stored, nil
}

// Get returns the record with the given ID from the repository.
func (r *PostgresPackageRepository) Get(ctx context.Context, repositoryID, id uuid.UUID) (Record, error) {
	var rec Record
	err := r.db.GetContext(ctx, &rec,
		`SELECT `+packageColumns+` FROM packages WHERE repository_id = $1 AND id = $2`, repositoryID, id)
	if err != nil {
		return Record{}, fmt.Errorf("get package: %w", translateError(err))
	}

	return rec, nil
}

// GetByIdentity returns the record of the repository with the given name, version and architecture.
func (r *PostgresPackageRepository) GetByIdentity(
	ctx context.Context, repositoryID uuid.UUID, name, version, architecture string,
) (Record, error) {
	var rec Record
	err := r.db.GetContext(ctx, &rec, `
		SELECT `+packageColumns+` FROM packages
		WHERE repository_id = $1 AND name = $2 AND version = $3 AND architecture = $4`,
		repositoryID, name, version, architecture,
	)
	if err != nil {
		return Record{}, fmt.Errorf("get package by identity: %w", translateError(err))
	}

	return rec, nil
}

// ListAll returns every record of the repository, in no particular order.
func (r *PostgresPackageRepository) ListAll(ctx context.Context, repositoryID uuid.UUID) ([]Record, error) {
	recs := []Record{}
	err := r.db.SelectContext(ctx, &recs,
		`SELECT `+packageColumns+` FROM packages WHERE repository_id = $1`, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", translateError(err))
	}

	return recs, nil
}

// Delete deletes the record with the given ID from the repository.
func (r *PostgresPackageRepository) Delete(ctx context.Context, repositoryID, id uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM packages WHERE repository_id = $1 AND id = $2`, repositoryID, id)
	if err != nil {
		return fmt.Errorf("delete package: %w", translateError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete package: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("delete package: %w", ErrNotFound)
	}

	return nil
}
