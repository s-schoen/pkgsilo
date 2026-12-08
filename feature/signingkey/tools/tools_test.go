package tools

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/mcpserver"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/signingkey/service"
	"pkgsilo/feature/signingkey/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/mcptest"
)

var (
	releases = service.SigningKey{
		ID:             uuid.MustParse("3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c"),
		Name:           authz.Visible("releases"),
		Description:    authz.Visible("Signs\nreleases"),
		Fingerprint:    authz.Visible("0123456789ABCDEF0123456789ABCDEF01234567"),
		Algorithm:      authz.Visible("rsa4096"),
		UserIDs:        authz.Visible([]string{"Example Releases <releases@example.org>"}),
		ExpiresAt:      authz.Visible[*time.Time](nil),
		Origin:         authz.Visible(service.OriginGenerated),
		PublicKey:      authz.Visible("-----BEGIN PGP PUBLIC KEY BLOCK-----\n"),
		CreatedBy:      authz.Visible(audit.SystemActor()),
		UpdatedBy:      authz.Visible(apitest.Actor),
		CreatedAt:      authz.Visible(time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)),
		UpdatedAt:      authz.Visible(time.Date(2026, time.December, 7, 11, 30, 0, 123456000, time.UTC)),
		AllowedActions: authz.AllowedActions{"signingkey:delete", "signingkey:use"},
	}
	releasesJSON = `{
		"id": "3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c",
		"name": "releases",
		"description": "Signs\nreleases",
		"fingerprint": "0123456789ABCDEF0123456789ABCDEF01234567",
		"algorithm": "rsa4096",
		"userIds": ["Example Releases <releases@example.org>"],
		"expiresAt": null,
		"origin": "generated",
		"publicKey": "-----BEGIN PGP PUBLIC KEY BLOCK-----\n",
		"createdBy": "00000000-0000-0000-0000-000000000000",
		"updatedBy": "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b",
		"createdAt": "2026-12-07T10:00:00Z",
		"updatedAt": "2026-12-07T11:30:00.123456Z",
		"allowedActions": ["signingkey:delete", "signingkey:use"]
	}`
	// nightly is a key that the actor may read only the name and fingerprint of, and do nothing to.
	nightly = service.SigningKey{
		ID:             uuid.MustParse("9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d"),
		Name:           authz.Visible("nightly"),
		Fingerprint:    authz.Visible("89ABCDEF0123456789ABCDEF0123456789ABCDEF"),
		AllowedActions: authz.AllowedActions{},
	}
	nightlyJSON = `{"id":"9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d","name":"nightly",` +
		`"fingerprint":"89ABCDEF0123456789ABCDEF0123456789ABCDEF","allowedActions":[]}`

	idArgs = `{"id":"` + releases.ID.String() + `"}`
)

// newTestClient returns a client for the signing key tools, backed by a mock service.
func newTestClient(t *testing.T) (*mcptest.Client, *mocks.MockSigningKeyService) {
	t.Helper()

	svc := mocks.NewMockSigningKeyService(t)

	return mcptest.New(t, New(svc)), svc
}

// TestTools_ReadableMembers checks that every member of the output but the ID can be hidden and has an action for
// reading it.
func TestTools_ReadableMembers(t *testing.T) {
	t.Parallel()

	mcptest.AssertReadableMembers(t, reflect.TypeFor[SigningKeyOutput](), service.Actions().ReadFields().Fields())
}

// TestTools_AllowedActions checks that the output lists the allowed actions, with the actions on signing keys as
// the enum in the output schema of every tool that returns a key, and the origins as the enum of its origin.
func TestTools_AllowedActions(t *testing.T) {
	t.Parallel()
	mcptest.AssertAllowedActionsMember(t, reflect.TypeFor[SigningKeyOutput](), service.Actions().Allowable())

	mcp, _ := newTestClient(t)
	for _, name := range []string{"signingkey_generate", "signingkey_get", "signingkey_list", "signingkey_update"} {
		schema := mcp.OutputSchema(name)
		if name == "signingkey_list" {
			schema = schema.Properties["items"].Items
		}

		assert.Equal(t, []any{
			"signingkey:delete", "signingkey:update:name", "signingkey:update:description",
			"signingkey:update:expiresAt", "signingkey:export", "signingkey:use",
		}, schema.Properties["allowedActions"].Items.Enum, name)
		assert.Equal(t, []any{"generated", "imported"}, schema.Properties["origin"].Enum, name)
	}
}

