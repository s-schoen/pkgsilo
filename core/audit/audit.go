// Package audit holds what the audit fields of all features share.
package audit

import "uuid"

// SystemActor returns the actor that attributes changes to pkgsilo itself rather than to an
// identity: the Nil UUID, which no identity has.
func SystemActor() uuid.UUID {
	return uuid.Nil()
}

// AnonymousActor returns the actor of a request without credentials on the routes that admit one, such as
// those of package clients: the Max UUID, which no identity has. It never changes anything, so it's never an
// audit field's value.
func AnonymousActor() uuid.UUID {
	return uuid.Max()
}
