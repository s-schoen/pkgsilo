package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/group/repository"
	"pkgsilo/feature/group/repository/mocks"
	"pkgsilo/test/loggertest"
)

// TestGroupService_LogsChanges checks that every change logs one line that names the actor and the group, and that a
// change that fails logs none.
func TestGroupService_LogsChanges(t *testing.T) {
	t.Parallel()
	line := func(msg string) map[string]any {
		return map[string]any{"msg": msg, "group_id": stored.ID.String(), "name": "Reviewers"}
	}
	memberLine := func(msg string) map[string]any {
		entry := line(msg)
		entry["target_identity_id"] = identity.String()
		return entry
	}
	tests := []struct {
		name string
		// change makes the change, whose write fails with repoErr.
		change func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error
		want   map[string]any
	}{
		{
			name: "create",
			change: func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Create(t.Context(), actor, input)
				return err
			},
			want: line("created group"),
		},
		{
			name: "replace",
			change: func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.EXPECT().Update(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Replace(t.Context(), actor, stored.ID, input)
				return err
			},
			want: line("changed group"),
		},
		{
			name: "patch",
			change: func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.EXPECT().Patch(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Patch(t.Context(), actor, stored.ID, patch)
				return err
			},
			want: line("changed group"),
		},
		{
			name: "delete",
			change: func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.EXPECT().Delete(mock.Anything, stored.ID).Return(repoErr)
				return svc.Delete(t.Context(), actor, stored.ID)
			},
			want: line("deleted group"),
		},
		{
			name: "add member",
			change: func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.EXPECT().ListIdentityGroups(mock.Anything, identity).Return(nil, nil)
				repo.EXPECT().InsertMember(mock.Anything, mock.Anything).Return(repoErr == nil, repoErr)
				return svc.AddMember(t.Context(), actor, stored.ID, identity)
			},
			want: memberLine("added group member"),
		},
		{
			name: "remove member",
			change: func(t *testing.T, svc *groupService, repo *mocks.MockGroupRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.EXPECT().ListIdentityGroups(mock.Anything, identity).Return(nil, nil)
				repo.EXPECT().DeleteMember(mock.Anything, stored.ID, identity).Return(repoErr)
				return svc.RemoveMember(t.Context(), actor, stored.ID, identity)
			},
			want: memberLine("removed group member"),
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

// TestGroupService_AddMember_AgainLogsNothing checks that adding a member again, which changes nothing, logs nothing.
func TestGroupService_AddMember_AgainLogsNothing(t *testing.T) {
	t.Parallel()
	svc, repo := newTestService(t)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
	repo.EXPECT().ListIdentityGroups(mock.Anything, identity).Return(nil, nil)
	repo.EXPECT().InsertMember(mock.Anything, mock.Anything).RunAndReturn(
		func(context.Context, repository.MemberRecord) (bool, error) { return false, nil })

	require.NoError(t, svc.AddMember(t.Context(), actor, stored.ID, identity))

	assert.Empty(t, logs.String())
}
