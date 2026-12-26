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
	// releasesKeyID is the ID of the signing key that signs internal.
	releasesKeyID = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")

	internal = service.Repository{
		ID:             uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Name:           authz.Visible("internal"),
		Format:         authz.Visible(service.FormatDeb),
		Description:    authz.Visible("Team packages\n\n* nightly"),
		SigningKeyID:   authz.Visible(&releasesKeyID),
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
		"signingKeyId": "3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f",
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

var (
	bookworm = service.Distribution{
		Name:        "bookworm",
		MaxVersions: 5,
		CreatedBy:   uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		UpdatedBy:   uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"),
		CreatedAt:   time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC),
	}
	bookwormJSON = `{
		"name": "bookworm",
		"maxVersions": 5,
		"createdBy": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"updatedBy": "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e",
		"createdAt": "2026-12-03T12:00:00Z",
		"updatedAt": "2026-12-04T12:00:00Z"
	}`
)

const (
	internalPath      = "/repositories/0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"
	distributionsPath = internalPath + "/distributions"
	bookwormPath      = distributionsPath + "/bookworm"
)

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
		{
			name: "signing key", body: `{"name":"internal","format":"deb","signingKeyId":"` + releasesKeyID.String() + `"}`,
			in: service.RepositoryInput{Name: "internal", Format: service.FormatDeb, SigningKeyID: &releasesKeyID},
		},
		// null is the same as absent: an unsigned repository.
		{
			name: "null signing key", body: `{"name":"internal","format":"deb","signingKeyId":null}`,
			in: service.RepositoryInput{Name: "internal", Format: service.FormatDeb},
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
		// A replace that leaves out the description sets the empty one, and one that leaves out the signing key
		// unlinks it.
		{name: "no description", body: `{}`, in: service.RepositoryReplacement{}},
		{
			name: "signing key", body: `{"signingKeyId":"` + releasesKeyID.String() + `"}`,
			in: service.RepositoryReplacement{SigningKeyID: &releasesKeyID},
		},
		{name: "null signing key", body: `{"signingKeyId":null}`, in: service.RepositoryReplacement{}},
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
		{
			name: "signing key", body: `{"signingKeyId":"` + releasesKeyID.String() + `"}`,
			patch: service.RepositoryPatch{SigningKeyID: new(&releasesKeyID)},
		},
		// null unlinks the signing key.
		{
			name: "null signing key", body: `{"signingKeyId":null}`,
			patch: service.RepositoryPatch{SigningKeyID: new((*uuid.UUID)(nil))},
		},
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

// TestHandler_InvalidSigningKeyID checks that a signingKeyId that isn't a UUID is rejected by every method that
// sets it, before the service is called. core/request answers a value that its Go type rejects without naming
// the member.
func TestHandler_InvalidSigningKeyID(t *testing.T) {
	t.Parallel()
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())
			target, body := internalPath, `{"signingKeyId":"releases"}`
			if method == http.MethodPost {
				target, body = "/repositories", `{"name":"internal","format":"deb","signingKeyId":"releases"}`
			}

			res := api.Send(method, target, body)

			assert.Equal(t, http.StatusBadRequest, res.Code)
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

func TestHandler_ListDistributions(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().ListDistributions(mock.Anything, apitest.Actor, internal.ID, 0, 50).
		Return(pagination.Page[service.Distribution]{Items: []service.Distribution{bookworm}}, nil)

	api.Get(distributionsPath).AssertCollection(`[`+bookwormJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
}

func TestHandler_ListDistributions_NextPage(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	page := pagination.Page[service.Distribution]{Items: []service.Distribution{bookworm}, HasMore: true}
	svc.EXPECT().ListDistributions(mock.Anything, apitest.Actor, internal.ID, 2, 1).Return(page, nil)

	api.Get(distributionsPath+"?offset=2&limit=1").
		AssertCollection(`[`+bookwormJSON+`]`, envelope.Pagination{Offset: 2, Limit: 1, NextOffset: new(3)})
}

func TestHandler_ListDistributions_Empty(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().ListDistributions(mock.Anything, apitest.Actor, internal.ID, 0, 50).
		Return(pagination.Page[service.Distribution]{}, nil)

	api.Get(distributionsPath).AssertCollection(`[]`, envelope.Pagination{Offset: 0, Limit: 50})
}

func TestHandler_CreateDistribution(t *testing.T) {
	t.Parallel()
	tests := []struct {
		body string
		want service.DistributionInput
	}{
		{body: `{"name":"bookworm"}`, want: service.DistributionInput{Name: "bookworm"}},
		{body: `{"name":"bookworm","maxVersions":0}`, want: service.DistributionInput{Name: "bookworm"}},
		{
			body: `{"name":"bookworm","maxVersions":2147483647}`,
			want: service.DistributionInput{Name: "bookworm", MaxVersions: 2147483647},
		},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().CreateDistribution(mock.Anything, apitest.Actor, internal.ID, tt.want).Return(bookworm, nil)

			api.Post(distributionsPath, tt.body).AssertCreated(bookwormPath, bookwormJSON)
		})
	}
}

