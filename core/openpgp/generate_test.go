package openpgp_test

import (
	"bytes"
	"crypto"
	"math"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"pkgsilo/core/openpgp"
	"pkgsilo/test/telemetrytest"
)

// TestKeys_Generate checks a generated key: RSA-4096 with a primary key that certifies and signs with SHA-512, no
// subkeys, the user ID and expiry asked for, and a round trip through its serialization.
func TestKeys_Generate(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		params    openpgp.GenerateParams
		userID    string
		expiresAt *time.Time
	}{
		"with an email and an expiry": {
			params: openpgp.GenerateParams{
				Name: "Example Releases", Email: "releases@example.org",
				ExpiresAt: new(time.Now().Add(48*time.Hour + 500*time.Millisecond)),
			},
			userID: "Example Releases <releases@example.org>",
		},
		"a name only, never expiring": {
			params: openpgp.GenerateParams{Name: "Example Releases"},
			userID: "Example Releases",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder := telemetrytest.New(t)

			key, err := openpgp.NewKeys(recorder.TracerProvider()).Generate(t.Context(), tt.params)

			require.NoError(t, err)
			assert.Equal(t, "rsa4096", key.Algorithm())
			assert.Equal(t, []string{tt.userID}, key.UserIDs())
			if tt.params.ExpiresAt == nil {
				assert.Nil(t, key.ExpiresAt())
			} else {
				require.NotNil(t, key.ExpiresAt())
				assert.Equal(t, tt.params.ExpiresAt.Unix(), key.ExpiresAt().Unix())
			}
			assertGenerated(t, key)
			spans := recorder.Spans()
			require.Len(t, spans, 1)
			assert.Equal(t, "pkgsilo.openpgp.generate", spans[0].Name())
			assert.ElementsMatch(t, []attribute.KeyValue{
				attribute.String("pkgsilo.openpgp.fingerprint", key.Fingerprint()),
				attribute.String("pkgsilo.openpgp.algorithm", "rsa4096"),
			}, spans[0].Attributes())
			assert.Equal(t, codes.Unset, spans[0].Status().Code)
		})
	}
}

// assertGenerated checks the packets of a generated key, as go-crypto reads them back from its armored private
// key, and that the key parses again with the same fields.
func assertGenerated(t *testing.T, key *openpgp.Key) {
	t.Helper()

	private, err := key.PrivateKey()
	require.NoError(t, err)
	entities, err := pgp.ReadArmoredKeyRing(bytes.NewReader(private))
	require.NoError(t, err)
	require.Len(t, entities, 1)
	entity := entities[0]
	assert.Equal(t, 4, entity.PrimaryKey.Version)
	assert.Empty(t, entity.Subkeys, "no encryption subkey")
	assert.False(t, entity.PrivateKey.Encrypted)
	selfSignature, _ := entity.PrimarySelfSignature()
	require.NotNil(t, selfSignature)
	assert.True(t, selfSignature.FlagsValid)
	assert.True(t, selfSignature.FlagSign)
	assert.True(t, selfSignature.FlagCertify)
	assert.False(t, selfSignature.FlagEncryptCommunications)
	assert.False(t, selfSignature.FlagEncryptStorage)
	assert.Equal(t, crypto.SHA512, selfSignature.Hash)
	bits, err := entity.PrimaryKey.BitLength()
	require.NoError(t, err)
	assert.Equal(t, uint16(4096), bits)
	_, canEncrypt := entity.EncryptionKey(time.Now())
	assert.False(t, canEncrypt)

	again, err := newKeys().Parse(t.Context(), private, nil)
	require.NoError(t, err)
	assert.Equal(t, key.Fingerprint(), again.Fingerprint())
	assert.Equal(t, key.Algorithm(), again.Algorithm())
	assert.Equal(t, key.UserIDs(), again.UserIDs())
	assert.Equal(t, key.ExpiresAt(), again.ExpiresAt())

	public, err := key.PublicKey()
	require.NoError(t, err)
	publics, err := pgp.ReadArmoredKeyRing(bytes.NewReader(public))
	require.NoError(t, err)
	require.Len(t, publics, 1)
	assert.Nil(t, publics[0].PrivateKey)
	assert.Equal(t, entity.PrimaryKey.Fingerprint, publics[0].PrimaryKey.Fingerprint)
	assert.Equal(t, packet.PubKeyAlgoRSA, publics[0].PrimaryKey.PubKeyAlgo)
}

