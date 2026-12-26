package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	"pkgsilo/core/envelope"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/package/service"
	"pkgsilo/feature/package/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

const mountPath = "/repositories/{repositoryID}/packages"

var (
	internalID = uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4")

	hello = service.Package{
		ID:            uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		Name:          authz.Visible("hello"),
		Version:       authz.Visible("1:2.10-3"),
		Architecture:  authz.Visible("amd64"),
		Filename:      authz.Visible("hello_2.10-3_amd64.deb"),
		Size:          authz.Visible(int64(1234)),
		SHA256:        authz.Visible(strings.Repeat("ab", 32)),
		Summary:       authz.Visible("Says hello"),
		Description:   authz.Visible("Says hello\nto the world."),
		Maintainer:    authz.Visible("Jane Doe <jane@example.com>"),
		Homepage:      authz.Visible("https://example.com/hello"),
		Distributions: authz.Visible([]string{"stable", "testing"}),
		Publications: authz.Visible([]service.Publication{
			{
				Distribution: "stable",
				CreatedBy:    new(uuid.MustParse("7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d")),
				CreatedAt:    new(time.Date(2026, time.December, 6, 11, 0, 0, 0, time.UTC)),
			},
			// Published before publishers were recorded.
			{Distribution: "testing"},
		}),
		CreatedBy:      authz.Visible(uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e")),
		CreatedAt:      authz.Visible(time.Date(2026, time.December, 6, 10, 0, 0, 0, time.UTC)),
		AllowedActions: authz.AllowedActions{"package:delete", "package:download"},
	}
	helloJSON = `{
		"id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
		"name": "hello",
		"version": "1:2.10-3",
		"architecture": "amd64",
		"filename": "hello_2.10-3_amd64.deb",
		"size": 1234,
		"sha256": "` + strings.Repeat("ab", 32) + `",
		"summary": "Says hello",
		"description": "Says hello\nto the world.",
		"maintainer": "Jane Doe <jane@example.com>",
		"homepage": "https://example.com/hello",
		"distributions": ["stable", "testing"],
		"publications": [
			{
				"distribution": "stable",
				"createdBy": "7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d",
				"createdAt": "2026-12-06T11:00:00Z"
			},
			{"distribution": "testing", "createdBy": null, "createdAt": null}
		],
		"createdBy": "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e",
		"createdAt": "2026-12-06T10:00:00Z",
		"allowedActions": ["package:delete", "package:download"]
	}`
)

const (
	packagesPath = "/repositories/0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4/packages"
	helloPath    = packagesPath + "/1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"
	helloFile    = helloPath + "/file"
	helloDeps    = helloPath + "/dependencies"
	stablePath   = helloPath + "/distributions/stable"
)

// newTestClient returns a client for a handler that is backed by a mock service and mounted on the application
// router, which checks every response against Docs.
func newTestClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockPackageService) {
	t.Helper()

	svc := mocks.NewMockPackageService(t)
	routes := apitest.Mount(mountPath, NewHandler(svc, logger).Routes())

	return apitest.NewClient(t, routes).WithDocs(mountPath, Docs()), svc
}

// uploadRequest returns a request that uploads the body "package" with the content type.
func uploadRequest(t *testing.T, contentType string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, packagesPath, strings.NewReader("package"))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	return req
}

// isBody matches a reader that holds want.
func isBody(want string) any {
	return mock.MatchedBy(func(r io.Reader) bool {
		got, err := io.ReadAll(r)
		return err == nil && string(got) == want
	})
}

func TestHandler_Upload(t *testing.T) {
	t.Parallel()
	for _, contentType := range []string{
		"application/octet-stream", "application/vnd.debian.binary-package", "application/x-rpm",
		"application/octet-stream; charset=binary",
	} {
		t.Run(contentType, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Upload(mock.Anything, apitest.Actor, internalID, isBody("package"), []string(nil)).
				Return(service.Upload{Package: hello, Created: true}, nil)

			api.Do(uploadRequest(t, contentType)).AssertCreated(helloPath, helloJSON)
		})
	}
}

