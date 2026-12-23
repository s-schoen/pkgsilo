package service

import (
	"reflect"

	"pkgsilo/core/authz"
)

// The actions on identities: identity:read, identity:delete, and an action for each field and kind of
// access, named after the authz tags of Identity, IdentityInput and IdentityReplacement, such as
// identity:read:username and identity:update:username, so that policies can limit access to some fields. Creating
// has actions of its own, so that an actor who may rename itself can't create identities.
var actions = authz.DeclareType(authz.TypeSpec{
	Type:   authz.IdentityType,
	Model:  reflect.TypeFor[Identity](),
	Create: reflect.TypeFor[IdentityInput](),
	Update: reflect.TypeFor[IdentityReplacement](),
	Patch:  reflect.TypeFor[IdentityPatch](),
})

// actionReadUsername is the action of reading the username of an identity, which the username filter of List checks.
var actionReadUsername = actions.ReadFields().Only("username").Actions()[0]

// Actions returns the actions on identities, for the schema that policies are validated against, for the
// handler tests, and for other features: they check its Read action on an identity that a request refers
// to, such as a new group member, and report an identity that the actor may not read like a missing one.
// The identity as the resource must carry its groups.
func Actions() authz.TypeActions {
	return actions
}
