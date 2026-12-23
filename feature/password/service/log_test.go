package service

import (
	"cmp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/loggertest"
)

// TestPasswordService_LogsChanges checks that setting and deleting a password log one line that names the actor and
// the identity, but holds neither a password nor a hash, even if ending the sessions fails afterwards, and that a
// change that fails logs none.
func TestPasswordService_LogsChanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                 string
		writeErr, sessionErr error
	}{
		{name: "succeeds"},
		{name: "sessions fail", sessionErr: errDB},
		{name: "write fails", writeErr: errDB},
	}
	for _, tt := range tests {
		for _, method := range []string{"set", "delete"} {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				svc, repo, terminator := newTestService(t)
				logger, logs := loggertest.NewJSON()
				svc.logger = logger
				expectStored(repo, true)
				if tt.writeErr == nil {
					terminator.EXPECT().EndSessions(mock.Anything, identityID).Return(tt.sessionErr)
				}

				var err error
				msg := "deleted password"
				if method == "set" {
					msg = "set password"
					repo.EXPECT().Set(mock.Anything, mock.Anything).Return(stored, tt.writeErr)
					_, err = svc.Set(t.Context(), actor, identityID, PasswordInput{NewPassword: "battery staple"})
				} else {
					repo.EXPECT().Delete(mock.Anything, identityID).Return(tt.writeErr)
					err = svc.Delete(t.Context(), actor, identityID)
				}

				require.ErrorIs(t, err, cmp.Or(tt.writeErr, tt.sessionErr))
				if tt.writeErr != nil {
					assert.Empty(t, logs.String())
					return
				}
				assert.Equal(t, []map[string]any{{
					"level": "INFO", "msg": msg, "identity_id": actor.String(), "target_identity_id": identityID.String(),
				}}, loggertest.Untimed(t, logs))
			})
		}
	}
}
