package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/feature/index/service"
	"pkgsilo/feature/index/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

const indexMount = "/repositories/{repositoryID}/distributions/{name}/index"

var (
	repositoryID = uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e")
	signingKeyID = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e1f-2a3b4c5d6e7f")
	indexPath    = "/repositories/" + repositoryID.String() + "/distributions/stable/index"
)

// The problems of the index endpoint, written out independently of the code: clients tell them apart by their
// types, which are the repository feature's.
var (
	wantRepositoryNotFound = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound).
		New(envelope.Occurrence{Detail: "The repository does not exist."})
	wantDistributionNotFound = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound).
		New(envelope.Occurrence{Detail: "The repository has no distribution with this name."})
	wantIndexNotFound = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound).
		New(envelope.Occurrence{Detail: "The distribution has no index yet. It's built when the application starts."})
)

func newViewClient(t *testing.T, logger *slog.Logger) (*apitest.Client, *mocks.MockViewService) {
	t.Helper()
	svc := mocks.NewMockViewService(t)
	routes := apitest.Mount(indexMount, NewViewHandler(svc, logger).Routes())

	return apitest.NewClient(t, routes).WithDocs(indexMount, Docs()), svc
}

func TestViewHandler_Get(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		index service.Index
		want  string
	}{
		{
			name: "signed",
			index: service.Index{
				Version: 4, BuiltAt: modifiedAt, SigningKeyID: &signingKeyID, Fingerprint: new("0123ABCD"),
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
			index: service.Index{Version: 1, BuiltAt: modifiedAt, Files: []service.IndexFile{}},
			want: `{"version":1,"builtAt":"2026-12-12T12:00:00Z","signingKeyId":null,"fingerprint":null,` +
				`"files":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newViewClient(t, loggertest.Discard())
			svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, "stable").Return(tt.index, nil)

			api.For(t).Get(indexPath).AssertResource(tt.want)
		})
	}
}

func TestViewHandler_Get_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want envelope.Problem
	}{
		{name: "repository not found", err: service.ErrRepositoryNotFound, want: wantRepositoryNotFound},
		{name: "distribution not found", err: service.ErrDistributionNotFound, want: wantDistributionNotFound},
		{name: "index not found", err: service.ErrIndexNotFound, want: wantIndexNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newViewClient(t, loggertest.Discard())
			svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, "stable").
				Return(service.Index{}, fmt.Errorf("get index: %w", tt.err))

			api.For(t).Get(indexPath).AssertProblem(tt.want)
		})
	}
}

// TestViewHandler_Get_InvalidRepositoryID checks that an ID that no repository can have is answered like an
// unknown one, without asking the service.
func TestViewHandler_Get_InvalidRepositoryID(t *testing.T) {
	t.Parallel()
	api, _ := newViewClient(t, loggertest.Discard())

	api.Get("/repositories/not-a-uuid/distributions/stable/index").AssertProblem(wantRepositoryNotFound)
}

// TestViewHandler_Get_InvalidName checks that a name that no distribution can have reaches the service as sent,
// which then answers it like an unknown one.
func TestViewHandler_Get_InvalidName(t *testing.T) {
	t.Parallel()
	api, svc := newViewClient(t, loggertest.Discard())
	svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, "Not a name").
		Return(service.Index{}, fmt.Errorf("get index: %w", service.ErrDistributionNotFound))

	api.Get("/repositories/" + repositoryID.String() + "/distributions/Not%20a%20name/index").
		AssertProblem(wantDistributionNotFound)
}

func TestViewHandler_Get_Fails(t *testing.T) {
	t.Parallel()
	logger, buf := loggertest.NewJSON()
	api, svc := newViewClient(t, logger)
	svc.EXPECT().Get(mock.Anything, apitest.Actor, repositoryID, "stable").
		Return(service.Index{}, errors.New("connection lost"))

	api.Get(indexPath).AssertInternalError()

	entries := loggertest.Entries(t, buf)
	require.Len(t, entries, 1)
	assert.Equal(t, "index request failed", entries[0]["msg"])
	assert.Equal(t, "connection lost", entries[0]["error"])
}
