package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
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
	"pkgsilo/feature/signingkey/service"
	"pkgsilo/feature/signingkey/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

var (
	releases = service.SigningKey{
		ID:          uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"),
		Name:        authz.Visible("releases"),
		Description: authz.Visible("Signs\nreleases"),
		Fingerprint: authz.Visible("0123456789ABCDEF0123456789ABCDEF01234567"),
		Algorithm:   authz.Visible("rsa4096"),
		UserIDs:     authz.Visible([]string{"Example Releases <releases@example.org>"}),
		ExpiresAt:   authz.Visible(new(time.Date(2027, time.December, 7, 12, 0, 0, 0, time.UTC))),
		Origin:      authz.Visible(service.OriginGenerated),
		PublicKey:   authz.Visible("-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nxsBN\n-----END PGP PUBLIC KEY BLOCK-----\n"),
		CreatedBy:   authz.Visible(audit.SystemActor()),
		UpdatedBy:   authz.Visible(uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")),
		CreatedAt:   authz.Visible(time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)),
		UpdatedAt:   authz.Visible(time.Date(2026, time.December, 7, 11, 30, 0, 123456000, time.UTC)),
		AllowedActions: authz.AllowedActions{
			"signingkey:delete", "signingkey:update:name", "signingkey:export", "signingkey:use",
		},
	}
	releasesJSON = `{
		"id": "0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4",
		"name": "releases",
		"description": "Signs\nreleases",
		"fingerprint": "0123456789ABCDEF0123456789ABCDEF01234567",
		"algorithm": "rsa4096",
		"userIds": ["Example Releases <releases@example.org>"],
		"expiresAt": "2027-12-07T12:00:00Z",
		"origin": "generated",
		"publicKey": "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nxsBN\n-----END PGP PUBLIC KEY BLOCK-----\n",
		"createdBy": "00000000-0000-0000-0000-000000000000",
		"updatedBy": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"createdAt": "2026-12-07T10:00:00Z",
		"updatedAt": "2026-12-07T11:30:00.123456Z",
		"allowedActions": ["signingkey:delete", "signingkey:update:name", "signingkey:export", "signingkey:use"]
	}`

	// expiresAt is a time in the future, as the rules of a request need it.
	expiresAt     = time.Now().Add(365 * 24 * time.Hour).UTC().Truncate(time.Second)
	releasesInput = service.GenerateInput{
		Name:        "releases",
		Description: new("Signs\nreleases"),
		UserID:      service.UserIDInput{Name: "Example Releases", Email: new("releases@example.org")},
		ExpiresAt:   &expiresAt,
	}
	releasesBody = `{"name":"releases","description":"Signs\nreleases","userName":"Example Releases",` +
		`"userEmail":"releases@example.org","expiresAt":"` + expiresAt.Format(time.RFC3339) + `"}`
)

const releasesPath = "/signing-keys/0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"

// newTestClient returns a client for a handler that is backed by a mock service and mounted on the application
// router, which checks every response against Docs.
func newTestClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockSigningKeyService) {
	t.Helper()

	svc := mocks.NewMockSigningKeyService(t)
	routes := apitest.Mount("/signing-keys", NewHandler(svc, logger).Routes())

	return apitest.NewClient(t, routes).WithDocs("/signing-keys", Docs()), svc
}

func TestHandler_List(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.SigningKey]{Items: []service.SigningKey{releases}}, nil)

	api.Get("/signing-keys").AssertCollection(`[`+releasesJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
}

func TestHandler_List_NextPage(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	page := pagination.Page[service.SigningKey]{Items: []service.SigningKey{releases}, HasMore: true}
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 2, 1).Return(page, nil)

	api.Get("/signing-keys?offset=2&limit=1").
		AssertCollection(`[`+releasesJSON+`]`, envelope.Pagination{Offset: 2, Limit: 1, NextOffset: new(3)})
}

// TestHandler_List_Name checks that the name reaches the service exactly as sent, even one that no key can have,
// which then matches nothing.
func TestHandler_List_Name(t *testing.T) {
	t.Parallel()
	for target, wantName := range map[string]string{
		"/signing-keys?name=releases": "releases", "/signing-keys?name=Not%20a%20name": "Not a name",
	} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{Name: &wantName}, 0, 50).
				Return(pagination.Page[service.SigningKey]{}, nil)

			api.For(t).Get(target).AssertCollection(`[]`, envelope.Pagination{Offset: 0, Limit: 50})
		})
	}
}

