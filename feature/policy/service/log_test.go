package service

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/policy/repository/mocks"
	"pkgsilo/test/loggertest"
)

// TestPolicyService_LogsChanges checks that every change logs one line that names the actor and the policy, with its
// source if the change set or removed it, and that a change that fails logs none.
func TestPolicyService_LogsChanges(t *testing.T) {
	t.Parallel()
	line := func(msg string) map[string]any {
		return map[string]any{"msg": msg, "policy_id": stored.ID.String(), "name": "everything"}
	}
	withSource := func(msg string) map[string]any {
		entry := line(msg)
		entry["source"] = stored.Source
		return entry
	}
	type mockRepo struct {
		*mocks.MockPolicyRepository

		writer *mocks.MockPolicyWriter
	}
	tests := []struct {
		name string
		// change makes the change, whose write fails with repoErr.
		change func(t *testing.T, svc *policyService, repo mockRepo, repoErr error) error
		want   map[string]any
	}{
		{
			name: "create",
			change: func(t *testing.T, svc *policyService, repo mockRepo, repoErr error) error {
				t.Helper()
				repo.writer.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Create(t.Context(), actor, input)
				return err
			},
			want: withSource("created policy"),
		},
		{
			name: "replace",
			change: func(t *testing.T, svc *policyService, repo mockRepo, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.writer.EXPECT().Update(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Replace(t.Context(), actor, stored.ID, input)
				return err
			},
			want: withSource("changed policy"),
		},
		{
			name: "patch source",
			change: func(t *testing.T, svc *policyService, repo mockRepo, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.writer.EXPECT().Patch(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Patch(t.Context(), actor, stored.ID, PolicyPatch{Source: &input.Source})
				return err
			},
			want: withSource("changed policy"),
		},
		{
			name: "patch name",
			change: func(t *testing.T, svc *policyService, repo mockRepo, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.writer.EXPECT().Patch(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Patch(t.Context(), actor, stored.ID, PolicyPatch{Name: &input.Name})
				return err
			},
			want: line("changed policy"),
		},
		{
			name: "delete",
			change: func(t *testing.T, svc *policyService, repo mockRepo, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				repo.writer.EXPECT().Delete(mock.Anything, stored.ID).Return(repoErr)
				return svc.Delete(t.Context(), actor, stored.ID)
			},
			want: withSource("deleted policy"),
		},
	}
	for _, tt := range tests {
		for _, repoErr := range []error{nil, errDB} {
			name := tt.name
			if repoErr != nil {
				name += " fails"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				svc, repo, writer := newTestService(t)
				logger, logs := loggertest.NewJSON()
				svc.logger = logger
				expectWrite(repo, writer)
				// What the limit on all policies counts.
				writer.EXPECT().ListAll(mock.Anything).Return(nil, nil).Maybe()
				writer.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil).Maybe()

				err := tt.change(t, svc, mockRepo{repo, writer}, repoErr)

				if repoErr != nil {
					require.ErrorIs(t, err, repoErr)
					assert.Empty(t, logs.String())
					return
				}
				require.NoError(t, err)
				want := map[string]any{"level": "INFO", "identity_id": actor.String()}
				maps.Copy(want, tt.want)
				assert.Equal(t, []map[string]any{want}, loggertest.Untimed(t, logs))
			})
		}
	}
}
