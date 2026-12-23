// Package service implements the session domain: logging in with a password, the sessions that keep a browser
// logged in afterwards, and the rules for seeing and ending them.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/pagination"
	passwordservice "pkgsilo/feature/password/service"
	"pkgsilo/feature/session/repository"
)

const (
	// tokenPrefix starts every token, so that a token can be told apart from other values, by secret scanners
	// too.
	tokenPrefix = "pss_"
	// lastSeenInterval is the least time between two writes of a session's last use, so that a busy session
	// doesn't cause a write per request. The idle timeout is accurate to about that much.
	lastSeenInterval = time.Minute
	// maxUserAgentBytes is the most of a User-Agent header that a session stores, so that a huge header isn't
	// stored with every session. Real ones are far shorter.
	maxUserAgentBytes = 512
)

// SessionService logs identities in with their passwords, authenticates the tokens of their sessions, and lists
// and ends sessions.
//
// Policies govern List, Get and Delete, which work on the sessions of any identity. Each first checks that the
// actor may read the sessions' identity, and reports one that it may not like a missing one, with
// ErrIdentityNotFound. A session that has expired or that the actor may not read is reported like a missing one
// too, with ErrSessionNotFound. The sessions that they return hold only the fields that the actor may read, and
// the ID.
//
// No other method checks a policy, which is a deliberate exception: logging in is authentication, like
// presenting an API key, and an identity always sees and ends the session that its request is authenticated
// with, through GetCurrent and DeleteCurrent, so that no policy can block a logout.
type SessionService interface {
	// Login checks the input's username and password and returns a new session of their identity, with its
	// token. It first ends every expired session, and the session of the input's presented token. It returns a
	// *RejectedError whose reason is ErrUnknownCredentials, ErrInvalidPassword or ErrDisabledIdentity if the
	// username and password aren't accepted, which includes a password that's changed and an identity that's
	// disabled while they're checked, so that no session outlasts either. It isn't authorized, since a request
	// has no actor before it logs in. Its errors never hold the username, the password or a token.
	Login(ctx context.Context, in LoginInput) (CreatedSession, error)
	// Authenticate returns the session that the presented token belongs to and records its use. It returns
	// an error wrapping ErrMalformedToken, ErrUnknownToken, ErrExpiredSession or ErrDisabledIdentity if the
	// token isn't accepted.
	// Its errors never hold the token. It isn't authorized, since a request has no actor before it's
	// authenticated.
	Authenticate(ctx context.Context, token string) (AuthenticatedSession, error)
	// GetCurrent returns the session with the given ID that the actor's request is authenticated with, or
	// ErrSessionNotFound if the actor has none with it. It checks no policy.
	GetCurrent(ctx context.Context, actor, id uuid.UUID) (CurrentSession, error)
	// DeleteCurrent ends the session with the given ID that the actor's request is authenticated with, whose
	// token stops working at once. It returns ErrSessionNotFound if the actor has none with it. It checks no
	// policy.
	DeleteCurrent(ctx context.Context, actor, id uuid.UUID) error
	// List returns the page of up to limit sessions of the identity that skips the first offset, out of those
	// that haven't expired and that the actor may read, ordered by creation time. Only the last page can be
	// short.
	List(ctx context.Context, actor, identityID uuid.UUID, offset, limit int) (pagination.Page[Session], error)
	// Get returns the session with the given ID of the identity.
	Get(ctx context.Context, actor, identityID, id uuid.UUID) (Session, error)
	// Delete ends the session with the given ID of the identity, whose token stops working at once. It may be
	// the one that the actor's request is authenticated with. A session that the actor may read but not end is
	// reported with authz.ErrDenied.
	Delete(ctx context.Context, actor, identityID, id uuid.UUID) error
	// EndSessions ends every session of the identity, whose tokens stop working at once. An identity without
	// sessions is not an error. It isn't authorized: the password and identity services call it after they
	// authorized the change of the identity's password and disabling the identity, as the session terminators
	// that they own.
	EndSessions(ctx context.Context, identityID uuid.UUID) error
}

