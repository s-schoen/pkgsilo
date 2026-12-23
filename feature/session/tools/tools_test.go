package tools

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/authz"
	"pkgsilo/core/mcpserver"
	"pkgsilo/core/pagination"
	identitytools "pkgsilo/feature/identity/tools"
	"pkgsilo/feature/session/service"
	"pkgsilo/feature/session/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/mcptest"
)

var (
	adaID = uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")
	// laptop is a session with every field visible, which the actor may end.
	laptop = service.Session{
		ID:             uuid.MustParse("3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c"),
		IdentityID:     authz.Visible(adaID),
		CreatedAt:      authz.Visible(time.Date(2026, time.December, 23, 10, 0, 0, 123456000, time.UTC)),
		LastSeenAt:     authz.Visible(time.Date(2026, time.December, 23, 11, 0, 0, 0, time.UTC)),
		ExpiresAt:      authz.Visible(time.Date(2026, time.December, 24, 10, 0, 0, 123456000, time.UTC)),
		ClientIP:       authz.Visible(new("192.0.2.1")),
		UserAgent:      authz.Visible("Laptop/1.0"),
		AllowedActions: authz.AllowedActions{"session:delete"},
	}
	laptopJSON = `{
		"id": "3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c",
		"identityId": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"createdAt": "2026-12-23T10:00:00.123456Z",
		"lastSeenAt": "2026-12-23T11:00:00Z",
		"expiresAt": "2026-12-24T10:00:00.123456Z",
		"clientIp": "192.0.2.1",
		"userAgent": "Laptop/1.0",
		"allowedActions": ["session:delete"]
	}`
	// phone is a session that the actor may read only the IP address and user agent of: the address is a
	// visible null and the user agent visibly empty. The actor may not end it.
	phone = service.Session{
		ID:             uuid.MustParse("9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d"),
		ClientIP:       authz.Visible[*string](nil),
		UserAgent:      authz.Visible(""),
		AllowedActions: authz.AllowedActions{},
	}
	phoneJSON = `{
		"id": "9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d",
		"clientIp": null,
		"userAgent": "",
		"allowedActions": []
	}`

	identityArg = `"identityId":"` + adaID.String() + `"`
	sessionArgs = `{` + identityArg + `,"id":"` + laptop.ID.String() + `"}`
)

// newTestClient returns a client for the session tools, backed by a mock service.
func newTestClient(t *testing.T) (*mcptest.Client, *mocks.MockSessionService) {
	t.Helper()

	svc := mocks.NewMockSessionService(t)

	return mcptest.New(t, New(svc)), svc
}

// TestTools_ReadableMembers checks that every member of the output but the ID can be hidden and has an action for
// reading it, so that there's none for the token or its hash.
func TestTools_ReadableMembers(t *testing.T) {
	t.Parallel()

	mcptest.AssertReadableMembers(t, reflect.TypeFor[SessionOutput](), service.Actions().ReadFields().Fields())
}

// TestTools_AllowedActions checks that the output lists the allowed actions, with the actions on sessions as the
// enum in the output schema of session_list.
func TestTools_AllowedActions(t *testing.T) {
	t.Parallel()
	mcptest.AssertAllowedActionsMember(t, reflect.TypeFor[SessionOutput](), service.Actions().Allowable())

	mcp, _ := newTestClient(t)
	item := mcp.OutputSchema("session_list").Properties["items"].Items
	assert.Equal(t, []any{"session:delete"}, item.Properties["allowedActions"].Items.Enum)
}

// TestTools_Descriptions checks that the output says that the IP address and the user agent are those of the login.
func TestTools_Descriptions(t *testing.T) {
	t.Parallel()

	mcptest.AssertDescriptionContains(t, reflect.TypeFor[SessionOutput](), "clientIp", "at the login")
	mcptest.AssertDescriptionContains(t, reflect.TypeFor[SessionOutput](), "userAgent", "of the login")
}

