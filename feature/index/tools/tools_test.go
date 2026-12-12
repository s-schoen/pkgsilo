package tools

import (
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/index/service"
	"pkgsilo/feature/index/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/mcptest"
)

var (
	repositoryID = uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e")
	signingKeyID = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e1f-2a3b4c5d6e7f")
	builtAt      = time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)
	hash         = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	getArgs      = `{"repositoryId":"` + repositoryID.String() + `","distribution":"stable"}`
)

func newTestClient(t *testing.T) (*mcptest.Client, *mocks.MockViewService) {
	t.Helper()
	svc := mocks.NewMockViewService(t)

	return mcptest.New(t, New(svc)), svc
}

func TestTools_Get(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		index service.Index
		want  string
	}{
		{
			name: "signed",
			index: service.Index{
				Version: 4, BuiltAt: builtAt, SigningKeyID: &signingKeyID, Fingerprint: new("0123ABCD"),
				Files: []service.IndexFile{
					{Path: "InRelease", Size: 12, SHA256: hash},
					{Path: "main/binary-amd64/Packages", Size: 34, SHA256: hash},
				},
			},
			want: `{"version":4,"builtAt":"2026-12-12T12:00:00Z","signingKeyId":"` + signingKeyID.String() + `",` +
				`"fingerprint":"0123ABCD","files":[` +
				`{"path":"InRelease","size":12,"sha256":"` + hash + `"},` +
				`{"path":"main/binary-amd64/Packages","size":34,"sha256":"` + hash + `"}]}`,
		},
		{
			name:  "unsigned",
			index: service.Index{Version: 1, BuiltAt: builtAt, Files: []service.IndexFile{}},
			want: `{"version":1,"builtAt":"2026-12-12T12:00:00Z","signingKeyId":null,"fingerprint":null,` +
				`"files":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, "stable").Return(tt.index, nil)

			mcp.For(t).Call("index_get", getArgs).AssertOutput(tt.want)
		})
	}
}

// TestTools_ServiceErrors checks that index_get answers the errors of the service with its tool errors, and
// leaves unexpected errors to mcpserver.
func TestTools_ServiceErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		err    error
		assert func(r *mcptest.Result)
	}{
		{
			name: "repository not found", err: service.ErrRepositoryNotFound,
			assert: func(r *mcptest.Result) { r.AssertToolError(errRepositoryNotFound) },
		},
		{
			name: "distribution not found", err: service.ErrDistributionNotFound,
			assert: func(r *mcptest.Result) { r.AssertToolError(errDistributionNotFound) },
		},
		{
			name: "index not found", err: service.ErrIndexNotFound,
			assert: func(r *mcptest.Result) { r.AssertToolError(errIndexNotFound) },
		},
		{
			name: "unexpected", err: errors.New("connection refused"),
			assert: func(r *mcptest.Result) { r.AssertInternalError() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mcp, svc := newTestClient(t)
			svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, "stable").
				Return(service.Index{}, fmt.Errorf("get index: %w", tt.err))

			tt.assert(mcp.For(t).Call("index_get", getArgs))
		})
	}
}

// TestTools_ArgumentsNotMatchingTheSchema checks that a call whose arguments don't match the input schema is
// answered with invalid_arguments before the tool is called.
func TestTools_ArgumentsNotMatchingTheSchema(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	mcp.Call("index_get", `{"repositoryId":"`+repositoryID.String()+`"}`).AssertToolError(
		mcpserver.InvalidArgumentsError(validation.Errors{"distribution": errors.New("is required")}))
}

// TestTools_Hints checks that index_get only reads.
func TestTools_Hints(t *testing.T) {
	t.Parallel()
	mcp, _ := newTestClient(t)

	assert.Equal(t, map[string]string{"index_get": "read-only"}, mcp.Hints())
}
