package openpgp_test

import (
	"bytes"
	"context"
	"crypto"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"pkgsilo/core/openpgp"
	"pkgsilo/test/telemetrytest"
)

// release is a message to sign, shaped like the start of a Release file.
const release = "Origin: pkgsilo\nSuite: stable\n-Dashed: line\nDate: Mon, 07 Dec 2026 00:00:00 UTC\n"

// generated returns an RSA-4096 key that Generate makes, once for every test, since each takes seconds.
var generated = sync.OnceValues(func() (*openpgp.Key, error) {
	return newKeys().Generate(context.Background(),
		openpgp.GenerateParams{Name: "Generated", Email: "generated@example.org"})
})

func generatedKey(t *testing.T) *openpgp.Key {
	t.Helper()
	key, err := generated()
	require.NoError(t, err)

	return key
}

// parsed returns the fixture file, parsed.
func parsed(t *testing.T, file string) *openpgp.Key {
	t.Helper()
	key, err := newKeys().Parse(t.Context(), fixture(t, file), nil)
	require.NoError(t, err)

	return key
}

// extended returns the fixture file, parsed and extended to expire in a year.
func extended(t *testing.T, file string) *openpgp.Key {
	t.Helper()
	key, err := newKeys().ChangeExpiry(t.Context(), parsed(t, file), new(time.Now().AddDate(1, 0, 0)))
	require.NoError(t, err)

	return key
}

// signingKeys returns the keys each test signs with, by name, and whether a subkey signs for each.
func signingKeys(t *testing.T) map[string]struct {
	key    *openpgp.Key
	subkey bool
} {
	t.Helper()

	return map[string]struct {
		key    *openpgp.Key
		subkey bool
	}{
		"generated RSA-4096": {key: generatedKey(t)},
		"RSA-2048":           {key: parsed(t, "rsa2048.asc")},
		"Ed25519":            {key: parsed(t, "ed25519.asc")},
		"RSA-4096 with a signing subkey, extended": {key: extended(t, "rsa4096-subkey.asc"), subkey: true},
		"expired, extended":                        {key: extended(t, "expired.asc")},
	}
}

// keyRing returns key's public key as a key ring.
func keyRing(t *testing.T, key *openpgp.Key) pgp.EntityList {
	t.Helper()
	public, err := key.PublicKey()
	require.NoError(t, err)
	ring, err := pgp.ReadArmoredKeyRing(bytes.NewReader(public))
	require.NoError(t, err)

	return ring
}

// readSignature reads a signature packet from r.
func readSignature(t *testing.T, r io.Reader) *packet.Signature {
	t.Helper()
	p, err := packet.Read(r)
	require.NoError(t, err)
	signature, ok := p.(*packet.Signature)
	require.True(t, ok, "a %T, not a signature", p)

	return signature
}

// assertSignature checks that signature is a SHA-512 signature of sigType by key's signing key: a subkey if subkey,
// else the primary key.
func assertSignature(t *testing.T, signature *packet.Signature, sigType packet.SignatureType, key *openpgp.Key,
	subkey bool,
) {
	t.Helper()
	primary := keyRing(t, key)[0].PrimaryKey
	assert.Equal(t, crypto.SHA512, signature.Hash)
	assert.Equal(t, sigType, signature.SigType)
	require.NotNil(t, signature.IssuerKeyId)
	assert.Equal(t, !subkey, *signature.IssuerKeyId == primary.KeyId, "issued by the primary key")
}

