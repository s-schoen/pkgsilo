package service

import (
	"reflect"

	"pkgsilo/core/authz"
)

// The actions on sessions, of the Cedar entity type Session: session:read, session:delete, and an action for
// reading each field, named after the authz tags of Session, such as session:read:clientIp. Only a login creates
// a session, which no policy governs, and nothing changes one. A session belongs to its identity, which policies
// refer to as resource.owner. Neither its token nor the token's hash is a field or an attribute.
var actions = authz.DeclareType(authz.TypeSpec{
	Type:  "Session",
	Owned: true,
	Model: reflect.TypeFor[Session](),
})

// Actions returns the actions on sessions, for the schema that policies are validated against and for the
// handler tests.
func Actions() authz.TypeActions {
	return actions
}