// TestTools_SettableMembers checks that every member that signingkey_generate and signingkey_update set has an
// action for setting it. userName and userEmail make the user ID together, the field userIds.
func TestTools_SettableMembers(t *testing.T) {
	t.Parallel()
	var generated []string
	for field := range reflect.TypeFor[GenerateInput]().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "userName" || name == "userEmail" {
			name = "userIds"
		}
		if !slices.Contains(generated, name) {
			generated = append(generated, name)
		}
	}

	assert.ElementsMatch(t, service.Actions().CreateFields().Fields(), generated)
	mcptest.AssertSettableMembers(t, reflect.TypeFor[UpdateInput](), service.Actions().UpdateFields().Fields())
}

// TestTools_List checks that signingkey_list pages through the keys, with a nextOffset while more follow, each
// masked like signingkey_get.
func TestTools_List(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		args          string
		offset, limit int
		page          pagination.Page[service.SigningKey]
		want          string
	}{
		{
			name: "defaults", args: "", offset: 0, limit: 50,
			page: pagination.Page[service.SigningKey]{Items: []service.SigningKey{releases, nightly}},
			want: `{"items":[` + releasesJSON + `,` + nightlyJSON + `]}`,
		},
		{
			name: "more follow", args: `{"limit":1}`, offset: 0, limit: 1,
			page: pagination.Page[service.SigningKey]{Items: []service.SigningKey{releases}, HasMore: true},
			want: `{"items":[` + releasesJSON + `],"nextOffset":1}`,
		},
		{name: "empty", args: `{"offset":5}`, offset: 5, limit: 50, want: `{"items":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, tt.offset, tt.limit).
				Return(tt.page, nil)

			mcp.Call("signingkey_list", tt.args).AssertOutput(tt.want)
		})
	}
}

// TestTools_List_Name checks that signingkey_list passes the name to the service.
func TestTools_List_Name(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{Name: new("nightly")}, 0, 50).
		Return(pagination.Page[service.SigningKey]{Items: []service.SigningKey{nightly}}, nil)

	mcp.Call("signingkey_list", `{"name":"nightly"}`).AssertOutput(`{"items":[` + nightlyJSON + `]}`)
}

func TestTools_Get(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, releases.ID).Return(releases, nil)

	mcp.Call("signingkey_get", idArgs).AssertOutput(releasesJSON)
}

func TestTools_Generate(t *testing.T) {
	t.Parallel()
	expiresAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	tests := []struct {
		name string
		args string
		in   service.GenerateInput
		key  service.SigningKey
		want string
	}{
		{
			name: "all",
			args: `{"name":"releases","description":"Signs\nreleases","userName":"Example Releases",` +
				`"userEmail":"releases@example.org","expiresAt":"` + expiresAt.Format(time.RFC3339) + `"}`,
			in: service.GenerateInput{
				Name: "releases", Description: new("Signs\nreleases"),
				UserID:    service.UserIDInput{Name: "Example Releases", Email: new("releases@example.org")},
				ExpiresAt: &expiresAt,
			},
			key: releases, want: releasesJSON,
		},
		{
			name: "only required", args: `{"name":"releases","userName":"Example Releases"}`,
			in:  service.GenerateInput{Name: "releases", UserID: service.UserIDInput{Name: "Example Releases"}},
			key: releases, want: releasesJSON,
		},
		{
			name: "unreadable", args: `{"name":"releases","userName":"Example Releases"}`,
			in:   service.GenerateInput{Name: "releases", UserID: service.UserIDInput{Name: "Example Releases"}},
			key:  service.SigningKey{ID: releases.ID},
			want: `{"id":"3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Generate(mock.Anything, apitest.Actor, tt.in).Return(tt.key, nil)

			mcp.Call("signingkey_generate", tt.args).AssertOutput(tt.want)
		})
	}
}

func TestTools_Update(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  string
		patch service.SigningKeyPatch
	}{
		{
			name:  "both",
			args:  `{"id":"` + releases.ID.String() + `","name":"nightly","description":""}`,
			patch: service.SigningKeyPatch{Name: new("nightly"), Description: new("")},
		},
		{name: "nothing", args: idArgs, patch: service.SigningKeyPatch{}},
		{
			name:  "expiry",
			args:  `{"id":"` + releases.ID.String() + `","expiresAt":"2030-01-01T00:00:00Z"}`,
			patch: service.SigningKeyPatch{ExpiresAt: new(new(time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)))},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, releases.ID, tt.patch).Return(releases, nil)

			mcp.Call("signingkey_update", tt.args).AssertOutput(releasesJSON)
		})
	}
}

