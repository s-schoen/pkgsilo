package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
	"pkgsilo/feature/identity/service"
	"pkgsilo/feature/identity/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

var (
	ada = service.Identity{
		ID:             uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Username:       authz.Visible("ada"),
		DisplayName:    authz.Visible("Ada Lovelace"),
		Disabled:       authz.Visible(false),
		DisabledAt:     authz.Visible[*time.Time](nil),
		CreatedBy:      authz.Visible(audit.SystemActor()),
		UpdatedBy:      authz.Visible(uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")),
		CreatedAt:      authz.Visible(time.Date(2026, time.October, 24, 10, 0, 0, 0, time.UTC)),
		UpdatedAt:      authz.Visible(time.Date(2026, time.October, 24, 11, 30, 0, 123456000, time.UTC)),
		AllowedActions: authz.AllowedActions{"identity:delete", "identity:update:displayName"},
	}
	adaJSON = `{
		"id": "0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4",
		"username": "ada",
		"displayName": "Ada Lovelace",
		"disabled": false,
		"disabledAt": null,
		"createdBy": "00000000-0000-0000-0000-000000000000",
		"updatedBy": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"createdAt": "2026-10-24T10:00:00Z",
		"updatedAt": "2026-10-24T11:30:00.123456Z",
		"allowedActions": ["identity:delete", "identity:update:displayName"]
	}`
	adaPath = "/identities/0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"

	adaInput = service.IdentityInput{Username: "ada", DisplayName: "Ada Lovelace"}
	adaBody  = `{"username":"ada","displayName":"Ada Lovelace"}`

	adaReplacement     = service.IdentityReplacement{Username: "ada", DisplayName: "Ada Lovelace", Disabled: true}
	adaReplacementBody = `{"username":"ada","displayName":"Ada Lovelace","disabled":true}`
)

// newTestClient returns a client for a handler that is backed by a mock service and mounted on the
// application router, which checks every response against Docs.
func newTestClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockIdentityService) {
	t.Helper()

	svc := mocks.NewMockIdentityService(t)
	routes := apitest.Mount("/identities", NewHandler(svc, logger).Routes())

	return apitest.NewClient(t, routes).WithDocs("/identities", Docs()), svc
}

func TestHandler_List(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Identity]{Items: []service.Identity{ada}}, nil)

	api.Get("/identities").AssertCollection(`[`+adaJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
}

func TestHandler_List_NextPage(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	page := pagination.Page[service.Identity]{Items: []service.Identity{ada}, HasMore: true}
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 2, 1).Return(page, nil)

	api.Get("/identities?offset=2&limit=1").
		AssertCollection(`[`+adaJSON+`]`, envelope.Pagination{Offset: 2, Limit: 1, NextOffset: new(3)})
}

func TestHandler_List_Empty(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Identity]{}, nil)

	api.Get("/identities").AssertCollection(`[]`, envelope.Pagination{Offset: 0, Limit: 50})
}

// TestHandler_List_Username checks that the username reaches the service exactly as sent, even one that no identity can
// have, which then matches nothing.
func TestHandler_List_Username(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{
		"username=ada": "ada", "username=Not%20a%0Aname": "Not a\nname", "username=": "",
	} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{Username: &want}, 0, 50).
				Return(pagination.Page[service.Identity]{}, nil)

			api.For(t).Get("/identities?"+query).AssertCollection(`[]`, envelope.Pagination{Offset: 0, Limit: 50})
		})
	}
}

func TestHandler_List_InvalidPagination(t *testing.T) {
	t.Parallel()
	api, _ := newTestClient(t, loggertest.Discard())

	api.Get("/identities?limit=0").
		AssertInvalidQuery(envelope.ValidationError{Parameter: "limit", Detail: "must be no less than 1"})
}

func TestHandler_Create(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Create(mock.Anything, apitest.Actor, adaInput).Return(ada, nil)

	api.Post("/identities", adaBody).AssertCreated(adaPath, adaJSON)
}

func TestHandler_Get(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, ada.ID).Return(ada, nil)

	api.Get(adaPath).AssertResource(adaJSON)
}

