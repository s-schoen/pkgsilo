package api

import (
	"net/netip"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/envelope"
	"pkgsilo/feature/session/service"
)

// LoginRequest is the body of a login.
type LoginRequest struct {
	Username string `json:"username" jsonschema:"The username of the identity to log in as."`
	Password string `json:"password" jsonschema:"The identity's password, exactly as it was set."`
}

// Validate reports the invalid members of r as validation.Errors.
func (r LoginRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Username, service.UsernameRules...),
		validation.Field(&r.Password, service.PasswordRules...),
	)
}

func (r LoginRequest) toInput(presentedToken string, clientIP netip.Addr, userAgent string) service.LoginInput {
	return service.LoginInput{
		Username: r.Username, Password: r.Password, PresentedToken: presentedToken, ClientIP: clientIP,
		UserAgent: userAgent,
	}
}

// CurrentSessionResponse is the representation of the request's own session, and of the one that a login created.
// It never holds the session's token, which only its cookie does. No policy hides its fields, unlike those of
// SessionResponse, since only its own identity ever sees it.
type CurrentSessionResponse struct {
	ID         uuid.UUID                 `json:"id"                  jsonschema:"The session's ID."`
	IdentityID envelope.Field[uuid.UUID] `json:"identityId,omitzero" jsonschema:"The identity that the session is logged in as."`
	CreatedAt  envelope.Field[time.Time] `json:"createdAt,omitzero"  jsonschema:"When the session was created by a login."`
	ExpiresAt  envelope.Field[time.Time] `json:"expiresAt,omitzero"  jsonschema:"When the session ends at the latest, however often it's used. It ends earlier if it's idle for too long."`
}

func toCurrentSessionResponse(s service.CurrentSession) CurrentSessionResponse {
	return CurrentSessionResponse{
		ID:         s.ID,
		IdentityID: envelope.Visible(s.IdentityID),
		CreatedAt:  envelope.Visible(s.CreatedAt),
		ExpiresAt:  envelope.Visible(s.ExpiresAt),
	}
}

// SessionResponse is the representation of a session of an identity in responses. A field that the caller may not
// read is absent. It never holds the session's token or its hash.
type SessionResponse struct {
	ID             uuid.UUID                       `json:"id"                      jsonschema:"The session's ID."`
	IdentityID     envelope.Field[uuid.UUID]       `json:"identityId,omitzero"     jsonschema:"The identity that the session is logged in as."`
	CreatedAt      envelope.Field[time.Time]       `json:"createdAt,omitzero"      jsonschema:"When the session was created by a login."`
	LastSeenAt     envelope.Field[time.Time]       `json:"lastSeenAt,omitzero"     jsonschema:"When the session was last used, accurate to about a minute."`
	ExpiresAt      envelope.Field[time.Time]       `json:"expiresAt,omitzero"      jsonschema:"When the session ends at the latest, however often it's used. It ends earlier if it's idle for too long."`
	ClientIP       envelope.Field[*string]         `json:"clientIp,omitzero"       jsonschema:"The client's IP address at the login, or null if it was unknown. Later addresses aren't tracked."`
	UserAgent      envelope.Field[string]          `json:"userAgent,omitzero"      jsonschema:"The User-Agent header of the login, without control characters and cut to 512 bytes. Empty if the login sent none."`
	AllowedActions envelope.Field[[]SessionAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow the caller to do to it: session:delete."`
}

// SessionAction is the name of an action that the caller may do to a session, as SessionResponse lists them: one of
// service.Actions().Allowable().
type SessionAction string

// EnumValues returns the names of the actions that SessionResponse can list, the enum of its schema.
func (SessionAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toSessionResponse(s service.Session) SessionResponse {
	return SessionResponse{
		ID:             s.ID,
		IdentityID:     envelope.NewField(s.IdentityID.Get()),
		CreatedAt:      envelope.NewField(s.CreatedAt.Get()),
		LastSeenAt:     envelope.NewField(s.LastSeenAt.Get()),
		ExpiresAt:      envelope.NewField(s.ExpiresAt.Get()),
		ClientIP:       envelope.NewField(s.ClientIP.Get()),
		UserAgent:      envelope.NewField(s.UserAgent.Get()),
		AllowedActions: envelope.NewActions[SessionAction](s.AllowedActions),
	}
}