func TestHandler_InvalidPagination(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Get("/signing-keys?limit=0").
		AssertInvalidQuery(envelope.ValidationError{Parameter: "limit", Detail: "must be no less than 1"})
}

func TestHandler_Generate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		in   service.GenerateInput
	}{
		{name: "all", body: releasesBody, in: releasesInput},
		{
			name: "only required", body: `{"name":"releases","userName":"Example Releases"}`,
			in: service.GenerateInput{Name: "releases", UserID: service.UserIDInput{Name: "Example Releases"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Generate(mock.Anything, apitest.Actor, tt.in).Return(releases, nil)

			api.Post("/signing-keys", tt.body).AssertCreated(releasesPath, releasesJSON)
		})
	}
}

// TestHandler_Generate_Unreadable checks that a new key that the caller may not read is answered with only its ID
// and Location, without allowed actions.
func TestHandler_Generate_Unreadable(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Generate(mock.Anything, apitest.Actor, releasesInput).Return(service.SigningKey{ID: releases.ID}, nil)

	api.Post("/signing-keys", releasesBody).
		AssertCreated(releasesPath, `{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4"}`)
}

func TestHandler_Generate_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []envelope.ValidationError
	}{
		{
			name: "empty", body: `{}`,
			want: []envelope.ValidationError{
				{Pointer: "#/name", Detail: "cannot be blank"},
				{Pointer: "#/userName", Detail: "cannot be blank"},
			},
		},
		{
			name: "invalid name", body: `{"name":"Releases","userName":"Releases"}`,
			want: []envelope.ValidationError{{
				Pointer: "#/name",
				Detail:  "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'",
			}},
		},
		{
			name: "user name with brackets", body: `{"name":"releases","userName":"Releases <a@example.org>"}`,
			want: []envelope.ValidationError{{Pointer: "#/userName", Detail: "must not contain '<', '>', '(' or ')'"}},
		},
		{
			name: "user name too long", body: `{"name":"releases","userName":"` + strings.Repeat("a", 129) + `"}`,
			want: []envelope.ValidationError{{Pointer: "#/userName", Detail: "the length must be between 1 and 128"}},
		},
		{
			name: "invalid email", body: `{"name":"releases","userName":"Releases","userEmail":"releases"}`,
			want: []envelope.ValidationError{{Pointer: "#/userEmail", Detail: "must be a valid email address"}},
		},
		{
			name: "empty email", body: `{"name":"releases","userName":"Releases","userEmail":""}`,
			want: []envelope.ValidationError{{Pointer: "#/userEmail", Detail: "cannot be blank"}},
		},
		{
			name: "expiry in the past",
			body: `{"name":"releases","userName":"Releases","expiresAt":"2020-01-01T00:00:00Z"}`,
			want: []envelope.ValidationError{{Pointer: "#/expiresAt", Detail: "must be in the future"}},
		},
		{
			name: "control character", body: `{"name":"releases","userName":"Releases","description":"a\u0000b"}`,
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

			api.Post("/signing-keys", tt.body).AssertInvalidBody(tt.want...)
		})
	}
}

// privateKey is an armored private key as a client sends it. The handler passes it on as it is; the service parses
// it.
const privateKey = "-----BEGIN PGP PRIVATE KEY BLOCK-----\n\nxcLY\n-----END PGP PRIVATE KEY BLOCK-----\n"

func TestHandler_Import(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		in   service.ImportInput
	}{
		{
			name: "all",
			body: `{"name":"releases","description":"Signs\nreleases","privateKey":"` +
				strings.ReplaceAll(privateKey, "\n", `\n`) + `","passphrase":"correct horse"}`,
			in: service.ImportInput{
				Name: "releases", Description: new("Signs\nreleases"), PrivateKey: []byte(privateKey),
				Passphrase: []byte("correct horse"),
			},
		},
		{
			name: "only required",
			body: `{"name":"releases","privateKey":"` + strings.ReplaceAll(privateKey, "\n", `\n`) + `"}`,
			in:   service.ImportInput{Name: "releases", PrivateKey: []byte(privateKey)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			imported := releases
			imported.Origin = authz.Visible(service.OriginImported)
			svc.EXPECT().Import(mock.Anything, apitest.Actor, tt.in).Return(imported, nil)

			api.Post("/signing-keys/import", tt.body).
				AssertCreated(releasesPath, strings.Replace(releasesJSON, `"generated"`, `"imported"`, 1))
		})
	}
}

