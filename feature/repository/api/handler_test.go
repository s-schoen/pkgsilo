package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/pagination"
	"pkgsilo/core/request"
	"pkgsilo/feature/repository/service"
	"pkgsilo/feature/repository/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

var (
	internal = service.Repository{
		ID:             uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Name:           authz.Visible("internal"),
		Format:         authz.Visible(service.FormatDeb),
		Description:    authz.Visible("Team packages\n\n* nightly"),
		CreatedBy:      authz.Visible(audit.SystemActor()),
		UpdatedBy:      authz.Visible(uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")),
		CreatedAt:      authz.Visible(time.Date(2026, time.December, 3, 10, 0, 0, 0, time.UTC)),
		UpdatedAt:      authz.Visible(time.Date(2026, time.December, 3, 11, 30, 0, 123456000, time.UTC)),
		AllowedActions: authz.AllowedActions{"repository:delete", "repository:update:description"},
	}
	internalJSON = `{
		"id": "0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4",
		"name": "internal",
		"format": "deb",
		"description": "Team packages\n\n* nightly",
		"createdBy": "00000000-0000-0000-0000-000000000000",
		"updatedBy": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"createdAt": "2026-12-03T10:00:00Z",
		"updatedAt": "2026-12-03T11:30:00.123456Z",
		"allowedActions": ["repository:delete", "repository:update:description"]
	}`

	internalInput = service.RepositoryInput{
		Name: "internal", Format: service.FormatDeb, Description: new("Team packages\n\n* nightly"),
	}
	internalBody = `{"name":"internal","format":"deb","description":"Team packages\n\n* nightly"}`
)

const internalPath = "/repositories/0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"

// newTestClient returns a client for a handler that is backed by a mock service and mounted on the
// application router, which checks every response against Docs.
func newTestClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockRepositoryService) {
	t.Helper()

	svc := mocks.NewMockRepositoryService(t)

	routes := apitest.Mount("/repositories", NewHandler(svc, logger).Routes())

	return apitest.NewClient(t, routes).WithDocs("/repositories", Docs()), svc
}

func TestHandler_List(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Repository]{Items: []service.Repository{internal}}, nil)

	api.Get("/repositories").AssertCollection(`[`+internalJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
}

func TestHandler_List_NextPage(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	page := pagination.Page[service.Repository]{Items: []service.Repository{internal}, HasMore: true}
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 2, 1).Return(page, nil)

	api.Get("/repositories?offset=2&limit=1").
		AssertCollection(`[`+internalJSON+`]`, envelope.Pagination{Offset: 2, Limit: 1, NextOffset: new(3)})
}

func TestHandler_List_Empty(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Repository]{}, nil)

	api.Get("/repositories").AssertCollection(`[]`, envelope.Pagination{Offset: 0, Limit: 50})
}

// TestHandler_List_Name checks that the name reaches the service exactly as sent, even one that no repository
// can have, which then matches nothing.
func TestHandler_List_Name(t *testing.T) {
	t.Parallel()
	tests := []struct {
		target   string
		wantName string
	}{
		{target: "/repositories?name=internal", wantName: "internal"},
		{target: "/repositories?name=Not%20a%20name", wantName: "Not a name"},
		{target: "/repositories?name=", wantName: ""},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{Name: &tt.wantName}, 0, 50).
				Return(pagination.Page[service.Repository]{Items: []service.Repository{internal}}, nil)

			api.For(t).Get(tt.target).
				AssertCollection(`[`+internalJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
		})
	}
}

func TestHandler_Create(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		in   service.RepositoryInput
	}{
		{name: "deb", body: internalBody, in: internalInput},
		{
			name: "rpm without description", body: `{"name":"internal","format":"rpm"}`,
			in: service.RepositoryInput{Name: "internal", Format: service.FormatRPM},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Create(mock.Anything, apitest.Actor, tt.in).Return(internal, nil)

			api.Post("/repositories", tt.body).AssertCreated(internalPath, internalJSON)
		})
	}
}

// TestHandler_Create_Unreadable checks that a new repository that the caller may not read is answered with
// only its ID and Location, without allowed actions.
func TestHandler_Create_Unreadable(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Create(mock.Anything, apitest.Actor, internalInput).
		Return(service.Repository{ID: internal.ID}, nil)

	api.Post("/repositories", internalBody).
		AssertCreated(internalPath, `{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"}`)
}

func TestHandler_Create_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []envelope.ValidationError
	}{
		{
			name: "empty", body: `{}`,
			want: []envelope.ValidationError{
				{Pointer: "#/format", Detail: "cannot be blank"},
				{Pointer: "#/name", Detail: "cannot be blank"},
			},
		},
		{
			name: "unknown format", body: `{"name":"internal","format":"apk"}`,
			want: []envelope.ValidationError{{Pointer: "#/format", Detail: "must be one of deb and rpm"}},
		},
		{
			name: "invalid name", body: `{"name":"Internal","format":"deb"}`,
			want: []envelope.ValidationError{{
				Pointer: "#/name",
				Detail:  "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'",
			}},
		},
		{
			name: "control character", body: `{"name":"internal","format":"deb","description":"a\u0000b"}`,
			want: []envelope.ValidationError{{
				Pointer: "#/description", Detail: "must not contain control characters other than tabs and line breaks",
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Post("/repositories", tt.body).AssertInvalidBody(tt.want...)
		})
	}
}