func TestTools_Delete(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, releases.ID).Return(nil)

	mcp.Call("signingkey_delete", idArgs).AssertOutput(`{}`)
}

// TestTools_InvalidArguments checks that the tools validate their arguments with the rules of the service,
// signingkey_update only those that it sets, and the list tool its page.
func TestTools_InvalidArguments(t *testing.T) {
	t.Parallel()
	invalidName := errors.New(
		"must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'")
	tests := []struct {
		name string
		tool string
		args string
		want validation.Errors
	}{
		{
			name: "generate name", tool: "signingkey_generate", args: `{"name":"Releases","userName":"Releases"}`,
			want: validation.Errors{"name": invalidName},
		},
		{
			name: "generate blank", tool: "signingkey_generate", args: `{"name":"","userName":""}`,
			want: validation.Errors{"name": errors.New("cannot be blank"), "userName": errors.New("cannot be blank")},
		},
		{
			name: "generate user name", tool: "signingkey_generate", args: `{"name":"releases","userName":"A (B)"}`,
			want: validation.Errors{"userName": errors.New("must not contain '<', '>', '(' or ')'")},
		},
		{
			name: "generate user email", tool: "signingkey_generate",
			args: `{"name":"releases","userName":"Releases","userEmail":"releases"}`,
			want: validation.Errors{"userEmail": errors.New("must be a valid email address")},
		},
		{
			name: "generate expiry", tool: "signingkey_generate",
			args: `{"name":"releases","userName":"Releases","expiresAt":"2020-01-01T00:00:00Z"}`,
			want: validation.Errors{"expiresAt": errors.New("must be in the future")},
		},
		{
			name: "generate description", tool: "signingkey_generate",
			args: `{"name":"releases","userName":"Releases","description":"a\u0000b"}`,
			want: validation.Errors{"description": errors.New(
				"must not contain control characters other than tabs and line breaks")},
		},
		{
			name: "update name", tool: "signingkey_update", args: `{"id":"` + releases.ID.String() + `","name":""}`,
			want: validation.Errors{"name": errors.New("cannot be blank")},
		},
		{
			name: "list", tool: "signingkey_list", args: `{"limit":101}`,
			want: validation.Errors{"limit": errors.New("must be no greater than 100")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, _ := newTestClient(t)

			mcp.Call(tt.tool, tt.args).AssertToolError(mcpserver.InvalidArgumentsError(tt.want))
		})
	}
}

// TestTools_ArgumentsNotMatchingTheSchema checks that a call whose arguments don't match the input schema, such as
// one with a member that it doesn't have, is answered with invalid_arguments before the tool is called.
func TestTools_ArgumentsNotMatchingTheSchema(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tool string
		args string
		want validation.Errors
	}{
		{
			name: "missing user name", tool: "signingkey_generate", args: `{"name":"releases"}`,
			want: validation.Errors{"userName": errors.New("is required")},
		},
		{
			name: "private key", tool: "signingkey_generate",
			args: `{"name":"releases","userName":"Releases","privateKey":"-----BEGIN PGP PRIVATE KEY BLOCK-----"}`,
			want: validation.Errors{"privateKey": errors.New("is not an argument of this tool")},
		},
		{
			name: "fixed member", tool: "signingkey_update", args: `{"id":"` + releases.ID.String() + `","algorithm":"ed25519"}`,
			want: validation.Errors{"algorithm": errors.New("is not an argument of this tool")},
		},
		// A member left out keeps its value, so null, as in the HTTP API's patch, can't clear it.
		{
			name: "null", tool: "signingkey_update", args: `{"id":"` + releases.ID.String() + `","description":null}`,
			want: validation.Errors{"description": errors.New("cannot be null")},
		},
		// Nor can it make a key never expire, which only the HTTP API's patch does.
		{
			name: "null expiry", tool: "signingkey_update", args: `{"id":"` + releases.ID.String() + `","expiresAt":null}`,
			want: validation.Errors{"expiresAt": errors.New("cannot be null")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, _ := newTestClient(t)

			mcp.Call(tt.tool, tt.args).AssertToolError(mcpserver.InvalidArgumentsError(tt.want))
		})
	}
}

