package service_test

import (
	"errors"
	"fmt"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/index/service"
	"pkgsilo/feature/index/service/mocks"
	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
	"pkgsilo/test/servicetest"
)

var (
	repositoryID = uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4")
	keyID        = uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")
	errDB        = errors.New("connection refused")
)

// TestPackageIndexer checks that the package indexer passes each call on, and answers with the package service's
// errors.
func TestPackageIndexer(t *testing.T) {
	t.Parallel()
	calls := map[string]func(indexes *mocks.MockIndexService, err error) error{
		"lock": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(err)
			return service.NewPackageIndexer(indexes).Lock(t.Context(), repositoryID, []string{"stable"})
		},
		"lock all": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().LockAll(mock.Anything, repositoryID).Return(err)
			return service.NewPackageIndexer(indexes).LockAll(t.Context(), repositoryID)
		},
		"rebuild": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().Rebuild(mock.Anything, repositoryID, []string{"stable"}).Return(err)
			return service.NewPackageIndexer(indexes).Rebuild(t.Context(), repositoryID, []string{"stable"})
		},
	}
	tests := []struct {
		name  string
		cause error
		want  error
	}{
		{"distribution not found", service.ErrDistributionNotFound, packageservice.ErrDistributionNotFound},
		{"repository not found", service.ErrRepositoryNotFound, packageservice.ErrRepositoryNotFound},
		{"unexpected", errDB, errDB},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, call(mocks.NewMockIndexService(t), nil))

			err := call(mocks.NewMockIndexService(t),
				fmt.Errorf("rebuild index: %w", &service.SigningKeyExpiredError{SigningKeyID: keyID}))
			expired, ok := errors.AsType[*packageservice.SigningKeyExpiredError](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, keyID, expired.SigningKeyID)

			for _, tt := range tests {
				err := call(mocks.NewMockIndexService(t), fmt.Errorf("lock: %w", tt.cause))
				servicetest.AssertTranslated(t, err, tt.want, tt.cause)
			}
		})
	}
}

// TestRepositoryIndexer checks that the repository indexer passes each call on, and answers with the repository
// service's errors.
func TestRepositoryIndexer(t *testing.T) {
	t.Parallel()
	calls := map[string]func(indexes *mocks.MockIndexService, err error) error{
		"rebuild": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().Rebuild(mock.Anything, repositoryID, []string{"stable"}).Return(err)
			return service.NewRepositoryIndexer(indexes).Rebuild(t.Context(), repositoryID, []string{"stable"})
		},
		"rebuild all": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().RebuildAll(mock.Anything, repositoryID).Return(err)
			return service.NewRepositoryIndexer(indexes).RebuildAll(t.Context(), repositoryID)
		},
		"lock all": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().LockAll(mock.Anything, repositoryID).Return(err)
			return service.NewRepositoryIndexer(indexes).LockAll(t.Context(), repositoryID)
		},
		"remove distribution": func(indexes *mocks.MockIndexService, err error) error {
			indexes.EXPECT().RemoveDistribution(mock.Anything, repositoryID, "stable").Return(err)
			return service.NewRepositoryIndexer(indexes).RemoveDistribution(t.Context(), repositoryID, "stable")
		},
	}
	tests := []struct {
		name  string
		cause error
		want  error
	}{
		{"distribution not found", service.ErrDistributionNotFound, repositoryservice.ErrDistributionNotFound},
		{"repository not found", service.ErrRepositoryNotFound, repositoryservice.ErrRepositoryNotFound},
		{"unexpected", errDB, errDB},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, call(mocks.NewMockIndexService(t), nil))

			err := call(mocks.NewMockIndexService(t),
				fmt.Errorf("rebuild index: %w", &service.SigningKeyExpiredError{SigningKeyID: keyID}))
			expired, ok := errors.AsType[*repositoryservice.SigningKeyExpiredError](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, keyID, expired.SigningKeyID)

			for _, tt := range tests {
				err := call(mocks.NewMockIndexService(t), fmt.Errorf("lock: %w", tt.cause))
				servicetest.AssertTranslated(t, err, tt.want, tt.cause)
			}
		})
	}
}
