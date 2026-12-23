// Package tools offers the session tools of the MCP endpoint, which let an agent review the sessions of
// pkgsilo's identities and end them. It offers no tool that logs in, since the password and the session's token
// would pass through the model's context.
package tools

import (
	"time"
	"uuid"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/session/service"
)

// ListInput is the input of session_list: the identity, and the page of its sessions. Its Validate is
// mcpserver.ListInput's, since any identity ID can be looked up.
type ListInput struct {
	mcpserver.ListInput

	IdentityID uuid.UUID `json:"identityId" jsonschema:"The ID of the identity whose sessions to list, as identity_list, identity_get and identity_whoami return it."`
}

// DeleteInput is the input of session_delete: a session of an identity.
type DeleteInput struct {
	IdentityID uuid.UUID `json:"identityId" jsonschema:"The ID of the identity that the session is logged in as, as identity_list, identity_get and identity_whoami return it."`
	ID         uuid.UUID `json:"id"         jsonschema:"The ID of the session, as session_list returns it."`
}

// Validate reports no error: any IDs can be looked up.
func (DeleteInput) Validate() error {
	return nil
}

// SessionOutput is a session in the output of a tool, as SessionResponse is in the HTTP API. It never holds the
// session's token or its hash. A field that the actor may not read is absent. The members' descriptions are part
// of the output schema, which describes them to agents.
type SessionOutput struct {
	ID             uuid.UUID                       `json:"id" jsonschema:"The session's ID."`
	IdentityID     envelope.Field[uuid.UUID]       `json:"identityId,omitzero" jsonschema:"The identity that it is logged in as."`
	CreatedAt      envelope.Field[time.Time]       `json:"createdAt,omitzero" jsonschema:"When a login created it."`
	LastSeenAt     envelope.Field[time.Time]       `json:"lastSeenAt,omitzero" jsonschema:"When it was last used, accurate to about a minute."`
	ExpiresAt      envelope.Field[time.Time]       `json:"expiresAt,omitzero" jsonschema:"When it ends at the latest, however often it is used. It ends earlier if it is idle for too long."`
	ClientIP       envelope.Field[*string]         `json:"clientIp,omitzero" jsonschema:"The client's IP address at the login, or null if it was unknown. Later addresses are not tracked."`
	UserAgent      envelope.Field[string]          `json:"userAgent,omitzero" jsonschema:"The User-Agent header of the login, shortened if it was very long. Empty if the login sent none. The client chose it, so it proves nothing."`
	AllowedActions envelope.Field[[]SessionAction] `json:"allowedActions,omitzero" jsonschema:"The actions that the policies allow you to do to it: session:delete to end it with session_delete."`
}

// SessionAction is the name of an action that the actor may do to a session, as SessionOutput lists them: one of
// service.Actions().Allowable().
type SessionAction string

// EnumValues returns the names of the actions that SessionOutput can list, the enum of its schema.
func (SessionAction) EnumValues() []string {
	return service.Actions().Allowable()
}

func toSessionOutput(s service.Session) SessionOutput {
	return SessionOutput{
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
