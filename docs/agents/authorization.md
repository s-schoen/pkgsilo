# Authorization in a feature

A service enforces authorization with the `authz.Authorizer` it's given (`core/authz`, whose package doc describes the model): `For(ctx, actor)` once per request, then `Can(action, resource)` for each object.
Everything that no policy permits is denied.
Code that runs without a caller, such as the functions in `app/` behind the `pkgsilo identity` commands (`app.CreateAdministrator`), passes `authz.AllowAll()`; every actor value goes through the checks.

An error from `For` or `Can` is wrapped with `%w` and becomes a logged 500; only `authz.ErrDenied` and `*authz.FieldsDeniedError` are denials.
The API answers an `*authz.FieldsDeniedError` with `request.FieldsDeniedProblem` and `authz.ErrDenied` with a 403.

## Actions (`actions.go`)

`authz.DeclareType` declares the feature's resource type and its actions, named `<type>:<verb>` after the type in lower case:

- `<type>:read`, in `authz.ActionGroupRead`, and `<type>:delete`.
- The field actions, derived from the `authz` tags of the types in its `authz.TypeSpec`:
  - `<type>:create:<field>` and `<type>:update:<field>`, grouped under `<type>:create` and `<type>:update`, for every member of `TypeSpec.Create` and `TypeSpec.Update`, each tagged `authz:"<field>"` with the name of its request member.
    `TypeSpec.Patch` holds the same members as pointers.
  - `<type>:read:<field>` for every field of the domain model, `TypeSpec.Model`, but the ID, grouped under `read` and `<type>:readFields`.
- Further actions, declared with `authz.NewAction`, those that read in `authz.ActionGroupRead`: those on one object in `TypeSpec.Actions`, such as `group:addMember`, and those on the resources as a whole in `TypeSpec.CollectionActions`, such as `policy:readSchema`, which the service checks on a resource that stands for them all.

`Actions()` exports them: `Actions().Declaration()` is the `authz.Declaration` that `app/app.go` adds to `authz.Schema`, so that saving a policy with an undeclared action fails validation, and `Actions().ReadFields().Fields()` returns the read field names for the handler test.

**Tags are a public contract.**
The field actions are named after the `authz` tags, so renaming a tag renames an action that stored policies may name.
`app/testdata/schema.cedarschema` pins the schema, and `app/testdata/schema.json` the same in Cedar's JSON format, which the web UI is built with; a deliberate change rewrites both with `go test ./app -run TestSchema -update`.

## One object

An object the actor can't read gets the same domain error as a missing one, so that both answer with the same 404.

## Reads and allowed actions

The domain model holds every field but `ID` as an `authz.Field` tagged `authz:"<field>"` with the name of its response member, and a member `AllowedActions authz.AllowedActions`, which `DeclareType` requires.
The service builds it from its record with `authz.NewMapper[<Name>Record, <Model>](actions)`, a package variable named `to<Model>`, on the `authz.Access` that `actions.Access(decider, resource)` returned: it reveals each field by its tag and fills `AllowedActions`.
`NewMapper` fails the package's initialization if a member of the model but `AllowedActions` has no member of the record with the same name and type, so that no field can be forgotten.

`AllowedActions` lists the actions that the actor may do to the object, so that a client offers only those: every action of `actions.Allowable()`, which is `<type>:delete`, `<type>:update:<field>` and the further actions, read ones too, such as `group:readMembers`.
A further action with a context (see below) can't be decided without one: `Access` leaves it out, and `AccessWith` and `AccessIfWith` take `authz.HintContexts`, the contexts to hint it with by action name, and list it if one of them allows it, such as `package:publish` for one of the repository's distributions.
It holds no `<type>:read`, `<type>:read:<field>` (the object and its visible fields tell those), no `<type>:create:<field>` (no existing object has them) and no collection action (one object says nothing about them).
`Access` enforces the field reads with `Can` and asks about the actions with `Decider.Hint`, which decides alike but counts as a hint in the decisions metric.
An action whose hint fails is left out rather than failing the read, since the request it hints at fails the same way.
The list is advisory: the service still checks every request.

