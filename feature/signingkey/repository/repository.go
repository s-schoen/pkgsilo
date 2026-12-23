// Package repository persists the OpenPGP keys that sign repositories.
package repository

import (
	"context"
	"database/sql"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"pkgsilo/core/database"
)

// Repository stores signing key records.
type Repository interface {
	// Insert stores a new record and returns it as stored.
	Insert(ctx context.Context, rec Record) (Record, error)
	// Get returns the record with the given ID.
	Get(ctx context.Context, id uuid.UUID) (Record, error)
	// ListAll returns all records, ordered by creation time.
	ListAll(ctx context.Context) ([]Record, error)
	// Update overwrites the name, the description, the key material if update sets it, UpdatedBy and UpdatedAt
	// of the record with update.ID and returns it as stored, with what it replaced.
	Update(ctx context.Context, update Update) (Written, error)
	// Patch overwrites the fields that patch sets, the key material among them, UpdatedBy and UpdatedAt of the
	// record with patch.ID and returns it as stored, with what it replaced. It writes no other column, so that
	// concurrent patches of other fields are kept.
	Patch(ctx context.Context, patch Patch) (Written, error)
	// Delete removes the record with the given ID. It returns ErrInUse, without removing it, while a repository
	// links it.
	Delete(ctx context.Context, id uuid.UUID) error
	// ListSecretIDs returns the distinct IDs of the secrets that the records' private keys are sealed under, in
	// order: none for a table without records.
	ListSecretIDs(ctx context.Context) ([]string, error)
}

const columns = "id, name, description, fingerprint, algorithm, user_ids, expires_at, origin, public_key, " +
	"sealed_private_key, secret_id, created_by, updated_by, created_at, updated_at"

