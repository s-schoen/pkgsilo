// Package repository persists the packages of the repositories: their records in PostgreSQL and their files in
// the blob store.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"pkgsilo/core/database"
)

// PackageRepository stores package records.
type PackageRepository interface {
	// Insert stores a new record, published into the distributions of its repository that rec.Distributions
	// names, by rec.CreatedBy at rec.CreatedAt, and returns it as stored. It ignores rec.Publications. It returns
	// ErrDuplicate if the repository already has a record with the name, version and architecture, without failing
	// the transaction that it runs in.
	Insert(ctx context.Context, rec Record) (Record, error)
	// Get returns the record with the given ID from the repository.
	Get(ctx context.Context, repositoryID, id uuid.UUID) (Record, error)
	// GetByIdentity returns the record of the repository with the given name, version and architecture.
	GetByIdentity(ctx context.Context, repositoryID uuid.UUID, name, version, architecture string) (Record, error)
	// ListAll returns every record of the repository, in no particular order, for the service to filter and
	// sort per row.
	ListAll(ctx context.Context, repositoryID uuid.UUID) ([]Record, error)
	// ListPublished returns the records of the repository with any of the names that are published in any of the
	// distributions, in no particular order, for the service to compare their versions.
	ListPublished(ctx context.Context, repositoryID uuid.UUID, distributions, names []string) ([]Record, error)
	// ListOverview returns the overview record of every package of all repositories, in no particular order, for
	// the service to filter per row.
	ListOverview(ctx context.Context) ([]OverviewRecord, error)
	// Delete deletes the record with the given ID from the repository.
	Delete(ctx context.Context, repositoryID, id uuid.UUID) error
	// DeleteUnpublished deletes those of the records with the given IDs from the repository that no distribution
	// holds, and returns their IDs, in no particular order. It waits for changes in progress that publish one of
	// them, whose package it then keeps.
	DeleteUnpublished(ctx context.Context, repositoryID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error)
	// Publish publishes the package with the given ID of the repository into the distributions of the
	// repository with the given names, and returns the new publications as stored, in the order of the
	// distributions. A distribution that already holds it keeps it, with its attribution, and isn't returned.
	Publish(
		ctx context.Context, repositoryID, id uuid.UUID, distributions []string, attribution Attribution,
	) ([]Publication, error)
	// ChangePublications publishes the packages of change.Publish into the distribution, and takes those of
	// change.Unpublish out of it, all or nothing, and returns those that it published and unpublished. A package
	// that the distribution already holds stays in it, with its attribution. It returns ErrNotPublished if the
	// distribution doesn't hold a package of change.Unpublish, ErrNotFound if the repository has no package of
	// change.Publish, and ErrDistributionNotFound if it has no distribution with the name.
	ChangePublications(ctx context.Context, change PublicationChange) (ChangedPublications, error)
}

// packageColumns are the columns of the packages table.
const packageColumns = "id, repository_id, name, version, architecture, filename, size, sha256, summary, " +
	"description, maintainer, homepage, created_by, created_at"

// publicationsColumn is the column of a record's publications, a JSON array in the order of the distributions, out
// of the rows named publications. It holds the times in UTC, whatever the time zone of the session.
const publicationsColumn = "COALESCE(json_agg(json_build_object('distribution', distribution, " +
	"'createdBy', created_by, 'createdAt', to_char(created_at AT TIME ZONE 'UTC', " +
	`'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')) ORDER BY distribution), '[]')`

// recordColumns are the columns of a record: those of the packages table, the names of the distributions that the
// package is published in, in order, and its publications in them.
const recordColumns = packageColumns + ", ARRAY(" +
	"SELECT distribution FROM publications WHERE package_id = packages.id ORDER BY distribution" +
	") AS distributions, (" +
	"SELECT " + publicationsColumn + " FROM publications WHERE package_id = packages.id" +
	") AS publications"

// PostgresPackageRepository stores package records in the packages table of PostgreSQL.
type PostgresPackageRepository struct {
	db database.Querier
}

var _ PackageRepository = (*PostgresPackageRepository)(nil)

// NewPostgresPackageRepository returns a PostgresPackageRepository that stores records in db.
func NewPostgresPackageRepository(db database.Querier) *PostgresPackageRepository {
	return &PostgresPackageRepository{db: db}
}

