package service

import (
	"reflect"

	"pkgsilo/core/authz"
)

// The actions on repositories: repository:read, repository:delete, and an action for each field and kind of
// access, named after the authz tags of Repository, RepositoryInput and RepositoryReplacement, such as
// repository:read:name and repository:update:description, so that policies can limit access to some fields.
// The name and the format are fixed at creation, so they have no update actions.
var actions = authz.DeclareType(authz.TypeSpec{
	Type:   "Repository",
	Model:  reflect.TypeFor[Repository](),
	Create: reflect.TypeFor[RepositoryInput](),
	Update: reflect.TypeFor[RepositoryReplacement](),
	Patch:  reflect.TypeFor[RepositoryPatch](),
})

// actionReadName is the action of reading the name of a repository, which the name filter of List checks.
var actionReadName = actions.ReadFields().Only("name").Actions()[0]

// Actions returns the actions on repositories, for the schema that policies are validated against and for the
// handler tests.
func Actions() authz.TypeActions {
	return actions
}