// TestHandler_Upload_Distributions checks that the distributions to publish into reach the service as sent, in
// their order, even names that no distribution can have.
func TestHandler_Upload_Distributions(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Upload(mock.Anything, apitest.Actor, internalID, mock.Anything,
		[]string{"testing", "stable", "Not a name", ""}).
		Return(service.Upload{Package: hello, Created: true}, nil)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		packagesPath+"?distribution=testing&distribution=stable&distribution=Not%20a%20name&distribution=",
		strings.NewReader("package"))
	req.Header.Set("Content-Type", "application/octet-stream")

	api.Do(req).AssertCreated(helloPath, helloJSON)
}

// TestHandler_Upload_Existing checks that an upload of a package that the repository has with the same bytes
// answers 200 with it.
func TestHandler_Upload_Existing(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Upload(mock.Anything, apitest.Actor, internalID, mock.Anything, mock.Anything).
		Return(service.Upload{Package: hello}, nil)

	api.Do(uploadRequest(t, "application/octet-stream")).AssertResource(helloJSON)
}

// TestHandler_Upload_Unreadable checks that a new package that the caller may not read is answered with only
// its ID.
func TestHandler_Upload_Unreadable(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Upload(mock.Anything, apitest.Actor, internalID, mock.Anything, mock.Anything).
		Return(service.Upload{Package: service.Package{ID: hello.ID}, Created: true}, nil)

	api.Do(uploadRequest(t, "application/octet-stream")).
		AssertCreated(helloPath, `{"id":"1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"}`)
}

// TestHandler_Upload_UnsupportedMediaType checks that an upload without one of the media types of a package is
// answered without calling the service, with a detail that names them.
func TestHandler_Upload_UnsupportedMediaType(t *testing.T) {
	t.Parallel()
	// curl --data-binary sends application/x-www-form-urlencoded unless told otherwise.
	for _, contentType := range []string{"", "application/x-www-form-urlencoded", "application/json", "a/b/c"} {
		t.Run(contentType, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t, loggertest.Discard())

			res := api.Do(uploadRequest(t, contentType))

			res.AssertProblem(unsupportedMediaTypeProblem)
			assert.Contains(t, res.Body.String(),
				"application/octet-stream, application/vnd.debian.binary-package, application/x-rpm")
		})
	}
}

// keyID is the ID of the signing key that errKeyExpired names.
var keyID = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")

// errKeyExpired is the service's error for a change that the expired key with keyID can't sign, wrapped as the
// service wraps it.
var errKeyExpired = fmt.Errorf("publish package: rebuild indexes: %w", &service.SigningKeyExpiredError{
	SigningKeyID: keyID,
})

// errPublishTooOld is the service's error for a version that a distribution wouldn't keep, wrapped as the service
// wraps it.
var errPublishTooOld = fmt.Errorf("publish package: %w", errVersionTooOld)

var errVersionTooOld = &service.VersionTooOldError{
	Name: authz.Visible("hello"), Version: authz.Visible("1.9"), Distribution: "stable", MaxVersions: 3,
}

// TestVersionTooOldProblem checks that the problem names the package, the version, the distribution and its limit.
func TestVersionTooOldProblem(t *testing.T) {
	t.Parallel()

	assert.Equal(t, versionTooOldType.New(envelope.Occurrence{
		Detail: "The distribution stable keeps only the highest versions of each package, at most 3, and hello 1.9 " +
			"would not be among them, so nothing was changed. Publish a higher version, or raise the distribution's " +
			"maxVersions.",
		Extensions: map[string]any{"name": "hello", "version": "1.9", "distribution": "stable", "maxVersions": 3},
	}), versionTooOldProblem(errVersionTooOld))
}

