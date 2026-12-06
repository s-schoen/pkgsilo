# OpenAPI document

`app.Docs()` builds the OpenAPI 3.1 document of the HTTP API, served publicly at `/api/v1/openapi.json`.
Each feature describes its own routes in `api/docs.go`; `core/openapi` adds everything the shared packages do.
`feature/identity/api/docs.go` is the reference.

## A feature's `Docs()`

`func Docs() openapi.Section` sits next to `Routes()` and has one `openapi.Operation` per route:

- `Pattern` is the chi pattern of `Routes()`, relative to the mount path.
  `Parameters` declares every path parameter of the full path with `openapi.PathID`, the mount path's ones included (see `feature/apikey/api/docs.go`).
  A parameter that names an identity takes `me` for the caller's own: the handler reads it with `request.IdentityParam` and `Docs()` declares it with `openapi.PathIdentityID`.
  An optional query parameter that names an identity does the same with `request.IdentityQueryParam` and `openapi.QueryIdentityID`, and lists `request.InvalidQueryType` in `Problems`.
  MCP tools keep UUIDs.
  A query parameter given once for each of its values, such as `?distribution=a&distribution=b`, is declared with `openapi.QueryStrings`.
- A public route in a section whose other routes need authentication, such as a login, sets `Public`; a section whose routes are all public is mounted with `spec.MountPublic` instead.
- `Body` and `Responses` name the api package's own types: `JSONBody`/`MergePatchBody` for what `request.DecodeJSON`/`DecodeMergePatch` read, and `Resource`, `Created`, `Collection`, `NoContent` or `JSON` for what the `envelope` writer writes.
  A handler that reads raw bytes itself, such as an uploaded package, declares `RawBody` with its media types, and one that serves a file with `http.ServeContent` declares `File` (see `feature/package/api/docs.go`).
- `Problems` lists every problem type that the handler answers with: the types of `errors.go`, `envelope.ForbiddenProblem`, `request.FieldsDeniedType`, and the not-found type of each `UUIDParam` or `IdentityParam`.
  Build adds the rest itself: the body's 400/413/415/422 (only the 415 for a `RawBody`, whose handler lists its own), the pagination's 400 for a `Collection`, the 401 of `authn.Require`, the 403 of `middleware.CrossOriginProtection` for a POST, PUT, PATCH or DELETE, and the 500.

Schemas come from `core/typeschema`, as for the MCP tools: a `jsonschema` tag is a member's description, and a member is required unless it's tagged `omitzero` or `omitempty`.
Every `envelope.Field` and `request.Optional` member is tagged `omitzero`; Build fails otherwise.
A slice or map of a response is never `null`, since `encoding/json/v2` encodes a nil one as empty.
A request member that may be left out is tagged `omitzero` too.
Describe the rules of a request member in its `jsonschema` tag, in the words of the matching MCP tool.

## `allowedActions`

Every resource response has the member `allowedActions`, the model's `AllowedActions` (see [authorization.md](authorization.md)), declared as in `feature/identity/api/types.go`:

- A string type `<Type>Action` whose `EnumValues()` returns `service.Actions().Allowable()`: it implements `typeschema.Enum`, so the schema lists the type's actions as an enum and the generated TypeScript has a string-literal union per resource.
- The member `AllowedActions envelope.Field[[]<Type>Action]`, tagged `json:"allowedActions,omitzero"`, filled with `envelope.NewActions[<Type>Action](model.AllowedActions)`: present, `[]` when nothing is allowed, and absent only from a new object that the caller can't read.

`apitest.AssertAllowedActionsMember` checks the member and its enum in `handler_test.go`; `apitest.AssertReadableMembers` leaves it out of the readable fields.

## How it stays true

- `handler_test.go` builds its client with `.WithDocs("<mount path>", Docs())`: every response must match the operation of its request, its status and problem type included, or the test fails.
  The e2e tests of `test/apptest` check against the full document in the same way.
- `app/openapi_test.go` fails for a route that `Docs()` doesn't describe, or the reverse, and pins the document in `app/testdata/openapi.json`.
  After a change of the API, run `go test ./app -run TestDocs -update` and check that the diff of the golden file shows exactly that change.

## Wiring

`app.Docs()` mounts each section at the path that `NewHandler` mounts its routes at, with the same path constants: `spec.Mount` for routes behind `authenticate`, `spec.MountPublic` for the others.
