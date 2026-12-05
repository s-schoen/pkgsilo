package service

import (
	"reflect"

	"pkgsilo/core/authz"
)

// The actions on repositories: repository:read, repository:delete, and an action for each field and kind of
// access, named after the authz tags of Repository, RepositoryInput and RepositoryReplacement, such as
// repository:read:name and repository:update:description, so that policies can limit access to some fields.
// The name and the format are fixed at creation, so they have no update actions. The distributions of a
// repository are managed with actions on the repository, and reading them is one action for the whole list.
var (
	actionReadDistributions  = authz.NewAction("repository:readDistributions", authz.ActionGroupRead)
	actionCreateDistribution = authz.NewAction("repository:createDistribution")
	actionDeleteDistribution = authz.NewAction("repository:deleteDistribution")

	actions = authz.DeclareType(authz.TypeSpec{
		Type:   "Repository",
		Model:  reflect.TypeFor[Repository](),
		Create: reflect.TypeFor[RepositoryInput](),
		Update: reflect.TypeFor[RepositoryReplacement](),
		Patch:  reflect.TypeFor[RepositoryPatch](),
		Actions: []authz.Action{
			actionReadDistributions, actionCreateDistribution, actionDeleteDistribution,
		},
	})
)

// actionReadName is the action of reading the name of a repository, which the name filter of List checks.
var actionReadName = actions.ReadFields().Only("name").Actions()[0]

// Actions returns the actions on repositories, for the schema that policies are validated against and for the
// handler tests.
func Actions() authz.TypeActions {
	return actions
}
