// Package repository persists the indexes of distributions: their versions, the files of each version and the
// packages that each version lists, in PostgreSQL, and the files' content as blobs.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"pkgsilo/core/database"
)

// Repository stores the index records of distributions.
type Repository interface {
	// Lock locks the index records of the distributions with the given names of the repository, in the byte order
	// of the names, so that two callers that lock overlapping distributions can't deadlock, creating those that are
	// missing, and returns them in that order, with the current versions that they hold once locked. The locks last
	// until the transaction in ctx ends, so a build that holds them runs alone; outside one, they end at once. It
	// returns ErrDistributionNotFound for a name that the repository has no distribution with, such as one deleted
	// while the lock waited for it.
	Lock(ctx context.Context, repositoryID uuid.UUID, distributions []string) ([]IndexRecord, error)
	// LockAll locks the index records of every distribution of the repository, as Lock does, and returns them in
	// the byte order of their names. It leaves out a distribution that's deleted while it waits for its lock, and
	// creates no record: a distribution has one from its first build on, which its creation runs.
	LockAll(ctx context.Context, repositoryID uuid.UUID) ([]IndexRecord, error)
	// ListVersionIDs returns the IDs of the versions of the index of the distribution of the repository, oldest
	// first, none for a distribution without any.
	ListVersionIDs(ctx context.Context, repositoryID uuid.UUID, distribution string) ([]uuid.UUID, error)
	// InsertVersion stores the version with its files and packages, makes it the current version of its
	// distribution, and deletes the versions of the distribution that are older than the newest keep, the new one
	// included. It returns the IDs of the deleted versions. It returns ErrDistributionNotFound for a distribution
	// without an index record, which Lock creates, ErrPackageNotFound for a package that doesn't exist, and
	// ErrDuplicateVersion for a number that the distribution has already.
	InsertVersion(ctx context.Context, rec VersionRecord, keep int) ([]uuid.UUID, error)
	// GetCurrent returns the current version of the distribution of the repository, with its files but without
	// its packages, or ErrNotFound if it has none.
	GetCurrent(ctx context.Context, repositoryID uuid.UUID, distribution string) (VersionRecord, error)
	// GetCurrentFile returns the file at the path of the current version of the distribution of the repository,
	// or ErrNotFound.
	GetCurrentFile(ctx context.Context, repositoryID uuid.UUID, distribution, path string) (StoredFile, error)
	// GetFileByHash returns a file with the SHA-256 among the versions of the distribution of the repository, the
	// newest version's if several hold it, or ErrNotFound.
	GetFileByHash(ctx context.Context, repositoryID uuid.UUID, distribution, sha256 string) (StoredFile, error)
	// ListPackageDistributions returns the names of the distributions of the repository whose versions list the
	// package with the given ID, in order.
	ListPackageDistributions(ctx context.Context, repositoryID, packageID uuid.UUID) ([]string, error)
	// ListGeneratorVersions returns the generator version of the current version of every distribution that has
	// one.
	ListGeneratorVersions(ctx context.Context) ([]GeneratorRecord, error)
}

const (
	versionColumns = "id, repository_id, distribution, number, generator_version, release_date, built_at, " +
		"signing_key_id, fingerprint"
	fileColumns = "path, sha256, size, content_type"
)

