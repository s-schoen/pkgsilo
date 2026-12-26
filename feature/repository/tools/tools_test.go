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

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/mcpserver"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/repository/service"
	"pkgsilo/feature/repository/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/mcptest"
)

var (
	// releasesKeyID is the ID of the signing key that signs internal.
	releasesKeyID = uuid.MustParse("1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f")

	internal = service.Repository{
		ID:             uuid.MustParse("3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c"),
		Name:           authz.Visible("internal"),
		Format:         authz.Visible(service.FormatDeb),
		Description:    authz.Visible("Team packages\n\n* nightly"),
		SigningKeyID:   authz.Visible(&releasesKeyID),
		CreatedBy:      authz.Visible(audit.SystemActor()),
		UpdatedBy:      authz.Visible(apitest.Actor),
		CreatedAt:      authz.Visible(time.Date(2026, time.December, 3, 10, 0, 0, 0, time.UTC)),
		UpdatedAt:      authz.Visible(time.Date(2026, time.December, 3, 11, 30, 0, 123456000, time.UTC)),
		AllowedActions: authz.AllowedActions{"repository:delete", "repository:update:description"},
	}
	internalJSON = `{
		"id": "3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c",
		"name": "internal",
		"format": "deb",
		"description": "Team packages\n\n* nightly",
		"signingKeyId": "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
		"createdBy": "00000000-0000-0000-0000-000000000000",
		"updatedBy": "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b",
		"createdAt": "2026-12-03T10:00:00Z",
		"updatedAt": "2026-12-03T11:30:00.123456Z",
		"allowedActions": ["repository:delete", "repository:update:description"]
	}`
	// public is an rpm repository that the actor may read only the name and format of, and do nothing to.
	public = service.Repository{
		ID:             uuid.MustParse("9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d"),
		Name:           authz.Visible("public"),
		Format:         authz.Visible(service.FormatRPM),
		AllowedActions: authz.AllowedActions{},
	}
	publicJSON = `{"id":"9a8b7c6d-5e4f-4a3b-9c2d-1e0f9a8b7c6d","name":"public","format":"rpm","allowedActions":[]}`

	bookworm = service.Distribution{
		Name:        "bookworm",
		MaxVersions: 5,
		CreatedBy:   apitest.Actor,
		UpdatedBy:   audit.SystemActor(),
		CreatedAt:   time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC),
	}
	bookwormInput = service.DistributionInput{Name: "bookworm"}
	bookwormJSON  = `{
		"name": "bookworm",
		"maxVersions": 5,
		"createdBy": "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b",
		"updatedBy": "00000000-0000-0000-0000-000000000000",
		"createdAt": "2026-12-03T12:00:00Z",
		"updatedAt": "2026-12-04T12:00:00Z"
	}`
	trixie = service.Distribution{
		Name:      "trixie",
		CreatedBy: audit.SystemActor(),
		UpdatedBy: audit.SystemActor(),
		CreatedAt: time.Date(2026, time.December, 3, 13, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, time.December, 3, 13, 0, 0, 0, time.UTC),
	}
	trixieJSON = `{
		"name": "trixie",
		"maxVersions": 0,
		"createdBy": "00000000-0000-0000-0000-000000000000",
		"updatedBy": "00000000-0000-0000-0000-000000000000",
		"createdAt": "2026-12-03T13:00:00Z",
		"updatedAt": "2026-12-03T13:00:00Z"
	}`

	repositoryIDArgs = `"repositoryId":"` + internal.ID.String() + `"`
	distributionArgs = `{` + repositoryIDArgs + `,"name":"bookworm"}`
	// limitArgs sets the limit of versions of bookworm.
	limitArgs = `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":5}`
)

// newTestClient returns a client for the repository tools, backed by a mock service.
func newTestClient(t *testing.T) (*mcptest.Client, *mocks.MockRepositoryService) {
	t.Helper()

	svc := mocks.NewMockRepositoryService(t)

	return mcptest.New(t, New(svc)), svc
}

// TestTools_ReadableMembers checks that every member of the output but the ID can be hidden and has an
// action for reading it.
func TestTools_ReadableMembers(t *testing.T) {
	t.Parallel()

	mcptest.AssertReadableMembers(t, reflect.TypeFor[RepositoryOutput](), service.Actions().ReadFields().Fields())
}

