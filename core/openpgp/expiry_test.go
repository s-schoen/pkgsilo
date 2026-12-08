package openpgp_test

import (
	"crypto"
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

// inAYear returns a time a year from now, cut to the second as a key holds it.
func inAYear() *time.Time {
	return new(time.Unix(time.Now().AddDate(1, 0, 0).Unix(), 0).UTC())
}

// TestKeys_ChangeExpiry checks that a changed key expires when asked, under the same fingerprint and user IDs, and
// round-trips through its serialization, while the key it was changed from stays as it was.
func TestKeys_ChangeExpiry(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		armored   []byte
		expiresAt *time.Time
	}{
		"an expired key, extended":            {armored: fixture(t, "expired.asc"), expiresAt: inAYear()},
		"an expired key, to never expire":     {armored: fixture(t, "expired.asc")},
		"a key that never expired, to expire": {armored: fixture(t, "rsa2048.asc"), expiresAt: inAYear()},
		"Ed25519, to expire":                  {armored: fixture(t, "ed25519.asc"), expiresAt: inAYear()},
		"RSA-4096 with a signing subkey, extended": {
			armored: fixture(t, "rsa4096-subkey.asc"), expiresAt: inAYear(),
		},
		"RSA-4096 with a signing subkey, to never": {armored: fixture(t, "rsa4096-subkey.asc")},
		"a user ID that only a revocation certifies, to expire": {
			armored: armoredRevocationOnly(t, "Second"), expiresAt: inAYear(),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			key, err := newKeys().Parse(t.Context(), tt.armored, nil)
			require.NoError(t, err)
			before := key.ExpiresAt()

			changed, err := newKeys().ChangeExpiry(t.Context(), key, tt.expiresAt)

			require.NoError(t, err)
			assert.Equal(t, tt.expiresAt, changed.ExpiresAt())
			assert.Equal(t, key.Fingerprint(), changed.Fingerprint())
			assert.Equal(t, key.Algorithm(), changed.Algorithm())
			assert.Equal(t, key.UserIDs(), changed.UserIDs())
			assert.Equal(t, before, key.ExpiresAt(), "the key changed from")
			private, err := changed.PrivateKey()
			require.NoError(t, err)
			again, err := newKeys().Parse(t.Context(), private, nil)
			require.NoError(t, err)
			assert.Equal(t, tt.expiresAt, again.ExpiresAt())
		})
	}
}

// TestKeys_ChangeExpiry_SelfSignatures checks the self-signatures of a changed key with two user IDs, a signing
// and an encryption subkey: each user ID's and the signing subkey's are new, with the expiry and SHA-512, and the
// encryption subkey's binding is the one it had.
func TestKeys_ChangeExpiry_SelfSignatures(t *testing.T) {
	t.Parallel()
	key := parsed(t, "rsa4096-subkey.asc")
	expiresAt := inAYear()
	start := time.Now().Add(-time.Second)

	changed, err := newKeys().ChangeExpiry(t.Context(), key, expiresAt)

	require.NoError(t, err)
	original, entity := keyRing(t, key)[0], keyRing(t, changed)[0]
	require.Len(t, entity.Identities, 2)
	for name, identity := range entity.Identities {
		signature := identity.SelfSignature
		assert.True(t, signature.CreationTime.After(start), "%s re-signed", name)
		assert.Equal(t, crypto.SHA512, signature.Hash, name)
		require.NotNil(t, signature.KeyLifetimeSecs, name)
		assert.Equal(t, *expiresAt,
			entity.PrimaryKey.CreationTime.Add(time.Duration(*signature.KeyLifetimeSecs)*time.Second).UTC(), name)
		assert.Equal(t, original.Identities[name].SelfSignature.FlagCertify, signature.FlagCertify, name)
		assert.Equal(t, original.Identities[name].SelfSignature.PreferredHash, signature.PreferredHash, name)
	}
	require.Len(t, entity.Subkeys, 2)
	for i, subkey := range entity.Subkeys {
		before := original.Subkeys[i].Sig
		if subkey.Sig.FlagSign {
			assert.True(t, subkey.Sig.CreationTime.After(start), "signing subkey re-bound")
			assert.Equal(t, *expiresAt,
				subkey.PublicKey.CreationTime.Add(time.Duration(*subkey.Sig.KeyLifetimeSecs)*time.Second).UTC())
			require.NotNil(t, subkey.Sig.EmbeddedSignature, "the back signature")
		} else {
			assert.Equal(t, before.CreationTime, subkey.Sig.CreationTime, "encryption subkey untouched")
			assert.Equal(t, before.KeyLifetimeSecs, subkey.Sig.KeyLifetimeSecs, "encryption subkey untouched")
		}
	}
}

