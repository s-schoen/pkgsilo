package tools

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/authz"
	"pkgsilo/core/mcpserver"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/package/service"
	"pkgsilo/feature/package/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/mcptest"
)

var (
	repositoryID = uuid.MustParse("3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c")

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
		CreatedBy:      authz.Visible(apitest.Actor),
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
		"createdBy": "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b",
		"createdAt": "2026-12-06T10:00:00Z",
		"allowedActions": ["package:delete", "package:download"]
	}`

	getArgs         = `{"repositoryId":"` + repositoryID.String() + `","id":"` + hello.ID.String() + `"}`
	publicationArgs = `{"repositoryId":"` + repositoryID.String() + `","id":"` + hello.ID.String() +
		`","distribution":"stable"}`
)

// newTestClient returns a client for the package tools, backed by a mock service.
func newTestClient(t *testing.T) (*mcptest.Client, *mocks.MockPackageService) {
	t.Helper()

	svc := mocks.NewMockPackageService(t)

	return mcptest.New(t, New(svc)), svc
}

// TestTools_ReadableMembers checks that every member of the output but the ID can be hidden and has an action
// for reading it.
func TestTools_ReadableMembers(t *testing.T) {
	t.Parallel()

	mcptest.AssertReadableMembers(t, reflect.TypeFor[PackageOutput](), service.Actions().ReadFields().Fields())
}

// TestTools_AllowedActions checks that the output lists the allowed actions, with the actions on packages as the
// enum in the output schema of every tool that returns a package.
func TestTools_AllowedActions(t *testing.T) {
	t.Parallel()
	mcptest.AssertAllowedActionsMember(t, reflect.TypeFor[PackageOutput](), service.Actions().Allowable())

	mcp, _ := newTestClient(t)

	enum := []any{
		"package:delete", "package:readDependencies", "package:download", "package:publish", "package:unpublish",
	}
	assert.Equal(t, enum, mcp.OutputSchema("package_get").Properties["allowedActions"].Items.Enum)
	assert.Equal(t, enum,
		mcp.OutputSchema("package_list").Properties["items"].Items.Properties["allowedActions"].Items.Enum)
}

func TestTools_Get(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(hello, nil)

	mcp.Call("package_get", getArgs).AssertOutput(helloJSON)
}

// TestTools_Get_Hidden checks that the fields that the actor may not read are absent.
func TestTools_Get_Hidden(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(service.Package{
		ID: hello.ID, Name: authz.Visible("hello"), AllowedActions: authz.AllowedActions{},
	}, nil)

	mcp.Call("package_get", getArgs).AssertOutput(`{"id":"` + hello.ID.String() + `","name":"hello",` +
		`"allowedActions":[]}`)
}