func TestHandler_PatchDistribution(t *testing.T) {
	t.Parallel()
	tests := []struct {
		body string
		want service.DistributionPatch
	}{
		{body: `{}`, want: service.DistributionPatch{}},
		{body: `{"maxVersions":0}`, want: service.DistributionPatch{MaxVersions: new(0)}},
		{body: `{"maxVersions":5}`, want: service.DistributionPatch{MaxVersions: new(5)}},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().PatchDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm", tt.want).
				Return(bookworm, nil)

			api.Patch(bookwormPath, tt.body).AssertResource(bookwormJSON)
		})
	}
}

// TestHandler_InvalidMaxVersions checks that a create and a patch reject the same limits.
func TestHandler_InvalidMaxVersions(t *testing.T) {
	t.Parallel()
	tests := []struct{ value, detail string }{
		{value: "-1", detail: "must be no less than 0"},
		{value: "null", detail: "cannot be null"},
		{value: "2147483648", detail: "must be no greater than 2147483647"},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())
			want := envelope.ValidationError{Pointer: "#/maxVersions", Detail: tt.detail}

			api.Post(distributionsPath, `{"name":"bookworm","maxVersions":`+tt.value+`}`).AssertInvalidBody(want)
			api.Patch(bookwormPath, `{"maxVersions":`+tt.value+`}`).AssertInvalidBody(want)
		})
	}
}

// TestHandler_PatchDistribution_FixedName checks that the name, which is fixed at creation, can't be patched.
func TestHandler_PatchDistribution_FixedName(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Patch(bookwormPath, `{"name":"trixie"}`).AssertStatus(http.StatusBadRequest)
}

func TestHandler_CreateDistribution_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		body   string
		detail string
	}{
		{body: `{}`, detail: "cannot be blank"},
		{
			body:   `{"name":"Bookworm"}`,
			detail: "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'",
		},
		{body: `{"name":"` + strings.Repeat("a", 65) + `"}`, detail: "the length must be between 1 and 64"},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Post(distributionsPath, tt.body).
				AssertInvalidBody(envelope.ValidationError{Pointer: "#/name", Detail: tt.detail})
		})
	}
}

func TestHandler_GetDistribution(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().GetDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm").Return(bookworm, nil)

	api.Get(bookwormPath).AssertResource(bookwormJSON)
}

// TestHandler_GetDistribution_InvalidName checks that a name that no distribution can have reaches the service
// as sent, which then answers it like an unknown one.
func TestHandler_GetDistribution_InvalidName(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().GetDistribution(mock.Anything, apitest.Actor, internal.ID, "Not a name").
		Return(service.Distribution{}, fmt.Errorf("get distribution: %w", service.ErrDistributionNotFound))

	api.Get(distributionsPath + "/Not%20a%20name").AssertProblem(distributionNotFoundProblem)
}

func TestHandler_DeleteDistribution(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().DeleteDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm").Return(nil)

	api.Delete(bookwormPath).AssertNoContent()
}

// TestHandler_DeleteDistribution_InvalidName checks that a name that no distribution can have reaches the
// service as sent, which then answers it like an unknown one.
func TestHandler_DeleteDistribution_InvalidName(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().DeleteDistribution(mock.Anything, apitest.Actor, internal.ID, "Not a name").
		Return(fmt.Errorf("delete distribution: %w", service.ErrDistributionNotFound))

	api.Delete(distributionsPath + "/Not%20a%20name").AssertProblem(distributionNotFoundProblem)
}

