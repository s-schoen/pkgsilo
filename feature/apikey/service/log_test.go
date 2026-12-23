package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/feature/apikey/repository/mocks"
	"pkgsilo/test/loggertest"
)

// TestAPIKeyService_LogsChanges checks that every change logs one line that names the actor, the API key and its owner,
// but nothing of the key itself, and that a change that fails logs none.
func TestAPIKeyService_LogsChanges(t *testing.T) {
	t.Parallel()
	line := func(msg string) map[string]any {
		return map[string]any{
			"msg": msg, "target_identity_id": identityID.String(), "target_api_key_id": stored.ID.String(), "name": "ci",
		}
	}
	tests := []struct {
		name string
		// change makes the change, whose write fails with repoErr.
		change func(t *testing.T, svc *apiKeyService, repo *mocks.MockAPIKeyRepository, repoErr error) error
		want   map[string]any
	}{
		{
			name: "create",
			change: func(t *testing.T, svc *apiKeyService, repo *mocks.MockAPIKeyRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Create(t.Context(), actor, identityID, APIKeyInput{Name: "ci"})
				return err
			},
			want: line("created api key"),
		},
		{
			name: "delete",
			change: func(t *testing.T, svc *apiKeyService, repo *mocks.MockAPIKeyRepository, repoErr error) error {
				t.Helper()
				repo.EXPECT().Get(mock.Anything, identityID, stored.ID).Return(stored, nil)
				repo.EXPECT().Delete(mock.Anything, identityID, stored.ID).Return(repoErr)
				return svc.Delete(t.Context(), actor, identityID, stored.ID)
			},
			want: line("deleted api key"),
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
