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
// Package clients pull a distribution's index and packages with repository:pull, whose context names the
// distribution, so that a policy can open one distribution and keep another closed; it doesn't need
// repository:read. It's the one action that the anonymous principal may be permitted, so that a policy can make a
// distribution public.
var (
	actionReadDistributions  = authz.NewAction("repository:readDistributions", authz.ActionGroupRead)
	actionCreateDistribution = authz.NewAction("repository:createDistribution")
	actionUpdateDistribution = authz.NewAction("repository:updateDistribution")
	actionDeleteDistribution = authz.NewAction("repository:deleteDistribution")
	actionPull               = authz.NewAction("repository:pull").WithContext(contextDistribution).WithAnonymous()

	actions = authz.DeclareType(authz.TypeSpec{
		Type:   "Repository",
		Model:  reflect.TypeFor[Repository](),
		Create: reflect.TypeFor[RepositoryInput](),
		Update: reflect.TypeFor[RepositoryReplacement](),
		Patch:  reflect.TypeFor[RepositoryPatch](),
		Actions: []authz.Action{
			actionReadDistributions, actionCreateDistribution, actionUpdateDistribution, actionDeleteDistribution,
			actionPull,
		},
	})
)

// contextDistribution is the member of the context of repository:pull that names the distribution.
const contextDistribution = "distribution"

// actionReadName is the action of reading the name of a repository, which the name filter of List checks.
var actionReadName = actions.ReadFields().Only("name").Actions()[0]

// Actions returns the actions on repositories, for the schema that policies are validated against and for the
// handler tests.
func Actions() authz.TypeActions {
	return actions
}
