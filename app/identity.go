package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	identityrepo "pkgsilo/feature/identity/repository"
	identityservice "pkgsilo/feature/identity/service"
	passwordrepo "pkgsilo/feature/password/repository"
	passwordservice "pkgsilo/feature/password/service"
	sessionrepo "pkgsilo/feature/session/repository"
	sessionservice "pkgsilo/feature/session/service"
)

// CheckUsernameFree returns an error wrapping identityservice.ErrUsernameTaken if an identity in db has the username.
// The username may still be taken afterwards: it only spares an operator from typing a password in vain.
func CheckUsernameFree(ctx context.Context, db *sqlx.DB, username string) error {
	identities := identityservice.NewIdentityService(identityrepo.NewPostgresIdentityRepository(db), authz.AllowAll())
	_, err := identities.GetByUsername(ctx, audit.SystemActor(), username)
	switch {
	case err == nil:
		return identityservice.ErrUsernameTaken
	case errors.Is(err, identityservice.ErrIdentityNotFound):
		return nil
	default:
		return fmt.Errorf("find identity: %w", err)
	}
}

// CreateIdentity creates an identity that logs in with the password, in one transaction, as pkgsilo itself, so that
// nothing limits what it may do. The caller validates in and password with the rules of their services. It returns an
// error wrapping identityservice.ErrUsernameTaken if the username is taken. An error leaves nothing behind.
func CreateIdentity(ctx context.Context, db *sqlx.DB, in identityservice.IdentityInput, password string) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	// Does nothing once the transaction is committed.
	defer func() { _ = tx.Rollback() }()

	identities := identityservice.NewIdentityService(identityrepo.NewPostgresIdentityRepository(tx), authz.AllowAll())
	identity, err := identities.Create(ctx, audit.SystemActor(), in)
	if err != nil {
		return err //nolint:wrapcheck // The service's error says what failed.
	}

	_, err = newSystemPasswordService(tx).Set(ctx, audit.SystemActor(), identity.ID,
		passwordservice.PasswordInput{NewPassword: password})
	if err != nil {
		return err //nolint:wrapcheck // The service's error says what failed.
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// newSystemPasswordService returns the password service on tx that allows everything. It ends the sessions of an
// identity whose password it sets in tx too.
func newSystemPasswordService(tx *sqlx.Tx) passwordservice.PasswordService {
	repo := passwordrepo.NewPostgresPasswordRepository(tx)
	// Only ends sessions, so it needs no lifetimes.
	sessions := sessionservice.NewSessionService(sessionrepo.NewPostgresSessionRepository(tx),
		passwordservice.NewVerifier(repo), sessionservice.Lifetimes{})

	return passwordservice.NewPasswordService(repo, authz.AllowAll(),
		authz.NewOwners(tx, identityservice.Actions().Read()), sessions)
}