The service gets the access of one object after its read check, of a list only for the rows on the page, and of a write before writing, as the object was before it.
A write's response is masked like a read.
A `POST` gets its access from `AccessIf`, which checks the object's read action first, so that an object the actor can't read returns only its ID, without `AllowedActions`.
A model that doesn't map member by member onto its record is built by hand from `Access.Fields()` and `Access.AllowedActions()`, as an identity is, whose `Disabled` follows from the record's `DisabledAt`.

`feature/identity/service` is the reference; its tests expect the hints with `servicetest.ExpectAllowedActions`, which lets an action with a context be hinted any number of times, so a test that cares about the contexts expects them first (see `feature/package/service`).

## Permissions without an object

`feature/permission` answers what the actor may do before it has an object in hand: `app/app.go` hands it every feature's `TypeActions`, so a new feature's actions appear there without further work.
It decides the creates of a type that isn't owned on a new resource, and every other action with `Decider.CanSome`, which answers "allowed on some resource of the type" and errs only toward yes.
`CanSome` is for that endpoint only: never use it to decide a request.

## Writes

Every check runs before anything is written, and an existing object's read check comes first.

- `POST` checks the field action of every member it sends.
  An optional input field is a pointer, and a `POST` that leaves it out checks only the fields it sends, with `FieldActions.Only(authz.SetFields(in)...)`.
- `PUT` checks every settable field, even one that doesn't change.
- `PATCH` checks only the fields it sets, with `FieldActions.Only(authz.SetFields(patch)...)`.
  A `PATCH` that sets no field writes nothing and returns the object.
- `DELETE` checks `<type>:delete`.

A handler test checks that each settable request member has a field action.

## Child objects and references

An endpoint on a child of an object, such as a group's members, checks `read` on the parent first and answers a denial with the parent's 404, then checks an action on the parent such as `group:addMember`.

A request that refers to another feature's object checks that feature's read action on it, exported by its service (`identityservice.Actions().Read()`), and answers a denial like a missing object, so that it can't reveal whether a hidden object exists.

### References that grant a privilege: `use`

Some references grant more than a look at the referenced object, such as a repository that links a signing key and so makes clients trust what the key signs.
Reading such an object can be permitted broadly, so a reference to it needs an action of its own on it, `<type>:use` (`signingkey:use`), declared by the referenced feature.

- The referenced feature's service exports the whole check as one method, such as `CheckUse(ctx, actor, id)`: the read first, answered like a missing object; then `use`, answered with `authz.ErrDenied`; then any rule of the object itself, such as the key not being expired.
  The referring feature calls it through a narrow interface of its own (`repositoryservice.SigningKeys`) and translates its errors into its own.
- The referring service checks the field action first, then `CheckUse`, then writes; it calls `CheckUse` only when the reference changes, so that keeping the current object and clearing the reference (`null`) need only the field action.
- The referring feature imports the referenced one, never the reverse: a foreign key with `ON DELETE RESTRICT` keeps a referenced object from being deleted, and the referenced feature's repository translates the violation (SQLSTATE `23001`) into an in-use error that names no referring object, since the actor may not be allowed to read them.

## Lists with per-row rules

These replace `limit+1`, because a filtered page would be short and reveal hidden rows.
The repository has `ListAll` instead of `List`.
The service loads the rows, checks every one with `authz.Filter` and cuts out the page with `pagination.FromAll`, so that only the last page can be short.

## Group members and owned resources

- A resource that can be a group member passes its groups in `authz.Resource.Groups`, loaded in bulk with one query per list.
  Without them, a `forbid` on the group silently allows.
- A resource that belongs to an identity, such as an API key, sets `Owned` in its `authz.TypeSpec` and passes its owner, with the owner's groups, in `authz.Resource.Owner`, so that policies can use `resource.owner`.
  The owner is the only attribute: secrets stay out of the schema.
  The service loads the owner with `authz.OwnerLoader.ReadableOwner`, which reports an identity that the actor can't read like a missing one, and translates `authz.ErrOwnerNotFound` to its own identity-not-found error.
