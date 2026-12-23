package service

import (
	"net/netip"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
)

// Session keeps a browser logged in as its identity, until it's idle for longer than the idle timeout or
// older than the maximum age. It's a session as the policies let an actor see it: every field but the ID is
// hidden unless the actor may read it. It never holds the token or its hash. The authz tag of a field names its
// action, such as session:read:clientIp.
type Session struct {
	ID         uuid.UUID
	IdentityID authz.Field[uuid.UUID] `authz:"identityId"`
	CreatedAt  authz.Field[time.Time] `authz:"createdAt"`
	// LastSeenAt is when the session was last used. It's accurate to about a minute.
	LastSeenAt authz.Field[time.Time] `authz:"lastSeenAt"`
	// ExpiresAt is when the session ends at the latest, however often it's used.
	ExpiresAt authz.Field[time.Time] `authz:"expiresAt"`
	// ClientIP is the client's IP address at login, or nil if it was unknown. Later addresses aren't tracked.
	ClientIP authz.Field[*string] `authz:"clientIp"`
	// UserAgent is the User-Agent header of the login, as LoginInput says it's stored.
	UserAgent authz.Field[string] `authz:"userAgent"`
	// AllowedActions are the actions that the actor may do to the session.
	AllowedActions authz.AllowedActions
}

// CurrentSession is the session that a request is authenticated with, or that a login just created, as its own
// identity sees it. No policy decides who may see it, unlike Session.
type CurrentSession struct {
	ID         uuid.UUID
	IdentityID uuid.UUID
	CreatedAt  time.Time
	// LastSeenAt is when the session was last used. It's accurate to about a minute.
	LastSeenAt time.Time
	// ExpiresAt is when the session ends at the latest, however often it's used.
	ExpiresAt time.Time
}

// CreatedSession is a new session with its token, which can't be retrieved later.
type CreatedSession struct {
	CurrentSession

	Token string
	// RehashErr is why the outdated hash of the password that logged in couldn't be replaced with a rehash,
	// or nil. The login succeeds all the same, and the next one tries the rehash again.
	RehashErr error
}

// AuthenticatedSession is the session that a presented token belongs to, as far as a request needs it once
// it's authenticated.
type AuthenticatedSession struct {
	ID uuid.UUID
	// IdentityID is the identity that the request acts as.
	IdentityID uuid.UUID
}

// LoginInput holds what a login sends and what the request tells about its client.
type LoginInput struct {
	Username string
	Password string
	// PresentedToken is the session token that the request already carries, or empty for none. Its session
	// ends, so that a token that someone planted in the browser before the login can't become logged in.
	PresentedToken string
	// ClientIP is the client's IP address, or the zero Addr if it's unknown.
	ClientIP netip.Addr
	// UserAgent is the request's User-Agent header as received. The session stores it as valid UTF-8 without
	// control characters, and only its first 512 bytes.
	UserAgent string
}

// Lifetimes are the limits of a session's life. A session has expired once either is exceeded.
type Lifetimes struct {
	// IdleTimeout is how long a session lasts without being used.
	IdleTimeout time.Duration
	// MaxAge is how long a session lasts at most after its login, however often it's used.
	MaxAge time.Duration
}

var (
	// UsernameRules are the rules of a login's username: it must not be empty. A username that no identity
	// could have is rejected like an unknown one, so that the login answers both in the same way.
	UsernameRules = []validation.Rule{validation.Required}
	// PasswordRules are the rules of a login's password: it must not be empty. It's never trimmed or
	// normalized, so that it's checked exactly as received.
	PasswordRules = []validation.Rule{validation.Required}
)