func TestHandler_Get(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, internal.ID).Return(internal, nil)

	api.Get(internalPath).AssertResource(internalJSON)
}

// TestHandler_Get_HiddenFields checks that a hidden field is absent from the response, and that a repository
// that the caller may do nothing to has an empty list of allowed actions.
func TestHandler_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, internal.ID).Return(service.Repository{
		ID: internal.ID, Name: internal.Name, AllowedActions: authz.AllowedActions{},
	}, nil)

	api.Get(internalPath).AssertResource(
		`{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4","name":"internal","allowedActions":[]}`)
}

// TestHandler_ReadableMembers checks that every member of the response but the ID can be hidden and has
// an action for reading it.
func TestHandler_ReadableMembers(t *testing.T) {
	t.Parallel()

	apitest.AssertReadableMembers(t, reflect.TypeFor[RepositoryResponse](), service.Actions().ReadFields().Fields())
}

// TestHandler_AllowedActionsMember checks that the response lists the allowed actions, with the actions on
// repositories as the enum of its schema.
func TestHandler_AllowedActionsMember(t *testing.T) {
	t.Parallel()

	apitest.AssertAllowedActionsMember(t, reflect.TypeFor[RepositoryResponse](), service.Actions().Allowable())
}

func TestHandler_Replace(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		in   service.RepositoryReplacement
	}{
		{
			name: "description", body: `{"description":"Team packages\n\n* nightly"}`,
			in: service.RepositoryReplacement{Description: "Team packages\n\n* nightly"},
		},
		// A replace that leaves out the description sets the empty one.
		{name: "no description", body: `{}`, in: service.RepositoryReplacement{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Replace(mock.Anything, apitest.Actor, internal.ID, tt.in).Return(internal, nil)

			api.Put(internalPath, tt.body).AssertResource(internalJSON)
		})
	}
}

// TestHandler_FixedMembers checks that the name and the format can't be changed: a replace or patch that sends
// them is rejected, rather than silently ignored.
func TestHandler_FixedMembers(t *testing.T) {
	t.Parallel()
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			res := api.Send(method, internalPath, `{"name":"public"}`)

			assert.Equal(t, http.StatusBadRequest, res.Code)
		})
	}
}

func TestHandler_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		body  string
		patch service.RepositoryPatch
	}{
		{
			name: "description", body: `{"description":"Line one\r\nLine two"}`,
			patch: service.RepositoryPatch{Description: new("Line one\r\nLine two")},
		},
		{name: "empty description", body: `{"description":""}`, patch: service.RepositoryPatch{Description: new("")}},
		{name: "none", body: `{}`, patch: service.RepositoryPatch{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, internal.ID, tt.patch).Return(internal, nil)

			api.Patch(internalPath, tt.body).AssertResource(internalJSON)
		})
	}
}

// TestHandler_Patch_InvalidBody checks that the description may be left out of a patch, but not set to null
// or to an invalid value.
func TestHandler_Patch_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		body   string
		detail string
	}{
		{body: `{"description":null}`, detail: "cannot be null"},
		{body: `{"description":"\u001b[31m"}`, detail: "must not contain control characters other than tabs and line breaks"},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Patch(internalPath, tt.body).
				AssertInvalidBody(envelope.ValidationError{Pointer: "#/description", Detail: tt.detail})
		})
	}
}

func TestHandler_Replace_InvalidBody(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Put(internalPath, `{"description":"a\u0000b"}`).AssertInvalidBody(envelope.ValidationError{
		Pointer: "#/description", Detail: "must not contain control characters other than tabs and line breaks",
	})
}

func TestHandler_Delete(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, internal.ID).Return(nil)

	api.Delete(internalPath).AssertNoContent()
}

func TestHandler_InvalidPagination(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Get("/repositories?limit=0").
		AssertInvalidQuery(envelope.ValidationError{Parameter: "limit", Detail: "must be no less than 1"})
}

// TestHandler_SettableMembersHaveActions checks that every member that a request body sets has an action
// of its own in the service, and that every such action has a member. A member without one would be
// written without being authorized, and a field denial couldn't point to a member that doesn't exist.
func TestHandler_SettableMembersHaveActions(t *testing.T) {
	t.Parallel()
	creatable := service.Actions().CreateFields().Fields()
	updatable := service.Actions().UpdateFields().Fields()
	tests := []struct {
		name    string
		body    reflect.Type
		actions []string
	}{
		{name: "create", body: reflect.TypeFor[CreateRepositoryRequest](), actions: creatable},
		{name: "replace", body: reflect.TypeFor[ReplaceRepositoryRequest](), actions: updatable},
		{name: "patch", body: reflect.TypeFor[PatchRepositoryRequest](), actions: updatable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var members []string
			for field := range tt.body.Fields() {
				name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				members = append(members, name)
			}

			assert.ElementsMatch(t, members, tt.actions)
		})
	}
}

