package authz

import (
	"fmt"
	"slices"
)

// AllowedActions holds the names of the actions that an actor may do to one object, such as identity:delete
// and identity:update:displayName, in the order of TypeActions.Allowable, so that a client can offer only
// what's allowed. It's a member of every model, named AllowedActions.
//
// It holds no read actions of the object or its fields, which the object and its visible fields already
// tell, and no create actions, which no existing object has. It's advisory: a client may still be denied,
// such as when the policies change in between, and the service checks every request on its own.
type AllowedActions []string

// Access is what an actor may do to one object: the fields of its model that the actor may read, and the
// actions that it may do to it. A Mapper builds the model from it.
type Access struct {
	fields  ReadableFields
	allowed AllowedActions
}

// Fields returns the fields that the actor may read, for a model built by hand with ReadableFields.Reveal.
func (a Access) Fields() ReadableFields {
	return a.fields
}

// AllowedActions returns the names of the actions that the actor may do, for a model built by hand.
func (a Access) AllowedActions() AllowedActions {
	return slices.Clone(a.allowed)
}

// HintContexts holds the contexts to hint the actions of Allowable that declare one with, by action name, such
// as the distributions of a package for package:publish. Such an action is allowed if the decider allows it with
// at least one of its contexts.
type HintContexts map[string][]Context

// Access checks what the decider allows on the resource: reading each field of the Model, and each action
// of Allowable, which count as hints. The resource must be one that the decider allows reading at all. The
// allowed actions are never nil, so that an object that the actor may do nothing to tells so.
//
// An error from a field read fails it, since it would hide a field that may be readable. An action whose hint
// fails is left out instead, since the request it hints at fails the same way: a forbid on a write that
// fails to evaluate must not fail every read of the type. The decider counts such a hint as an error.
//
// An action that declares a context can't be decided without one, so Access leaves it out without asking
// about it; AccessWith hints it with the contexts it's given.
func (a TypeActions) Access(decider Decider, resource Resource) (Access, error) {
	return a.AccessWith(decider, resource, nil)
}

// AccessWith returns what the decider allows on the resource like Access, but hints each action that declares a
// context with its contexts in contexts: it's allowed if it's allowed with at least one of them, and left out
// without any.
func (a TypeActions) AccessWith(decider Decider, resource Resource, contexts HintContexts) (Access, error) {
	fields, err := a.readFields.Readable(decider, resource)
	if err != nil {
		return Access{}, err
	}

	allowed := AllowedActions{}
	for _, action := range a.allowable {
		if hintAny(decider, action, resource, contexts) {
			allowed = append(allowed, action.Name())
		}
	}

	return Access{fields: fields, allowed: allowed}, nil
}

// hintAny reports whether the decider allows the action on the resource, as a hint: an action that declares a
// context with at least one of its contexts, and one that declares none as it is. A hint that fails counts as
// not allowed.
func hintAny(decider Decider, action Action, resource Resource, contexts HintContexts) bool {
	if len(action.contextMembers) == 0 {
		can, err := decider.Hint(action, resource)
		return can && err == nil
	}

	for _, values := range contexts[action.Name()] {
		if can, err := decider.Hint(action.With(values), resource); can && err == nil {
			return true
		}
	}

	return false
}

// AccessIf checks the action Read of reading the object first, and returns what the decider allows on the
// resource like Access if it allows that, and NoAccess otherwise. It's for an object whose read isn't
// checked yet, such as one that the actor creates, which it may not be allowed to read.
func (a TypeActions) AccessIf(decider Decider, resource Resource) (Access, error) {
	return a.AccessIfWith(decider, resource, nil)
}

// AccessIfWith checks the action Read like AccessIf, and returns what the decider allows on the resource like
// AccessWith if it allows that, and NoAccess otherwise.
func (a TypeActions) AccessIfWith(decider Decider, resource Resource, contexts HintContexts) (Access, error) {
	can, err := decider.Can(a.read, resource)
	if err != nil {
		return Access{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return a.NoAccess(), nil
	}

	return a.AccessWith(decider, resource, contexts)
}

// NoAccess returns that no field is readable and no action allowed, for an object that the actor may not
// read at all, such as one that it created without being allowed to read it. Its allowed actions are nil,
// unlike those of an object that the actor may read but do nothing to.
func (a TypeActions) NoAccess() Access {
	return Access{fields: a.readFields.NoneReadable()}
}

// Allowable returns the names of the actions that AllowedActions can hold, in its order: <type>:delete,
// <type>:update:<field> for each field of Update, and the further Actions of the TypeSpec, but not its
// CollectionActions. They're the values that an API can declare for it.
func (a TypeActions) Allowable() []string {
	names := make([]string, len(a.allowable))
	for i, action := range a.allowable {
		names[i] = action.Name()
	}

	return names
}