// TestTools_AllowedActions checks that the output lists the allowed actions, with the actions on repositories
// as the enum in the output schema of every tool that returns a repository, and the formats as the enum of
// its format.
func TestTools_AllowedActions(t *testing.T) {
	t.Parallel()
	mcptest.AssertAllowedActionsMember(t, reflect.TypeFor[RepositoryOutput](), service.Actions().Allowable())

	mcp, _ := newTestClient(t)
	for _, name := range []string{"repository_create", "repository_get", "repository_list", "repository_update"} {
		schema := mcp.OutputSchema(name)
		if name == "repository_list" {
			schema = schema.Properties["items"].Items
		}

		assert.Equal(t, []any{
			"repository:delete", "repository:update:description", "repository:update:signingKeyId",
			"repository:readDistributions", "repository:createDistribution", "repository:updateDistribution",
			"repository:deleteDistribution", "repository:pull",
		}, schema.Properties["allowedActions"].Items.Enum, name)
		assert.Equal(t, []any{"deb", "rpm"}, schema.Properties["format"].Enum, name)
	}
}

// TestTools_SettableMembers checks that every member that repository_create and repository_update set has an
// action for setting it, so that neither the name nor the format can be updated.
func TestTools_SettableMembers(t *testing.T) {
	t.Parallel()

	mcptest.AssertSettableMembers(t, reflect.TypeFor[CreateInput](), service.Actions().CreateFields().Fields())
	mcptest.AssertSettableMembers(t, reflect.TypeFor[UpdateInput](), service.Actions().UpdateFields().Fields())
}

// TestTools_List checks that repository_list pages through the repositories, with a nextOffset while more
// follow, each masked like repository_get.
func TestTools_List(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		args          string
		offset, limit int
		page          pagination.Page[service.Repository]
		want          string
	}{
		{
			name: "defaults", args: "", offset: 0, limit: 50,
			page: pagination.Page[service.Repository]{Items: []service.Repository{internal, public}},
			want: `{"items":[` + internalJSON + `,` + publicJSON + `]}`,
		},
		{
			name: "more follow", args: `{"limit":1}`, offset: 0, limit: 1,
			page: pagination.Page[service.Repository]{Items: []service.Repository{internal}, HasMore: true},
			want: `{"items":[` + internalJSON + `],"nextOffset":1}`,
		},
		{
			name: "last page", args: `{"offset":1,"limit":1}`, offset: 1, limit: 1,
			page: pagination.Page[service.Repository]{Items: []service.Repository{public}},
			want: `{"items":[` + publicJSON + `]}`,
		},
		{
			name: "empty", args: `{"offset":5}`, offset: 5, limit: 50,
			want: `{"items":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, tt.offset, tt.limit).
				Return(tt.page, nil)

			mcp.Call("repository_list", tt.args).AssertOutput(tt.want)
		})
	}
}

// TestTools_List_Name checks that repository_list passes the name to the service.
func TestTools_List_Name(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{Name: new("public")}, 0, 50).
		Return(pagination.Page[service.Repository]{Items: []service.Repository{public}}, nil)

	mcp.Call("repository_list", `{"name":"public"}`).AssertOutput(`{"items":[` + publicJSON + `]}`)
}

func TestTools_Get(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, public.ID).Return(public, nil)

	mcp.Call("repository_get", `{"id":"`+public.ID.String()+`"}`).AssertOutput(publicJSON)
}

func TestTools_Create(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		args       string
		in         service.RepositoryInput
		repository service.Repository
		want       string
	}{
		{
			name: "readable", args: `{"name":"internal","format":"deb","description":"Team packages\n\n* nightly"}`,
			in: service.RepositoryInput{
				Name: "internal", Format: service.FormatDeb, Description: new("Team packages\n\n* nightly"),
			},
			repository: internal, want: internalJSON,
		},
		{
			name: "without description", args: `{"name":"public","format":"rpm"}`,
			in:         service.RepositoryInput{Name: "public", Format: service.FormatRPM},
			repository: public, want: publicJSON,
		},
		{
			name: "signing key", args: `{"name":"internal","format":"deb","signingKeyId":"` + releasesKeyID.String() + `"}`,
			in:         service.RepositoryInput{Name: "internal", Format: service.FormatDeb, SigningKeyID: &releasesKeyID},
			repository: internal, want: internalJSON,
		},
		{
			name: "unreadable", args: `{"name":"internal","format":"deb"}`,
			in:         service.RepositoryInput{Name: "internal", Format: service.FormatDeb},
			repository: service.Repository{ID: internal.ID},
			want:       `{"id":"3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Create(mock.Anything, apitest.Actor, tt.in).Return(tt.repository, nil)

			mcp.Call("repository_create", tt.args).AssertOutput(tt.want)
		})
	}
}