func TestHandler_InvalidPagination(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"/repositories", distributionsPath} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Get(target + "?limit=0").
				AssertInvalidQuery(envelope.ValidationError{Parameter: "limit", Detail: "must be no less than 1"})
		})
	}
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
	tests := []struct{ method, target, body string }{
		{method: http.MethodGet, target: badRepository},
		{method: http.MethodPut, target: badRepository, body: `{}`},
		{method: http.MethodPatch, target: badRepository, body: `{}`},
		{method: http.MethodDelete, target: badRepository},
		{method: http.MethodGet, target: badRepository + "/distributions"},
		{method: http.MethodPost, target: badRepository + "/distributions", body: `{"name":"bookworm"}`},
		{method: http.MethodGet, target: badRepository + "/distributions/bookworm"},
		{method: http.MethodPatch, target: badRepository + "/distributions/bookworm", body: `{}`},
		{method: http.MethodDelete, target: badRepository + "/distributions/bookworm"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Send(tt.method, tt.target, tt.body).AssertProblem(repositoryNotFoundProblem)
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
		listDistributions = endpoint{
			method: http.MethodGet, target: distributionsPath,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().ListDistributions(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(pagination.Page[service.Distribution]{}, err)
			},
		}
		createDistribution = endpoint{
			method: http.MethodPost, target: distributionsPath, body: `{"name":"bookworm"}`,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().CreateDistribution(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.Distribution{}, err)
			},
		}
		getDistribution = endpoint{
			method: http.MethodGet, target: bookwormPath,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().GetDistribution(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.Distribution{}, err)
			},
		}
		patchDistribution = endpoint{
			method: http.MethodPatch, target: bookwormPath, body: `{"maxVersions":5}`,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().
					PatchDistribution(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.Distribution{}, err)
			},
		}
		deleteDistribution = endpoint{
			method: http.MethodDelete, target: bookwormPath,
			expect: func(svc *mocks.MockRepositoryService, err error) {
				svc.EXPECT().DeleteDistribution(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(err)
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
	distributionNameTakenErr := fmt.Errorf("create distribution: %w", service.ErrDistributionNameTaken)
	distributionNotFoundErr := fmt.Errorf("delete distribution: %w", service.ErrDistributionNotFound)
	keyNotFoundErr := fmt.Errorf("patch repository: %w", service.ErrSigningKeyNotFound)
	keyExpiredErr := fmt.Errorf("patch repository: %w", service.ErrSigningKeyExpired)
	keyID := uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")
	indexKeyExpiredErr := fmt.Errorf("create distribution: rebuild indexes: %w",
		&service.SigningKeyExpiredError{SigningKeyID: keyID})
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
		{name: "create signing key not found", endpoint: create, err: keyNotFoundErr, want: signingKeyNotFoundProblem},
		{name: "create signing key expired", endpoint: create, err: keyExpiredErr, want: signingKeyExpiredProblem},
		{name: "create denied", endpoint: create, err: deniedErr, want: forbiddenProblem},
		{name: "replace signing key not found", endpoint: replace, err: keyNotFoundErr, want: signingKeyNotFoundProblem},
		{name: "replace signing key expired", endpoint: replace, err: keyExpiredErr, want: signingKeyExpiredProblem},
		{name: "replace denied", endpoint: replace, err: deniedErr, want: forbiddenProblem},
		{name: "patch signing key not found", endpoint: patch, err: keyNotFoundErr, want: signingKeyNotFoundProblem},
		{name: "patch signing key expired", endpoint: patch, err: keyExpiredErr, want: signingKeyExpiredProblem},
		{name: "patch denied", endpoint: patch, err: deniedErr, want: forbiddenProblem},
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
		{
			name: "list distributions not found", endpoint: listDistributions,
			err: notFoundErr, want: repositoryNotFoundProblem,
		},
		{name: "list distributions denied", endpoint: listDistributions, err: deniedErr, want: forbiddenProblem},
		{name: "list distributions unexpected", endpoint: listDistributions, err: unexpectedErr, want: internalError},
		{
			name: "create distribution not found", endpoint: createDistribution,
			err: notFoundErr, want: repositoryNotFoundProblem,
		},
		{name: "create distribution denied", endpoint: createDistribution, err: deniedErr, want: forbiddenProblem},
		{
			name: "create distribution signing key expired", endpoint: createDistribution,
			err: indexKeyExpiredErr, want: indexKeyExpiredProblem(keyID),
		},
		{
			name: "patch index signing key expired", endpoint: patch,
			err: indexKeyExpiredErr, want: indexKeyExpiredProblem(keyID),
		},
		{
			name: "replace index signing key expired", endpoint: replace,
			err: indexKeyExpiredErr, want: indexKeyExpiredProblem(keyID),
		},
		{
			name: "create distribution name taken", endpoint: createDistribution,
			err: distributionNameTakenErr, want: distributionNameTakenProblem,
		},
		{
			name: "create distribution unexpected", endpoint: createDistribution,
			err: unexpectedErr, want: internalError,
		},
		{
			name: "get distribution repository not found", endpoint: getDistribution,
			err: notFoundErr, want: repositoryNotFoundProblem,
		},
		{name: "get distribution denied", endpoint: getDistribution, err: deniedErr, want: forbiddenProblem},
		{
			name: "get distribution not found", endpoint: getDistribution,
			err: distributionNotFoundErr, want: distributionNotFoundProblem,
		},
		{name: "get distribution unexpected", endpoint: getDistribution, err: unexpectedErr, want: internalError},
		{
			name: "patch distribution repository not found", endpoint: patchDistribution,
			err: notFoundErr, want: repositoryNotFoundProblem,
		},
		{name: "patch distribution denied", endpoint: patchDistribution, err: deniedErr, want: forbiddenProblem},
		{
			name: "patch distribution not found", endpoint: patchDistribution,
			err: distributionNotFoundErr, want: distributionNotFoundProblem,
		},
		{name: "patch distribution unexpected", endpoint: patchDistribution, err: unexpectedErr, want: internalError},
		{
			name: "delete distribution repository not found", endpoint: deleteDistribution,
			err: notFoundErr, want: repositoryNotFoundProblem,
		},
		{name: "delete distribution denied", endpoint: deleteDistribution, err: deniedErr, want: forbiddenProblem},
		{
			name: "delete distribution not found", endpoint: deleteDistribution,
			err: distributionNotFoundErr, want: distributionNotFoundProblem,
		},
		{
			name: "delete distribution unexpected", endpoint: deleteDistribution,
			err: unexpectedErr, want: internalError,
		},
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
