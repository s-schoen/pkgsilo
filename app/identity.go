package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/jmoiron/sqlx"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/database"
	identityrepo "pkgsilo/feature/identity/repository"
	identityservice "pkgsilo/feature/identity/service"
	passwordrepo "pkgsilo/feature/password/repository"
	passwordservice "pkgsilo/feature/password/service"
	sessionrepo "pkgsilo/feature/session/repository"
	sessionservice "pkgsilo/feature/session/service"
)

// FindIdentity returns the ID of the identity in db that has the username, or an error wrapping
// identityservice.ErrIdentityNotFound if none has it.
func FindIdentity(ctx context.Context, db *sqlx.DB, username string) (uuid.UUID, error) {
	identities := newSystemIdentityService(db)
	identity, err := identities.GetByUsername(ctx, audit.SystemActor(), username)
	if err != nil {
		return uuid.UUID{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	return identity.ID, nil
}

// HasIdentities reports whether db has any identity. Without one, nobody can log in.
func HasIdentities(ctx context.Context, db *sqlx.DB) (bool, error) {
	identities := newSystemIdentityService(db)
	page, err := identities.List(ctx, audit.SystemActor(), identityservice.ListFilter{}, 0, 1)
	if err != nil {
		return false, err //nolint:wrapcheck // The service's error says what failed.
	}

	return len(page.Items) > 0, nil
}

// CheckUsernameFree returns an error wrapping identityservice.ErrUsernameTaken if an identity in db has the username.
// The username may still be taken afterwards: it only spares an operator from typing a password in vain.
func CheckUsernameFree(ctx context.Context, db *sqlx.DB, username string) error {
	_, err := FindIdentity(ctx, db, username)
	switch {
	case err == nil:
		return identityservice.ErrUsernameTaken
	case errors.Is(err, identityservice.ErrIdentityNotFound):
		return nil
	default:
		return err
	}
}

// CreateIdentity creates an identity that logs in with the password, in one transaction, as pkgsilo itself, so that
// nothing limits what it may do. The caller validates in and password with the rules of their services. It returns an
// error wrapping identityservice.ErrUsernameTaken if the username is taken. An error leaves nothing behind. It logs the
// new identity to logger.
func CreateIdentity(
	ctx context.Context, db *sqlx.DB, in identityservice.IdentityInput, password string, logger *slog.Logger,
) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	// Does nothing once the transaction is committed.
	defer func() { _ = tx.Rollback() }()

	identityID, err := createIdentity(ctx, tx, in, password)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	logger.InfoContext(ctx, "created identity", append(systemLogAttrs(identityID), "username", in.Username)...)

	return nil
}

// createIdentity creates an identity with the password in tx, as pkgsilo itself, and returns its ID.
func createIdentity(
	ctx context.Context, tx *sqlx.Tx, in identityservice.IdentityInput, password string,
) (uuid.UUID, error) {
	identities := newSystemIdentityService(tx)
	identity, err := identities.Create(ctx, audit.SystemActor(), in)
	if err != nil {
		return uuid.UUID{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	_, err = newSystemPasswordService(tx).Set(ctx, audit.SystemActor(), identity.ID,
		passwordservice.PasswordInput{NewPassword: password})
	if err != nil {
		return uuid.UUID{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	return identity.ID, nil
}

// SetDisabled disables or enables the identity in db that has the username, as pkgsilo itself, so that nothing limits
// what it may do, and reports whether that changed anything. Disabling ends the identity's sessions, in the same
// transaction. An identity that already is in that state isn't written. It returns an error wrapping
// identityservice.ErrIdentityNotFound if no identity has the username. An error changes nothing. It logs the change to
// logger.
func SetDisabled(
	ctx context.Context, db *sqlx.DB, username string, disabled bool, logger *slog.Logger,
) (changed bool, err error) {
	// The service commits the change itself, so it logs it too.
	identities := newIdentityService(db, newSystemSessionService(db), authz.AllowAll(), logger)
	identity, err := identities.GetByUsername(ctx, audit.SystemActor(), username)
	if err != nil {
		return false, err //nolint:wrapcheck // The service's error says what failed.
	}
	if identity.Disabled == authz.Visible(disabled) {
		return false, nil
	}

	_, err = identities.Patch(ctx, audit.SystemActor(), identity.ID, identityservice.IdentityPatch{Disabled: &disabled})
	if err != nil {
		return false, err //nolint:wrapcheck // The service's error says what failed.
	}

	return true, nil
}

// SetPassword sets the password of the identity, also a first one, and ends its sessions, in one transaction, as
// pkgsilo itself, so that nothing limits what it may do. It reports whether the identity is disabled, which it stays,
// so that the password doesn't log in yet. The caller validates password with the rules of the password service. It
// returns an error wrapping passwordservice.ErrIdentityNotFound if the identity doesn't exist. An error changes
// nothing. It logs the change to logger, without the password.
func SetPassword(
	ctx context.Context, db *sqlx.DB, identityID uuid.UUID, password string, logger *slog.Logger,
) (disabled bool, err error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin transaction: %w", err)
	}
	// Does nothing once the transaction is committed.
	defer func() { _ = tx.Rollback() }()

	_, err = newSystemPasswordService(tx).Set(ctx, audit.SystemActor(), identityID,
		passwordservice.PasswordInput{NewPassword: password})
	if err != nil {
		return false, err //nolint:wrapcheck // The service's error says what failed.
	}
	identity, err := newSystemIdentityService(tx).Get(ctx, audit.SystemActor(), identityID)
	if err != nil {
		return false, err //nolint:wrapcheck // The service's error says what failed.
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit transaction: %w", err)
	}
	logger.InfoContext(ctx, "set password", systemLogAttrs(identityID)...)

	return identity.Disabled == authz.Visible(true), nil
}

// newIdentityService returns the identity service on db, a connection pool or a transaction, which asks authorizer. It
// ends the sessions of an identity that it disables with sessions, in the same transaction, and logs to logger.
func newIdentityService(
	db database.Querier, sessions sessionservice.SessionService, authorizer authz.Authorizer, logger *slog.Logger,
) identityservice.IdentityService {
	return identityservice.NewIdentityService(identityrepo.NewPostgresIdentityRepository(db),
		database.NewPostgresTransactor(db), sessions, authorizer, logger)
}

// newSystemIdentityService returns the identity service on db, a connection pool or a transaction, that allows
// everything.
func newSystemIdentityService(db database.Querier) identityservice.IdentityService {
	return newIdentityService(db, newSystemSessionService(db), authz.AllowAll(), discardLogger())
}

// newSystemPasswordService returns the password service on tx that allows everything. It ends the sessions of an
// identity whose password it sets in tx too.
func newSystemPasswordService(tx *sqlx.Tx) passwordservice.PasswordService {
	return passwordservice.NewPasswordService(passwordrepo.NewPostgresPasswordRepository(tx), authz.AllowAll(),
		authz.NewOwners(tx, identityservice.Actions().Read()), newSystemSessionService(tx), discardLogger())
}

// newSystemSessionService returns the session service on db, for services that end sessions.
func newSystemSessionService(db database.Querier) sessionservice.SessionService {
	// Only ends all sessions of an identity, so it needs no lifetimes.
	return sessionservice.NewSessionService(sessionrepo.NewPostgresSessionRepository(db),
		passwordservice.NewVerifier(passwordrepo.NewPostgresPasswordRepository(db)), authz.AllowAll(),
		authz.NewOwners(db, identityservice.Actions().Read()), sessionservice.Lifetimes{})
}

// discardLogger returns the logger of the services that run in a transaction of this package: it drops their lines,
// since the change that they log may still be rolled back. The function that commits the transaction logs it instead.
func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// systemLogAttrs returns the attributes of a log line about a change that pkgsilo itself made to the identity with
// the given ID, named like those of the services.
func systemLogAttrs(identityID uuid.UUID) []any {
	return []any{"identity_id", audit.SystemActor().String(), "target_identity_id", identityID.String()}
}