// TestVersionTooOldProblem_Hidden checks that the problem leaves out a name or version that the actor may not read,
// in the members and in the detail.
func TestVersionTooOldProblem_Hidden(t *testing.T) {
	t.Parallel()
	name, version := authz.Visible("hello"), authz.Visible("1.9")
	tests := map[string]struct {
		name, version authz.Field[string]
		want          map[string]any
	}{
		"name":    {version: version, want: map[string]any{"version": "1.9"}},
		"version": {name: name, want: map[string]any{"name": "hello"}},
		"both":    {want: map[string]any{}},
	}
	for hidden, tt := range tests {
		t.Run(hidden, func(t *testing.T) {
			t.Parallel()
			tt.want["distribution"], tt.want["maxVersions"] = "stable", 3

			assert.Equal(t, versionTooOldType.New(envelope.Occurrence{
				Detail: "The distribution stable keeps only the highest versions of each package, at most 3, and this " +
					"version would not be among them, so nothing was changed. Publish a higher version, or raise the " +
					"distribution's maxVersions.",
				Extensions: tt.want,
			}), versionTooOldProblem(&service.VersionTooOldError{
				Name: tt.name, Version: tt.version, Distribution: "stable", MaxVersions: 3,
			}))
		})
	}
}

func TestHandler_Upload_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found":   {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"denied":                 {err: authz.ErrDenied, want: forbiddenProblem},
		"exists":                 {err: service.ErrPackageExists, want: packageExistsProblem},
		"too large":              {err: service.ErrPackageTooLarge, want: packageTooLargeProblem},
		"version too old":        {err: errPublishTooOld, want: versionTooOldProblem(errVersionTooOld)},
		"distribution not found": {err: service.ErrDistributionNotFound, want: distributionNotFoundProblem},
		"signing key expired":    {err: errKeyExpired, want: signingKeyExpiredProblem(keyID)},
		"invalid": {
			err:  &service.InvalidPackageError{Reason: "invalid deb package: not an ar archive"},
			want: invalidPackageProblem("invalid deb package: not an ar archive"),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Upload(mock.Anything, apitest.Actor, internalID, mock.Anything, mock.Anything).
				Return(service.Upload{}, tt.err)

			api.Do(uploadRequest(t, "application/octet-stream")).AssertProblem(tt.want)
		})
	}
}

// TestHandler_Upload_BrokenOff checks that an upload whose body breaks off is answered with 400, not as the
// unexpected error that the service fails with, and isn't logged.
func TestHandler_Upload_BrokenOff(t *testing.T) {
	t.Parallel()
	logger, buf := loggertest.NewJSON()
	api, svc := newTestClient(t, logger)
	svc.EXPECT().Upload(mock.Anything, apitest.Actor, internalID, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _, _ uuid.UUID, body io.Reader, _ []string) (service.Upload, error) {
			_, err := io.ReadAll(body)
			return service.Upload{}, fmt.Errorf("store package file: %w", err)
		})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, packagesPath,
		io.MultiReader(strings.NewReader("pack"), iotest.ErrReader(io.ErrUnexpectedEOF)))
	req.Header.Set("Content-Type", "application/octet-stream")

	api.Do(req).AssertProblem(bodyBrokenOffProblem)

	assert.Empty(t, loggertest.Entries(t, buf))
}

// TestHandler_Upload_InvalidRepositoryID checks that a repository ID that isn't a UUID is answered like an
// unknown one.
func TestHandler_Upload_InvalidRepositoryID(t *testing.T) {
	t.Parallel()
	api, _ := newTestClient(t, loggertest.Discard())
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/repositories/nope/packages",
		strings.NewReader("package"))
	req.Header.Set("Content-Type", "application/octet-stream")

	api.Do(req).AssertProblem(repositoryNotFoundProblem)
}

func TestHandler_List(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, internalID, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Package]{Items: []service.Package{hello}}, nil)

	api.Get(packagesPath).AssertCollection(`[`+helloJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
}

