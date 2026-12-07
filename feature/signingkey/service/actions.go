package service

import (
	"reflect"

	"pkgsilo/core/authz"
)

// The actions on signing keys: signingkey:read, signingkey:delete, and an action for each field and kind of
// access, named after the authz tags of SigningKey, GenerateInput and SigningKeyReplacement, such as
// signingkey:read:fingerprint and signingkey:update:name, so that policies can limit access to some fields.
// signingkey:create covers generating and importing alike. Beyond them:
//
//   - signingkey:export reveals the private key. It isn't in the read group, so that reading everything never
//     exports.
//   - signingkey:use makes a repository trust the key, checked when a repository is linked to it: reading a
//     public key can be granted broadly, signing a repository with a key can't.
var (
	actionExport = authz.NewAction("signingkey:export")
	actionUse    = authz.NewAction("signingkey:use")

	actions = authz.DeclareType(authz.TypeSpec{
		Type:    "SigningKey",
		Model:   reflect.TypeFor[SigningKey](),
		Create:  reflect.TypeFor[GenerateInput](),
		Update:  reflect.TypeFor[SigningKeyReplacement](),
		Patch:   reflect.TypeFor[SigningKeyPatch](),
		Actions: []authz.Action{actionExport, actionUse},
	})
)

// actionReadName is the action of reading the name of a signing key, which the name filter of List checks.
var actionReadName = actions.ReadFields().Only("name").Actions()[0]

// Actions returns the actions on signing keys, for the schema that policies are validated against and for the
// handler tests.
func Actions() authz.TypeActions {
	return actions
}