// TestHandler_Get_HiddenFields checks that a hidden field is absent from the response, and that an identity
// that the caller may do nothing to has an empty list of allowed actions.
func TestHandler_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, ada.ID).
		Return(service.Identity{ID: ada.ID, DisplayName: ada.DisplayName, AllowedActions: authz.AllowedActions{}}, nil)

	api.Get(adaPath).AssertResource(
		`{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4","displayName":"Ada Lovelace","allowedActions":[]}`)
}

// TestHandler_Get_Disabled checks that a disabled identity says so, and since when.
func TestHandler_Get_Disabled(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, ada.ID).Return(service.Identity{
		ID:             ada.ID,
		Disabled:       authz.Visible(true),
		DisabledAt:     authz.Visible(new(time.Date(2026, time.December, 23, 10, 0, 0, 0, time.UTC))),
		AllowedActions: authz.AllowedActions{},
	}, nil)

	api.Get(adaPath).AssertResource(`{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4","disabled":true,` +
		`"disabledAt":"2026-12-23T10:00:00Z","allowedActions":[]}`)
}

// TestHandler_Create_Unreadable checks that a new identity that the caller may not read is answered with
// only its ID and Location, without allowed actions.
func TestHandler_Create_Unreadable(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Create(mock.Anything, apitest.Actor, adaInput).Return(service.Identity{ID: ada.ID}, nil)

	api.Post("/identities", adaBody).AssertCreated(adaPath, `{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"}`)
}

// TestHandler_ReadableMembers checks that every member of the response but the ID can be hidden and has
// an action for reading it.
func TestHandler_ReadableMembers(t *testing.T) {
	t.Parallel()

	apitest.AssertReadableMembers(t, reflect.TypeFor[IdentityResponse](), service.Actions().ReadFields().Fields())
}

// TestHandler_AllowedActionsMember checks that the response lists the allowed actions, with the actions on
// identities as the enum of its schema.
func TestHandler_AllowedActionsMember(t *testing.T) {
	t.Parallel()

	apitest.AssertAllowedActionsMember(t, reflect.TypeFor[IdentityResponse](), service.Actions().Allowable())
}

func TestHandler_Replace(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Replace(mock.Anything, apitest.Actor, ada.ID, adaReplacement).Return(ada, nil)

	api.Put(adaPath, adaReplacementBody).AssertResource(adaJSON)
}

func TestHandler_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		body  string
		patch service.IdentityPatch
	}{
		{name: "username", body: `{"username":"ada"}`, patch: service.IdentityPatch{Username: new("ada")}},
		{
			name: "display name", body: `{"displayName":"Ada Lovelace"}`,
			patch: service.IdentityPatch{DisplayName: new("Ada Lovelace")},
		},
		{
			name: "both", body: adaBody,
			patch: service.IdentityPatch{Username: new("ada"), DisplayName: new("Ada Lovelace")},
		},
		{name: "disable", body: `{"disabled":true}`, patch: service.IdentityPatch{Disabled: new(true)}},
		{name: "enable", body: `{"disabled":false}`, patch: service.IdentityPatch{Disabled: new(false)}},
		{name: "none", body: `{}`, patch: service.IdentityPatch{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, ada.ID, tt.patch).Return(ada, nil)

			api.Patch(adaPath, tt.body).AssertResource(adaJSON)
		})
	}
}

// TestHandler_Patch_InvalidBody checks that a member of a patch may be left out, but not set to null or to
// an invalid value.
func TestHandler_Patch_InvalidBody(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Patch(adaPath, `{"username":"ab","displayName":null,"disabled":null}`).AssertInvalidBody(
		envelope.ValidationError{Pointer: "#/disabled", Detail: "cannot be null"},
		envelope.ValidationError{Pointer: "#/displayName", Detail: "cannot be null"},
		envelope.ValidationError{Pointer: "#/username", Detail: "the length must be between 3 and 64"},
	)
}

// TestHandler_Patch_WrongType checks that a member of the wrong JSON type is named, though encoding/json
// doesn't name it for an optional member.
func TestHandler_Patch_WrongType(t *testing.T) {
	t.Parallel()
	api, _ := newTestClient(t, loggertest.Discard())

	api.Patch(adaPath, `{"username":5}`).AssertProblem(envelope.BadRequestProblem.New(envelope.Occurrence{
		Detail: `The member "username" must be of type string.`,
	}))
}

