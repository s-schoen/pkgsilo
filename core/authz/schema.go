package authz

import (
	"slices"
	"strconv"
	"strings"

	"github.com/cedar-policy/cedar-go/types"
)

// Declaration declares a resource type and the actions on it, so that policies can use them. Each feature
// declares its own, and app assembles the schema of all of them with Schema.
type Declaration struct {
	// Type is the Cedar entity type of the resources, such as Identity.
	Type string
	// Owned declares that each resource belongs to an identity, which policies refer to as resource.owner,
	// such as an API key. Every resource of the type must then carry its Resource.Owner. Group and
	// Identity can't be owned.
	Owned bool
	// Parent is the Cedar entity type of the resource that each resource is in, if any, such as Repository.
	// Every resource of the type must then carry its Resource.Parent.
	Parent string
	// Attributes are the names of the string attributes of the resources. Every resource of the type must
	// then carry a value for each in Resource.Attributes.
	Attributes []string
	// Actions are the actions on the resources that aren't field actions.
	Actions []Action
	// Fields are the field actions of the writes of the resources.
	Fields []FieldActions
}

// Schema returns the Cedar schema, in the human-readable format, that policies are validated against when
// they're saved: the entity types Group, Identity, which is a member of groups, and Anonymous, the declared
// types, and the declared actions, each of which applies to an Identity as the principal, and to Anonymous too
// if it's declared WithAnonymous, and its declaration's type as the resource. The action groups that the
// actions are members of are declared as actions that apply to nothing, since they're never requested
// themselves.
//
// A declared type is in its parent type, if it has one, and its attributes are the owner of the types
// declared as Owned and the declared string attributes, all of which every resource of them carries: an
// attribute that the schema declared and a resource lacked would pass validation and then fail every
// decision. Secrets never become attributes, since a policy could reveal them through its decisions. An
// action's context holds the string members that it declares, which every decision on it passes, and is
// empty otherwise.
func Schema(declarations ...Declaration) string {
	var b strings.Builder
	writeEntityTypes(&b, declarations)

	for _, group := range actionGroups(declarations) {
		b.WriteString("action " + strconv.Quote(string(group.ID)) + ";\n")
	}

	for _, declaration := range declarations {
		for _, action := range declaration.actions() {
			writeAction(&b, action, declaration.Type)
		}
	}

	return b.String()
}

// writeEntityTypes writes the entity types of the schema to b: Group, Identity, Anonymous and each declared type
// once, in the parents and with the attributes of all its declarations: an owner if any of them is Owned, then
// their declared attributes.
func writeEntityTypes(b *strings.Builder, declarations []Declaration) {
	b.WriteString("entity " + GroupType + ";\n")
	b.WriteString("entity " + IdentityType + " in [" + GroupType + "];\n")
	b.WriteString("entity " + AnonymousType + ";\n")

	var declared []string
	owned := map[string]bool{}
	parents := map[string][]string{}
	attributes := map[string][]string{}
	for _, declaration := range declarations {
		if declaration.Type == GroupType || declaration.Type == IdentityType || declaration.Type == AnonymousType {
			continue
		}
		if !slices.Contains(declared, declaration.Type) {
			declared = append(declared, declaration.Type)
		}
		owned[declaration.Type] = owned[declaration.Type] || declaration.Owned
		parents[declaration.Type] = appendNew(parents[declaration.Type], declaration.Parent)
		attributes[declaration.Type] = appendNew(attributes[declaration.Type], declaration.Attributes...)
	}

	for _, entityType := range declared {
		b.WriteString("entity " + entityType)
		if len(parents[entityType]) > 0 {
			b.WriteString(" in [" + strings.Join(parents[entityType], ", ") + "]")
		}
		b.WriteString(entityShape(owned[entityType], attributes[entityType]) + ";\n")
	}
}

// entityShape returns the shape of an entity type with an owner, if it's owned, and string attributes, with
// a leading space, or nothing for one without attributes.
func entityShape(owned bool, attributes []string) string {
	var members []string
	if owned {
		members = append(members, OwnerAttribute+": "+IdentityType)
	}
	for _, attribute := range attributes {
		members = append(members, attribute+": String")
	}
	if len(members) == 0 {
		return ""
	}

	return " { " + strings.Join(members, ", ") + " }"
}

// appendNew appends the values to list that are neither empty nor in it already.
func appendNew(list []string, values ...string) []string {
	for _, value := range values {
		if value != "" && !slices.Contains(list, value) {
			list = append(list, value)
		}
	}

	return list
}

// actionGroups returns the action groups that the declared actions are members of, without those that are
// declared actions themselves, in the order of their first use.
func actionGroups(declarations []Declaration) []types.EntityUID {
	var actions, groups []types.EntityUID
	for _, declaration := range declarations {
		for _, action := range declaration.actions() {
			actions = append(actions, action.entity.UID)
			for _, parent := range action.parents() {
				if !slices.Contains(groups, parent) {
					groups = append(groups, parent)
				}
			}
		}
	}

	return slices.DeleteFunc(groups, func(group types.EntityUID) bool {
		return slices.Contains(actions, group)
	})
}

// writeAction writes the declaration of the action on resources of the given type to b.
func writeAction(b *strings.Builder, action Action, resourceType string) {
	b.WriteString("action " + strconv.Quote(string(action.entity.UID.ID)))
	if parents := action.parents(); len(parents) > 0 {
		names := make([]string, len(parents))
		for i, parent := range parents {
			names[i] = strconv.Quote(string(parent.ID))
		}
		b.WriteString(" in [" + strings.Join(names, ", ") + "]")
	}
	context := "{}"
	if len(action.contextMembers) > 0 {
		members := make([]string, len(action.contextMembers))
		for i, member := range action.contextMembers {
			members[i] = member + ": String"
		}
		context = "{ " + strings.Join(members, ", ") + " }"
	}
	principal := IdentityType
	if action.anonymous {
		principal = "[" + IdentityType + ", " + AnonymousType + "]"
	}
	b.WriteString(" appliesTo { principal: " + principal + ", resource: " + resourceType + ", context: " +
		context + " };\n")
}

// actions returns all actions of the declaration, the field actions included.
func (d Declaration) actions() []Action {
	actions := slices.Clone(d.Actions)
	for _, fields := range d.Fields {
		actions = append(actions, fields.actions...)
	}

	return actions
}

// parents returns the action groups that the action is a member of, sorted by name, so that the schema
// doesn't change from one call to the next.
func (a Action) parents() []types.EntityUID {
	parents := a.entity.Parents.Slice()
	slices.SortFunc(parents, func(x, y types.EntityUID) int {
		return strings.Compare(string(x.ID), string(y.ID))
	})

	return parents
}