var _ passwordservice.SessionTerminator = SessionService(nil)

type sessionService struct {
	repo       repository.SessionRepository
	verifier   passwordservice.Verifier
	authorizer authz.Authorizer
	owners     authz.OwnerLoader
	lifetimes  Lifetimes
	now        func() time.Time
}

// NewSessionService returns a SessionService that stores sessions in repo, checks passwords with verifier, asks
// authorizer what an actor may do, loads the identities that own sessions with owners, and ends sessions after
// lifetimes.
func NewSessionService(
	repo repository.SessionRepository, verifier passwordservice.Verifier, authorizer authz.Authorizer,
	owners authz.OwnerLoader, lifetimes Lifetimes,
) SessionService {
	return newSessionService(repo, verifier, authorizer, owners, lifetimes, time.Now)
}

func newSessionService(
	repo repository.SessionRepository, verifier passwordservice.Verifier, authorizer authz.Authorizer,
	owners authz.OwnerLoader, lifetimes Lifetimes, now func() time.Time,
) *sessionService {
	return &sessionService{
		repo: repo, verifier: verifier, authorizer: authorizer, owners: owners, lifetimes: lifetimes, now: now,
	}
}

func (s *sessionService) Login(ctx context.Context, in LoginInput) (CreatedSession, error) {
	verified, err := s.verifier.Verify(ctx, in.Username, in.Password)
	if err != nil {
		return CreatedSession{}, fmt.Errorf("log in: %w", translateVerifyError(err))
	}

	now := s.now()
	if err := s.repo.DeleteExpired(ctx, now, now.Add(-s.lifetimes.IdleTimeout)); err != nil {
		return CreatedSession{}, fmt.Errorf("log in: %w", err)
	}
	// Any token with the prefix, whether its session is valid or not: deleting what doesn't exist is cheap.
	if strings.HasPrefix(in.PresentedToken, tokenPrefix) {
		if err := s.repo.DeleteByHash(ctx, hash(in.PresentedToken)); err != nil {
			return CreatedSession{}, fmt.Errorf("log in: %w", err)
		}
	}

	token := generateToken()
	rec := repository.SessionRecord{
		ID:         uuid.NewV4(),
		IdentityID: verified.IdentityID,
		TokenHash:  hash(token),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(s.lifetimes.MaxAge),
		UserAgent:  cleanUserAgent(in.UserAgent),
	}
	if in.ClientIP.IsValid() {
		rec.ClientIP = new(in.ClientIP.String())
	}
	stored, err := s.repo.Insert(ctx, rec, verified.PasswordHash)
	if errors.Is(err, repository.ErrPasswordChanged) {
		// The password was changed or deleted since it was verified, or its identity deleted: the password
		// given is no longer the identity's.
		return CreatedSession{}, fmt.Errorf("log in: %w",
			&RejectedError{IdentityID: verified.IdentityID, Reason: ErrInvalidPassword})
	}
	if errors.Is(err, repository.ErrIdentityDisabled) {
		// The identity was disabled since its password was verified.
		return CreatedSession{}, fmt.Errorf("log in: %w",
			&RejectedError{IdentityID: verified.IdentityID, Reason: ErrDisabledIdentity})
	}
	if err != nil {
		return CreatedSession{}, fmt.Errorf("log in: %w", err)
	}

	return CreatedSession{CurrentSession: toCurrentSession(stored), Token: token, RehashErr: verified.RehashErr}, nil
}

