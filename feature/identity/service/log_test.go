package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/identity/repository"
	"pkgsilo/feature/identity/repository/mocks"
	"pkgsilo/test/loggertest"
)

// TestIdentityService_LogsChanges checks that every change logs one line that names the actor and the identity, and
// that a change that fails logs none.
func TestIdentityService_LogsChanges(t *testing.T) {
	t.Parallel()
	line := func(msg string) map[string]any {
		return map[string]any{"msg": msg, "target_identity_id": stored.ID.String(), "username": "grace"}
	}
	expectGet := func(repo *mocks.MockIdentityRepository) {
		repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
		repo.EXPECT().ListMemberships(mock.Anything, mock.Anything).Return([]repository.MembershipRecord{}, nil)
	}
	tests := []struct {
		name string
		// change makes the change, whose write fails with repoErr.
		change func(t *testing.T, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error
		want   map[string]any
	}{
		{
			name: "create",
			change: func(t *testing.T, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Create(t.Context(), actor, input)
				return err
			},
			want: line("created identity"),
		},
		{
			name: "replace",
			change: func(t *testing.T, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
				t.Helper()
				expectGet(repo)
				repo.EXPECT().Update(mock.Anything, mock.Anything).Return(stored, false, repoErr)
				_, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
				return err
			},
			want: line("changed identity"),
		},
		{
			name: "patch",
			change: func(t *testing.T, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
				t.Helper()
				expectGet(repo)
				repo.EXPECT().Patch(mock.Anything, mock.Anything).Return(stored, false, repoErr)
				_, err := svc.Patch(t.Context(), actor, stored.ID, patch)
				return err
			},
			want: line("changed identity"),
		},
		{
			name: "delete",
			change: func(t *testing.T, svc *identityService, repo *mocks.MockIdentityRepository, repoErr error) error {
				t.Helper()
				expectGet(repo)
				repo.EXPECT().Delete(mock.Anything, stored.ID).Return(repoErr)
				return svc.Delete(t.Context(), actor, stored.ID)
			},
			want: line("deleted identity"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, repo := newTestService(t)
			logger, logs := loggertest.NewJSON()
			svc.logger = logger

			require.NoError(t, tt.change(t, svc, repo, nil))

			tt.want["level"], tt.want["identity_id"] = "INFO", actor.String()
			assert.Equal(t, []map[string]any{tt.want}, loggertest.Untimed(t, logs))
		})
		t.Run(tt.name+" fails", func(t *testing.T) {
			t.Parallel()
			svc, repo := newTestService(t)
			logger, logs := loggertest.NewJSON()
			svc.logger = logger

			require.ErrorIs(t, tt.change(t, svc, repo, errDB), errDB)

			assert.Empty(t, logs.String())
		})
	}
}
