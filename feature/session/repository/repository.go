// Package repository persists sessions.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"uuid"

	"pkgsilo/core/database"
)

// SessionRepository stores session records.
type SessionRepository interface {
	// Insert stores a new record and returns it as stored, but only while the password of its identity still
	// has the hash passwordHash, which its login verified, so that a session can't outlast a change of that
	// password. It returns ErrPasswordChanged if the password was changed or deleted since, or the identity
	// was deleted.
	Insert(ctx context.Context, rec SessionRecord, passwordHash string) (SessionRecord, error)
	// Get returns the record with the given ID of the given identity.
	Get(ctx context.Context, identityID, id uuid.UUID) (SessionRecord, error)
	// GetByHash returns the record with the given token hash, whatever its identity.
	GetByHash(ctx context.Context, tokenHash []byte) (SessionRecord, error)
	// UpdateLastSeen sets the last use of the record with the given ID. A record that no longer exists is
	// not an error: its session ended while it was in use.
	UpdateLastSeen(ctx context.Context, id uuid.UUID, lastSeenAt time.Time) error
	// Delete removes the record with the given ID of the given identity.
	Delete(ctx context.Context, identityID, id uuid.UUID) error
	// DeleteByHash removes the record with the given token hash, if there is one.
	DeleteByHash(ctx context.Context, tokenHash []byte) error
	// DeleteByIdentity removes every record of the given identity. An identity without records is not an
	// error.
	DeleteByIdentity(ctx context.Context, identityID uuid.UUID) error
	// DeleteExpired removes every record that expires at or before now, or was last seen at or before
	// idleSince.
	DeleteExpired(ctx context.Context, now, idleSince time.Time) error
}

// sessionColumns are the columns of a record. The client IP is read in its text form without a prefix
// length, so that it parses as an address.
const (
	sessionColumns = "id, identity_id, token_hash, created_at, last_seen_at, expires_at, client_ip, user_agent"
	selectColumns  = "id, identity_id, token_hash, created_at, last_seen_at, expires_at, host(client_ip) AS client_ip, " +
		"user_agent"
)

// PostgresSessionRepository stores session records in the sessions table of PostgreSQL.
type PostgresSessionRepository struct {
	db database.Querier
}

var _ SessionRepository = (*PostgresSessionRepository)(nil)

// NewPostgresSessionRepository returns a PostgresSessionRepository that stores records in db.
func NewPostgresSessionRepository(db database.Querier) *PostgresSessionRepository {
	return &PostgresSessionRepository{db: db}
}

// Insert stores a new record and returns it as stored, but only while the password of its identity still has
// the hash passwordHash, in one statement. It reads the passwords table of the password feature, and locks the
// password's row until it's done: a change of the password that comes first leaves another hash, and one that
// comes later waits for the session and then ends it with the identity's other sessions.
func (r *PostgresSessionRepository) Insert(
	ctx context.Context, rec SessionRecord, passwordHash string,
) (SessionRecord, error) {
	var stored SessionRecord
	err := r.querier(ctx).GetContext(ctx, &stored, `
		INSERT INTO sessions (`+sessionColumns+`)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8 FROM passwords
		WHERE identity_id = $2 AND hash = $9
		FOR SHARE
		RETURNING `+selectColumns,
		rec.ID, rec.IdentityID, rec.TokenHash, rec.CreatedAt, rec.LastSeenAt, rec.ExpiresAt, rec.ClientIP,
		rec.UserAgent, passwordHash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionRecord{}, fmt.Errorf("insert session: %w", ErrPasswordChanged)
	}
	if err != nil {
		return SessionRecord{}, fmt.Errorf("insert session: %w", err)
	}

	return stored, nil
}

// Get returns the record with the given ID of the given identity.
func (r *PostgresSessionRepository) Get(ctx context.Context, identityID, id uuid.UUID) (SessionRecord, error) {
	var rec SessionRecord
	err := r.querier(ctx).GetContext(ctx, &rec,
		`SELECT `+selectColumns+` FROM sessions WHERE identity_id = $1 AND id = $2`, identityID, id)
	if err != nil {
		return SessionRecord{}, fmt.Errorf("get session: %w", translateError(err))
	}

	return rec, nil
}

// GetByHash returns the record with the given token hash, whatever its identity.
func (r *PostgresSessionRepository) GetByHash(ctx context.Context, tokenHash []byte) (SessionRecord, error) {
	var rec SessionRecord
	err := r.querier(ctx).GetContext(ctx, &rec, `SELECT `+selectColumns+` FROM sessions WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return SessionRecord{}, fmt.Errorf("get session by hash: %w", translateError(err))
	}

	return rec, nil
}

// UpdateLastSeen sets the last use of the record with the given ID. A record that no longer exists is not an
// error: its session ended while it was in use.
func (r *PostgresSessionRepository) UpdateLastSeen(ctx context.Context, id uuid.UUID, lastSeenAt time.Time) error {
	_, err := r.querier(ctx).ExecContext(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, id, lastSeenAt)
	if err != nil {
		return fmt.Errorf("update session last seen: %w", err)
	}

	return nil
}

// Delete removes the record with the given ID of the given identity.
func (r *PostgresSessionRepository) Delete(ctx context.Context, identityID, id uuid.UUID) error {
	res, err := r.querier(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE identity_id = $1 AND id = $2`, identityID, id)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("delete session: %w", ErrNotFound)
	}

	return nil
}

// DeleteByHash removes the record with the given token hash, if there is one.
func (r *PostgresSessionRepository) DeleteByHash(ctx context.Context, tokenHash []byte) error {
	if _, err := r.querier(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session by hash: %w", err)
	}

	return nil
}

// DeleteByIdentity removes every record of the given identity, in one statement.
func (r *PostgresSessionRepository) DeleteByIdentity(ctx context.Context, identityID uuid.UUID) error {
	if _, err := r.querier(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE identity_id = $1`, identityID); err != nil {
		return fmt.Errorf("delete sessions of identity: %w", err)
	}

	return nil
}

// DeleteExpired removes every record that expires at or before now, or was last seen at or before idleSince,
// in one statement.
func (r *PostgresSessionRepository) DeleteExpired(ctx context.Context, now, idleSince time.Time) error {
	_, err := r.querier(ctx).ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at <= $1 OR last_seen_at <= $2`, now, idleSince)
	if err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}

	return nil
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresSessionRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}
