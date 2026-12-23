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
	// password, and only while the identity is enabled. It returns ErrPasswordChanged if the password was
	// changed or deleted since, or the identity was deleted, and ErrIdentityDisabled if only the identity was
	// disabled since.
	Insert(ctx context.Context, rec SessionRecord, passwordHash string) (SessionRecord, error)
	// Get returns the record with the given ID of the given identity.
	Get(ctx context.Context, identityID, id uuid.UUID) (SessionRecord, error)
	// GetByHash returns the record with the given token hash, whatever its identity, and whether that identity
	// is disabled.
	GetByHash(ctx context.Context, tokenHash []byte) (CredentialRecord, error)
	// ListAll returns all records of the given identity, ordered by creation time, including those of sessions
	// that have expired but aren't deleted yet.
	ListAll(ctx context.Context, identityID uuid.UUID) ([]SessionRecord, error)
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
// the hash passwordHash and the identity is enabled, in one statement. It reads the identities and passwords
// tables of the identity and password features, and locks both rows until it's done: a change of the password or
// a disabling that comes first is seen, and one that comes later waits for the session and then ends it with the
// identity's other sessions. The lock that the foreign key takes on the identity isn't enough, since it lets an
// update of disabled_at pass. The identity is locked first, as a delete of the identity does, which cascades to
// the password, so that the two can't deadlock.
func (r *PostgresSessionRepository) Insert(
	ctx context.Context, rec SessionRecord, passwordHash string,
) (SessionRecord, error) {
	var stored SessionRecord
	err := r.querier(ctx).GetContext(ctx, &stored, `
		INSERT INTO sessions (`+sessionColumns+`)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8 FROM identities i
		JOIN passwords p ON p.identity_id = i.id
		WHERE i.id = $2 AND i.disabled_at IS NULL AND p.hash = $9
		FOR SHARE OF i, p
		RETURNING `+selectColumns,
		rec.ID, rec.IdentityID, rec.TokenHash, rec.CreatedAt, rec.LastSeenAt, rec.ExpiresAt, rec.ClientIP,
		rec.UserAgent, passwordHash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionRecord{}, fmt.Errorf("insert session: %w", r.insertRefusal(ctx, rec.IdentityID, passwordHash))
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

// GetByHash returns the record with the given token hash, whatever its identity, and whether that identity is
// disabled, in one query. It reads the identities table of the identity feature.
func (r *PostgresSessionRepository) GetByHash(ctx context.Context, tokenHash []byte) (CredentialRecord, error) {
	var rec CredentialRecord
	err := r.querier(ctx).GetContext(ctx, &rec, `
		SELECT `+selectColumns+`,
			(SELECT i.disabled_at IS NOT NULL FROM identities i WHERE i.id = identity_id) AS identity_disabled
		FROM sessions
		WHERE token_hash = $1`,
		tokenHash,
	)
	if err != nil {
		return CredentialRecord{}, fmt.Errorf("get session by hash: %w", translateError(err))
	}

	return rec, nil
}

// ListAll returns all records of the given identity, ordered by creation time, including those of sessions that
// have expired but aren't deleted yet.
func (r *PostgresSessionRepository) ListAll(ctx context.Context, identityID uuid.UUID) ([]SessionRecord, error) {
	var recs []SessionRecord
	err := r.querier(ctx).SelectContext(ctx, &recs, `
		SELECT `+selectColumns+` FROM sessions
		WHERE identity_id = $1
		ORDER BY created_at, id`,
		identityID,
	)
	if err != nil {
		return nil, fmt.Errorf("list all sessions: %w", err)
	}

	return recs, nil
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

// insertRefusal returns why Insert stored nothing: ErrIdentityDisabled if the password of the identity still has
// the hash passwordHash and the identity is disabled, and ErrPasswordChanged otherwise. Only a login that loses
// a race against a disabling or a change of the password needs this query.
func (r *PostgresSessionRepository) insertRefusal(
	ctx context.Context, identityID uuid.UUID, passwordHash string,
) error {
	var disabled bool
	err := r.querier(ctx).GetContext(ctx, &disabled, `
		SELECT EXISTS (
			SELECT FROM identities i
			JOIN passwords p ON p.identity_id = i.id
			WHERE i.id = $1 AND i.disabled_at IS NOT NULL AND p.hash = $2
		)`,
		identityID, passwordHash,
	)
	if err != nil {
		return fmt.Errorf("find out why nothing was stored: %w", err)
	}
	if disabled {
		return ErrIdentityDisabled
	}

	return ErrPasswordChanged
}

// querier returns the transaction in ctx, or the repository's db outside one.
func (r *PostgresSessionRepository) querier(ctx context.Context) database.Querier {
	return database.QuerierFrom(ctx, r.db)
}