// Insert stores a new record, published into the distributions of its repository that rec.Distributions names, by
// rec.CreatedBy at rec.CreatedAt, and returns it as stored. The record and its publications are one statement, so that
// a distribution that doesn't exist stores neither. A duplicate inserts nothing rather than violating the constraint,
// so that the transaction that the insert runs in goes on, for the caller to use the existing record.
func (r *PostgresPackageRepository) Insert(ctx context.Context, rec Record) (Record, error) {
	distributions := slices.Sorted(slices.Values(rec.Distributions))
	distributions = slices.Compact(distributions)

	var stored Record
	err := r.querier(ctx).GetContext(ctx, &stored, `
		WITH inserted AS (
			INSERT INTO packages (`+packageColumns+`)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT ON CONSTRAINT packages_repository_id_name_version_architecture_key DO NOTHING
			RETURNING `+packageColumns+`
		), published AS (
			INSERT INTO publications (repository_id, package_id, distribution, created_by, created_at)
			SELECT repository_id, id, unnest($15::text[]), created_by, created_at FROM inserted
			RETURNING distribution, created_by, created_at
		)
		SELECT `+packageColumns+`, COALESCE($15::text[], '{}') AS distributions,
			(SELECT `+publicationsColumn+` FROM published) AS publications
		FROM inserted`,
		rec.ID, rec.RepositoryID, rec.Name, rec.Version, rec.Architecture, rec.Filename, rec.Size, rec.SHA256,
		rec.Summary, rec.Description, rec.Maintainer, rec.Homepage, rec.CreatedBy, rec.CreatedAt, distributions,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, fmt.Errorf("insert package: %w", ErrDuplicate)
	}
	if err != nil {
		return Record{}, fmt.Errorf("insert package: %w", translateError(err))
	}

	return stored, nil
}

// Get returns the record with the given ID from the repository.
func (r *PostgresPackageRepository) Get(ctx context.Context, repositoryID, id uuid.UUID) (Record, error) {
	var rec Record
	err := r.querier(ctx).GetContext(ctx, &rec,
		`SELECT `+recordColumns+` FROM packages WHERE repository_id = $1 AND id = $2`, repositoryID, id)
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
	err := r.querier(ctx).GetContext(ctx, &rec, `
		SELECT `+recordColumns+` FROM packages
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
	err := r.querier(ctx).SelectContext(ctx, &recs,
		`SELECT `+recordColumns+` FROM packages WHERE repository_id = $1`, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", translateError(err))
	}

	return recs, nil
}

// ListPublished returns the records of the repository with any of the names that are published in any of the
// distributions, in no particular order.
func (r *PostgresPackageRepository) ListPublished(
	ctx context.Context, repositoryID uuid.UUID, distributions, names []string,
) ([]Record, error) {
	recs := []Record{}
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT `+recordColumns+` FROM packages
		WHERE repository_id = $1 AND name = ANY($2::text[]) AND EXISTS (
			SELECT 1 FROM publications WHERE package_id = packages.id AND distribution = ANY($3::text[])
		)`,
		repositoryID, names, distributions)
	if err != nil {
		return nil, fmt.Errorf("list published packages: %w", translateError(err))
	}

	return recs, nil
}