- A type whose identity owns at most one resource, such as a password, also sets `OnePerOwner`: its resource's ID is the owner's.
  A create checks `TypeActions.NewResource(owner)`, which is the owner's resource for a one-per-owner type and a fresh ID otherwise; the service stores the new resource under that ID.

## Parents, attributes and contexts

Policies can read only what the schema declares, and a policy that reads something a decision lacks fails every decision: a forbid with an error, a permit by granting nothing.
So whatever a type or action declares, every resource and decision must carry.

- A resource that lives in another feature's object, such as a package in a repository, sets `Parent` in its `authz.TypeSpec` to that type, so that policies can say `resource in Repository::"…"`.
  The parent is another declared type, never `Group`, whose members pass `Resource.Groups` instead.
- A type whose policies may read some of its values, such as `resource.name like "foo-*"`, lists them in `TypeSpec.Attributes`: string attributes, named in lower camel case, never secrets and never `owner`.
- A type with a parent or attributes builds every resource, a new one for a create too, with `TypeActions.Resource(id, parent, attributes)`, which panics on a missing parent or attribute (a type without a parent passes `uuid.Nil()`).
  Like `Owner`, they must be there on every decision, lists included.
- An action whose decision depends on the request rather than the resource, such as the distribution of `package:publish`, declares a context with `authz.NewAction(…).WithContext("distribution")`.
  Every decision on it passes the values with `action.With(authz.Context{"distribution": name})`; a decision without exactly the declared members fails with an error.
  Other actions keep the empty context.

`app/testdata/schema.cedarschema` and `app/testdata/schema.json` show the parents, attributes and contexts, so that a change to them is deliberate.
`Decider.CanSome` ignores attributes and context, so the permissions endpoint can decide such actions without an object.

## The anonymous principal

A request without credentials on `/repos/` acts as `audit.AnonymousActor()`, a reserved UUID like the system actor, which `authn.RequireOrAnonymous` passes on and `core/authz` decides as the principal `Anonymous::"anonymous"`, without groups.
Only `/repos/` admits it: the API, MCP and the UI stay behind `authn.Require`.

- **The rail:** its decisions consider only the `permit` statements whose principal scope names `Anonymous` (`principal == Anonymous::"anonymous"`, `principal is Anonymous`, and their `in` forms), plus every `forbid`.
  A permit with an unconstrained `principal`, such as the seeded ones, never opens anything to it, so only a policy that says so makes something public.
- **Its actions:** an action declared with `authz.NewAction(…).WithAnonymous()` applies to `[Identity, Anonymous]` in the schema; the anonymous principal is denied every other action, whatever the policies say.
  Only `repository:pull` is declared so; add another only for a route that admits the anonymous actor.
- **`repository:pull`** on a repository, with the context `{ distribution: String }`, admits a package client to a distribution's index files, to the pool files that a kept version of it lists, and to the repository's public key if it may pull any distribution.
  It doesn't need `repository:read`, and per-package policies (`package:download`, a forbid on `resource.name`) don't govern client reads, since an index is built once for every client.
- **Its answers:** a file that the anonymous actor can't have, missing or denied, answers `401` with the challenges (`authn.Unauthorized`), so that clients that send credentials only after one (EL7 yum, zypper) send them; an authenticated actor gets the `404` of a missing object.
  An immutable file that it may pull is cached `public`.

A public distribution:

```cedar
permit (
  principal == Anonymous::"anonymous",
  action == Action::"repository:pull",
  resource == Repository::"<repository id>"
) when { context.distribution == "stable" };
```

## No filters on hidden data

Never add a filter or search parameter on a field the caller can't read: it turns a timing side channel into "does this exact value exist?".
The package doc of `core/authz` lists this and the other accepted risks.