func TestHandler_Import_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []envelope.ValidationError
	}{
		{
			name: "empty", body: `{}`,
			want: []envelope.ValidationError{
				{Pointer: "#/name", Detail: "cannot be blank"},
				{Pointer: "#/privateKey", Detail: "cannot be blank"},
			},
		},
		{
			name: "invalid name", body: `{"name":"Releases","privateKey":"key"}`,
			want: []envelope.ValidationError{{
				Pointer: "#/name",
				Detail:  "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'",
			}},
		},
		{
			name: "control character", body: `{"name":"releases","privateKey":"key","description":"a\u0000b"}`,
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

			api.Post("/signing-keys/import", tt.body).AssertInvalidBody(tt.want...)
		})
	}
}

// TestHandler_Import_UnknownMember checks that a member of a generation isn't taken by an import.
func TestHandler_Import_UnknownMember(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	res := api.Post("/signing-keys/import", `{"name":"releases","privateKey":"key","userName":"Releases"}`)

	assert.Equal(t, http.StatusBadRequest, res.Code)
}

func TestHandler_Get(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, releases.ID).Return(releases, nil)

	api.Get(releasesPath).AssertResource(releasesJSON)
}

// TestHandler_Get_NeverExpires checks that a key without an expiry has a null one.
func TestHandler_Get_NeverExpires(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, releases.ID).Return(service.SigningKey{
		ID: releases.ID, ExpiresAt: authz.Visible[*time.Time](nil), AllowedActions: authz.AllowedActions{},
	}, nil)

	api.Get(releasesPath).AssertResource(
		`{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4","expiresAt":null,"allowedActions":[]}`)
}

// TestHandler_Get_HiddenFields checks that a hidden field is absent from the response, and that a key that the
// caller may do nothing to has an empty list of allowed actions.
func TestHandler_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, releases.ID).Return(service.SigningKey{
		ID: releases.ID, Fingerprint: releases.Fingerprint, AllowedActions: authz.AllowedActions{},
	}, nil)

	api.Get(releasesPath).AssertResource(`{"id":"0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4",` +
		`"fingerprint":"0123456789ABCDEF0123456789ABCDEF01234567","allowedActions":[]}`)
}

// TestHandler_ReadableMembers checks that every member of the response but the ID can be hidden and has an
// action for reading it.
func TestHandler_ReadableMembers(t *testing.T) {
	t.Parallel()

	apitest.AssertReadableMembers(t, reflect.TypeFor[SigningKeyResponse](), service.Actions().ReadFields().Fields())
}

// TestHandler_AllowedActionsMember checks that the response lists the allowed actions, with the actions on signing
// keys as the enum of its schema.
func TestHandler_AllowedActionsMember(t *testing.T) {
	t.Parallel()

	apitest.AssertAllowedActionsMember(t, reflect.TypeFor[SigningKeyResponse](), service.Actions().Allowable())
}

func TestHandler_Replace(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		in   service.SigningKeyReplacement
	}{
		{
			name: "all", body: `{"name":"nightly","description":"Signs\nnightlies"}`,
			in: service.SigningKeyReplacement{Name: "nightly", Description: "Signs\nnightlies"},
		},
		// A replace that leaves out the description sets the empty one, and the expiry never.
		{name: "no description", body: `{"name":"nightly"}`, in: service.SigningKeyReplacement{Name: "nightly"}},
		{
			name: "expiry", body: `{"name":"nightly","expiresAt":"` + expiresAt.Format(time.RFC3339) + `"}`,
			in: service.SigningKeyReplacement{Name: "nightly", ExpiresAt: &expiresAt},
		},
		// The service decides whether a past expiry is the current one, which it keeps.
		{
			name: "past expiry", body: `{"name":"nightly","expiresAt":"2020-01-01T00:00:00Z"}`,
			in: service.SigningKeyReplacement{
				Name: "nightly", ExpiresAt: new(time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)),
			},
		},
		{name: "never", body: `{"name":"nightly","expiresAt":null}`, in: service.SigningKeyReplacement{Name: "nightly"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Replace(mock.Anything, apitest.Actor, releases.ID, tt.in).Return(releases, nil)

			api.Put(releasesPath, tt.body).AssertResource(releasesJSON)
		})
	}
}

func TestHandler_Replace_InvalidBody(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Put(releasesPath, `{"description":"a\u0000b"}`).AssertInvalidBody(
		envelope.ValidationError{
			Pointer: "#/description", Detail: "must not contain control characters other than tabs and line breaks",
		},
		envelope.ValidationError{Pointer: "#/name", Detail: "cannot be blank"},
	)
}

