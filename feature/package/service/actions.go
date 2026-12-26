package service

import (
	"reflect"

	"pkgsilo/core/authz"
)

// The actions on packages: package:read, package:delete, package:read:<field> for every field of Package,
// package:create, package:readDependencies and package:download. A package is in its repository, so that policies
// can say `resource in Repository::"…"`, and carries its name, version and architecture as attributes, so that they
// can say `resource.name like "foo-*"`.
//
// Nothing of a package is set by its uploader, and packages never change, so there are no create or update
// field actions. package:create is decided on the new package, with the attributes parsed from its file. It's a
// collection action, so that no package's allowed actions list it, and the permissions endpoint decides it with
// authz.Decider.CanSome, which ignores the attributes: deciding it on a fresh package without them would deny
// every policy that reads them. package:download reads the file, separately from reading the metadata.
//
// package:readDependencies reads all dependencies that a package states. They have an action of their own, since
// they can reveal fields that the actor may not read: an rpm provides itself, with its name, version and
// architecture.
//
// package:publish and package:unpublish put a package into a distribution of its repository and take it out. They
// carry the distribution in their context, so that one policy covers both the package and the distribution, such
// as `when { context.distribution == "testing" }`. A package's allowed actions list them if they're allowed for at
// least one distribution: package:publish for one of the repository's, package:unpublish for one the package is
// in.
var (
	actionCreate           = authz.NewAction("package:create")
	actionReadDependencies = authz.NewAction("package:readDependencies", authz.ActionGroupRead)
	actionDownload         = authz.NewAction("package:download", authz.ActionGroupRead)
	actionPublish          = authz.NewAction("package:publish").WithContext(contextDistribution)
	actionUnpublish        = authz.NewAction("package:unpublish").WithContext(contextDistribution)

	actions = authz.DeclareType(authz.TypeSpec{
		Type:              "Package",
		Parent:            "Repository",
		Attributes:        []string{attributeName, attributeVersion, attributeArchitecture},
		Model:             reflect.TypeFor[Package](),
		Actions:           []authz.Action{actionReadDependencies, actionDownload, actionPublish, actionUnpublish},
		CollectionActions: []authz.Action{actionCreate},
	})
)

// contextDistribution is the member of the context of package:publish and package:unpublish that names the
// distribution.
const contextDistribution = "distribution"

// The actions of reading the fields of a package that the filters of List compare.
var (
	actionReadName          = actions.ReadFields().Only("name").Actions()[0]
	actionReadArchitecture  = actions.ReadFields().Only("architecture").Actions()[0]
	actionReadDistributions = actions.ReadFields().Only("distributions").Actions()[0]
)

// readIdentity are the actions of reading the fields that a *VersionTooOldError names a package by.
var readIdentity = actions.ReadFields().Only("name", "version")

// The attributes of a package that policies can read.
const (
	attributeName         = "name"
	attributeVersion      = "version"
	attributeArchitecture = "architecture"
)

// Actions returns the actions on packages, for the schema that policies are validated against and for the
// handler tests.
func Actions() authz.TypeActions {
	return actions
}