// TestKeys_Clearsign checks that a clearsigned message holds the message and verifies with the key's public key.
func TestKeys_Clearsign(t *testing.T) {
	t.Parallel()
	for name, tt := range signingKeys(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			signed, err := newKeys().Clearsign(t.Context(), tt.key, []byte(release))

			require.NoError(t, err)
			assert.Contains(t, string(signed), "-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA512\n\n")
			assert.Contains(t, string(signed), "\n- -Dashed: line\n", "dash-escaped")
			block, rest := clearsign.Decode(signed)
			require.NotNil(t, block)
			assert.Empty(t, rest)
			assert.Contains(t, string(signed), "UTC\n-----BEGIN PGP SIGNATURE-----\n", "no blank line")
			assert.Regexp(t, `\n=[A-Za-z0-9+/]{4}\n-----END PGP SIGNATURE-----\n$`, string(signed),
				"the armor ends with a checksum and a line break, without which gpgv fails")
			// As with gpg --clearsign, the message's last line break belongs to the armor.
			assert.Equal(t, strings.TrimSuffix(release, "\n"), string(block.Plaintext))
			_, err = block.VerifySignature(keyRing(t, tt.key), nil)
			require.NoError(t, err)
			// Verifying read the signature's armor, so it's decoded again.
			block, _ = clearsign.Decode(signed)
			assertSignature(t, readSignature(t, block.ArmoredSignature.Body), packet.SigTypeText, tt.key, tt.subkey)
		})
	}
}

// TestKeys_DetachSign checks that a detached signature is armored, binary and verifies with the key's public key.
func TestKeys_DetachSign(t *testing.T) {
	t.Parallel()
	for name, tt := range signingKeys(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			signed, err := newKeys().DetachSign(t.Context(), tt.key, []byte(release))

			require.NoError(t, err)
			_, err = pgp.CheckArmoredDetachedSignature(keyRing(t, tt.key), bytes.NewReader([]byte(release)),
				bytes.NewReader(signed), nil)
			require.NoError(t, err)
			block, err := armor.Decode(bytes.NewReader(signed))
			require.NoError(t, err)
			assert.Equal(t, pgp.SignatureType, block.Type)
			assertSignature(t, readSignature(t, block.Body), packet.SigTypeBinary, tt.key, tt.subkey)
		})
	}
}

// TestKeys_Sign_Expired checks that an expired key signs nothing: the primary key's expiry and the signing subkey's
// count alike.
func TestKeys_Sign_Expired(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"expired.asc", "rsa4096-subkey.asc"} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			key := parsed(t, file)

			_, clearsignErr := newKeys().Clearsign(t.Context(), key, []byte(release))
			_, detachErr := newKeys().DetachSign(t.Context(), key, []byte(release))

			require.ErrorIs(t, clearsignErr, openpgp.ErrKeyExpired)
			require.ErrorIs(t, detachErr, openpgp.ErrKeyExpired)
		})
	}
}

// TestKeys_Sign_Span checks the spans of signing, and that of a failed signature.
func TestKeys_Sign_Span(t *testing.T) {
	t.Parallel()
	recorder := telemetrytest.New(t)
	keys := openpgp.NewKeys(recorder.TracerProvider())

	_, err := keys.Clearsign(t.Context(), parsed(t, "rsa2048.asc"), []byte(release))
	require.NoError(t, err)
	_, err = keys.DetachSign(t.Context(), parsed(t, "expired.asc"), []byte(release))
	require.ErrorIs(t, err, openpgp.ErrKeyExpired)

	spans := recorder.Spans()
	require.Len(t, spans, 2)
	assert.Equal(t, "pkgsilo.openpgp.sign", spans[0].Name())
	assert.ElementsMatch(t, []attribute.KeyValue{
		attribute.String("pkgsilo.openpgp.signature", "clearsigned"),
		attribute.String("pkgsilo.openpgp.fingerprint", rsa2048Fingerprint),
		attribute.String("pkgsilo.openpgp.algorithm", "rsa2048"),
	}, spans[0].Attributes())
	assert.Equal(t, codes.Unset, spans[0].Status().Code)
	assert.Equal(t, "pkgsilo.openpgp.sign", spans[1].Name())
	assert.ElementsMatch(t, []attribute.KeyValue{
		attribute.String("pkgsilo.openpgp.signature", "detached"),
		attribute.String("pkgsilo.openpgp.fingerprint", expiredFingerprint),
		attribute.String("pkgsilo.openpgp.algorithm", "rsa2048"),
	}, spans[1].Attributes())
	assert.Equal(t, codes.Error, spans[1].Status().Code)
}