// TestHandler_Patch_JSON checks that a patch must be a JSON Merge Patch, so that a client can't mistake a
// partial body for a replacement.
func TestHandler_Patch_JSON(t *testing.T) {
	t.Parallel()
	api, _ := newTestClient(t, loggertest.Discard())
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, adaPath, strings.NewReader(adaBody))
	req.Header.Set("Content-Type", "application/json")

	resp := api.Do(req)

	resp.AssertProblem(envelope.UnsupportedMediaTypeProblem.New(envelope.Occurrence{
		Detail: "The request body must be application/merge-patch+json.",
	}))
	assert.Equal(t, "application/merge-patch+json", resp.Header().Get("Accept-Patch"))
}

func TestHandler_Delete(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, ada.ID).Return(nil)

	api.Delete(adaPath).AssertNoContent()
}

func TestHandler_InvalidBody(t *testing.T) {
	t.Parallel()
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())
			target := "/identities"
			var want []envelope.ValidationError
			if method == http.MethodPut {
				target = adaPath
				want = append(want, envelope.ValidationError{Pointer: "#/disabled", Detail: "is required"})
			}
			want = append(want,
				envelope.ValidationError{Pointer: "#/displayName", Detail: "cannot be blank"},
				envelope.ValidationError{Pointer: "#/username", Detail: "the length must be between 3 and 64"},
			)

			api.Send(method, target, `{"username":"ab"}`).AssertInvalidBody(want...)
		})
	}
}

// TestHandler_Create_Disabled checks that a new identity can't be created disabled.
func TestHandler_Create_Disabled(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Post("/identities", adaReplacementBody).AssertProblem(envelope.BadRequestProblem.New(envelope.Occurrence{
		Detail: `The member "disabled" is not allowed.`,
	}))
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
		{name: "create", body: reflect.TypeFor[CreateIdentityRequest](), actions: creatable},
		{name: "replace", body: reflect.TypeFor[ReplaceIdentityRequest](), actions: updatable},
		{name: "patch", body: reflect.TypeFor[PatchIdentityRequest](), actions: updatable},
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

// TestHandler_Me checks that "me" in the path stands for the actor's identity.
func TestHandler_Me(t *testing.T) {
	t.Parallel()
	me := ada
	me.ID = apitest.Actor
	meJSON := strings.Replace(adaJSON, ada.ID.String(), apitest.Actor.String(), 1)
	tests := []struct {
		name   string
		method string
		body   string
		expect func(svc *mocks.MockIdentityService)
	}{
		{
			name: "get", method: http.MethodGet,
			expect: func(svc *mocks.MockIdentityService) {
				svc.EXPECT().Get(mock.Anything, apitest.Actor, apitest.Actor).Return(me, nil)
			},
		},
		{
			name: "replace", method: http.MethodPut, body: adaReplacementBody,
			expect: func(svc *mocks.MockIdentityService) {
				svc.EXPECT().Replace(mock.Anything, apitest.Actor, apitest.Actor, adaReplacement).Return(me, nil)
			},
		},
		{
			name: "patch", method: http.MethodPatch, body: `{"displayName":"Ada Lovelace"}`,
			expect: func(svc *mocks.MockIdentityService) {
				patch := service.IdentityPatch{DisplayName: new("Ada Lovelace")}
				svc.EXPECT().Patch(mock.Anything, apitest.Actor, apitest.Actor, patch).Return(me, nil)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			tt.expect(svc)

			api.Send(tt.method, "/identities/me", tt.body).AssertResource(meJSON)
		})
	}
	t.Run("delete", func(t *testing.T) {
		t.Parallel()
		api, svc := newTestClient(t, loggertest.Discard())
		svc.EXPECT().Delete(mock.Anything, apitest.Actor, apitest.Actor).Return(nil)

		api.Delete("/identities/me").AssertNoContent()
	})
}

func TestHandler_InvalidID(t *testing.T) {
	t.Parallel()
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			api, _ := newTestClient(t, loggertest.Discard())

			api.Send(method, "/identities/not-a-uuid", adaBody).AssertProblem(IdentityNotFoundProblem)
		})
	}
}