func TestHandler_List_NextPage(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	page := pagination.Page[service.Package]{Items: []service.Package{hello}, HasMore: true}
	svc.EXPECT().List(mock.Anything, apitest.Actor, internalID, service.ListFilter{}, 2, 1).Return(page, nil)

	api.Get(packagesPath+"?offset=2&limit=1").
		AssertCollection(`[`+helloJSON+`]`, envelope.Pagination{Offset: 2, Limit: 1, NextOffset: new(3)})
}

func TestHandler_List_Empty(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, internalID, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Package]{}, nil)

	api.Get(packagesPath).AssertCollection(`[]`, envelope.Pagination{Offset: 0, Limit: 50})
}

// TestHandler_List_Filters checks that the filters reach the service exactly as sent, even values that no
// package can have, which then match nothing.
func TestHandler_List_Filters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		filter service.ListFilter
	}{
		{query: "?name=hello", filter: service.ListFilter{Name: new("hello")}},
		{query: "?architecture=amd64", filter: service.ListFilter{Architecture: new("amd64")}},
		{
			query:  "?name=hello&architecture=amd64",
			filter: service.ListFilter{Name: new("hello"), Architecture: new("amd64")},
		},
		{query: "?name=Not%20a%20name", filter: service.ListFilter{Name: new("Not a name")}},
		{query: "?architecture=", filter: service.ListFilter{Architecture: new("")}},
		{query: "?distribution=stable", filter: service.ListFilter{Distribution: new("stable")}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().List(mock.Anything, apitest.Actor, internalID, tt.filter, 0, 50).
				Return(pagination.Page[service.Package]{Items: []service.Package{hello}}, nil)

			api.For(t).Get(packagesPath+tt.query).
				AssertCollection(`[`+helloJSON+`]`, envelope.Pagination{Offset: 0, Limit: 50})
		})
	}
}

func TestHandler_List_RepositoryNotFound(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().List(mock.Anything, apitest.Actor, internalID, service.ListFilter{}, 0, 50).
		Return(pagination.Page[service.Package]{}, service.ErrRepositoryNotFound)

	api.Get(packagesPath).AssertProblem(repositoryNotFoundProblem)
}

func TestHandler_List_InvalidPagination(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Get(packagesPath + "?limit=0").
		AssertInvalidQuery(envelope.ValidationError{Parameter: "limit", Detail: "must be no less than 1"})
}

func TestHandler_Delete(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, internalID, hello.ID).Return(nil)

	api.Delete(helloPath).AssertNoContent()
}

func TestHandler_Delete_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found": {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"package not found":    {err: service.ErrPackageNotFound, want: packageNotFoundProblem},
		"denied":               {err: authz.ErrDenied, want: forbiddenProblem},
		"signing key expired":  {err: errKeyExpired, want: signingKeyExpiredProblem(keyID)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Delete(mock.Anything, apitest.Actor, internalID, hello.ID).Return(tt.err)

			api.Delete(helloPath).AssertProblem(tt.want)
		})
	}
}

func TestHandler_Get(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, internalID, hello.ID).Return(hello, nil)

	api.Get(helloPath).AssertResource(helloJSON)
}

func TestHandler_Get_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found": {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"package not found":    {err: service.ErrPackageNotFound, want: packageNotFoundProblem},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Get(mock.Anything, apitest.Actor, internalID, hello.ID).Return(service.Package{}, tt.err)

			api.Get(helloPath).AssertProblem(tt.want)
		})
	}
}

func TestHandler_Dependencies(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Dependencies(mock.Anything, apitest.Actor, internalID, hello.ID).Return([]service.DependencyGroup{
		{Kind: "depends", Items: []string{"libc6 (>= 2.34)", "default-mta | mail-transport-agent"}},
		{Kind: "provides", Items: []string{"greeter"}},
	}, nil)

	api.Get(helloDeps).AssertResource(`{"dependencies": [
		{"kind": "depends", "items": ["libc6 (>= 2.34)", "default-mta | mail-transport-agent"]},
		{"kind": "provides", "items": ["greeter"]}
	]}`)
}

