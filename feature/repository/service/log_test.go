package service

import (
	"maps"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
	"pkgsilo/test/loggertest"
)

// TestRepositoryService_LogsChanges checks that every change logs one line that names the actor and the repository,
// with its signing key or the distribution, and that a change that fails, and is rolled back, logs none.
func TestRepositoryService_LogsChanges(t *testing.T) {
	t.Parallel()
	line := func(msg string) map[string]any {
		return map[string]any{"msg": msg, "repository_id": stored.ID.String(), "name": "public"}
	}
	with := func(entry map[string]any, key string, value any) map[string]any {
		entry[key] = value
		return entry
	}
	unsigned := stored
	unsigned.SigningKeyID = nil
	tests := []struct {
		name string
		// change makes the change, whose write fails with repoErr.
		change func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error
		want   map[string]any
	}{
		{
			name: "create",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(stored, repoErr)
				_, err := svc.Create(t.Context(), actor, input)
				return err
			},
			want: with(line("created repository"), "signing_key_id", stored.SigningKeyID.String()),
		},
		{
			name: "replace",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.repo.EXPECT().Update(inTx, mock.Anything).Return(stored, false, repoErr)
				_, err := svc.Replace(t.Context(), actor, stored.ID, replacement)
				return err
			},
			want: with(line("changed repository"), "signing_key_id", stored.SigningKeyID.String()),
		},
		{
			name: "unlink key",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.repo.EXPECT().Patch(inTx, mock.Anything).Return(unsigned, true, nil)
				m.indexer.EXPECT().RebuildAll(inTx, stored.ID).Return(repoErr)
				_, err := svc.Patch(t.Context(), actor, stored.ID, RepositoryPatch{SigningKeyID: new((*uuid.UUID)(nil))})
				return err
			},
			want: with(line("changed repository"), "signing_key_id", "none"),
		},
		{
			name: "delete",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.repo.EXPECT().Lock(inTx, stored.ID).Return(nil)
				m.indexer.EXPECT().LockAll(inTx, stored.ID).Return(nil)
				m.repo.EXPECT().Delete(inTx, stored.ID).Return(repoErr)
				return svc.Delete(t.Context(), actor, stored.ID)
			},
			want: line("deleted repository"),
		},
		{
			name: "create distribution",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.repo.EXPECT().InsertDistribution(inTx, mock.Anything).Return(storedDistribution, nil)
				m.indexer.EXPECT().Rebuild(inTx, stored.ID, []string{"bookworm"}).Return(repoErr)
				_, err := svc.CreateDistribution(t.Context(), actor, stored.ID, distributionInput)
				return err
			},
			// JSON numbers decode as float64.
			want: with(with(line("created distribution"), "distribution", "bookworm"), "max_versions", 5.0),
		},
		{
			name: "patch distribution",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.repo.EXPECT().PatchDistribution(mock.Anything, mock.Anything).Return(storedDistribution, repoErr)
				_, err := svc.PatchDistribution(t.Context(), actor, stored.ID, "bookworm", distributionPatch)
				return err
			},
			want: with(with(line("changed distribution"), "distribution", "bookworm"), "max_versions", 5.0),
		},
		{
			name: "delete distribution",
			change: func(t *testing.T, svc *repositoryService, m testMocks, repoErr error) error {
				t.Helper()
				m.repo.EXPECT().Get(mock.Anything, stored.ID).Return(stored, nil)
				m.indexer.EXPECT().RemoveDistribution(inTx, stored.ID, "bookworm").Return(nil)
				m.repo.EXPECT().DeleteDistribution(inTx, stored.ID, "bookworm").Return(repoErr)
				return svc.DeleteDistribution(t.Context(), actor, stored.ID, "bookworm")
			},
			want: with(line("deleted distribution"), "distribution", "bookworm"),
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
				svc, m := newTestServiceWithMocks(t, authz.AllowAll())
				logger, logs := loggertest.NewJSON()
				svc.logger = logger

				err := tt.change(t, svc, m, repoErr)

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