func TestHandler_ServiceErrors(t *testing.T) {
	t.Parallel()
	type endpoint struct {
		method, target, body string
		expect               func(svc *mocks.MockIdentityService, err error)
	}
	var (
		list = endpoint{
			method: http.MethodGet, target: "/identities",
			expect: func(svc *mocks.MockIdentityService, err error) {
				svc.EXPECT().List(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(pagination.Page[service.Identity]{}, err)
			},
		}
		create = endpoint{
			method: http.MethodPost, target: "/identities", body: adaBody,
			expect: func(svc *mocks.MockIdentityService, err error) {
				svc.EXPECT().Create(mock.Anything, mock.Anything, mock.Anything).Return(service.Identity{}, err)
			},
		}
		get = endpoint{
			method: http.MethodGet, target: adaPath,
			expect: func(svc *mocks.MockIdentityService, err error) {
				svc.EXPECT().Get(mock.Anything, mock.Anything, mock.Anything).Return(service.Identity{}, err)
			},
		}
		replace = endpoint{
			method: http.MethodPut, target: adaPath, body: adaReplacementBody,
			expect: func(svc *mocks.MockIdentityService, err error) {
				svc.EXPECT().Replace(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(service.Identity{}, err)
			},
		}
		patch = endpoint{
			method: http.MethodPatch, target: adaPath, body: adaBody,
			expect: func(svc *mocks.MockIdentityService, err error) {
				svc.EXPECT().Patch(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(service.Identity{}, err)
			},
		}
		del = endpoint{
			method: http.MethodDelete, target: adaPath,
			expect: func(svc *mocks.MockIdentityService, err error) {
				svc.EXPECT().Delete(mock.Anything, mock.Anything, mock.Anything).Return(err)
			},
		}
	)

	internal := envelope.InternalServerErrorProblem.New(envelope.Occurrence{})
	// Wrapped like the service wraps its errors.
	notFoundErr := fmt.Errorf("get identity: %w", service.ErrIdentityNotFound)
	takenErr := fmt.Errorf("create identity: %w", service.ErrUsernameTaken)
	fieldsDeniedErr := fmt.Errorf("create identity: %w",
		&authz.FieldsDeniedError{Fields: []string{"username", "displayName"}})
	fieldsDenied := request.FieldsDeniedProblem("username", "displayName")
	deniedErr := fmt.Errorf("delete identity: %w", authz.ErrDenied)
	unexpectedErr := errors.New("connection refused")

	tests := []struct {
		name     string
		endpoint endpoint
		err      error
		want     envelope.Problem
	}{
		{name: "list unexpected", endpoint: list, err: unexpectedErr, want: internal},
		{name: "create username taken", endpoint: create, err: takenErr, want: usernameTakenProblem},
		{name: "create fields denied", endpoint: create, err: fieldsDeniedErr, want: fieldsDenied},
		{name: "create unexpected", endpoint: create, err: unexpectedErr, want: internal},
		{name: "get not found", endpoint: get, err: notFoundErr, want: IdentityNotFoundProblem},
		{name: "get unexpected", endpoint: get, err: unexpectedErr, want: internal},
		{name: "replace not found", endpoint: replace, err: notFoundErr, want: IdentityNotFoundProblem},
		{name: "replace username taken", endpoint: replace, err: takenErr, want: usernameTakenProblem},
		{name: "replace fields denied", endpoint: replace, err: fieldsDeniedErr, want: fieldsDenied},
		{name: "replace unexpected", endpoint: replace, err: unexpectedErr, want: internal},
		{name: "patch not found", endpoint: patch, err: notFoundErr, want: IdentityNotFoundProblem},
		{name: "patch username taken", endpoint: patch, err: takenErr, want: usernameTakenProblem},
		{name: "patch fields denied", endpoint: patch, err: fieldsDeniedErr, want: fieldsDenied},
		{name: "patch unexpected", endpoint: patch, err: unexpectedErr, want: internal},
		{name: "delete not found", endpoint: del, err: notFoundErr, want: IdentityNotFoundProblem},
		{name: "delete denied", endpoint: del, err: deniedErr, want: forbiddenProblem},
		{name: "delete unexpected", endpoint: del, err: unexpectedErr, want: internal},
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
	svc.EXPECT().Get(mock.Anything, apitest.Actor, ada.ID).Return(service.Identity{}, errors.New("connection refused"))

	api.Get(adaPath).AssertInternalError()

	entries := loggertest.Entries(t, buf)
	require.Len(t, entries, 1)
	assert.Equal(t, "identity request failed", entries[0]["msg"])
	assert.Equal(t, "connection refused", entries[0]["error"])
}