// TestHandler_Dependencies_None checks that a package without dependencies has an empty list.
func TestHandler_Dependencies_None(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Dependencies(mock.Anything, apitest.Actor, internalID, hello.ID).Return(nil, nil)

	api.Get(helloDeps).AssertResource(`{"dependencies": []}`)
}

func TestHandler_Dependencies_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found": {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"package not found":    {err: service.ErrPackageNotFound, want: packageNotFoundProblem},
		"denied":               {err: authz.ErrDenied, want: forbiddenProblem},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Dependencies(mock.Anything, apitest.Actor, internalID, hello.ID).Return(nil, tt.err)

			api.Get(helloDeps).AssertProblem(tt.want)
		})
	}
}

// TestHandler_InvalidIDs checks that IDs that aren't UUIDs are answered like unknown ones.
func TestHandler_InvalidIDs(t *testing.T) {
	t.Parallel()
	const otherPath = "/repositories/nope/packages/"
	tests := map[string]struct {
		method, path string
		want         envelope.Problem
	}{
		"list repository": {method: http.MethodGet, path: otherPath, want: repositoryNotFoundProblem},
		"get repository": {
			method: http.MethodGet, path: otherPath + hello.ID.String(), want: repositoryNotFoundProblem,
		},
		"get package": {method: http.MethodGet, path: packagesPath + "/nope", want: packageNotFoundProblem},
		"delete repository": {
			method: http.MethodDelete, path: otherPath + hello.ID.String(), want: repositoryNotFoundProblem,
		},
		"delete package": {method: http.MethodDelete, path: packagesPath + "/nope", want: packageNotFoundProblem},
		"dependencies repository": {
			method: http.MethodGet, path: otherPath + hello.ID.String() + "/dependencies",
			want: repositoryNotFoundProblem,
		},
		"dependencies package": {
			method: http.MethodGet, path: packagesPath + "/nope/dependencies", want: packageNotFoundProblem,
		},
		"download repository": {
			method: http.MethodGet, path: otherPath + hello.ID.String() + "/file", want: repositoryNotFoundProblem,
		},
		"download package": {method: http.MethodGet, path: packagesPath + "/nope/file", want: packageNotFoundProblem},
		"publish repository": {
			method: http.MethodPut, path: otherPath + hello.ID.String() + "/distributions/stable",
			want: repositoryNotFoundProblem,
		},
		"publish package": {
			method: http.MethodPut, path: packagesPath + "/nope/distributions/stable", want: packageNotFoundProblem,
		},
		"unpublish repository": {
			method: http.MethodDelete, path: otherPath + hello.ID.String() + "/distributions/stable",
			want: repositoryNotFoundProblem,
		},
		"unpublish package": {
			method: http.MethodDelete, path: packagesPath + "/nope/distributions/stable",
			want: packageNotFoundProblem,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, _ := newTestClient(t, loggertest.Discard())

			api.Do(httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)).AssertProblem(tt.want)
		})
	}
}

// TestHandler_ReadableMembers checks that the response has a member for every field that policies can hide.
func TestHandler_ReadableMembers(t *testing.T) {
	t.Parallel()

	apitest.AssertReadableMembers(t, reflect.TypeFor[PackageResponse](), service.Actions().ReadFields().Fields())
}

// TestHandler_AllowedActionsMember checks that the response lists the allowed actions, with the actions on
// packages as the enum of its schema.
func TestHandler_AllowedActionsMember(t *testing.T) {
	t.Parallel()

	apitest.AssertAllowedActionsMember(t, reflect.TypeFor[PackageResponse](), service.Actions().Allowable())
}