// TestHandler_FixedMembers checks that the members that come from the key can't be changed: a replace or patch
// that sends them is rejected, rather than silently ignored.
func TestHandler_FixedMembers(t *testing.T) {
	t.Parallel()
	for _, member := range []string{`"userName":"Other"`, `"fingerprint":"0123"`, `"algorithm":"ed25519"`} {
		for _, method := range []string{http.MethodPut, http.MethodPatch} {
			t.Run(method+" "+member, func(t *testing.T) {
				t.Parallel()
				// The mock fails the test if the service is called.
				api, _ := newTestClient(t, loggertest.Discard())

				res := api.Send(method, releasesPath, `{"name":"releases",`+member+`}`)

				assert.Equal(t, http.StatusBadRequest, res.Code)
			})
		}
	}
}

func TestHandler_Patch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		body  string
		patch service.SigningKeyPatch
	}{
		{name: "name", body: `{"name":"nightly"}`, patch: service.SigningKeyPatch{Name: new("nightly")}},
		{name: "empty description", body: `{"description":""}`, patch: service.SigningKeyPatch{Description: new("")}},
		{name: "none", body: `{}`, patch: service.SigningKeyPatch{}},
		{
			name: "expiry", body: `{"expiresAt":"` + expiresAt.Format(time.RFC3339) + `"}`,
			patch: service.SigningKeyPatch{ExpiresAt: new(&expiresAt)},
		},
		// null makes the key never expire, unlike a member left out.
		{name: "never", body: `{"expiresAt":null}`, patch: service.SigningKeyPatch{ExpiresAt: new((*time.Time)(nil))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, releases.ID, tt.patch).Return(releases, nil)

			api.Patch(releasesPath, tt.body).AssertResource(releasesJSON)
		})
	}
}

// TestHandler_Patch_InvalidBody checks that a member may be left out of a patch, but not set to null or to an
// invalid value.
func TestHandler_Patch_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		body string
		want envelope.ValidationError
	}{
		{body: `{"name":null}`, want: envelope.ValidationError{Pointer: "#/name", Detail: "cannot be null"}},
		{body: `{"name":""}`, want: envelope.ValidationError{Pointer: "#/name", Detail: "cannot be blank"}},
		{body: `{"description":null}`, want: envelope.ValidationError{Pointer: "#/description", Detail: "cannot be null"}},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Patch(releasesPath, tt.body).AssertInvalidBody(tt.want)
		})
	}
}

func TestHandler_Delete(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, releases.ID).Return(nil)

	api.Delete(releasesPath).AssertNoContent()
}

func TestHandler_Export(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	const armored = "-----BEGIN PGP PRIVATE KEY BLOCK-----\n\nxcLYBGk\n-----END PGP PRIVATE KEY BLOCK-----\n"
	svc.EXPECT().Export(mock.Anything, apitest.Actor, releases.ID).Return([]byte(armored), nil)

	resp := api.Post(releasesPath+"/export", "")

	resp.AssertResource(`{"privateKey":"-----BEGIN PGP PRIVATE KEY BLOCK-----\n\nxcLYBGk\n` +
		`-----END PGP PRIVATE KEY BLOCK-----\n"}`)
	assert.Equal(t, "no-store", resp.Header().Get("Cache-Control"), "the private key must not end up in a cache")
}

// TestHandler_Export_Body checks that an export with a body is refused, so that a client doesn't mistake input
// that would be ignored, such as a passphrase, for input that was accepted.
func TestHandler_Export_Body(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Post(releasesPath+"/export", `{"passphrase":"secret"}`).AssertProblem(
		envelope.BadRequestProblem.New(envelope.Occurrence{Detail: "The request body must be empty."}))
}

// TestHandler_SettableMembersHaveActions checks that every member that a request body sets has an action in the
// service, and that every such action has a member. A member without one would be written without being
// authorized. userName and userEmail make the key's user ID together, the field userIds.
func TestHandler_SettableMembersHaveActions(t *testing.T) {
	t.Parallel()
	fields := map[string]string{"userName": "userIds", "userEmail": "userIds"}
	creatable := service.Actions().CreateFields().Fields()
	updatable := service.Actions().UpdateFields().Fields()
	tests := []struct {
		name    string
		body    reflect.Type
		actions []string
	}{
		{name: "generate", body: reflect.TypeFor[GenerateSigningKeyRequest](), actions: creatable},
		// The key and its passphrase aren't fields: only name and description are.
		{
			name: "import", body: reflect.TypeFor[ImportSigningKeyRequest](),
			actions: []string{"name", "description", "privateKey", "passphrase"},
		},
		{name: "replace", body: reflect.TypeFor[ReplaceSigningKeyRequest](), actions: updatable},
		{name: "patch", body: reflect.TypeFor[PatchSigningKeyRequest](), actions: updatable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var members []string
			for field := range tt.body.Fields() {
				name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				if mapped, ok := fields[name]; ok {
					name = mapped
				}
				if !slices.Contains(members, name) {
					members = append(members, name)
				}
			}

			assert.ElementsMatch(t, members, tt.actions)
		})
	}
}