// TestKeys_ChangeExpiry_RetiredSubkey checks that a changed key signs by the subkey that signed before, and that a
// signing subkey retired by letting it expire keeps its binding signature, so that it stays expired.
func TestKeys_ChangeExpiry_RetiredSubkey(t *testing.T) {
	t.Parallel()
	key, err := newKeys().Parse(t.Context(), armoredRetiredSubkey(t), nil)
	require.NoError(t, err)
	require.Equal(t, "ed25519", key.Algorithm())
	expiresAt := inAYear()

	changed, err := newKeys().ChangeExpiry(t.Context(), key, expiresAt)

	require.NoError(t, err)
	assert.Equal(t, "ed25519", changed.Algorithm())
	assert.Equal(t, expiresAt, changed.ExpiresAt())
	original, entity := keyRing(t, key)[0], keyRing(t, changed)[0]
	require.Len(t, entity.Subkeys, 2)
	retired := entity.Subkeys[0]
	assert.Equal(t, original.Subkeys[0].Sig.CreationTime, retired.Sig.CreationTime, "the retired subkey's binding")
	assert.True(t, retired.PublicKey.KeyExpired(retired.Sig, time.Now()), "the retired subkey stays expired")
}

// armoredRetiredSubkey returns an armored Ed25519 private key made three years ago with two signing subkeys: an
// RSA-2048 one, retired by letting it expire two years ago, and an Ed25519 one bound a year ago, which signs.
func armoredRetiredSubkey(t *testing.T) []byte {
	t.Helper()
	threeYearsAgo, aYearAgo := time.Now().AddDate(-3, 0, 0), time.Now().AddDate(-1, 0, 0)
	config := &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA, Time: func() time.Time { return threeYearsAgo }}

	return armoredEntity(t, config, func(e *pgp.Entity) {
		require.NoError(t, e.AddSigningSubkey(&packet.Config{
			Algorithm: packet.PubKeyAlgoRSA, RSABits: 2048, Time: func() time.Time { return threeYearsAgo },
			KeyLifetimeSecs: 365 * 24 * 60 * 60,
		}))
		require.NoError(t, e.AddSigningSubkey(&packet.Config{
			Algorithm: packet.PubKeyAlgoEdDSA, Time: func() time.Time { return aYearAgo },
		}))
	})
}

// TestKeys_ChangeExpiry_Refused checks the expiries and keys that ChangeExpiry refuses.
func TestKeys_ChangeExpiry_Refused(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		file      string
		expiresAt *time.Time
		err       error
	}{
		"an expiry in the past": {
			file: "rsa2048.asc", expiresAt: new(time.Now().Add(-time.Minute)), err: openpgp.ErrInvalidExpiry,
		},
		"an expiry now":               {file: "rsa2048.asc", expiresAt: new(time.Now()), err: openpgp.ErrInvalidExpiry},
		"a primary key that's a stub": {file: "subkeys-only.asc", expiresAt: inAYear(), err: openpgp.ErrCannotCertify},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := newKeys().ChangeExpiry(t.Context(), parsed(t, tt.file), tt.expiresAt)

			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestKeys_ChangeExpiry_Span checks the spans of an expiry change, and that of a refused one.
func TestKeys_ChangeExpiry_Span(t *testing.T) {
	t.Parallel()
	recorder := telemetrytest.New(t)
	keys := openpgp.NewKeys(recorder.TracerProvider())
	expiresAt := time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC)

	_, err := keys.ChangeExpiry(t.Context(), parsed(t, "expired.asc"), &expiresAt)
	require.NoError(t, err)
	_, err = keys.ChangeExpiry(t.Context(), parsed(t, "subkeys-only.asc"), nil)
	require.ErrorIs(t, err, openpgp.ErrCannotCertify)

	spans := recorder.Spans()
	require.Len(t, spans, 2)
	assert.Equal(t, "pkgsilo.openpgp.change_expiry", spans[0].Name())
	assert.ElementsMatch(t, []attribute.KeyValue{
		attribute.String("pkgsilo.openpgp.fingerprint", expiredFingerprint),
		attribute.String("pkgsilo.openpgp.expires_at", "2100-01-01T00:00:00Z"),
	}, spans[0].Attributes())
	assert.Equal(t, codes.Unset, spans[0].Status().Code)
	assert.ElementsMatch(t, []attribute.KeyValue{
		attribute.String("pkgsilo.openpgp.fingerprint", rsa4096Fingerprint),
		attribute.String("pkgsilo.openpgp.expires_at", "never"),
		attribute.Bool("pkgsilo.openpgp.invalid", true),
	}, spans[1].Attributes())
	assert.Equal(t, codes.Unset, spans[1].Status().Code)
}