// nopCloser is a file in memory whose Close it records.
type nopCloser struct {
	*bytes.Reader

	closed bool
}

func (c *nopCloser) Close() error {
	c.closed = true
	return nil
}

func TestHandler_Download(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		format, filename, wantType, wantDisposition string
	}{
		"deb": {
			format: "deb", filename: "hello_2.10-3_amd64.deb", wantType: "application/vnd.debian.binary-package",
			wantDisposition: `attachment; filename=hello_2.10-3_amd64.deb`,
		},
		"rpm": {
			format: "rpm", filename: "hello-2.10-3.x86_64.rpm", wantType: "application/x-rpm",
			wantDisposition: `attachment; filename=hello-2.10-3.x86_64.rpm`,
		},
		// The parsers reject names with whitespace or slashes, but an rpm name may hold quotes.
		"quoted": {
			format: "rpm", filename: `say"hi-1-1.noarch.rpm`, wantType: "application/x-rpm",
			wantDisposition: `attachment; filename="say\"hi-1-1.noarch.rpm"`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			content := &nopCloser{Reader: bytes.NewReader([]byte("package"))}
			svc.EXPECT().Download(mock.Anything, apitest.Actor, internalID, hello.ID).Return(service.Download{
				Filename: tt.filename, Format: tt.format, Size: 7, CreatedAt: time.Date(2026, time.December, 6, 10,
					0, 0, 0, time.UTC),
				Content: content,
			}, nil)

			res := api.Get(helloFile)

			res.AssertStatus(http.StatusOK)
			assert.Equal(t, "package", res.Body.String())
			assert.Equal(t, tt.wantType, res.Header().Get("Content-Type"))
			assert.Equal(t, tt.wantDisposition, res.Header().Get("Content-Disposition"))
			assert.Equal(t, "7", res.Header().Get("Content-Length"))
			assert.True(t, content.closed)
		})
	}
}

func TestHandler_Download_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found": {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"package not found":    {err: service.ErrPackageNotFound, want: packageNotFoundProblem},
		"denied":               {err: authz.ErrDenied, want: forbiddenProblem},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Download(mock.Anything, apitest.Actor, internalID, hello.ID).
				Return(service.Download{}, tt.err)

			api.Get(helloFile).AssertProblem(tt.want)
		})
	}
}

func TestHandler_Publish(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Publish(mock.Anything, apitest.Actor, internalID, hello.ID, "stable").Return(nil)

	api.Put(stablePath, "").AssertNoContent()
}

// TestHandler_Publish_Body checks that a publish with a body is answered without calling the service, so that a
// client doesn't take input that would be ignored as accepted.
func TestHandler_Publish_Body(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Put(stablePath, `{"name":"stable"}`).AssertProblem(envelope.BadRequestProblem.New(envelope.Occurrence{
		Detail: "The request body must be empty.",
	}))
}

func TestHandler_Unpublish(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Unpublish(mock.Anything, apitest.Actor, internalID, hello.ID, "stable").Return(nil)

	api.Delete(stablePath).AssertNoContent()
}

func TestHandler_Publication_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found":   {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"package not found":      {err: service.ErrPackageNotFound, want: packageNotFoundProblem},
		"distribution not found": {err: service.ErrDistributionNotFound, want: distributionNotFoundProblem},
		"denied":                 {err: authz.ErrDenied, want: forbiddenProblem},
		"signing key expired":    {err: errKeyExpired, want: signingKeyExpiredProblem(keyID)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().Publish(mock.Anything, apitest.Actor, internalID, hello.ID, "stable").Return(tt.err)
			svc.EXPECT().Unpublish(mock.Anything, apitest.Actor, internalID, hello.ID, "stable").Return(tt.err)

			api.Put(stablePath, "").AssertProblem(tt.want)
			api.Delete(stablePath).AssertProblem(tt.want)
		})
	}
}