// PostgresRepository stores index records in the indexes, index_versions, index_files and index_version_packages
// tables of PostgreSQL.
type PostgresRepository struct {
	db database.Querier
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository returns a PostgresRepository that stores records in db.
func NewPostgresRepository(db database.Querier) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// lockedRow is a row of indexes with the columns of its current version, NULL without one.
type lockedRow struct {
	RepositoryID     uuid.UUID  `db:"repository_id"`
	Distribution     string     `db:"distribution"`
	ID               *uuid.UUID `db:"id"`
	Number           *int64     `db:"number"`
	GeneratorVersion *int       `db:"generator_version"`
	ReleaseDate      *time.Time `db:"release_date"`
}

// Lock locks the index records of the distributions in the byte order of their names.
func (r *PostgresRepository) Lock(
	ctx context.Context, repositoryID uuid.UUID, distributions []string,
) ([]IndexRecord, error) {
	names := slices.Compact(slices.Sorted(slices.Values(distributions)))
	var recs []IndexRecord
	err := database.InTx(ctx, r.querier(ctx), func(ctx context.Context, tx database.Querier) error {
		for _, name := range names {
			// An insert that meets a row that another transaction inserted and hasn't committed waits for it.
			_, err := tx.ExecContext(ctx, `
				INSERT INTO indexes (repository_id, distribution) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
				repositoryID, name)
			if err != nil {
				return fmt.Errorf("insert index %s: %w", name, translateError(err))
			}

			var locked bool
			err = tx.GetContext(ctx, &locked, `
				SELECT true FROM indexes WHERE repository_id = $1 AND distribution = $2 FOR UPDATE`,
				repositoryID, name)
			if errors.Is(err, sql.ErrNoRows) {
				// Deleted with its distribution by the transaction that held the lock.
				return fmt.Errorf("lock index %s: %w", name, ErrDistributionNotFound)
			}
			if err != nil {
				return fmt.Errorf("lock index %s: %w", name, translateError(err))
			}
		}

		var err error
		recs, err = getLocked(ctx, tx, repositoryID, names)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("lock indexes: %w", err)
	}

	return recs, nil
}

// LockAll locks the index records of every distribution of the repository in the byte order of their names.
func (r *PostgresRepository) LockAll(ctx context.Context, repositoryID uuid.UUID) ([]IndexRecord, error) {
	var recs []IndexRecord
	err := database.InTx(ctx, r.querier(ctx), func(ctx context.Context, tx database.Querier) error {
		// PostgreSQL locks the rows in the order that ORDER BY sorts them, and the C collation sorts by bytes, as
		// Lock does. A row deleted by the transaction that held its lock is left out.
		var names []string
		err := tx.SelectContext(ctx, &names, `
			SELECT distribution FROM indexes WHERE repository_id = $1
			ORDER BY distribution COLLATE "C"
			FOR UPDATE`, repositoryID)
		if err != nil {
			return fmt.Errorf("lock indexes: %w", translateError(err))
		}

		recs, err = getLocked(ctx, tx, repositoryID, names)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("lock all indexes: %w", err)
	}

	return recs, nil
}

// getLocked returns the index records of the distributions with the given names of the repository, which the
// transaction tx has locked, with their current versions, in the byte order of the names. It reads them in a
// statement of its own: a statement that waited for a lock gets the row that it locked as the transaction that
// held the lock left it, but joined with the rows that it read before it waited, such as the version that was
// current then.
func getLocked(
	ctx context.Context, tx database.Querier, repositoryID uuid.UUID, names []string,
) ([]IndexRecord, error) {
	recs := make([]IndexRecord, 0, len(names))
	if len(names) == 0 {
		return recs, nil
	}

	var rows []lockedRow
	err := tx.SelectContext(ctx, &rows, `
		SELECT i.repository_id, i.distribution, v.id, v.number, v.generator_version, v.release_date
		FROM indexes i LEFT JOIN index_versions v ON v.id = i.current_version_id
		WHERE i.repository_id = $1 AND i.distribution = ANY($2::text[])
		ORDER BY i.distribution COLLATE "C"`, repositoryID, names)
	if err != nil {
		return nil, fmt.Errorf("get locked indexes: %w", translateError(err))
	}
	for _, row := range rows {
		recs = append(recs, row.toRecord())
	}

	return recs, nil
}

func (row lockedRow) toRecord() IndexRecord {
	rec := IndexRecord{RepositoryID: row.RepositoryID, Distribution: row.Distribution}
	if row.ID != nil {
		rec.Current = &CurrentRecord{
			ID: *row.ID, Number: *row.Number, GeneratorVersion: *row.GeneratorVersion, ReleaseDate: *row.ReleaseDate,
		}
	}

	return rec
}

// InsertVersion stores the version and makes it current, in one transaction.
func (r *PostgresRepository) InsertVersion(ctx context.Context, rec VersionRecord, keep int) ([]uuid.UUID, error) {
	var deleted []uuid.UUID
	err := database.InTx(ctx, r.querier(ctx), func(ctx context.Context, tx database.Querier) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO index_versions (`+versionColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			rec.ID, rec.RepositoryID, rec.Distribution, rec.Number, rec.GeneratorVersion, rec.ReleaseDate,
			rec.BuiltAt, rec.SigningKeyID, rec.Fingerprint)
		if err != nil {
			return fmt.Errorf("insert version: %w", translateError(err))
		}

		if err := insertFiles(ctx, tx, rec.ID, rec.Files); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO index_version_packages (version_id, package_id) SELECT $1, unnest($2::uuid[])`,
			rec.ID, nonNil(rec.PackageIDs))
		if err != nil {
			return fmt.Errorf("insert packages: %w", translateError(err))
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE indexes SET current_version_id = $3 WHERE repository_id = $1 AND distribution = $2`,
			rec.RepositoryID, rec.Distribution, rec.ID)
		if err != nil {
			return fmt.Errorf("make version current: %w", translateError(err))
		}

		err = tx.SelectContext(ctx, &deleted, `
			DELETE FROM index_versions WHERE repository_id = $1 AND distribution = $2 AND number <= $3
			RETURNING id`,
			rec.RepositoryID, rec.Distribution, rec.Number-int64(keep))
		if err != nil {
			return fmt.Errorf("delete old versions: %w", translateError(err))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("insert index version: %w", err)
	}

	return deleted, nil
}

// insertFiles stores the files of the version with the given ID, in one statement.
func insertFiles(ctx context.Context, tx database.Querier, versionID uuid.UUID, files []FileRecord) error {
	paths := make([]string, len(files))
	hashes := make([]string, len(files))
	sizes := make([]int64, len(files))
	types := make([]string, len(files))
	for i, f := range files {
		paths[i], hashes[i], sizes[i], types[i] = f.Path, f.SHA256, f.Size, f.ContentType
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO index_files (version_id, `+fileColumns+`)
		SELECT $1, * FROM unnest($2::text[], $3::text[], $4::bigint[], $5::text[])`,
		versionID, paths, hashes, sizes, types)
	if err != nil {
		return fmt.Errorf("insert files: %w", translateError(err))
	}

	return nil
}

// GetCurrent returns the current version of the distribution with its files.
func (r *PostgresRepository) GetCurrent(
	ctx context.Context, repositoryID uuid.UUID, distribution string,
) (VersionRecord, error) {
	q := r.querier(ctx)
	var rec VersionRecord
	err := q.GetContext(ctx, &rec, `
		SELECT `+prefixed("v.", versionColumns)+`
		FROM indexes i JOIN index_versions v ON v.id = i.current_version_id
		WHERE i.repository_id = $1 AND i.distribution = $2`, repositoryID, distribution)
	if err != nil {
		return VersionRecord{}, fmt.Errorf("get current index version: %w", translateError(err))
	}

	err = q.SelectContext(ctx, &rec.Files, `
		SELECT `+fileColumns+` FROM index_files WHERE version_id = $1 ORDER BY path`, rec.ID)
	if err != nil {
		return VersionRecord{}, fmt.Errorf("get current index files: %w", translateError(err))
	}

	return rec, nil
}

// GetCurrentFile returns the file at the path of the current version of the distribution.
func (r *PostgresRepository) GetCurrentFile(
	ctx context.Context, repositoryID uuid.UUID, distribution, path string,
) (StoredFile, error) {
	var f StoredFile
	err := r.querier(ctx).GetContext(ctx, &f, `
		SELECT `+prefixed("f.", fileColumns)+`, v.id AS version_id, v.built_at
		FROM indexes i
		JOIN index_versions v ON v.id = i.current_version_id
		JOIN index_files f ON f.version_id = v.id
		WHERE i.repository_id = $1 AND i.distribution = $2 AND f.path = $3`, repositoryID, distribution, path)
	if err != nil {
		return StoredFile{}, fmt.Errorf("get current index file: %w", translateError(err))
	}

	return f, nil
}

// GetFileByHash returns a file with the SHA-256 among the versions of the distribution, the newest one's.
func (r *PostgresRepository) GetFileByHash(
	ctx context.Context, repositoryID uuid.UUID, distribution, sha256 string,
) (StoredFile, error) {
	var f StoredFile
	err := r.querier(ctx).GetContext(ctx, &f, `
		SELECT `+prefixed("f.", fileColumns)+`, v.id AS version_id, v.built_at
		FROM index_files f JOIN index_versions v ON v.id = f.version_id
		WHERE v.repository_id = $1 AND v.distribution = $2 AND f.sha256 = $3
		ORDER BY v.number DESC, f.path
		LIMIT 1`, repositoryID, distribution, sha256)
	if err != nil {
		return StoredFile{}, fmt.Errorf("get index file by hash: %w", translateError(err))
	}

	return f, nil
}

// ListPackageDistributions returns the distributions whose versions list the package.
func (r *PostgresRepository) ListPackageDistributions(
	ctx context.Context, repositoryID, packageID uuid.UUID,
) ([]string, error) {
	names := []string{}
	err := r.querier(ctx).SelectContext(ctx, &names, `
		SELECT DISTINCT v.distribution
		FROM index_version_packages p JOIN index_versions v ON v.id = p.version_id
		WHERE p.package_id = $2 AND v.repository_id = $1
		ORDER BY v.distribution`, repositoryID, packageID)
	if err != nil {
		return nil, fmt.Errorf("list package distributions: %w", translateError(err))
	}

	return names, nil
}

// ListGeneratorVersions returns the generator versions of the current versions.
func (r *PostgresRepository) ListGeneratorVersions(ctx context.Context) ([]GeneratorRecord, error) {
	recs := []GeneratorRecord{}
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT i.repository_id, i.distribution, v.generator_version
		FROM indexes i JOIN index_versions v ON v.id = i.current_version_id
		ORDER BY i.repository_id, i.distribution`)
	if err != nil {
		return nil, fmt.Errorf("list index generator versions: %w", translateError(err))
	}

	return recs, nil
}

// ListVersionIDs returns the IDs of the versions of the distribution's index, oldest first.
func (r *PostgresRepository) ListVersionIDs(
	ctx context.Context, repositoryID uuid.UUID, distribution string,
) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	err := r.querier(ctx).SelectContext(ctx, &ids, `
		SELECT id FROM index_versions WHERE repository_id = $1 AND distribution = $2 ORDER BY number`,
		repositoryID, distribution)
	if err != nil {
		return nil, fmt.Errorf("list index version IDs: %w", translateError(err))
	}

	return ids, nil
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}

// prefixed returns the comma-separated columns, each with the prefix, such as a table's alias.
func prefixed(prefix, columns string) string {
	parts := strings.Split(columns, ", ")
	for i, c := range parts {
		parts[i] = prefix + c
	}

	return strings.Join(parts, ", ")
}

// nonNil returns ids, or an empty slice for nil, which the driver would send as NULL.
func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}

	return ids
}