// TestTools_DescribedLimits checks that the descriptions of the arguments name the limits of the service's rules.
func TestTools_DescribedLimits(t *testing.T) {
	t.Parallel()
	mcptest.AssertDescriptionContains(t, reflect.TypeFor[GenerateInput](), "name",
		fmt.Sprintf("1 to %d lowercase letters", service.MaxNameLength))
	mcptest.AssertDescriptionContains(t, reflect.TypeFor[GenerateInput](), "userName",
		fmt.Sprintf("1 to %d characters", service.MaxUserNameLength))
}

// TestTools_ExpiryDescription checks that a new expiry tells an agent that clients need the refreshed public key,
// and where to make a key never expire, which the tool can't.
func TestTools_ExpiryDescription(t *testing.T) {
	t.Parallel()
	mcptest.AssertDescriptionContains(t, reflect.TypeFor[UpdateInput](), "expiresAt",
		"clients need the refreshed public key", "PATCH /api/v1/signing-keys/{id} with expiresAt null")
}

// TestTools_Hints checks what the annotations of the tools tell clients: signingkey_generate only adds,
// signingkey_update overwrites a name, a description or an expiry, and signingkey_delete takes a key away.
func TestTools_Hints(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	assert.Equal(t, map[string]string{
		"signingkey_list":     "read-only",
		"signingkey_get":      "read-only",
		"signingkey_generate": "additive",
		"signingkey_update":   "destructive, idempotent",
		"signingkey_delete":   "destructive, idempotent",
	}, mcp.Hints())
}

// TestTools_ImportAndExportAreRESTOnly checks that every tool tells an agent where importing and exporting are.
func TestTools_ImportAndExportAreRESTOnly(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	for _, tool := range mcp.Tools() {
		assert.Contains(t, tool.Description, "POST /api/v1/signing-keys/import", tool.Name)
		assert.Contains(t, tool.Description, "POST /api/v1/signing-keys/{id}/export", tool.Name)
	}
}