// cleanUserAgent returns the User-Agent header ua as valid UTF-8 without control characters, which PostgreSQL
// text can't always hold, and cut to at most maxUserAgentBytes bytes at a character boundary. Each run of bytes
// that isn't valid UTF-8 becomes one U+FFFD.
func cleanUserAgent(ua string) string {
	ua = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, strings.ToValidUTF8(ua, string(utf8.RuneError)))
	if len(ua) <= maxUserAgentBytes {
		return ua
	}

	end := maxUserAgentBytes
	for end > 0 && !utf8.RuneStart(ua[end]) {
		end--
	}

	return ua[:end]
}

func (s *sessionService) Authenticate(ctx context.Context, token string) (AuthenticatedSession, error) {
	if !strings.HasPrefix(token, tokenPrefix) {
		return AuthenticatedSession{}, ErrMalformedToken
	}

	rec, err := s.repo.GetByHash(ctx, hash(token))
	if errors.Is(err, repository.ErrNotFound) {
		return AuthenticatedSession{}, ErrUnknownToken
	}
	if err != nil {
		return AuthenticatedSession{}, fmt.Errorf("authenticate session: %w", err)
	}

	now := s.now()
	if s.hasExpired(rec.SessionRecord, now) {
		return AuthenticatedSession{}, fmt.Errorf("session %s: %w", rec.ID, ErrExpiredSession)
	}
	if rec.IdentityDisabled {
		return AuthenticatedSession{}, fmt.Errorf("session %s of identity %s: %w",
			rec.ID, rec.IdentityID, ErrDisabledIdentity)
	}

	if now.Sub(rec.LastSeenAt) >= lastSeenInterval {
		if err := s.repo.UpdateLastSeen(ctx, rec.ID, now); err != nil {
			return AuthenticatedSession{}, fmt.Errorf("authenticate session: %w", err)
		}
	}

	return AuthenticatedSession{ID: rec.ID, IdentityID: rec.IdentityID}, nil
}

func (s *sessionService) GetCurrent(ctx context.Context, actor, id uuid.UUID) (CurrentSession, error) {
	rec, err := s.repo.Get(ctx, actor, id)
	if err != nil {
		return CurrentSession{}, fmt.Errorf("get current session: %w", translateError(err))
	}

	return toCurrentSession(rec), nil
}

func (s *sessionService) DeleteCurrent(ctx context.Context, actor, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, actor, id); err != nil {
		return fmt.Errorf("delete current session: %w", translateError(err))
	}

	return nil
}

func (s *sessionService) List(
	ctx context.Context, actor, identityID uuid.UUID, offset, limit int,
) (pagination.Page[Session], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Session]{}, fmt.Errorf("list sessions: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return pagination.Page[Session]{}, fmt.Errorf("list sessions: %w", translateError(err))
	}

	recs, err := s.repo.ListAll(ctx, identityID)
	if err != nil {
		return pagination.Page[Session]{}, fmt.Errorf("list sessions: %w", err)
	}
	now := s.now()
	recs = slices.DeleteFunc(recs, func(rec repository.SessionRecord) bool { return s.hasExpired(rec, now) })

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, func(rec repository.SessionRecord) authz.Resource {
		return toResource(rec.ID, owner)
	})
	if err != nil {
		return pagination.Page[Session]{}, fmt.Errorf("list sessions: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	sessions := make([]Session, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.Access(decider, toResource(rec.ID, owner))
		if err != nil {
			return pagination.Page[Session]{}, fmt.Errorf("list sessions: %w", err)
		}
		sessions[i] = toSession.Map(rec, access)
	}

	return pagination.Page[Session]{Items: sessions, HasMore: page.HasMore}, nil
}

func (s *sessionService) Get(ctx context.Context, actor, identityID, id uuid.UUID) (Session, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Session{}, fmt.Errorf("get session: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return Session{}, fmt.Errorf("get session: %w", translateError(err))
	}

	rec, err := s.getReadable(ctx, decider, owner, id)
	if err != nil {
		return Session{}, fmt.Errorf("get session: %w", err)
	}

	access, err := actions.Access(decider, toResource(id, owner))
	if err != nil {
		return Session{}, fmt.Errorf("get session: %w", err)
	}

	return toSession.Map(rec, access), nil
}