func TestTools_Update(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  string
		patch service.RepositoryPatch
	}{
		{
			name:  "description",
			args:  `{"id":"` + internal.ID.String() + `","description":"Line one\r\nLine two"}`,
			patch: service.RepositoryPatch{Description: new("Line one\r\nLine two")},
		},
		{
			name:  "empty description",
			args:  `{"id":"` + internal.ID.String() + `","description":""}`,
			patch: service.RepositoryPatch{Description: new("")},
		},
		{
			name:  "nothing",
			args:  `{"id":"` + internal.ID.String() + `"}`,
			patch: service.RepositoryPatch{},
		},
		{
			name:  "signing key",
			args:  `{"id":"` + internal.ID.String() + `","signingKeyId":"` + releasesKeyID.String() + `"}`,
			patch: service.RepositoryPatch{SigningKeyID: new(&releasesKeyID)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, internal.ID, tt.patch).Return(internal, nil)

			mcp.Call("repository_update", tt.args).AssertOutput(internalJSON)
		})
	}
}

// TestTools_ListDistributions checks that repository_list_distributions pages through the distributions of the
// repository, with a nextOffset while more follow.
func TestTools_ListDistributions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		args          string
		offset, limit int
		page          pagination.Page[service.Distribution]
		want          string
	}{
		{
			name: "defaults", args: `{` + repositoryIDArgs + `}`, offset: 0, limit: 50,
			page: pagination.Page[service.Distribution]{Items: []service.Distribution{bookworm, trixie}},
			want: `{"items":[` + bookwormJSON + `,` + trixieJSON + `]}`,
		},
		{
			name: "more follow", args: `{` + repositoryIDArgs + `,"limit":1}`, offset: 0, limit: 1,
			page: pagination.Page[service.Distribution]{Items: []service.Distribution{bookworm}, HasMore: true},
			want: `{"items":[` + bookwormJSON + `],"nextOffset":1}`,
		},
		{
			name: "last page", args: `{` + repositoryIDArgs + `,"offset":1,"limit":1}`, offset: 1, limit: 1,
			page: pagination.Page[service.Distribution]{Items: []service.Distribution{trixie}},
			want: `{"items":[` + trixieJSON + `]}`,
		},
		{
			name: "empty", args: `{` + repositoryIDArgs + `}`, offset: 0, limit: 50,
			want: `{"items":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().ListDistributions(mock.Anything, apitest.Actor, internal.ID, tt.offset, tt.limit).
				Return(tt.page, nil)

			mcp.Call("repository_list_distributions", tt.args).AssertOutput(tt.want)
		})
	}
}

func TestTools_CreateDistribution(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().CreateDistribution(mock.Anything, apitest.Actor, internal.ID, bookwormInput).
		Return(bookworm, nil)

	mcp.Call("repository_create_distribution", distributionArgs).AssertOutput(bookwormJSON)
}

func TestTools_CreateDistribution_MaxVersions(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().CreateDistribution(mock.Anything, apitest.Actor, internal.ID,
		service.DistributionInput{Name: "bookworm", MaxVersions: 5}).Return(bookworm, nil)

	mcp.Call("repository_create_distribution", limitArgs).AssertOutput(bookwormJSON)
}

// TestTools_UpdateDistribution checks that repository_update_distribution changes only the members that it sets,
// so that 0, which turns the limit off, differs from a limit left out.
func TestTools_UpdateDistribution(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  string
		patch service.DistributionPatch
	}{
		{name: "limit", args: limitArgs, patch: service.DistributionPatch{MaxVersions: new(5)}},
		{
			name: "no limit", args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":0}`,
			patch: service.DistributionPatch{MaxVersions: new(0)},
		},
		{name: "nothing", args: distributionArgs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().PatchDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm", tt.patch).
				Return(bookworm, nil)

			mcp.Call("repository_update_distribution", tt.args).AssertOutput(bookwormJSON)
		})
	}
}