// TestKeys_Generate_Refused checks that params that can't make a key fail before generating one, with an error
// that says why.
func TestKeys_Generate_Refused(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		params openpgp.GenerateParams
		want   error
		text   string
	}{
		"no name":             {params: name(" "), want: openpgp.ErrInvalidUserID, text: "empty"},
		"a control character": {params: name("A\nB"), want: openpgp.ErrInvalidUserID, text: "control"},
		"a NUL":               {params: name("A\x00B"), want: openpgp.ErrInvalidUserID, text: "control"},
		"invalid UTF-8":       {params: name("A\xffB"), want: openpgp.ErrInvalidUserID, text: "UTF-8"},
		"an angle bracket":    {params: name("A <B"), want: openpgp.ErrInvalidUserID, text: "<"},
		"a parenthesis":       {params: name("A (B)"), want: openpgp.ErrInvalidUserID, text: "("},
		"an invalid email": {
			params: openpgp.GenerateParams{Name: "A", Email: "not an address"}, want: openpgp.ErrInvalidUserID,
			text: "email",
		},
		"an email with a name": {
			params: openpgp.GenerateParams{Name: "A", Email: "B <b@example.org>"}, want: openpgp.ErrInvalidUserID,
			text: "email",
		},
		"an email with a comment": {
			params: openpgp.GenerateParams{Name: "A", Email: "b@example.org (B)"}, want: openpgp.ErrInvalidUserID,
			text: "email",
		},
		"an expiry in the past": {
			params: openpgp.GenerateParams{Name: "A", ExpiresAt: new(time.Now().Add(-time.Hour))},
			want:   openpgp.ErrInvalidExpiry, text: "future",
		},
		"an expiry now": {
			params: openpgp.GenerateParams{Name: "A", ExpiresAt: new(time.Now())},
			want:   openpgp.ErrInvalidExpiry, text: "future",
		},
		// The subtest runs well after the table is built, next to tests that generate keys: the day keeps the
		// expiry past the bound, however long it waits.
		"an expiry past what a key holds": {
			params: openpgp.GenerateParams{
				Name: "A", ExpiresAt: new(time.Now().Add(time.Duration(math.MaxUint32)*time.Second + 24*time.Hour)),
			},
			want: openpgp.ErrInvalidExpiry, text: "years ahead",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder := telemetrytest.New(t)

			_, err := openpgp.NewKeys(recorder.TracerProvider()).Generate(t.Context(), tt.params)

			require.ErrorIs(t, err, tt.want)
			assert.Contains(t, err.Error(), tt.text)
			spans := recorder.Spans()
			require.Len(t, spans, 1)
			assert.Equal(t, []attribute.KeyValue{attribute.Bool("pkgsilo.openpgp.invalid", true)},
				spans[0].Attributes())
			assert.Equal(t, codes.Unset, spans[0].Status().Code)
		})
	}
}

// TestGenerateParams_UserID checks the user IDs that valid params make.
func TestGenerateParams_UserID(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		params openpgp.GenerateParams
		want   string
	}{
		"name and email": {
			params: openpgp.GenerateParams{Name: "Jane Doe", Email: "jane@example.org"},
			want:   "Jane Doe <jane@example.org>",
		},
		"name only":           {params: name("Jane Doe"), want: "Jane Doe"},
		"non-ASCII name":      {params: name("Jürgen Müller"), want: "Jürgen Müller"},
		"punctuation in name": {params: name("Example, Inc. Releases"), want: "Example, Inc. Releases"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.params.UserID()

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func name(name string) openpgp.GenerateParams {
	return openpgp.GenerateParams{Name: name}
}