func TestTools_ListDependencies(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Dependencies(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return([]service.DependencyGroup{
		{Kind: "depends", Items: []string{"libc6 (>= 2.34)", "default-mta | mail-transport-agent"}},
		{Kind: "provides", Items: []string{"greeter"}},
	}, nil)

	mcp.Call("package_list_dependencies", getArgs).AssertOutput(`{"dependencies": [
		{"kind": "depends", "items": ["libc6 (>= 2.34)", "default-mta | mail-transport-agent"]},
		{"kind": "provides", "items": ["greeter"]}
	]}`)
}

// TestTools_ListDependencies_None checks that a package without dependencies has an empty list.
func TestTools_ListDependencies_None(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Dependencies(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(nil, nil)

	mcp.Call("package_list_dependencies", getArgs).AssertOutput(`{"dependencies": []}`)
}

func TestTools_List(t *testing.T) {
	t.Parallel()
	bye := service.Package{ID: uuid.MustParse("2c3d4e5f-6a7b-4c8d-9e0f-1a2b3c4d5e6f"), Name: authz.Visible("bye")}
	byeJSON := `{"id":"2c3d4e5f-6a7b-4c8d-9e0f-1a2b3c4d5e6f","name":"bye"}`
	repositoryIDArgs := `"repositoryId":"` + repositoryID.String() + `"`
	tests := []struct {
		name          string
		args          string
		offset, limit int
		page          pagination.Page[service.Package]
		want          string
	}{
		{
			name: "defaults", args: `{` + repositoryIDArgs + `}`, offset: 0, limit: 50,
			page: pagination.Page[service.Package]{Items: []service.Package{bye, hello}},
			want: `{"items":[` + byeJSON + `,` + helloJSON + `]}`,
		},
		{
			name: "more follow", args: `{` + repositoryIDArgs + `,"limit":1}`, offset: 0, limit: 1,
			page: pagination.Page[service.Package]{Items: []service.Package{bye}, HasMore: true},
			want: `{"items":[` + byeJSON + `],"nextOffset":1}`,
		},
		{
			name: "last page", args: `{` + repositoryIDArgs + `,"offset":1,"limit":1}`, offset: 1, limit: 1,
			page: pagination.Page[service.Package]{Items: []service.Package{hello}},
			want: `{"items":[` + helloJSON + `]}`,
		},
		{
			name: "empty", args: `{` + repositoryIDArgs + `,"offset":5}`, offset: 5, limit: 50,
			want: `{"items":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().List(mock.Anything, apitest.Actor, repositoryID, service.ListFilter{}, tt.offset, tt.limit).
				Return(tt.page, nil)

			mcp.Call("package_list", tt.args).AssertOutput(tt.want)
		})
	}
}

func TestTools_List_Filters(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	filter := service.ListFilter{Name: new("hello"), Architecture: new("amd64"), Distribution: new("stable")}
	svc.EXPECT().List(mock.Anything, apitest.Actor, repositoryID, filter, 0, 50).
		Return(pagination.Page[service.Package]{Items: []service.Package{hello}}, nil)

	mcp.Call("package_list", `{"repositoryId":"`+repositoryID.String()+`","name":"hello","architecture":"amd64",`+
		`"distribution":"stable"}`).
		AssertOutput(`{"items":[` + helloJSON + `]}`)
}

// TestTools_Overview checks the output with every member, and that hidden ones are absent while a visible 0 stays.
func TestTools_Overview(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	otherID := uuid.MustParse("5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f")
	createdAt := time.Date(2026, time.December, 6, 10, 0, 0, 0, time.UTC)
	svc.EXPECT().Overview(mock.Anything, apitest.Actor).Return(service.Overview{
		Repositories: []service.RepositoryOverview{
			{RepositoryID: repositoryID, Packages: 2, Size: authz.Visible(int64(1234)), Unpublished: authz.Visible(0)},
			{RepositoryID: otherID, Packages: 1},
		},
		Uploads: []service.UploadDay{{Date: time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC), Packages: 3}},
		Latest: []service.LatestPackage{
			{
				ID: hello.ID, RepositoryID: repositoryID, Name: hello.Name, Version: hello.Version,
				Architecture: hello.Architecture, CreatedBy: hello.CreatedBy, CreatedAt: createdAt,
			},
			{ID: other, RepositoryID: otherID, CreatedAt: createdAt},
		},
	}, nil)

	mcp.Call("package_overview", `{}`).AssertOutput(`{
		"repositories": [
			{"repositoryId": "3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c", "packages": 2, "size": 1234, "unpublished": 0},
			{"repositoryId": "5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f", "packages": 1}
		],
		"uploads": [{"date": "2026-01-02", "packages": 3}],
		"latest": [
			{
				"id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
				"repositoryId": "3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c",
				"name": "hello",
				"version": "1:2.10-3",
				"architecture": "amd64",
				"createdBy": "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b",
				"createdAt": "2026-12-06T10:00:00Z"
			},
			{
				"id": "4d5e6f7a-8b9c-4d0e-9f1a-2b3c4d5e6f7a",
				"repositoryId": "5c4d3e2f-1a0b-4c9d-8e7f-6a5b4c3d2e1f",
				"createdAt": "2026-12-06T10:00:00Z"
			}
		]
	}`)
}

// TestTools_Overview_Empty checks that an overview of nothing holds empty lists.
func TestTools_Overview_Empty(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Overview(mock.Anything, apitest.Actor).Return(service.Overview{}, nil)

	mcp.Call("package_overview", `{}`).AssertOutput(`{"repositories":[],"uploads":[],"latest":[]}`)
}

func TestTools_Overview_UnexpectedError(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Overview(mock.Anything, apitest.Actor).Return(service.Overview{}, errors.New("connection refused"))

	mcp.Call("package_overview", `{}`).AssertInternalError()
}

// TestTools_Overview_Limit checks that the description of latest names the service's limit.
func TestTools_Overview_Limit(t *testing.T) {
	t.Parallel()

	mcptest.AssertDescriptionContains(t, reflect.TypeFor[PackageOverviewOutput](), "latest",
		strconv.Itoa(service.MaxLatestPackages))
}

func TestTools_Delete(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Delete(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(nil)

	mcp.Call("package_delete", getArgs).AssertOutput(`{}`)
}

func TestTools_Publish(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Publish(mock.Anything, apitest.Actor, repositoryID, hello.ID, "stable").Return(nil)

	mcp.Call("package_publish", publicationArgs).AssertOutput(`{}`)
}

func TestTools_Unpublish(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Unpublish(mock.Anything, apitest.Actor, repositoryID, hello.ID, "stable").Return(nil)

	mcp.Call("package_unpublish", publicationArgs).AssertOutput(`{}`)
}

// updateArgs are the arguments of package_update_publications that publish hello into stable and unpublish
// other from it.
var updateArgs = `{"repositoryId":"` + repositoryID.String() + `","distribution":"stable","publish":["` +
	hello.ID.String() + `"],"unpublish":["` + other.String() + `"]}`

// other is the ID of a package besides hello.
var other = uuid.MustParse("4d5e6f7a-8b9c-4d0e-9f1a-2b3c4d5e6f7a")

func TestTools_UpdatePublications(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args string
		want service.PublicationChange
	}{
		"both": {
			args: updateArgs,
			want: service.PublicationChange{
				Distribution: "stable", Publish: []uuid.UUID{hello.ID}, Unpublish: []uuid.UUID{other},
			},
		},
		"unpublish only": {
			args: `{"repositoryId":"` + repositoryID.String() + `","distribution":"stable","unpublish":["` +
				other.String() + `"]}`,
			want: service.PublicationChange{Distribution: "stable", Unpublish: []uuid.UUID{other}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().UpdatePublications(mock.Anything, apitest.Actor, repositoryID, tt.want).Return(nil)

			mcp.Call("package_update_publications", tt.args).AssertOutput(`{}`)
		})
	}
}

func TestTools_UpdatePublications_InvalidArguments(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	mcp, _ := newTestClient(t)
	prefix := `{"repositoryId":"` + repositoryID.String() + `","distribution":"stable"`

	mcp.Call("package_update_publications", prefix+`}`).
		AssertToolError(mcpserver.InvalidArgumentsError(validation.Errors{
			"publish":   errors.New("must hold an ID, unless unpublish does"),
			"unpublish": errors.New("must hold an ID, unless publish does"),
		}))
	id := `"` + hello.ID.String() + `"`
	mcp.Call("package_update_publications", prefix+`,"publish":[`+id+`],"unpublish":[`+id+`]}`).
		AssertToolError(mcpserver.InvalidArgumentsError(validation.Errors{
			"unpublish": errors.New("must not hold an ID that publish holds too"),
		}))
}

func TestTools_InvalidArguments(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	mcp.Call("package_list", `{"repositoryId":"`+repositoryID.String()+`","limit":101}`).
		AssertToolError(mcpserver.InvalidArgumentsError(
			validation.Errors{"limit": errors.New("must be no greater than 100")}))
}

func TestTools_Hints(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	assert.Equal(t, map[string]string{
		"package_list":              "read-only",
		"package_get":               "read-only",
		"package_list_dependencies": "read-only",
		"package_overview":          "read-only",
		"package_delete":            "destructive, idempotent",
		// A distribution's limit of versions may delete other packages.
		"package_publish":   "destructive, idempotent",
		"package_unpublish": "destructive, idempotent",
		// Taking packages out of a distribution takes them away from its clients, and a repeated call fails for
		// a package that is no longer published.
		"package_update_publications": "destructive",
	}, mcp.Hints())
}

// TestTools_ServiceErrors checks that each tool answers the errors of the service with its tool errors, and
// leaves unexpected errors to mcpserver.
func TestTools_ServiceErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err    error
		assert func(r *mcptest.Result)
	}{
		"repository not found": {
			err:    fmt.Errorf("get package: %w", service.ErrRepositoryNotFound),
			assert: func(r *mcptest.Result) { r.AssertToolError(errRepositoryNotFound) },
		},
		"package not found": {
			err:    fmt.Errorf("get package: %w", service.ErrPackageNotFound),
			assert: func(r *mcptest.Result) { r.AssertToolError(errPackageNotFound) },
		},
		"unexpected": {
			err:    errors.New("connection refused"),
			assert: func(r *mcptest.Result) { r.AssertInternalError() },
		},
		"signing key expired": {
			err: fmt.Errorf("publish package: rebuild indexes: %w",
				&service.SigningKeyExpiredError{SigningKeyID: keyID}),
			assert: func(r *mcptest.Result) { r.AssertToolError(signingKeyExpiredError(keyID)) },
		},
	}
	calls := map[string]struct {
		args   string
		expect func(svc *mocks.MockPackageService, err error)
	}{
		"package_get": {args: getArgs, expect: func(svc *mocks.MockPackageService, err error) {
			svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(service.Package{}, err)
		}},
		"package_list_dependencies": {args: getArgs, expect: func(svc *mocks.MockPackageService, err error) {
			svc.EXPECT().Dependencies(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(nil, err)
		}},
		"package_delete": {args: getArgs, expect: func(svc *mocks.MockPackageService, err error) {
			svc.EXPECT().Delete(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(err)
		}},
		"package_publish": {args: publicationArgs, expect: func(svc *mocks.MockPackageService, err error) {
			svc.EXPECT().Publish(mock.Anything, apitest.Actor, repositoryID, hello.ID, "stable").Return(err)
		}},
		"package_unpublish": {args: publicationArgs, expect: func(svc *mocks.MockPackageService, err error) {
			svc.EXPECT().Unpublish(mock.Anything, apitest.Actor, repositoryID, hello.ID, "stable").Return(err)
		}},
		"package_update_publications": {args: updateArgs, expect: func(svc *mocks.MockPackageService, err error) {
			svc.EXPECT().UpdatePublications(mock.Anything, apitest.Actor, repositoryID, mock.Anything).Return(err)
		}},
		"package_list": {
			args: `{"repositoryId":"` + repositoryID.String() + `"}`,
			expect: func(svc *mocks.MockPackageService, err error) {
				svc.EXPECT().List(mock.Anything, apitest.Actor, repositoryID, service.ListFilter{}, 0, 50).
					Return(pagination.Page[service.Package]{}, err)
			},
		},
	}
	for tool, call := range calls {
		for name, tt := range tests {
			if tool == "package_list" && (name == "package not found" || name == "signing key expired") {
				continue
			}
			if (tool == "package_get" || tool == "package_list_dependencies") && name == "signing key expired" {
				continue
			}
			t.Run(tool+" "+name, func(t *testing.T) {
				t.Parallel()
				mcp, svc := newTestClient(t)
				call.expect(svc, tt.err)

				tt.assert(mcp.Call(tool, call.args))
			})
		}
	}
	// The errors that only some of the tools answer with.
	toolErrors := map[string]struct {
		err  error
		want *mcpserver.ToolError
	}{
		"package_publish distribution not found": {
			err: fmt.Errorf("publish package: %w", service.ErrDistributionNotFound), want: errDistributionNotFound,
		},
		"package_unpublish distribution not found": {
			err: fmt.Errorf("unpublish package: %w", service.ErrDistributionNotFound), want: errDistributionNotFound,
		},
		"package_publish version too old": {
			err: fmt.Errorf("publish package: %w", errVersionTooOld), want: versionTooOldError(errVersionTooOld),
		},
		"package_update_publications version too old": {
			err: fmt.Errorf("update publications: %w", errVersionTooOld), want: versionTooOldError(errVersionTooOld),
		},
		"package_unpublish not published": {
			err: fmt.Errorf("unpublish package: %w", service.ErrPackageNotPublished), want: errPackageNotPublished,
		},
		"package_list_dependencies forbidden": {
			err: fmt.Errorf("get package dependencies: %w", authz.ErrDenied), want: mcpserver.ErrForbidden,
		},
		"package_delete forbidden": {
			err: fmt.Errorf("delete package: %w", authz.ErrDenied), want: mcpserver.ErrForbidden,
		},
		"package_publish forbidden": {
			err: fmt.Errorf("publish package: %w", authz.ErrDenied), want: mcpserver.ErrForbidden,
		},
		"package_unpublish forbidden": {
			err: fmt.Errorf("unpublish package: %w", authz.ErrDenied), want: mcpserver.ErrForbidden,
		},
		"package_update_publications distribution not found": {
			err: fmt.Errorf("update publications: %w", service.ErrDistributionNotFound), want: errDistributionNotFound,
		},
		"package_update_publications not published": {
			err: fmt.Errorf("update publications: %w", service.ErrPackageNotPublished), want: errPackageNotPublished,
		},
		"package_update_publications forbidden": {
			err: fmt.Errorf("update publications: %w", authz.ErrDenied), want: mcpserver.ErrForbidden,
		},
	}
	for name, tt := range toolErrors {
		tool := strings.Fields(name)[0]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			calls[tool].expect(svc, tt.err)

			mcp.Call(tool, calls[tool].args).AssertToolError(tt.want)
		})
	}
}

// errVersionTooOld is the service's error for a version that a distribution wouldn't keep.
var errVersionTooOld = &service.VersionTooOldError{
	Name: authz.Visible("hello"), Version: authz.Visible("1.9"), Distribution: "stable", MaxVersions: 3,
}

// TestVersionTooOldError checks that the error names the package only if the actor may read its name and version.
func TestVersionTooOldError(t *testing.T) {
	t.Parallel()
	hidden := *errVersionTooOld
	hidden.Version = authz.Field[string]{}

	assert.Contains(t, versionTooOldError(errVersionTooOld).Error(), "hello 1.9 would not be among them")
	assert.Contains(t, versionTooOldError(&hidden).Error(), "this version would not be among them")
	assert.NotContains(t, versionTooOldError(&hidden).Error(), "hello")
}

// keyID is the ID of an expired signing key that the service names.
var keyID = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")