// TestTools_List checks that session_list pages through the sessions of the identity, with a nextOffset while more
// follow, each masked: a visible null stays null, and a hidden field is absent.
func TestTools_List(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		args          string
		offset, limit int
		page          pagination.Page[service.Session]
		want          string
	}{
		{
			name: "defaults", args: `{` + identityArg + `}`, offset: 0, limit: 50,
			page: pagination.Page[service.Session]{Items: []service.Session{laptop, phone}},
			want: `{"items":[` + laptopJSON + `,` + phoneJSON + `]}`,
		},
		{
			name: "more follow", args: `{` + identityArg + `,"limit":1}`, offset: 0, limit: 1,
			page: pagination.Page[service.Session]{Items: []service.Session{laptop}, HasMore: true},
			want: `{"items":[` + laptopJSON + `],"nextOffset":1}`,
		},
		{
			name: "last page", args: `{` + identityArg + `,"offset":1,"limit":1}`, offset: 1, limit: 1,
			page: pagination.Page[service.Session]{Items: []service.Session{phone}},
			want: `{"items":[` + phoneJSON + `]}`,
		},
		{
			name: "empty", args: `{` + identityArg + `,"offset":5}`, offset: 5, limit: 50,
			want: `{"items":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().List(mock.Anything, apitest.Actor, adaID, tt.offset, tt.limit).Return(tt.page, nil)

			mcp.Call("session_list", tt.args).AssertOutput(tt.want)
		})
	}
}

func TestTools_Delete(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, adaID, laptop.ID).Return(nil)

	mcp.Call("session_delete", sessionArgs).AssertOutput(`{}`)
}

// TestTools_InvalidArguments checks that a call with an invalid page, or whose arguments don't match the input
// schema, is answered with invalid_arguments before the service is called.
func TestTools_InvalidArguments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tool string
		args string
		want validation.Errors
	}{
		{
			name: "list page",
			tool: "session_list",
			args: `{` + identityArg + `,"offset":-1,"limit":101}`,
			want: validation.Errors{
				"offset": errors.New("must be no less than 0"),
				"limit":  errors.New("must be no greater than 100"),
			},
		},
		{
			name: "list without identity",
			tool: "session_list",
			args: `{"limit":1}`,
			want: validation.Errors{"identityId": errors.New("is required")},
		},
		{
			name: "delete without arguments",
			tool: "session_delete",
			args: `{}`,
			want: validation.Errors{
				"identityId": errors.New("is required"),
				"id":         errors.New("is required"),
			},
		},
		{
			name: "malformed ID",
			tool: "session_delete",
			args: `{` + identityArg + `,"id":"current"}`,
			want: validation.Errors{"id": errors.New("must be a UUID")},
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

// TestTools_Hints checks which tools there are, none of which logs in, and what their annotations tell clients.
func TestTools_Hints(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	assert.Equal(t, map[string]string{
		"session_list":   "read-only",
		"session_delete": "destructive, idempotent",
	}, mcp.Hints())
}

// TestTools_ServiceErrors checks that each tool answers the errors of the service with its tool errors, and leaves
// denials and unexpected errors to mcpserver.
func TestTools_ServiceErrors(t *testing.T) {
	t.Parallel()
	var (
		identityNotFound = fmt.Errorf("list sessions: %w", service.ErrIdentityNotFound)
		sessionNotFound  = fmt.Errorf("delete session: %w", service.ErrSessionNotFound)
		denied           = fmt.Errorf("delete session: %w", authz.ErrDenied)
		unexpected       = errors.New("connection refused")

		wantIdentityNotFound = func(r *mcptest.Result) { r.AssertToolError(identitytools.ErrIdentityNotFound) }
		wantSessionNotFound  = func(r *mcptest.Result) { r.AssertToolError(errSessionNotFound) }
		wantForbidden        = func(r *mcptest.Result) { r.AssertToolError(mcpserver.ErrForbidden) }
		wantInternal         = func(r *mcptest.Result) { r.AssertInternalError() }
	)
	tests := []struct {
		name   string
		tool   string
		err    error
		assert func(r *mcptest.Result)
	}{
		{name: "list identity not found", tool: "session_list", err: identityNotFound, assert: wantIdentityNotFound},
		{name: "list unexpected", tool: "session_list", err: unexpected, assert: wantInternal},
		{name: "delete identity not found", tool: "session_delete", err: identityNotFound, assert: wantIdentityNotFound},
		{name: "delete not found", tool: "session_delete", err: sessionNotFound, assert: wantSessionNotFound},
		{name: "delete forbidden", tool: "session_delete", err: denied, assert: wantForbidden},
		{name: "delete unexpected", tool: "session_delete", err: unexpected, assert: wantInternal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			args := sessionArgs
			if tt.tool == "session_list" {
				args = `{` + identityArg + `}`
				svc.EXPECT().List(mock.Anything, apitest.Actor, adaID, 0, 50).
					Return(pagination.Page[service.Session]{}, tt.err)
			} else {
				svc.EXPECT().Delete(mock.Anything, apitest.Actor, adaID, laptop.ID).Return(tt.err)
			}

			tt.assert(mcp.Call(tt.tool, args))
		})
	}
}
