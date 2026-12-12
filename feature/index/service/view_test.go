package service

import (
	"errors"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	"pkgsilo/feature/index/repository"
	"pkgsilo/feature/index/repository/mocks"
	repositoryservice "pkgsilo/feature/repository/service"
	"pkgsilo/test/servicetest"
)

var viewActor = uuid.MustParse("9c0d1e2f-3a4b-4c5d-8e6f-7a8b9c0d1e2f")

// newTestViewService returns a view service with its mocks.
func newTestViewService(t *testing.T) (ViewService, *mocks.MockRepository, *MockDistributions) {
	t.Helper()
	repo, distributions := mocks.NewMockRepository(t), NewMockDistributions(t)

	return NewViewService(repo, distributions), repo, distributions
}

func TestViewService_Get(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		signingKeyID *uuid.UUID
		fingerprint  *string
	}{
		{name: "signed", signingKeyID: new(signingKeyID), fingerprint: new("0123456789ABCDEF")},
		{name: "unsigned"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, distributions := newTestViewService(t)
			distributions.EXPECT().GetDistribution(mock.Anything, viewActor, repositoryID, "stable").
				Return(repositoryservice.Distribution{Name: "stable"}, nil)
			repo.EXPECT().GetCurrent(mock.Anything, repositoryID, "stable").Return(repository.VersionRecord{
				ID: versionID, RepositoryID: repositoryID, Distribution: "stable", Number: 4, GeneratorVersion: 1,
				ReleaseDate: builtAt, BuiltAt: builtAt, SigningKeyID: tt.signingKeyID, Fingerprint: tt.fingerprint,
				Files: []repository.FileRecord{
					{Path: "InRelease", SHA256: hash, Size: 12, ContentType: "text/plain"},
					{Path: "main/binary-amd64/Packages", SHA256: hash, Size: 34, ContentType: "text/plain"},
				},
			}, nil)

			index, err := svc.Get(t.Context(), viewActor, repositoryID, "stable")

			require.NoError(t, err)
			assert.Equal(t, Index{
				Version: 4, BuiltAt: builtAt, SigningKeyID: tt.signingKeyID, Fingerprint: tt.fingerprint,
				Files: []IndexFile{
					{Path: "InRelease", Size: 12, SHA256: hash},
					{Path: "main/binary-amd64/Packages", Size: 34, SHA256: hash},
				},
			}, index)
		})
	}
}

// TestViewService_Get_NotFound checks that a missing or hidden repository or distribution, and a distribution
// without an index, are translated, and that a denial hides the distribution.
func TestViewService_Get_NotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                 string
		distributionErr, err error
		want                 error
	}{
		{
			name: "repository missing or hidden", distributionErr: repositoryservice.ErrRepositoryNotFound,
			want: ErrRepositoryNotFound,
		},
		{
			name: "distribution missing", distributionErr: repositoryservice.ErrDistributionNotFound,
			want: ErrDistributionNotFound,
		},
		{name: "distributions denied", distributionErr: authz.ErrDenied, want: ErrDistributionNotFound},
		{name: "no index yet", err: repository.ErrNotFound, want: ErrIndexNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, distributions := newTestViewService(t)
			distributions.EXPECT().GetDistribution(mock.Anything, viewActor, repositoryID, "stable").
				Return(repositoryservice.Distribution{}, tt.distributionErr)
			if tt.err != nil {
				repo.EXPECT().GetCurrent(mock.Anything, repositoryID, "stable").
					Return(repository.VersionRecord{}, tt.err)
			}

			_, err := svc.Get(t.Context(), viewActor, repositoryID, "stable")

			cause := tt.distributionErr
			if cause == nil {
				cause = tt.err
			}
			servicetest.AssertTranslated(t, err, tt.want, cause)
		})
	}
}

func TestViewService_Get_Fails(t *testing.T) {
	t.Parallel()
	svc, repo, distributions := newTestViewService(t)
	distributions.EXPECT().GetDistribution(mock.Anything, viewActor, repositoryID, "stable").
		Return(repositoryservice.Distribution{Name: "stable"}, nil)
	failure := errors.New("connection lost")
	repo.EXPECT().GetCurrent(mock.Anything, repositoryID, "stable").Return(repository.VersionRecord{}, failure)

	_, err := svc.Get(t.Context(), viewActor, repositoryID, "stable")

	assert.ErrorIs(t, err, failure)
}