func (s *sessionService) Delete(ctx context.Context, actor, identityID, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return fmt.Errorf("delete session: %w", translateError(err))
	}

	if _, err := s.getReadable(ctx, decider, owner, id); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	can, err := decider.Can(actions.Delete(), toResource(id, owner))
	if err != nil {
		return fmt.Errorf("delete session: check action: %w", err)
	}
	if !can {
		return fmt.Errorf("delete session: %w", authz.ErrDenied)
	}

	if err := s.repo.Delete(ctx, identityID, id); err != nil {
		return fmt.Errorf("delete session: %w", translateError(err))
	}

	return nil
}

func (s *sessionService) EndSessions(ctx context.Context, identityID uuid.UUID) error {
	if err := s.repo.DeleteByIdentity(ctx, identityID); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}

	return nil
}

// getReadable returns the record of the session with the given ID of the owner. It reports a session that has
// expired, or that the decider doesn't allow to read, like a missing one.
func (s *sessionService) getReadable(
	ctx context.Context, decider authz.Decider, owner *authz.Owner, id uuid.UUID,
) (repository.SessionRecord, error) {
	rec, err := s.repo.Get(ctx, owner.ID, id)
	if err != nil {
		return repository.SessionRecord{}, translateError(err)
	}
	if s.hasExpired(rec, s.now()) {
		return repository.SessionRecord{}, ErrSessionNotFound
	}

	can, err := decider.Can(actions.Read(), toResource(id, owner))
	if err != nil {
		return repository.SessionRecord{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.SessionRecord{}, ErrSessionNotFound
	}

	return rec, nil
}

// hasExpired reports whether the session of rec has reached its maximum age or been idle for too long at now. Its
// record stays stored until the next login.
func (s *sessionService) hasExpired(rec repository.SessionRecord, now time.Time) bool {
	return !now.Before(rec.ExpiresAt) || !now.Before(rec.LastSeenAt.Add(s.lifetimes.IdleTimeout))
}

// toResource returns the session with the given ID of the owner as a resource of a decision.
func toResource(id uuid.UUID, owner *authz.Owner) authz.Resource {
	return authz.Resource{Type: actions.Type(), ID: id, Owner: owner}
}

// translateVerifyError replaces a rejection of the verifier with the service's own.
func translateVerifyError(err error) error {
	rejected, ok := errors.AsType[*passwordservice.RejectedError](err)
	if !ok {
		return err
	}

	reason := ErrInvalidPassword
	switch {
	case errors.Is(rejected.Reason, passwordservice.ErrUnknownCredentials):
		reason = ErrUnknownCredentials
	case errors.Is(rejected.Reason, passwordservice.ErrDisabledIdentity):
		reason = ErrDisabledIdentity
	}

	return &RejectedError{IdentityID: rejected.IdentityID, Reason: reason}
}

// toSession builds the session of a record, with its ID and the fields that the actor may read. Every other field
// stays hidden.
var toSession = authz.NewMapper[repository.SessionRecord, Session](actions)

// toCurrentSession builds the session of a record as its own identity sees it.
func toCurrentSession(rec repository.SessionRecord) CurrentSession {
	return CurrentSession{
		ID:         rec.ID,
		IdentityID: rec.IdentityID,
		CreatedAt:  rec.CreatedAt,
		LastSeenAt: rec.LastSeenAt,
		ExpiresAt:  rec.ExpiresAt,
	}
}

// hash returns the hash of token that's stored and looked up. It's deterministic, so that a token can be
// found by it, which is safe without a slow password hash because tokens can't be guessed.
func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

// generateToken returns a new token: the prefix and at least 256 random bits, since rand.Text holds at least
// 128.
func generateToken() string {
	return tokenPrefix + rand.Text() + rand.Text()
}