func TestTools_DeleteDistribution(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().DeleteDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm").Return(nil)

	mcp.Call("repository_delete_distribution", distributionArgs).AssertOutput(`{}`)
}

// TestTools_DeleteDistribution_AnyName checks that repository_delete_distribution looks up a name that no
// distribution can have, which the service then reports like an unknown one.
func TestTools_DeleteDistribution_AnyName(t *testing.T) {
	t.Parallel()
	mcp, svc := newTestClient(t)
	svc.EXPECT().DeleteDistribution(mock.Anything, apitest.Actor, internal.ID, "Not a name").
		Return(fmt.Errorf("delete distribution: %w", service.ErrDistributionNotFound))

	mcp.Call("repository_delete_distribution", `{`+repositoryIDArgs+`,"name":"Not a name"}`).
		AssertToolError(errDistributionNotFound)
}

// TestTools_InvalidArguments checks that the tools validate their arguments: those that create and update with
// the rules of the service, the update tools only the members that they set, and the list tools their page.
func TestTools_InvalidArguments(t *testing.T) {
	t.Parallel()
	controlCharacters := errors.New("must not contain control characters other than tabs and line breaks")
	tests := []struct {
		name string
		tool string
		args string
		want validation.Errors
	}{
		{
			name: "create name",
			tool: "repository_create",
			args: `{"name":"Internal","format":"deb"}`,
			want: validation.Errors{"name": errors.New(
				"must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'")},
		},
		{
			name: "create blank",
			tool: "repository_create",
			args: `{"name":"","format":""}`,
			want: validation.Errors{"name": errors.New("cannot be blank"), "format": errors.New("cannot be blank")},
		},
		{
			name: "unknown format",
			tool: "repository_create",
			args: `{"name":"internal","format":"apk"}`,
			want: validation.Errors{"format": errors.New("must be one of deb and rpm")},
		},
		{
			name: "create description",
			tool: "repository_create",
			args: `{"name":"internal","format":"rpm","description":"a\u0000b"}`,
			want: validation.Errors{"description": controlCharacters},
		},
		{
			name: "update",
			tool: "repository_update",
			args: `{"id":"` + internal.ID.String() + `","description":"\u001b[31m"}`,
			want: validation.Errors{"description": controlCharacters},
		},
		{
			name: "list",
			tool: "repository_list",
			args: `{"limit":101}`,
			want: validation.Errors{"limit": errors.New("must be no greater than 100")},
		},
		{
			name: "list distributions",
			tool: "repository_list_distributions",
			args: `{` + repositoryIDArgs + `,"limit":101}`,
			want: validation.Errors{"limit": errors.New("must be no greater than 100")},
		},
		{
			name: "create distribution name",
			tool: "repository_create_distribution",
			args: `{` + repositoryIDArgs + `,"name":"Bookworm"}`,
			want: validation.Errors{"name": errors.New(
				"must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'")},
		},
		{
			name: "create distribution blank",
			tool: "repository_create_distribution",
			args: `{` + repositoryIDArgs + `,"name":""}`,
			want: validation.Errors{"name": errors.New("cannot be blank")},
		},
		{
			name: "create distribution negative limit",
			tool: "repository_create_distribution",
			args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":-1}`,
			want: validation.Errors{"maxVersions": errors.New("must be no less than 0")},
		},
		{
			name: "create distribution limit too high",
			tool: "repository_create_distribution",
			args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":2147483648}`,
			want: validation.Errors{"maxVersions": errors.New("must be no greater than 2147483647")},
		},
		{
			name: "update distribution negative limit",
			tool: "repository_update_distribution",
			args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":-1}`,
			want: validation.Errors{"maxVersions": errors.New("must be no less than 0")},
		},
		{
			name: "update distribution limit too high",
			tool: "repository_update_distribution",
			args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":2147483648}`,
			want: validation.Errors{"maxVersions": errors.New("must be no greater than 2147483647")},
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

// TestTools_ArgumentsNotMatchingTheSchema checks that a call whose arguments don't match the input schema,
// such as one with a member that it doesn't have, is answered with invalid_arguments before the tool is called.
func TestTools_ArgumentsNotMatchingTheSchema(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tool string
		args string
		want validation.Errors
	}{
		{
			name: "missing format",
			tool: "repository_create",
			args: `{"name":"internal"}`,
			want: validation.Errors{"format": errors.New("is required")},
		},
		{
			name: "fixed name",
			tool: "repository_update",
			args: `{"id":"` + internal.ID.String() + `","name":"public"}`,
			want: validation.Errors{"name": errors.New("is not an argument of this tool")},
		},
		// A member left out keeps its value, so null, as in the HTTP API's patch, can't clear it.
		{
			name: "null",
			tool: "repository_update",
			args: `{"id":"` + internal.ID.String() + `","description":null}`,
			want: validation.Errors{"description": errors.New("cannot be null")},
		},
		{
			name: "create distribution null limit",
			tool: "repository_create_distribution",
			args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":null}`,
			want: validation.Errors{"maxVersions": errors.New("cannot be null")},
		},
		{
			name: "update distribution null limit",
			tool: "repository_update_distribution",
			args: `{` + repositoryIDArgs + `,"name":"bookworm","maxVersions":null}`,
			want: validation.Errors{"maxVersions": errors.New("cannot be null")},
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

// TestTools_DescribedLimits checks that the descriptions of the arguments name the limits of the service's
// rules.
func TestTools_DescribedLimits(t *testing.T) {
	t.Parallel()

	mcptest.AssertDescriptionContains(t, reflect.TypeFor[CreateInput](), "name",
		fmt.Sprintf("1 to %d lowercase letters", service.MaxNameLength))
	mcptest.AssertDescriptionContains(t, reflect.TypeFor[DistributionInput](), "name",
		fmt.Sprintf("1 to %d lowercase letters", service.MaxNameLength))
	for _, input := range []reflect.Type{
		reflect.TypeFor[DistributionInput](), reflect.TypeFor[UpdateDistributionInput](),
	} {
		mcptest.AssertDescriptionContains(t, input, "maxVersions", fmt.Sprintf("0 to %d", service.MaxMaxVersions))
	}
}

// TestTools_Hints checks what the annotations of the tools tell clients: repository_create and
// repository_create_distribution only add, repository_update and repository_update_distribution
// overwrite what was set, and repository_delete_distribution takes a distribution away.
func TestTools_Hints(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	assert.Equal(t, map[string]string{
		"repository_list":   "read-only",
		"repository_get":    "read-only",
		"repository_create": "additive",
		"repository_update": "destructive, idempotent",

		"repository_list_distributions":  "read-only",
		"repository_create_distribution": "additive",
		"repository_update_distribution": "destructive, idempotent",
		"repository_delete_distribution": "destructive, idempotent",
	}, mcp.Hints())
}

// TestTools_ServiceErrors checks that each tool answers the errors of the service with its tool errors, and
// leaves denials and unexpected errors to mcpserver.
func TestTools_ServiceErrors(t *testing.T) {
	t.Parallel()
	var (
		notFound     = fmt.Errorf("get repository: %w", service.ErrRepositoryNotFound)
		nameTaken    = fmt.Errorf("create repository: %w", service.ErrRepositoryNameTaken)
		fieldsDenied = fmt.Errorf("create repository: %w", &authz.FieldsDeniedError{Fields: []string{"format"}})
		denied       = fmt.Errorf("create distribution: %w", authz.ErrDenied)
		unexpected   = errors.New("connection refused")
		idArgs       = `{"id":"` + internal.ID.String() + `"}`
		createArgs   = `{"name":"internal","format":"deb"}`
		updateArgs   = `{"id":"` + internal.ID.String() + `","description":""}`

		wantNotFound     = func(r *mcptest.Result) { r.AssertToolError(errRepositoryNotFound) }
		wantNameTaken    = func(r *mcptest.Result) { r.AssertToolError(errRepositoryNameTaken) }
		wantFieldsDenied = func(r *mcptest.Result) { r.AssertToolError(mcpserver.FieldsDeniedError("format")) }
		wantInternal     = func(r *mcptest.Result) { r.AssertInternalError() }
		wantForbidden    = func(r *mcptest.Result) { r.AssertToolError(mcpserver.ErrForbidden) }
		listArgs         = `{` + repositoryIDArgs + `}`

		expectList = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().List(mock.Anything, apitest.Actor, service.ListFilter{}, 0, 50).
				Return(pagination.Page[service.Repository]{}, err)
		}
		expectGet = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().Get(mock.Anything, apitest.Actor, internal.ID).Return(service.Repository{}, err)
		}
		expectCreate = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().Create(mock.Anything, apitest.Actor,
				service.RepositoryInput{Name: "internal", Format: service.FormatDeb}).
				Return(service.Repository{}, err)
		}
		expectPatch = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().Patch(mock.Anything, apitest.Actor, internal.ID,
				service.RepositoryPatch{Description: new("")}).
				Return(service.Repository{}, err)
		}
		expectListDistributions = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().ListDistributions(mock.Anything, apitest.Actor, internal.ID, 0, 50).
				Return(pagination.Page[service.Distribution]{}, err)
		}
		expectCreateDistribution = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().CreateDistribution(mock.Anything, apitest.Actor, internal.ID, bookwormInput).
				Return(service.Distribution{}, err)
		}
		expectPatchDistribution = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().PatchDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm",
				service.DistributionPatch{MaxVersions: new(5)}).
				Return(service.Distribution{}, err)
		}
		expectDeleteDistribution = func(svc *mocks.MockRepositoryService, err error) {
			svc.EXPECT().DeleteDistribution(mock.Anything, apitest.Actor, internal.ID, "bookworm").Return(err)
		}
	)
	tests := []struct {
		name   string
		tool   string
		args   string
		expect func(svc *mocks.MockRepositoryService, err error)
		err    error
		assert func(r *mcptest.Result)
	}{
		{name: "list unexpected", tool: "repository_list", expect: expectList, err: unexpected, assert: wantInternal},
		{
			name: "get not found", tool: "repository_get", args: idArgs, expect: expectGet, err: notFound,
			assert: wantNotFound,
		},
		{
			name: "get unexpected", tool: "repository_get", args: idArgs, expect: expectGet, err: unexpected,
			assert: wantInternal,
		},
		{
			name: "create taken", tool: "repository_create", args: createArgs, expect: expectCreate, err: nameTaken,
			assert: wantNameTaken,
		},
		{
			name: "create fields denied", tool: "repository_create", args: createArgs, expect: expectCreate,
			err: fieldsDenied, assert: wantFieldsDenied,
		},
		{
			name: "create unexpected", tool: "repository_create", args: createArgs, expect: expectCreate,
			err: unexpected, assert: wantInternal,
		},
		{
			name: "update not found", tool: "repository_update", args: updateArgs, expect: expectPatch,
			err: notFound, assert: wantNotFound,
		},
		{
			name: "update fields denied", tool: "repository_update", args: updateArgs, expect: expectPatch,
			err:    fmt.Errorf("patch repository: %w", &authz.FieldsDeniedError{Fields: []string{"description"}}),
			assert: func(r *mcptest.Result) { r.AssertToolError(mcpserver.FieldsDeniedError("description")) },
		},
		{
			name: "update unexpected", tool: "repository_update", args: updateArgs, expect: expectPatch,
			err: unexpected, assert: wantInternal,
		},
		{
			name: "create signing key not found", tool: "repository_create", args: createArgs, expect: expectCreate,
			err:    fmt.Errorf("create repository: %w", service.ErrSigningKeyNotFound),
			assert: func(r *mcptest.Result) { r.AssertToolError(errSigningKeyNotFound) },
		},
		{
			name: "create signing key forbidden", tool: "repository_create", args: createArgs, expect: expectCreate,
			err:    fmt.Errorf("create repository: check signing key use: %w", authz.ErrDenied),
			assert: wantForbidden,
		},
		{
			name: "update signing key not found", tool: "repository_update", args: updateArgs, expect: expectPatch,
			err:    fmt.Errorf("patch repository: %w", service.ErrSigningKeyNotFound),
			assert: func(r *mcptest.Result) { r.AssertToolError(errSigningKeyNotFound) },
		},
		{
			name: "update signing key expired", tool: "repository_update", args: updateArgs, expect: expectPatch,
			err:    fmt.Errorf("patch repository: %w", service.ErrSigningKeyExpired),
			assert: func(r *mcptest.Result) { r.AssertToolError(errSigningKeyExpired) },
		},
		{
			name: "list distributions not found", tool: "repository_list_distributions", args: listArgs,
			expect: expectListDistributions, err: notFound, assert: wantNotFound,
		},
		{
			name: "list distributions forbidden", tool: "repository_list_distributions", args: listArgs,
			expect: expectListDistributions, err: denied, assert: wantForbidden,
		},
		{
			name: "list distributions unexpected", tool: "repository_list_distributions", args: listArgs,
			expect: expectListDistributions, err: unexpected, assert: wantInternal,
		},
		{
			name: "create distribution not found", tool: "repository_create_distribution", args: distributionArgs,
			expect: expectCreateDistribution, err: notFound, assert: wantNotFound,
		},
		{
			name: "create distribution forbidden", tool: "repository_create_distribution", args: distributionArgs,
			expect: expectCreateDistribution, err: denied, assert: wantForbidden,
		},
		{
			name: "create distribution taken", tool: "repository_create_distribution", args: distributionArgs,
			expect: expectCreateDistribution,
			err:    fmt.Errorf("create distribution: %w", service.ErrDistributionNameTaken),
			assert: func(r *mcptest.Result) { r.AssertToolError(errDistributionNameTaken) },
		},
		{
			name: "create distribution unexpected", tool: "repository_create_distribution", args: distributionArgs,
			expect: expectCreateDistribution, err: unexpected, assert: wantInternal,
		},
		{
			name: "create distribution signing key expired", tool: "repository_create_distribution",
			args: distributionArgs, expect: expectCreateDistribution,
			err: fmt.Errorf("create distribution: rebuild indexes: %w",
				&service.SigningKeyExpiredError{SigningKeyID: indexKeyID}),
			assert: func(r *mcptest.Result) { r.AssertToolError(indexKeyExpiredError(indexKeyID)) },
		},
		{
			name: "update index signing key expired", tool: "repository_update", args: updateArgs, expect: expectPatch,
			err: fmt.Errorf("patch repository: rebuild indexes: %w",
				&service.SigningKeyExpiredError{SigningKeyID: indexKeyID}),
			assert: func(r *mcptest.Result) { r.AssertToolError(indexKeyExpiredError(indexKeyID)) },
		},
		{
			name: "update distribution repository not found", tool: "repository_update_distribution",
			args: limitArgs, expect: expectPatchDistribution, err: notFound, assert: wantNotFound,
		},
		{
			name: "update distribution forbidden", tool: "repository_update_distribution", args: limitArgs,
			expect: expectPatchDistribution, err: denied, assert: wantForbidden,
		},
		{
			name: "update distribution not found", tool: "repository_update_distribution", args: limitArgs,
			expect: expectPatchDistribution,
			err:    fmt.Errorf("patch distribution: %w", service.ErrDistributionNotFound),
			assert: func(r *mcptest.Result) { r.AssertToolError(errDistributionNotFound) },
		},
		{
			name: "update distribution unexpected", tool: "repository_update_distribution", args: limitArgs,
			expect: expectPatchDistribution, err: unexpected, assert: wantInternal,
		},
		{
			name: "delete distribution repository not found", tool: "repository_delete_distribution",
			args: distributionArgs, expect: expectDeleteDistribution, err: notFound, assert: wantNotFound,
		},
		{
			name: "delete distribution forbidden", tool: "repository_delete_distribution", args: distributionArgs,
			expect: expectDeleteDistribution, err: denied, assert: wantForbidden,
		},
		{
			name: "delete distribution not found", tool: "repository_delete_distribution", args: distributionArgs,
			expect: expectDeleteDistribution,
			err:    fmt.Errorf("delete distribution: %w", service.ErrDistributionNotFound),
			assert: func(r *mcptest.Result) { r.AssertToolError(errDistributionNotFound) },
		},
		{
			name: "delete distribution unexpected", tool: "repository_delete_distribution", args: distributionArgs,
			expect: expectDeleteDistribution, err: unexpected, assert: wantInternal,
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

// indexKeyID is the ID of an expired signing key that the service names.
var indexKeyID = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")