func TestHandler_Unpublish_NotPublished(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Unpublish(mock.Anything, apitest.Actor, internalID, hello.ID, "stable").
		Return(service.ErrPackageNotPublished)

	api.Delete(stablePath).AssertProblem(packageNotPublishedProblem)
}

// publicationsPath is the path of the changes to the publications of the repository's packages.
const publicationsPath = packagesPath + "/publications"

func TestHandler_UpdatePublications(t *testing.T) {
	t.Parallel()
	other := uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e")
	tests := map[string]struct {
		body string
		want service.PublicationChange
	}{
		"both": {
			body: `{"distribution":"stable","publish":["` + hello.ID.String() + `"],"unpublish":["` +
				other.String() + `"]}`,
			want: service.PublicationChange{
				Distribution: "stable", Publish: []uuid.UUID{hello.ID}, Unpublish: []uuid.UUID{other},
			},
		},
		"publish only": {
			body: `{"distribution":"stable","publish":["` + hello.ID.String() + `"]}`,
			want: service.PublicationChange{Distribution: "stable", Publish: []uuid.UUID{hello.ID}},
		},
		"unpublish only": {
			body: `{"distribution":"stable","publish":[],"unpublish":["` + other.String() + `"]}`,
			want: service.PublicationChange{
				Distribution: "stable", Publish: []uuid.UUID{}, Unpublish: []uuid.UUID{other},
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().UpdatePublications(mock.Anything, apitest.Actor, internalID, tt.want).Return(nil)

			api.Post(publicationsPath, tt.body).AssertNoContent()
		})
	}
}

// TestHandler_UpdatePublications_InvalidBody checks that a change without IDs, or with an ID in both lists, is
// answered without calling the service.
func TestHandler_UpdatePublications_InvalidBody(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t, loggertest.Discard())

	api.Post(publicationsPath, `{"distribution":"stable","publish":[]}`).AssertInvalidBody(
		envelope.ValidationError{Pointer: "#/publish", Detail: "must hold an ID, unless unpublish does"},
		envelope.ValidationError{Pointer: "#/unpublish", Detail: "must hold an ID, unless publish does"},
	)
	id := `"` + hello.ID.String() + `"`
	api.Post(publicationsPath, `{"distribution":"stable","publish":[`+id+`],"unpublish":[`+id+`]}`).
		AssertInvalidBody(envelope.ValidationError{
			Pointer: "#/unpublish", Detail: "must not hold an ID that publish holds too",
		})
}

// TestHandler_Publish_VersionTooOld checks the problem that only publishing answers with, not unpublishing.
func TestHandler_Publish_VersionTooOld(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t, loggertest.Discard())
	svc.EXPECT().Publish(mock.Anything, apitest.Actor, internalID, hello.ID, "stable").Return(errPublishTooOld)

	api.Put(stablePath, "").AssertProblem(versionTooOldProblem(errVersionTooOld))
}

func TestHandler_UpdatePublications_Errors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want envelope.Problem
	}{
		"repository not found":   {err: service.ErrRepositoryNotFound, want: repositoryNotFoundProblem},
		"package not found":      {err: service.ErrPackageNotFound, want: packageNotFoundProblem},
		"distribution not found": {err: service.ErrDistributionNotFound, want: distributionNotFoundProblem},
		"not published":          {err: service.ErrPackageNotPublished, want: packageNotPublishedProblem},
		"version too old":        {err: errPublishTooOld, want: versionTooOldProblem(errVersionTooOld)},
		"denied":                 {err: authz.ErrDenied, want: forbiddenProblem},
		"signing key expired":    {err: errKeyExpired, want: signingKeyExpiredProblem(keyID)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t, loggertest.Discard())
			svc.EXPECT().UpdatePublications(mock.Anything, apitest.Actor, internalID, mock.Anything).Return(tt.err)

			api.Post(publicationsPath, `{"distribution":"stable","publish":["`+hello.ID.String()+`"]}`).
				AssertProblem(tt.want)
		})
	}
}

