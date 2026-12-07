package app

import (
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/secretbox"
	signingkeyrepo "pkgsilo/feature/signingkey/repository"
	signingkeyservice "pkgsilo/feature/signingkey/service"
	"pkgsilo/test/databasetest"
)

// newBox returns a secret box for secret.
func newBox(t *testing.T, secret string) *secretbox.Box {
	t.Helper()

	box, err := secretbox.New([]byte(secret), tracenoop.NewTracerProvider())
	require.NoError(t, err)

	return box
}

// TestCheckSigningKeySecret checks that the start goes on with no stored keys or keys sealed under the configured
// secret, and stops with keys sealed under another one.
func TestCheckSigningKeySecret(t *testing.T) {
	t.Parallel()
	current := newBox(t, "current-secret-of-at-least-32-characters")
	previous := newBox(t, "previous-secret-of-at-least-32-characters")
	tests := []struct {
		name      string
		sealedBy  []*secretbox.Box
		wantError bool
	}{
		{name: "no keys"},
		{name: "same secret", sealedBy: []*secretbox.Box{current, current}},
		{name: "changed secret", sealedBy: []*secretbox.Box{previous}, wantError: true},
		{name: "some changed", sealedBy: []*secretbox.Box{current, previous}, wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := databasetest.New(t)
			repo := signingkeyrepo.NewPostgresRepository(db)
			for i, box := range tt.sealedBy {
				_, err := repo.Insert(t.Context(), signingkeyrepo.Record{
					ID: uuid.NewV4(), Name: string(rune('a' + i)), Fingerprint: string(rune('A' + i)),
					UserIDs: []string{"Releases"}, Origin: "generated", SealedPrivateKey: []byte{1},
					SecretID: box.ID(), CreatedAt: time.Now(), UpdatedAt: time.Now(),
				})
				require.NoError(t, err)
			}

			err := CheckSigningKeySecret(t.Context(), db, current)

			if !tt.wantError {
				assert.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, signingkeyservice.ErrSecretChanged)
			assert.ErrorContains(t, err, "rotating it isn't supported")
		})
	}
}
