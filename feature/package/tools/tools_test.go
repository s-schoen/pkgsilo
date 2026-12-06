package tools

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/authz"
	"pkgsilo/feature/package/service"
	"pkgsilo/feature/package/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/mcptest"
)

var (
	repositoryID = uuid.MustParse("3f4a5b6c-7d8e-4f9a-8b0c-1d2e3f4a5b6c")

	hello = service.Package{
		ID:             uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		Name:           authz.Visible("hello"),
		Version:        authz.Visible("1:2.10-3"),
		Architecture:   authz.Visible("amd64"),
		Filename:       authz.Visible("hello_2.10-3_amd64.deb"),
		Size:           authz.Visible(int64(1234)),
		SHA256:         authz.Visible(strings.Repeat("ab", 32)),
		Summary:        authz.Visible("Says hello"),
		Description:    authz.Visible("Says hello\nto the world."),
		Maintainer:     authz.Visible("Jane Doe <jane@example.com>"),
		Homepage:       authz.Visible("https://example.com/hello"),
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
		"createdBy": "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b",
		"createdAt": "2026-12-06T10:00:00Z",
		"allowedActions": ["package:delete", "package:download"]
	}`

	getArgs = `{"repositoryId":"` + repositoryID.String() + `","id":"` + hello.ID.String() + `"}`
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

	assert.Equal(t, []any{"package:delete", "package:download"},
		mcp.OutputSchema("package_get").Properties["allowedActions"].Items.Enum)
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

func TestTools_Hints(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	assert.Equal(t, map[string]string{"package_get": "read-only"}, mcp.Hints())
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
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, hello.ID).Return(service.Package{}, tt.err)

			tt.assert(mcp.Call("package_get", getArgs))
		})
	}
}
