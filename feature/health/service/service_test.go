package service

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/health/repository/mocks"
)

// newTestService returns a HealthService on the mocks of the database and the storage, which it returns too.
func newTestService(t *testing.T) (HealthService, *mocks.MockHealthRepository, *mocks.MockStorageRepository) {
	t.Helper()

	repo, storage := mocks.NewMockHealthRepository(t), mocks.NewMockStorageRepository(t)

	return NewHealthService(repo, storage), repo, storage
}

func TestHealthService_Check(t *testing.T) {
	t.Parallel()
	errDB, errStorage := errors.New("connection refused"), errors.New("read-only file system")
	tests := []struct {
		name                      string
		dbErr, storageErr         error
		want, wantDB, wantStorage Status
	}{
		{name: "healthy", want: StatusHealthy, wantDB: StatusHealthy, wantStorage: StatusHealthy},
		{
			name: "database unreachable", dbErr: errDB,
			want: StatusUnhealthy, wantDB: StatusUnhealthy, wantStorage: StatusHealthy,
		},
		{
			name: "storage not writable", storageErr: errStorage,
			want: StatusUnhealthy, wantDB: StatusHealthy, wantStorage: StatusUnhealthy,
		},
		{
			name: "both failing", dbErr: errDB, storageErr: errStorage,
			want: StatusUnhealthy, wantDB: StatusUnhealthy, wantStorage: StatusUnhealthy,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, storage := newTestService(t)
			repo.EXPECT().Ping(mock.Anything).Return(tt.dbErr)
			storage.EXPECT().Check(mock.Anything).Return(tt.storageErr)

			got := svc.Check(t.Context())

			assert.Equal(t, tt.want, got.Status)
			assert.Len(t, got.Components, 2)
			assertComponent(t, got.Components[0], "database", tt.wantDB, tt.dbErr)
			assertComponent(t, got.Components[1], "storage", tt.wantStorage, tt.storageErr)
		})
	}
}

// assertComponent asserts the name and status of got, and that its cause wraps cause, or is nil if cause is.
func assertComponent(t *testing.T, got Component, name string, status Status, cause error) {
	t.Helper()

	assert.Equal(t, name, got.Name)
	assert.Equal(t, status, got.Status)
	if cause == nil {
		assert.NoError(t, got.Cause)
		return
	}
	require.ErrorIs(t, got.Cause, cause)
	assert.ErrorContains(t, got.Cause, "check "+name)
}

func TestHealthService_Check_BoundsHangingComponents(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		svc, repo, storage := newTestService(t)
		hang := func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}
		repo.EXPECT().Ping(mock.Anything).RunAndReturn(hang)
		storage.EXPECT().Check(mock.Anything).RunAndReturn(hang)
		start := time.Now()

		got := svc.Check(t.Context())

		assert.Equal(t, checkTimeout, time.Since(start), "the components are checked at the same time")
		assert.Equal(t, StatusUnhealthy, got.Status)
		for _, c := range got.Components {
			assert.ErrorIs(t, c.Cause, context.DeadlineExceeded, c.Name)
		}
	})
}
