package secretbox_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/secretbox"
	"pkgsilo/test/telemetrytest"
)

const (
	secret      = "0123456789abcdef0123456789abcdef"
	otherSecret = "fedcba9876543210fedcba9876543210"
)

var (
	plaintext = []byte("-----BEGIN PGP PRIVATE KEY BLOCK-----")
	rowID     = []byte("0193a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
)

func newBox(t *testing.T, secret string) *secretbox.Box {
	t.Helper()

	box, err := secretbox.New([]byte(secret), noop.NewTracerProvider())
	require.NoError(t, err)

	return box
}

func TestBox_RoundTrip(t *testing.T) {
	t.Parallel()
	box := newBox(t, secret)

	sealed := box.Seal(t.Context(), plaintext, rowID)
	got, err := box.Open(t.Context(), sealed, rowID)

	require.NoError(t, err)
	assert.Equal(t, plaintext, got)
	assert.NotContains(t, string(sealed), string(plaintext))
}

func TestBox_OpenWithAnotherBoxOfTheSameSecret(t *testing.T) {
	t.Parallel()

	sealed := newBox(t, secret).Seal(t.Context(), plaintext, rowID)
	got, err := newBox(t, secret).Open(t.Context(), sealed, rowID)

	require.NoError(t, err)
	assert.Equal(t, plaintext, got)
}

func TestBox_SealUsesFreshNonces(t *testing.T) {
	t.Parallel()
	box := newBox(t, secret)

	first := box.Seal(t.Context(), plaintext, rowID)
	second := box.Seal(t.Context(), plaintext, rowID)

	assert.NotEqual(t, first, second)
}

func TestBox_OpenFails(t *testing.T) {
	t.Parallel()
	sealed := newBox(t, secret).Seal(t.Context(), plaintext, rowID)
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 0x01

	tests := map[string]struct {
		box            *secretbox.Box
		ciphertext     []byte
		additionalData []byte
	}{
		"wrong secret":          {box: newBox(t, otherSecret), ciphertext: sealed, additionalData: rowID},
		"wrong additional data": {box: newBox(t, secret), ciphertext: sealed, additionalData: []byte("another row")},
		"tampered ciphertext":   {box: newBox(t, secret), ciphertext: tampered, additionalData: rowID},
		"truncated ciphertext":  {box: newBox(t, secret), ciphertext: sealed[:4], additionalData: rowID},
		"empty ciphertext":      {box: newBox(t, secret), ciphertext: nil, additionalData: rowID},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.box.Open(t.Context(), tt.ciphertext, tt.additionalData)

			require.ErrorIs(t, err, secretbox.ErrOpen)
			assert.Nil(t, got)
		})
	}
}

func TestBox_ID(t *testing.T) {
	t.Parallel()

	id := newBox(t, secret).ID()

	assert.Len(t, id, 16)
	assert.Equal(t, id, newBox(t, secret).ID(), "the same secret has the same ID")
	assert.NotEqual(t, id, newBox(t, otherSecret).ID(), "another secret has another ID")
	assert.NotContains(t, secret, id)
	// Pinned, since stored IDs have to keep matching across releases.
	assert.Equal(t, "cacb272fd15fed43", id)
}

func TestNew_ShortSecret(t *testing.T) {
	t.Parallel()
	short := "too-short-to-be-a-secret"

	_, err := secretbox.New([]byte(short), noop.NewTracerProvider())

	require.ErrorIs(t, err, secretbox.ErrSecretTooShort)
	assert.NotContains(t, err.Error(), short)
}

func TestBox_Spans(t *testing.T) {
	t.Parallel()
	rec := telemetrytest.New(t)
	box, err := secretbox.New([]byte(secret), rec.TracerProvider())
	require.NoError(t, err)

	sealed := box.Seal(t.Context(), plaintext, rowID)
	_, err = box.Open(t.Context(), sealed, rowID)
	require.NoError(t, err)
	_, err = box.Open(t.Context(), sealed, []byte("another row"))
	require.ErrorIs(t, err, secretbox.ErrOpen)

	spans := rec.Spans()
	require.Len(t, spans, 3)
	seal, open, failed := spans[0], spans[1], spans[2]
	assert.Equal(t, "pkgsilo.secretbox.seal", seal.Name())
	assert.Equal(t, []attribute.KeyValue{attribute.Int("pkgsilo.secretbox.size", len(plaintext))}, seal.Attributes())
	assert.Equal(t, codes.Unset, seal.Status().Code)
	assert.Equal(t, "pkgsilo.secretbox.open", open.Name())
	assert.Equal(t, []attribute.KeyValue{attribute.Int("pkgsilo.secretbox.size", len(sealed))}, open.Attributes())
	assert.Equal(t, codes.Unset, open.Status().Code)
	assert.Equal(t, "pkgsilo.secretbox.open", failed.Name())
	assert.Equal(t, codes.Error, failed.Status().Code)
	assert.Equal(t, secretbox.ErrOpen.Error(), failed.Status().Description)
}