func TestHandler_InvalidID(t *testing.T) {
	t.Parallel()
	const badRepository = "/repositories/not-a-uuid"
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Send(method, badRepository, `{}`).AssertProblem(repositoryNotFoundProblem)
		})
	}
}

func TestHandler_ServiceErrors(t *testing.T) {
	t.Parallel()
	type endpoint struct {
		method, target, body string
		expect               func(svc *mocks.MockRepositoryService, err error)
	}
	var (
		list = endpoint{
			method: http.MethodGet, target: "/repositories",
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().List(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(pagination.Page[service.Repository]{}, err)
			},
		}
		create = endpoint{
			method: http.MethodPost, target: "/repositories", body: internalBody,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().Create(mock.Anything, mock.Anything, mock.Anything).Return(service.Repository{}, err)
			},
		}
		get = endpoint{
			method: http.MethodGet, target: internalPath,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().Get(mock.Anything, mock.Anything, mock.Anything).Return(service.Repository{}, err)
			},
		}
		replace = endpoint{
			method: http.MethodPut, target: internalPath, body: `{"description":""}`,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().Replace(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.Repository{}, err)
			},
		}
		patch = endpoint{
			method: http.MethodPatch, target: internalPath, body: `{"description":""}`,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().Patch(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.Repository{}, err)
			},
		}
		del = endpoint{
			method: http.MethodDelete, target: internalPath,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().Delete(mock.Anything, mock.Anything, mock.Anything).Return(err)
			},
		}
	)

	internalError := envelope.InternalServerErrorProblem.New(envelope.Occurrence{})
	// Wrapped like the service wraps its errors.
	notFoundErr := fmt.Errorf("get repository: %w", service.ErrRepositoryNotFound)
	nameTakenErr := fmt.Errorf("create repository: %w", service.ErrRepositoryNameTaken)
	createDeniedErr := fmt.Errorf("create repository: %w", &authz.FieldsDeniedError{Fields: []string{"format"}})
	updateDeniedErr := fmt.Errorf("patch repository: %w", &authz.FieldsDeniedError{Fields: []string{"description"}})
	deniedErr := fmt.Errorf("delete repository: %w", authz.ErrDenied)
	unexpectedErr := errors.New("connection refused")

	tests := []struct {
		name     string
		endpoint endpoint
		err      error
		want     envelope.Problem
	}{
		{name: "list unexpected", endpoint: list, err: unexpectedErr, want: internalError},
		{name: "create name taken", endpoint: create, err: nameTakenErr, want: repositoryNameTakenProblem},
		{name: "create fields denied", endpoint: create, err: createDeniedErr, want: request.FieldsDeniedProblem("format")},
		{name: "create unexpected", endpoint: create, err: unexpectedErr, want: internalError},
		{name: "get not found", endpoint: get, err: notFoundErr, want: repositoryNotFoundProblem},
		{name: "get unexpected", endpoint: get, err: unexpectedErr, want: internalError},
		{name: "replace not found", endpoint: replace, err: notFoundErr, want: repositoryNotFoundProblem},
		{
			name: "replace fields denied", endpoint: replace,
			err: updateDeniedErr, want: request.FieldsDeniedProblem("description"),
		},
		{name: "replace unexpected", endpoint: replace, err: unexpectedErr, want: internalError},
		{name: "patch not found", endpoint: patch, err: notFoundErr, want: repositoryNotFoundProblem},
		{
			name: "patch fields denied", endpoint: patch,
			err: updateDeniedErr, want: request.FieldsDeniedProblem("description"),
		},
		{name: "patch unexpected", endpoint: patch, err: unexpectedErr, want: internalError},
		{name: "delete not found", endpoint: del, err: notFoundErr, want: repositoryNotFoundProblem},
		{name: "delete denied", endpoint: del, err: deniedErr, want: forbiddenProblem},
		{name: "delete unexpected", endpoint: del, err: unexpectedErr, want: internalError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			tt.endpoint.expect(svc, tt.err)

			api.Send(tt.endpoint.method, tt.endpoint.target, tt.endpoint.body).AssertProblem(tt.want)
		})
	}
}

func TestHandler_UnexpectedErrorIsLogged(t *testing.T) {
	t.Parallel()
	logger, buf := loggertest.NewJSON()
	api, svc := newTestClient(t, logger)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, internal.ID).
		Return(service.Repository{}, errors.New("connection refused"))

	api.Get(internalPath).AssertInternalError()

	entries := loggertest.Entries(t, buf)
	require.Len(t, entries, 1)
	assert.Equal(t, "repository request failed", entries[0]["msg"])
	assert.Equal(t, "connection refused", entries[0]["error"])
}