// TestTools_ServiceErrors checks that each tool answers the errors of the service with its tool errors, and leaves
// denials and unexpected errors to mcpserver.
func TestTools_ServiceErrors(t *testing.T) {
	t.Parallel()
	var (
		notFound     = fmt.Errorf("get signing key: %w", service.ErrSigningKeyNotFound)
		nameTaken    = fmt.Errorf("generate signing key: %w", service.ErrSigningKeyNameTaken)
		fieldsDenied = fmt.Errorf("generate signing key: %w", &authz.FieldsDeniedError{Fields: []string{"userIds"}})
		denied       = fmt.Errorf("delete signing key: %w", authz.ErrDenied)
		userID       = fmt.Errorf("generate signing key: %w: the name is empty", service.ErrInvalidUserID)
		expiry       = fmt.Errorf("generate signing key: %w: the expiry isn't in the future", service.ErrInvalidExpiry)
		unchangeable = fmt.Errorf("patch signing key: change expiry: %w: key can't certify", service.ErrExpiryUnchangeable)
		unexpected   = errors.New("connection refused")

		generateArgs = `{"name":"releases","userName":"Releases"}`
		updateArgs   = `{"id":"` + releases.ID.String() + `","name":"nightly"}`

		wantNotFound  = func(r *mcptest.Result) { r.AssertToolError(errSigningKeyNotFound) }
		wantNameTaken = func(r *mcptest.Result) { r.AssertToolError(errSigningKeyNameTaken) }
		wantInternal  = func(r *mcptest.Result) { r.AssertInternalError() }

		expectList = func(svc *mocks.MockSigningKeyService, err error) {
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
				Return(pagination.Page[service.SigningKey]{}, err)
		}
		expectGet = func(svc *mocks.MockSigningKeyService, err error) {
			svc.EXPECT().Get(mock.Anything, apitest.Actor, releases.ID).Return(service.SigningKey{}, err)
		}
		expectGenerate = func(svc *mocks.MockSigningKeyService, err error) {
			svc.EXPECT().Generate(mock.Anything, apitest.Actor,
				service.GenerateInput{Name: "releases", UserID: service.UserIDInput{Name: "Releases"}}).
				Return(service.SigningKey{}, err)
		}
		expectPatch = func(svc *mocks.MockSigningKeyService, err error) {
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, releases.ID, service.SigningKeyPatch{Name: new("nightly")}).
				Return(service.SigningKey{}, err)
		}
		expectDelete = func(svc *mocks.MockSigningKeyService, err error) {
			svc.EXPECT().Delete(mock.Anything, apitest.Actor, releases.ID).Return(err)
		}
	)
	tests := []struct {
		name   string
		tool   string
		args   string
		expect func(svc *mocks.MockSigningKeyService, err error)
		err    error
		assert func(r *mcptest.Result)
	}{
		{name: "list unexpected", tool: "signingkey_list", expect: expectList, err: unexpected, assert: wantInternal},
		{name: "get not found", tool: "signingkey_get", args: idArgs, expect: expectGet, err: notFound, assert: wantNotFound},
		{
			name: "get unexpected", tool: "signingkey_get", args: idArgs, expect: expectGet,
			err: unexpected, assert: wantInternal,
		},
		{
			name: "generate taken", tool: "signingkey_generate", args: generateArgs, expect: expectGenerate,
			err: nameTaken, assert: wantNameTaken,
		},
		{
			name: "generate fields denied", tool: "signingkey_generate", args: generateArgs, expect: expectGenerate,
			err: fieldsDenied, assert: func(r *mcptest.Result) { r.AssertToolError(mcpserver.FieldsDeniedError("userIds")) },
		},
		{
			name: "generate invalid user ID", tool: "signingkey_generate", args: generateArgs, expect: expectGenerate,
			err: userID, assert: func(r *mcptest.Result) { r.AssertToolError(errInvalidUserID) },
		},
		{
			name: "generate invalid expiry", tool: "signingkey_generate", args: generateArgs, expect: expectGenerate,
			err: expiry, assert: func(r *mcptest.Result) { r.AssertToolError(errInvalidExpiry) },
		},
		{
			name: "generate unexpected", tool: "signingkey_generate", args: generateArgs, expect: expectGenerate,
			err: unexpected, assert: wantInternal,
		},
		{
			name: "update not found", tool: "signingkey_update", args: updateArgs, expect: expectPatch,
			err: notFound, assert: wantNotFound,
		},
		{
			name: "update taken", tool: "signingkey_update", args: updateArgs, expect: expectPatch,
			err: nameTaken, assert: wantNameTaken,
		},
		{
			name: "update fields denied", tool: "signingkey_update", args: updateArgs, expect: expectPatch,
			err:    fmt.Errorf("patch signing key: %w", &authz.FieldsDeniedError{Fields: []string{"name"}}),
			assert: func(r *mcptest.Result) { r.AssertToolError(mcpserver.FieldsDeniedError("name")) },
		},
		{
			name: "update invalid expiry", tool: "signingkey_update", args: updateArgs, expect: expectPatch,
			err: expiry, assert: func(r *mcptest.Result) { r.AssertToolError(errInvalidExpiry) },
		},
		{
			name: "update expiry unchangeable", tool: "signingkey_update", args: updateArgs, expect: expectPatch,
			err: unchangeable, assert: func(r *mcptest.Result) { r.AssertToolError(errExpiryUnchangeable) },
		},
		{
			name: "update unexpected", tool: "signingkey_update", args: updateArgs, expect: expectPatch,
			err: unexpected, assert: wantInternal,
		},
		{
			name: "delete not found", tool: "signingkey_delete", args: idArgs, expect: expectDelete,
			err: notFound, assert: wantNotFound,
		},
		{
			name: "delete forbidden", tool: "signingkey_delete", args: idArgs, expect: expectDelete,
			err: denied, assert: func(r *mcptest.Result) { r.AssertToolError(mcpserver.ErrForbidden) },
		},
		{
			name: "delete in use", tool: "signingkey_delete", args: idArgs, expect: expectDelete,
			err:    fmt.Errorf("delete signing key: %w", service.ErrSigningKeyInUse),
			assert: func(r *mcptest.Result) { r.AssertToolError(errSigningKeyInUse) },
		},
		{
			name: "delete unexpected", tool: "signingkey_delete", args: idArgs, expect: expectDelete,
			err: unexpected, assert: wantInternal,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			tt.expect(svc, tt.err)

			tt.assert(mcp.Call(tt.tool, tt.args))
		})
	}
}
