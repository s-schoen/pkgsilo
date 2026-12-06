// Package servicetest provides assertions and mock helpers for service tests.
package servicetest

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
)

// AssertTranslated asserts that err, returned by a service after the layer below failed with cause,
// matches want. Unless want is cause, as for an unexpected error that the service only wraps, err
// must no longer match cause: errors of the layer below must not leak into the domain.
func AssertTranslated(tb testing.TB, err, want, cause error) {
	tb.Helper()
	if !errors.Is(want, cause) && errors.Is(err, cause) {
		tb.Errorf("error %q still matches %q: errors of the layer below must not leak into the domain", err, cause)
	}
	assert.ErrorIs(tb, err, want)
}

// Capture returns a mock argument matcher that matches any value of type T and stores it in dst,
// so that an argument can be asserted on as a whole after the call, such as a record whose ID the
// service generates.
//
// testify runs the matcher whenever it compares a call with the expectation, so use it in the
// method's only expectation: dst then holds the argument of the method's latest call.
func Capture[T any](dst *T) any {
	return mock.MatchedBy(func(v T) bool {
		*dst = v
		return true
	})
}

// ExpectReadableFields makes the decider allow reading the fields with the given names of the resource, and
// deny reading its other fields out of fields, the read field actions of a service. Each field is expected
// to be checked once, as when a service builds the visible object.
func ExpectReadableFields(
	decider *authzmocks.MockDecider, fields authz.FieldActions, resource authz.Resource, readable ...string,
) {
	names := fields.Fields()
	for i, action := range fields.Actions() {
		decider.EXPECT().Can(action, resource).Return(slices.Contains(readable, names[i]), nil).Once()
	}
}

// ExpectAllowedActions makes the decider hint that the actions with the given names are allowed on the
// resource, and deny the others that actions.Allowable names, as when a service tells an object's
// AllowedActions. Each action is expected to be asked about once, but one that declares a context, which is
// asked about once for each of its contexts until one allows it, any number of times, with any context; a test
// that cares about the contexts expects them before.
func ExpectAllowedActions(
	decider *authzmocks.MockDecider, actions authz.TypeActions, resource any, allowed ...string,
) {
	for _, name := range actions.Allowable() {
		call := decider.EXPECT().
			Hint(mock.MatchedBy(func(action authz.Action) bool { return action.Name() == name }), resource).
			Return(slices.Contains(allowed, name), nil)
		if hasContext(actions, name) {
			call.Maybe()
		} else {
			call.Once()
		}
	}
}

// hasContext reports whether the action of actions with the name declares a context.
func hasContext(actions authz.TypeActions, name string) bool {
	for _, action := range actions.Actions() {
		if action.Name() == name {
			return len(action.ContextMembers()) > 0
		}
	}

	return false
}