func TestHandler_InvalidID(t *testing.T) {
	t.Parallel()
	const bad = "/signing-keys/not-a-uuid"
	tests := []struct{ method, target, body string }{
		{method: http.MethodGet},
		{method: http.MethodPut, body: `{"name":"releases"}`},
		{method: http.MethodPatch, body: `{}`},
		{method: http.MethodDelete},
		{method: http.MethodPost, target: "/export"},
	}
	for _, tt := range tests {
		t.Run(tt.method+tt.target, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			api.Send(tt.method, bad+tt.target, tt.body).AssertProblem(signingKeyNotFoundProblem)
		})
	}
}

func TestHandler_ServiceErrors(t *testing.T) {
	t.Parallel()
	type endpoint struct {
		method, target, body string
		expect               func(svc *mocks.MockSigningKeyService, err error)
	}
	var (
		list = endpoint{
			method: http.MethodGet, target: "/signing-keys",
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().List(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(pagination.Page[service.SigningKey]{}, err)
			},
		}
		generate = endpoint{
			method: http.MethodPost, target: "/signing-keys", body: releasesBody,
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Generate(mock.Anything, mock.Anything, mock.Anything).Return(service.SigningKey{}, err)
			},
		}
		importKey = endpoint{
			method: http.MethodPost, target: "/signing-keys/import", body: `{"name":"releases","privateKey":"key"}`,
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Import(mock.Anything, mock.Anything, mock.Anything).Return(service.SigningKey{}, err)
			},
		}
		get = endpoint{
			method: http.MethodGet, target: releasesPath,
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Get(mock.Anything, mock.Anything, mock.Anything).Return(service.SigningKey{}, err)
			},
		}
		replace = endpoint{
			method: http.MethodPut, target: releasesPath, body: `{"name":"nightly"}`,
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Replace(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.SigningKey{}, err)
			},
		}
		patch = endpoint{
			method: http.MethodPatch, target: releasesPath, body: `{"name":"nightly"}`,
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Patch(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(service.SigningKey{}, err)
			},
		}
		export = endpoint{
			method: http.MethodPost, target: releasesPath + "/export",
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Export(mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
			},
		}
		del = endpoint{
			method: http.MethodDelete, target: releasesPath,
			expect: func(svc *mocks.MockSigningKeyService, err error) {
				svc.EXPECT().Delete(mock.Anything, mock.Anything, mock.Anything).Return(err)
			},
		}
	)

	internalError := envelope.InternalServerErrorProblem.New(envelope.Occurrence{})
	// Wrapped like the service wraps its errors.
	notFoundErr := fmt.Errorf("get signing key: %w", service.ErrSigningKeyNotFound)
	nameTakenErr := fmt.Errorf("generate signing key: %w", service.ErrSigningKeyNameTaken)
	createDeniedErr := fmt.Errorf("generate signing key: %w", &authz.FieldsDeniedError{Fields: []string{"userIds"}})
	updateDeniedErr := fmt.Errorf("patch signing key: %w", &authz.FieldsDeniedError{Fields: []string{"name"}})
	deniedErr := fmt.Errorf("delete signing key: %w", authz.ErrDenied)
	userIDErr := fmt.Errorf("generate signing key: %w: invalid user ID: the name is empty", service.ErrInvalidUserID)
	expiryErr := fmt.Errorf("generate signing key: %w: the expiry isn't in the future", service.ErrInvalidExpiry)
	unchangeableErr := fmt.Errorf("patch signing key: change expiry: %w: key can't certify",
		service.ErrExpiryUnchangeable)
	existsErr := fmt.Errorf("import signing key: %w", service.ErrSigningKeyExists)
	invalidKeyErr := fmt.Errorf("import signing key: %w",
		&service.InvalidSigningKeyError{Reason: "invalid OpenPGP key: revoked key: the key is revoked"})
	importDeniedErr := fmt.Errorf("import signing key: %w", &authz.FieldsDeniedError{Fields: []string{"name"}})
	inUseErr := fmt.Errorf("delete signing key: %w", service.ErrSigningKeyInUse)
	unexpectedErr := errors.New("connection refused")

	tests := []struct {
		name     string
		endpoint endpoint
		err      error
		want     envelope.Problem
	}{
		{name: "list unexpected", endpoint: list, err: unexpectedErr, want: internalError},
		{name: "generate name taken", endpoint: generate, err: nameTakenErr, want: signingKeyNameTakenProblem},
		{
			name: "generate fields denied", endpoint: generate,
			err: createDeniedErr, want: request.FieldsDeniedProblem("userName"),
		},
		{name: "generate invalid user ID", endpoint: generate, err: userIDErr, want: invalidUserIDProblem},
		{name: "generate invalid expiry", endpoint: generate, err: expiryErr, want: invalidExpiryProblem},
		{name: "generate unexpected", endpoint: generate, err: unexpectedErr, want: internalError},
		{name: "generate exists", endpoint: generate, err: existsErr, want: signingKeyExistsProblem},
		{name: "import name taken", endpoint: importKey, err: nameTakenErr, want: signingKeyNameTakenProblem},
		{name: "import exists", endpoint: importKey, err: existsErr, want: signingKeyExistsProblem},
		{
			name: "import invalid key", endpoint: importKey, err: invalidKeyErr,
			want: invalidSigningKeyProblem("invalid OpenPGP key: revoked key: the key is revoked"),
		},
		{
			name: "import fields denied", endpoint: importKey,
			err: importDeniedErr, want: request.FieldsDeniedProblem("name"),
		},
		{name: "import unexpected", endpoint: importKey, err: unexpectedErr, want: internalError},
		{name: "get not found", endpoint: get, err: notFoundErr, want: signingKeyNotFoundProblem},
		{name: "get unexpected", endpoint: get, err: unexpectedErr, want: internalError},
		{name: "replace not found", endpoint: replace, err: notFoundErr, want: signingKeyNotFoundProblem},
		{name: "replace name taken", endpoint: replace, err: nameTakenErr, want: signingKeyNameTakenProblem},
		{
			name: "replace fields denied", endpoint: replace,
			err: updateDeniedErr, want: request.FieldsDeniedProblem("name"),
		},
		{name: "replace invalid expiry", endpoint: replace, err: expiryErr, want: invalidExpiryProblem},
		{name: "replace expiry unchangeable", endpoint: replace, err: unchangeableErr, want: expiryUnchangeableProblem},
		{name: "replace unexpected", endpoint: replace, err: unexpectedErr, want: internalError},
		{name: "patch not found", endpoint: patch, err: notFoundErr, want: signingKeyNotFoundProblem},
		{name: "patch name taken", endpoint: patch, err: nameTakenErr, want: signingKeyNameTakenProblem},
		{name: "patch fields denied", endpoint: patch, err: updateDeniedErr, want: request.FieldsDeniedProblem("name")},
		{name: "patch invalid expiry", endpoint: patch, err: expiryErr, want: invalidExpiryProblem},
		{name: "patch expiry unchangeable", endpoint: patch, err: unchangeableErr, want: expiryUnchangeableProblem},
		{name: "patch unexpected", endpoint: patch, err: unexpectedErr, want: internalError},
		{name: "delete not found", endpoint: del, err: notFoundErr, want: signingKeyNotFoundProblem},
		{name: "delete denied", endpoint: del, err: deniedErr, want: forbiddenProblem},
		{name: "delete in use", endpoint: del, err: inUseErr, want: signingKeyInUseProblem},
		{name: "delete unexpected", endpoint: del, err: unexpectedErr, want: internalError},
		{name: "export not found", endpoint: export, err: notFoundErr, want: signingKeyNotFoundProblem},
		{name: "export denied", endpoint: export, err: deniedErr, want: forbiddenProblem},
		{name: "export unexpected", endpoint: export, err: unexpectedErr, want: internalError},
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
	svc.EXPECT().Get(mock.Anything, apitest.Actor, releases.ID).
		Return(service.SigningKey{}, errors.New("connection refused"))

	api.Get(releasesPath).AssertInternalError()

	entries := loggertest.Entries(t, buf)
	require.Len(t, entries, 1)
	assert.Equal(t, "signing key request failed", entries[0]["msg"])
	assert.Equal(t, "connection refused", entries[0]["error"])
}