// PostgresRepository stores signing key records in the signing_keys table of PostgreSQL.
type PostgresRepository struct {
	db database.Querier
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository returns a PostgresRepository that stores records in db.
func NewPostgresRepository(db database.Querier) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// row is a record as it's scanned, with its user IDs through a scanner for the array.
type row struct {
	Record

	UserIDs textArray `db:"user_ids"` //nolint:tagliatelle // The column of the user IDs.
}

func (r row) record() Record {
	rec := r.Record
	rec.UserIDs = r.UserIDs

	return rec
}

// writtenColumns are the columns that an UPDATE returns for a writtenRow.
const writtenColumns = columns + ", old.name AS old_name, old.description AS old_description"

// writtenRow is a Written as it's scanned.
type writtenRow struct {
	row

	OldName        string `db:"old_name"`
	OldDescription string `db:"old_description"`
}

func (r writtenRow) written() Written {
	return Written{Record: r.record(), OldName: r.OldName, OldDescription: r.OldDescription}
}

// textArray scans a text[] column into a slice, which database/sql can't on its own.
type textArray []string

// Scan implements sql.Scanner with pgx's codec of the column. A NULL becomes nil.
func (a *textArray) Scan(src any) error {
	var values []string
	if err := pgtype.NewMap().SQLScanner(&values).Scan(src); err != nil {
		return fmt.Errorf("scan text array: %w", err)
	}
	*a = values

	return nil
}

var _ sql.Scanner = (*textArray)(nil)

// Insert stores a new record and returns it as stored.
func (r *PostgresRepository) Insert(ctx context.Context, rec Record) (Record, error) {
	var stored row
	err := r.querier(ctx).GetContext(ctx, &stored, `
		INSERT INTO signing_keys (`+columns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING `+columns,
		rec.ID, rec.Name, rec.Description, rec.Fingerprint, rec.Algorithm, rec.UserIDs, rec.ExpiresAt, rec.Origin,
		rec.PublicKey, rec.SealedPrivateKey, rec.SecretID, rec.CreatedBy, rec.UpdatedBy, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return Record{}, fmt.Errorf("insert signing key: %w", translateError(err))
	}

	return stored.record(), nil
}

// Get returns the record with the given ID.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (Record, error) {
	var rec row
	err := r.querier(ctx).GetContext(ctx, &rec, `SELECT `+columns+` FROM signing_keys WHERE id = $1`, id)
	if err != nil {
		return Record{}, fmt.Errorf("get signing key: %w", translateError(err))
	}

	return rec.record(), nil
}

// ListAll returns all records, ordered by creation time.
func (r *PostgresRepository) ListAll(ctx context.Context) ([]Record, error) {
	var rows []row
	err := r.querier(ctx).SelectContext(ctx, &rows, `SELECT `+columns+` FROM signing_keys ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list all signing keys: %w", err)
	}

	recs := make([]Record, len(rows))
	for i, row := range rows {
		recs[i] = row.record()
	}

	return recs, nil
}

// setKey sets the columns of a KeyMaterial from the parameters $6 to $10 if $6 is true, and keeps them otherwise:
// expires_at is nullable, so a NULL can't mean "keep" as it does with COALESCE.
const setKey = `
	expires_at = CASE WHEN $6::boolean THEN $7::timestamptz ELSE expires_at END,
	public_key = CASE WHEN $6 THEN $8::text ELSE public_key END,
	sealed_private_key = CASE WHEN $6 THEN $9::bytea ELSE sealed_private_key END,
	secret_id = CASE WHEN $6 THEN $10::text ELSE secret_id END`

// keyArgs returns the parameters $6 to $10 of setKey for key, nil to keep the key material.
func keyArgs(key *KeyMaterial) []any {
	if key == nil {
		return []any{false, nil, nil, nil, nil}
	}

	return []any{true, key.ExpiresAt, key.PublicKey, key.SealedPrivateKey, key.SecretID}
}

// Update overwrites the name, the description, the key material if update sets it, UpdatedBy and UpdatedAt of
// the record with update.ID and returns it as stored, with what it replaced.
func (r *PostgresRepository) Update(ctx context.Context, update Update) (Written, error) {
	var stored writtenRow
	args := append(
		[]any{update.ID, update.Name, update.Description, update.UpdatedBy, update.UpdatedAt}, keyArgs(update.Key)...,
	)
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE signing_keys
		SET name = $2, description = $3, updated_by = $4, updated_at = $5,`+setKey+`
		WHERE id = $1
		RETURNING `+writtenColumns,
		args...,
	)
	if err != nil {
		return Written{}, fmt.Errorf("update signing key: %w", translateError(err))
	}

	return stored.written(), nil
}

// Patch overwrites the fields that patch sets, the key material among them, UpdatedBy and UpdatedAt of the record
// with patch.ID and returns it as stored, with what it replaced. It writes no other column, so that concurrent
// patches of other fields are kept.
func (r *PostgresRepository) Patch(ctx context.Context, patch Patch) (Written, error) {
	var stored writtenRow
	// COALESCE keeps a column whose field is nil, which only works for NOT NULL columns; setKey keeps the
	// nullable expires_at with a parameter of its own.
	args := append(
		[]any{patch.ID, patch.Name, patch.Description, patch.UpdatedBy, patch.UpdatedAt}, keyArgs(patch.Key)...,
	)
	err := r.querier(ctx).GetContext(ctx, &stored, `
		UPDATE signing_keys
		SET name = COALESCE($2::text, name), description = COALESCE($3::text, description),
			updated_by = $4, updated_at = $5,`+setKey+`
		WHERE id = $1
		RETURNING `+writtenColumns,
		args...,
	)
	if err != nil {
		return Written{}, fmt.Errorf("patch signing key: %w", translateError(err))
	}

	return stored.written(), nil
}

// Delete removes the record with the given ID. It returns ErrInUse, without removing it, while a repository links
// it.
func (r *PostgresRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res, err := r.querier(ctx).ExecContext(ctx, `DELETE FROM signing_keys WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete signing key: %w", translateError(err))
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete signing key: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("delete signing key: %w", ErrNotFound)
	}

	return nil
}

// ListSecretIDs returns the distinct IDs of the secrets that the records' private keys are sealed under, in
// order: none for a table without records.
func (r *PostgresRepository) ListSecretIDs(ctx context.Context) ([]string, error) {
	ids := []string{}
	err := r.querier(ctx).SelectContext(ctx, &ids, `SELECT DISTINCT secret_id FROM signing_keys ORDER BY secret_id`)
	if err != nil {
		return nil, fmt.Errorf("list signing key secret ids: %w", err)
	}

	return ids, nil
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}