// ListOverview returns the overview record of every package of all repositories, in no particular order.
func (r *PostgresPackageRepository) ListOverview(ctx context.Context) ([]OverviewRecord, error) {
	recs := []OverviewRecord{}
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT id, repository_id, name, version, architecture, size, created_by, created_at,
			EXISTS (SELECT 1 FROM publications WHERE package_id = packages.id) AS published
		FROM packages`)
	if err != nil {
		return nil, fmt.Errorf("list package overview: %w", translateError(err))
	}

	return recs, nil
}

// Delete deletes the record with the given ID from the repository.
func (r *PostgresPackageRepository) Delete(ctx context.Context, repositoryID, id uuid.UUID) error {
	res, err := r.querier(ctx).ExecContext(ctx,
		`DELETE FROM packages WHERE repository_id = $1 AND id = $2`, repositoryID, id)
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

// DeleteUnpublished deletes those of the records with the given IDs from the repository that no distribution holds,
// and returns their IDs. A transaction that publishes a package holds a key share lock on its row, as the foreign key
// of the publication takes it, so locking the rows waits for it. The publications are read in a statement of their
// own after that: one that waited would still see those from before it waited.
func (r *PostgresPackageRepository) DeleteUnpublished(
	ctx context.Context, repositoryID uuid.UUID, ids []uuid.UUID,
) ([]uuid.UUID, error) {
	deleted := []uuid.UUID{}
	err := database.InTx(ctx, r.querier(ctx), func(ctx context.Context, tx database.Querier) error {
		// In the order of the IDs, so that two deletions don't wait for each other.
		_, err := tx.ExecContext(ctx, `
			SELECT 1 FROM packages WHERE repository_id = $1 AND id = ANY($2::uuid[]) ORDER BY id FOR UPDATE`,
			repositoryID, ids)
		if err != nil {
			return fmt.Errorf("lock packages: %w", translateError(err))
		}

		err = tx.SelectContext(ctx, &deleted, `
			DELETE FROM packages
			WHERE repository_id = $1 AND id = ANY($2::uuid[])
				AND NOT EXISTS (SELECT 1 FROM publications WHERE package_id = packages.id)
			RETURNING id`,
			repositoryID, ids)
		if err != nil {
			return fmt.Errorf("delete packages: %w", translateError(err))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("delete unpublished packages: %w", err)
	}

	return deleted, nil
}

// Publish publishes the package with the given ID of the repository into the distributions of the repository with
// the given names, and returns the new publications as stored, in the order of the distributions. A distribution that
// already holds it keeps it, with its attribution, and isn't returned.
func (r *PostgresPackageRepository) Publish(
	ctx context.Context, repositoryID, id uuid.UUID, distributions []string, attribution Attribution,
) ([]Publication, error) {
	published := []Publication{}
	err := r.querier(ctx).SelectContext(ctx, &published, `
		WITH published AS (
			INSERT INTO publications (repository_id, package_id, distribution, created_by, created_at)
			SELECT $1, $2, unnest($3::text[]), $4, $5
			ON CONFLICT DO NOTHING
			RETURNING distribution, created_by, created_at
		)
		SELECT distribution, created_by, created_at FROM published ORDER BY distribution`,
		repositoryID, id, distributions, attribution.CreatedBy, attribution.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("publish package: %w", translateError(err))
	}

	return published, nil
}

// ChangePublications publishes the packages of change.Publish into the distribution, and takes those of
// change.Unpublish out of it, in one transaction, and returns those that it published and unpublished. A package
// that the distribution already holds stays in it, with its attribution.
func (r *PostgresPackageRepository) ChangePublications(
	ctx context.Context, change PublicationChange,
) (ChangedPublications, error) {
	publish, unpublish := distinct(change.Publish), distinct(change.Unpublish)

	var changed ChangedPublications
	err := database.InTx(ctx, r.querier(ctx), func(ctx context.Context, tx database.Querier) error {
		res, err := tx.ExecContext(ctx, `
			DELETE FROM publications
			WHERE repository_id = $1 AND distribution = $2 AND package_id = ANY($3::uuid[])`,
			change.RepositoryID, change.Distribution, unpublish,
		)
		if err != nil {
			return fmt.Errorf("unpublish packages: %w", translateError(err))
		}
		unpublished, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("unpublish packages: %w", err)
		}
		if unpublished < int64(len(unpublish)) {
			return fmt.Errorf("unpublish packages: %w", ErrNotPublished)
		}

		var published []uuid.UUID
		err = tx.SelectContext(ctx, &published, `
			INSERT INTO publications (repository_id, package_id, distribution, created_by, created_at)
			SELECT $1, unnest($3::uuid[]), $2, $4, $5
			ON CONFLICT DO NOTHING
			RETURNING package_id`,
			change.RepositoryID, change.Distribution, publish, change.Attribution.CreatedBy,
			change.Attribution.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("publish packages: %w", translateError(err))
		}

		changed = ChangedPublications{
			// In the order of the change, which RETURNING doesn't promise.
			Published: slices.DeleteFunc(publish, func(id uuid.UUID) bool {
				return !slices.Contains(published, id)
			}),
			// All of them, or the change failed above.
			Unpublished: unpublish,
		}
		return nil
	})
	if err != nil {
		return ChangedPublications{}, fmt.Errorf("change publications: %w", err)
	}

	return changed, nil
}

// distinct returns the IDs each once, in their first order, and never nil, which would be a NULL array.
func distinct(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}

	return out
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresPackageRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}