func TestHandler_UnexpectedErrorIsLogged(t *testing.T) {
	t.Parallel()
	logger, buf := loggertest.NewJSON()
	api, svc := newTestClient(t, logger)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, internalID, hello.ID).
		Return(service.Package{}, errors.New("connection refused"))

	api.Get(helloPath).AssertInternalError()

	entries := loggertest.Entries(t, buf)
	require.Len(t, entries, 1)
	assert.Equal(t, "package request failed", entries[0]["msg"])
	assert.Equal(t, "connection refused", entries[0]["error"])
}

const overviewPath = "/packages/overview"

// newOverviewClient is newTestClient for the routes on the packages of all repositories.
func newOverviewClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockPackageService) {
	t.Helper()

	svc := mocks.NewMockPackageService(t)
	routes := apitest.Mount("/packages", NewHandler(svc, logger).OverviewRoutes())

	return apitest.NewClient(t, routes).WithDocs("/packages", OverviewDocs()), svc
}

// TestHandler_Overview checks the response with every member, and that hidden ones are absent while a visible 0
// stays.
func TestHandler_Overview(t *testing.T) {
	t.Parallel()
	api, svc := newOverviewClient(t, loggertest.Discard())
	otherID := uuid.MustParse("5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f")
	createdAt := time.Date(2026, time.December, 6, 10, 0, 0, 0, time.UTC)
	svc.EXPECT().Overview(mock.Anything, apitest.Actor).Return(service.Overview{
		Repositories: []service.RepositoryOverview{
			{RepositoryID: internalID, Packages: 2, Size: authz.Visible(int64(1234)), Unpublished: authz.Visible(0)},
			{RepositoryID: otherID, Packages: 1},
		},
		Uploads: []service.UploadDay{{Date: time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC), Packages: 3}},
		Latest: []service.LatestPackage{
			{
				ID: hello.ID, RepositoryID: internalID, Name: hello.Name, Version: hello.Version,
				Architecture: hello.Architecture, CreatedBy: hello.CreatedBy, CreatedAt: createdAt,
			},
			{ID: hello.ID, RepositoryID: otherID, CreatedAt: createdAt},
		},
	}, nil)

	api.Get(overviewPath).AssertResource(`{
		"repositories": [
			{"repositoryId": "0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4", "packages": 2, "size": 1234, "unpublished": 0},
			{"repositoryId": "5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f", "packages": 1}
		],
		"uploads": [{"date": "2026-01-02", "packages": 3}],
		"latest": [
			{
				"id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
				"repositoryId": "0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4",
				"name": "hello",
				"version": "1:2.10-3",
				"architecture": "amd64",
				"createdBy": "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e",
				"createdAt": "2026-12-06T10:00:00Z"
			},
			{
				"id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
				"repositoryId": "5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f",
				"createdAt": "2026-12-06T10:00:00Z"
			}
		]
	}`)
}

// TestHandler_Overview_Empty checks that an overview of nothing holds empty lists.
func TestHandler_Overview_Empty(t *testing.T) {
	t.Parallel()
	api, svc := newOverviewClient(t, loggertest.Discard())
	svc.EXPECT().Overview(mock.Anything, apitest.Actor).Return(service.Overview{}, nil)

	api.Get(overviewPath).AssertResource(`{"repositories": [], "uploads": [], "latest": []}`)
}

func TestHandler_Overview_UnexpectedError(t *testing.T) {
	t.Parallel()
	logger, buf := loggertest.NewJSON()
	api, svc := newOverviewClient(t, logger)
	svc.EXPECT().Overview(mock.Anything, apitest.Actor).Return(service.Overview{}, errors.New("connection refused"))

	api.Get(overviewPath).AssertInternalError()

	require.Len(t, loggertest.Entries(t, buf), 1)
}
