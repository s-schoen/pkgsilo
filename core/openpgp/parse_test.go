package openpgp_test

import (
	"bytes"
	"crypto"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/ProtonMail/go-crypto/openpgp/s2k"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/openpgp"
	"pkgsilo/test/telemetrytest"
)

// The fixtures' fingerprints, as gpg prints them. Rebuilding the fixtures with testdata/build.sh changes them.
const (
	rsa2048Fingerprint    = "CBB46867892401D020C1A4FFD986CB43D190A459"
	ed25519Fingerprint    = "1A2EE69566C72CF0A7F4D8DE6BA57A648C0BD345"
	rsa4096Fingerprint    = "955339531A1E2F888846FD0E4BE4C94C248E13F0"
	expiredFingerprint    = "7F664B9E9AF47F9572370EBD284559C6DA1F2FEB"
	passphraseFingerprint = "DC8C604E1571F22BA43118025DA040A3C929CA5A"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return b
}

func newKeys() *openpgp.Keys {
	return openpgp.NewKeys(noop.NewTracerProvider())
}

func date(year int, month time.Month, day int) *time.Time {
	return new(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

// TestKeys_Parse checks the fields of each key that the import accepts.
func TestKeys_Parse(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		file        string
		passphrase  string
		fingerprint string
		algorithm   string
		userIDs     []string
		expiresAt   *time.Time
	}{
		"RSA-2048": {
			file: "rsa2048.asc", fingerprint: rsa2048Fingerprint, algorithm: "rsa2048",
			userIDs: []string{"RSA 2048 <rsa2048@example.org>"},
		},
		"Ed25519": {
			file: "ed25519.asc", fingerprint: ed25519Fingerprint, algorithm: "ed25519",
			userIDs: []string{"Ed25519 <ed25519@example.org>"},
		},
		// The signing subkey expires a year before the primary key.
		"RSA-4096 with a signing subkey": {
			file: "rsa4096-subkey.asc", fingerprint: rsa4096Fingerprint, algorithm: "rsa4096",
			userIDs:   []string{"RSA 4096 <rsa4096@example.org>", "RSA 4096 Second <second@example.org>"},
			expiresAt: date(2024, time.December, 31),
		},
		"only the subkeys' secrets": {
			file: "subkeys-only.asc", fingerprint: rsa4096Fingerprint, algorithm: "rsa4096",
			userIDs:   []string{"RSA 4096 <rsa4096@example.org>", "RSA 4096 Second <second@example.org>"},
			expiresAt: date(2024, time.December, 31),
		},
		"expired": {
			file: "expired.asc", fingerprint: expiredFingerprint, algorithm: "rsa2048",
			userIDs: []string{"Expired <expired@example.org>"}, expiresAt: date(2024, time.December, 31),
		},
		"protected by a passphrase": {
			file: "passphrase.asc", passphrase: "correct horse battery staple", fingerprint: passphraseFingerprint,
			algorithm: "rsa2048", userIDs: []string{"Passphrase <passphrase@example.org>"},
		},
		"a passphrase for an unprotected key": {
			file: "rsa2048.asc", passphrase: "unused", fingerprint: rsa2048Fingerprint, algorithm: "rsa2048",
			userIDs: []string{"RSA 2048 <rsa2048@example.org>"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			key, err := newKeys().Parse(t.Context(), fixture(t, tt.file), []byte(tt.passphrase))

			require.NoError(t, err)
			assert.Equal(t, tt.fingerprint, key.Fingerprint())
			assert.Equal(t, tt.algorithm, key.Algorithm())
			assert.Equal(t, tt.userIDs, key.UserIDs())
			assert.Equal(t, tt.expiresAt, key.ExpiresAt())
		})
	}
}

// TestKeys_Parse_Refused checks that each key that the import refuses fails with ErrInvalid and the sentinel that
// tells why, and a text that says so.
func TestKeys_Parse_Refused(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		armored    []byte
		passphrase string
		reason     error
		text       string
	}{
		"DSA": {
			armored: fixture(t, "dsa.asc"), reason: openpgp.ErrUnsupportedAlgorithm, text: "the signing key is dsa2048",
		},
		"NIST P-256": {
			armored: fixture(t, "p256.asc"), reason: openpgp.ErrUnsupportedAlgorithm,
			text: "the signing key is ecdsa-p256",
		},
		"Ed448, a v5 key from GnuPG": {
			armored: fixture(t, "ed448.asc"), reason: openpgp.ErrUnsupportedVersion, text: "v5 key",
		},
		"Ed448 in a v4 key": {
			armored: armoredEntity(t, &packet.Config{Algorithm: packet.PubKeyAlgoEd448}),
			reason:  openpgp.ErrUnsupportedAlgorithm, text: "the signing key is ed448",
		},
		"RSA-1024": {
			armored: armoredEntity(t, &packet.Config{Algorithm: packet.PubKeyAlgoRSA, RSABits: 1024}),
			reason:  openpgp.ErrUnsupportedAlgorithm, text: "the signing key is rsa1024",
		},
		"v6": {armored: fixture(t, "v6.asc"), reason: openpgp.ErrUnsupportedVersion, text: "v6 key"},
		"v3": {armored: armoredV3(t), reason: openpgp.ErrUnsupportedVersion, text: "v3 key"},
		"revoked": {
			armored: fixture(t, "revoked.asc"), reason: openpgp.ErrRevoked, text: "the key is revoked",
		},
		"no passphrase": {
			armored: fixture(t, "passphrase.asc"), reason: openpgp.ErrPassphrase, text: "none was given",
		},
		"a wrong passphrase": {
			armored: fixture(t, "passphrase.asc"), passphrase: "wrong", reason: openpgp.ErrPassphrase,
			text: "the passphrase doesn't decrypt the key",
		},
		"public only": {
			armored: fixture(t, "public-only.asc"), reason: openpgp.ErrNoSecretKey, text: "a private key is needed",
		},
		"public packets in a private key block": {
			armored: rearmor(t, fixture(t, "public-only.asc"), pgp.PrivateKeyType), reason: openpgp.ErrNoSecretKey,
			text: "no secret key material",
		},
		"a user ID that only a revocation certifies": {
			armored: armoredRevocationOnly(t), reason: openpgp.ErrMalformed,
			text: "the primary user ID has no self-signature",
		},
		"two keys in one block": {
			armored: fixture(t, "two-keys.asc"), reason: openpgp.ErrNotOneKey, text: "more than one key",
		},
		"two blocks": {
			armored: append(fixture(t, "rsa2048.asc"), fixture(t, "ed25519.asc")...),
			reason:  openpgp.ErrNotOneKey, text: "2 armored blocks",
		},
		"no armor": {
			armored: []byte("not a key"), reason: openpgp.ErrMalformed, text: "no armored OpenPGP block",
		},
		"broken armor": {
			armored: []byte("-----BEGIN PGP PRIVATE KEY BLOCK-----\n\n!!!\n-----END PGP PRIVATE KEY BLOCK-----\n"),
			reason:  openpgp.ErrMalformed,
		},
		"a signature block": {
			armored: armorPackets(t, "PGP SIGNATURE", nil), reason: openpgp.ErrMalformed,
			text: `"PGP SIGNATURE" block`,
		},
		"an empty key block": {
			armored: armorPackets(t, pgp.PrivateKeyType, nil), reason: openpgp.ErrNotOneKey, text: "no key",
		},
		"too long": {
			armored: append(fixture(t, "rsa2048.asc"), bytes.Repeat([]byte(" "), openpgp.MaxArmoredSize)...),
			reason:  openpgp.ErrLimitExceeded, text: "longer than",
		},
		"too many user IDs": {
			armored: armoredEntity(t, &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA}, func(e *pgp.Entity) {
				for i := range openpgp.MaxUserIDs {
					require.NoError(t, e.AddUserId("User", "", "user"+strings.Repeat("x", i)+"@example.org", nil))
				}
			}),
			reason: openpgp.ErrLimitExceeded, text: "user IDs",
		},
		"too many subkeys": {
			armored: armoredEntity(t, &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA}, func(e *pgp.Entity) {
				for range openpgp.MaxSubkeys + 1 {
					require.NoError(t, e.AddSigningSubkey(&packet.Config{Algorithm: packet.PubKeyAlgoEdDSA}))
				}
			}),
			reason: openpgp.ErrLimitExceeded, text: "subkeys",
		},
		"Argon2 past the memory cap": {
			armored: armoredProtected(t, &s2k.Argon2Config{
				NumberOfPasses: 1, DegreeOfParallelism: 1, Memory: 2 << openpgp.MaxArgon2MemoryExponent,
			}),
			passphrase: "secret", reason: openpgp.ErrLimitExceeded, text: "Argon2",
		},
		"Argon2 past the passes cap": {
			armored: armoredProtected(t, &s2k.Argon2Config{
				NumberOfPasses: openpgp.MaxArgon2Passes + 1, DegreeOfParallelism: 1, Memory: 64,
			}),
			passphrase: "secret", reason: openpgp.ErrLimitExceeded, text: "Argon2",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder := telemetrytest.New(t)

			_, err := openpgp.NewKeys(recorder.TracerProvider()).Parse(t.Context(), tt.armored, []byte(tt.passphrase))

			require.ErrorIs(t, err, openpgp.ErrInvalid)
			require.ErrorIs(t, err, tt.reason)
			assert.Contains(t, err.Error(), tt.text)
			spans := recorder.Spans()
			require.Len(t, spans, 1)
			assert.Equal(t, "pkgsilo.openpgp.parse", spans[0].Name())
			assert.ElementsMatch(t, []attribute.KeyValue{
				attribute.Int("pkgsilo.openpgp.size", len(tt.armored)),
				attribute.Bool("pkgsilo.openpgp.invalid", true),
			}, spans[0].Attributes())
			assert.Equal(t, codes.Unset, spans[0].Status().Code)
		})
	}
}

// TestKeys_Parse_Argon2WithinTheCaps checks that a key protected with Argon2 at the caps decrypts.
func TestKeys_Parse_Argon2WithinTheCaps(t *testing.T) {
	t.Parallel()
	armored := armoredProtected(t, &s2k.Argon2Config{
		NumberOfPasses: openpgp.MaxArgon2Passes, DegreeOfParallelism: 4, Memory: 1 << openpgp.MaxArgon2MemoryExponent,
	})

	key, err := newKeys().Parse(t.Context(), armored, []byte("secret"))

	require.NoError(t, err)
	assert.Equal(t, "ed25519", key.Algorithm())
}

// TestKeys_Parse_Span checks the span of a key that parses.
func TestKeys_Parse_Span(t *testing.T) {
	t.Parallel()
	recorder := telemetrytest.New(t)
	armored := fixture(t, "rsa2048.asc")

	_, err := openpgp.NewKeys(recorder.TracerProvider()).Parse(t.Context(), armored, nil)

	require.NoError(t, err)
	spans := recorder.Spans()
	require.Len(t, spans, 1)
	assert.Equal(t, "pkgsilo.openpgp.parse", spans[0].Name())
	assert.ElementsMatch(t, []attribute.KeyValue{
		attribute.Int("pkgsilo.openpgp.size", len(armored)),
		attribute.String("pkgsilo.openpgp.fingerprint", rsa2048Fingerprint),
		attribute.String("pkgsilo.openpgp.algorithm", "rsa2048"),
	}, spans[0].Attributes())
	assert.Equal(t, codes.Unset, spans[0].Status().Code)
}

// TestKey_PrivateKey_KeepsTheKeyAsImported checks that an unprotected key serializes to the packets it was imported
// from, every user ID, subkey and signature included, and parses again.
func TestKey_PrivateKey_KeepsTheKeyAsImported(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"rsa2048.asc", "ed25519.asc", "rsa4096-subkey.asc", "subkeys-only.asc"} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			imported := fixture(t, file)
			key, err := newKeys().Parse(t.Context(), imported, nil)
			require.NoError(t, err)

			private, err := key.PrivateKey()

			require.NoError(t, err)
			assert.Equal(t, packets(t, imported, pgp.PrivateKeyType), packets(t, private, pgp.PrivateKeyType))
			again, err := newKeys().Parse(t.Context(), private, nil)
			require.NoError(t, err)
			assert.Equal(t, key.Fingerprint(), again.Fingerprint())
			assert.Equal(t, key.UserIDs(), again.UserIDs())
			assert.Equal(t, key.ExpiresAt(), again.ExpiresAt())
		})
	}
}

// TestKeys_Parse_PublicPrimaryKey checks a private key whose primary key is a public key packet, as RFC 9580 lets
// a secret key hold one whose secret is kept elsewhere: it parses like the same key with a GnuPG stub, serializes
// to the packets it was imported from, and can't change its expiry.
func TestKeys_Parse_PublicPrimaryKey(t *testing.T) {
	t.Parallel()
	stub := parsed(t, "subkeys-only.asc")
	imported := withPublicPrimaryKey(t, fixture(t, "subkeys-only.asc"))

	key, err := newKeys().Parse(t.Context(), imported, nil)

	require.NoError(t, err)
	assert.Equal(t, stub.Fingerprint(), key.Fingerprint())
	assert.Equal(t, stub.Algorithm(), key.Algorithm())
	assert.Equal(t, stub.UserIDs(), key.UserIDs())
	assert.Equal(t, stub.ExpiresAt(), key.ExpiresAt())
	private, err := key.PrivateKey()
	require.NoError(t, err)
	assert.Equal(t, packets(t, imported, pgp.PrivateKeyType), packets(t, private, pgp.PrivateKeyType))
	_, err = newKeys().ChangeExpiry(t.Context(), key, inAYear())
	require.ErrorIs(t, err, openpgp.ErrCannotCertify)
}

// TestKey_PrivateKey_Decrypted checks that a protected key is stored without its passphrase.
func TestKey_PrivateKey_Decrypted(t *testing.T) {
	t.Parallel()
	key, err := newKeys().Parse(t.Context(), fixture(t, "passphrase.asc"), []byte("correct horse battery staple"))
	require.NoError(t, err)

	private, err := key.PrivateKey()

	require.NoError(t, err)
	again, err := newKeys().Parse(t.Context(), private, nil)
	require.NoError(t, err)
	assert.Equal(t, passphraseFingerprint, again.Fingerprint())
}

// TestKey_PublicKey checks that the public key is what gpg exports for the key, with no private key material.
func TestKey_PublicKey(t *testing.T) {
	t.Parallel()
	key, err := newKeys().Parse(t.Context(), fixture(t, "rsa2048.asc"), nil)
	require.NoError(t, err)

	public, err := key.PublicKey()

	require.NoError(t, err)
	assert.Equal(t, packets(t, fixture(t, "public-only.asc"), pgp.PublicKeyType), packets(t, public, pgp.PublicKeyType))
}

// armoredEntity returns an armored private key that go-crypto generates for config, without its encryption
// subkey, after changes, for keys that GnuPG doesn't make.
func armoredEntity(t *testing.T, config *packet.Config, changes ...func(*pgp.Entity)) []byte {
	t.Helper()

	entity, err := pgp.NewEntity("Test", "", "test@example.org", config)
	require.NoError(t, err)
	entity.Subkeys = nil
	for _, change := range changes {
		change(entity)
	}

	var body bytes.Buffer
	require.NoError(t, entity.SerializePrivateWithoutSigning(&body, config))

	return armorPackets(t, pgp.PrivateKeyType, body.Bytes())
}

// armoredProtected returns an armored Ed25519 private key protected by the passphrase "secret" with Argon2.
func armoredProtected(t *testing.T, argon2 *s2k.Argon2Config) []byte {
	t.Helper()

	return armoredEntity(t, &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA}, func(e *pgp.Entity) {
		require.NoError(t, e.EncryptPrivateKeys([]byte("secret"), &packet.Config{
			AEADConfig: &packet.AEADConfig{},
			S2KConfig:  &s2k.Config{S2KMode: s2k.Argon2S2K, Argon2Config: argon2},
		}))
	})
}

// armoredRevocationOnly returns an armored Ed25519 private key with a signing subkey, made two days ago, whose user
// ID Test <test@example.org> only a certification revocation certifies, which has expired, and whose user IDs
// selfSigned each have a self-signature.
func armoredRevocationOnly(t *testing.T, selfSigned ...string) []byte {
	t.Helper()
	twoDaysAgo := time.Now().Add(-48 * time.Hour)
	config := &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA, Time: func() time.Time { return twoDaysAgo }}

	return armoredEntity(t, config, func(e *pgp.Entity) {
		require.NoError(t, e.AddSigningSubkey(config))
		for _, name := range selfSigned {
			require.NoError(t, e.AddUserId(name, "", "", config))
		}
		lifetime := uint32(60)
		revocation := &packet.Signature{
			SigType: packet.SigTypeCertificationRevocation, PubKeyAlgo: e.PrimaryKey.PubKeyAlgo,
			Hash: crypto.SHA512, CreationTime: twoDaysAgo, SigLifetimeSecs: &lifetime,
			IssuerKeyId: &e.PrimaryKey.KeyId,
		}
		identity := e.Identities["Test <test@example.org>"]
		require.NoError(t, revocation.SignUserId(identity.Name, e.PrimaryKey, e.PrivateKey, config))
		identity.SelfSignature = nil
		identity.Signatures = []*packet.Signature{revocation}
		identity.Revocations = []*packet.Signature{revocation}
	})
}

// withPublicPrimaryKey returns the private key block armored with its primary key as a public key packet.
func withPublicPrimaryKey(t *testing.T, armored []byte) []byte {
	t.Helper()

	entities, err := pgp.ReadArmoredKeyRing(bytes.NewReader(armored))
	require.NoError(t, err)
	var body bytes.Buffer
	require.NoError(t, entities[0].PrimaryKey.Serialize(&body))
	for _, p := range packets(t, armored, pgp.PrivateKeyType)[1:] {
		require.NoError(t, p.Serialize(&body))
	}

	return armorPackets(t, pgp.PrivateKeyType, body.Bytes())
}

// armoredV3 returns an armored secret key packet of version 3, which nothing makes any more.
func armoredV3(t *testing.T) []byte {
	t.Helper()

	var body bytes.Buffer
	v3 := &packet.OpaquePacket{Tag: 5, Contents: append([]byte{3}, make([]byte, 16)...)}
	require.NoError(t, v3.Serialize(&body))

	return armorPackets(t, pgp.PrivateKeyType, body.Bytes())
}

// rearmor returns the packets of armored in a block of another type.
func rearmor(t *testing.T, armored []byte, blockType string) []byte {
	t.Helper()

	block, err := armor.Decode(bytes.NewReader(armored))
	require.NoError(t, err)
	body, err := io.ReadAll(block.Body)
	require.NoError(t, err)

	return armorPackets(t, blockType, body)
}

func armorPackets(t *testing.T, blockType string, body []byte) []byte {
	t.Helper()

	var buf bytes.Buffer
	w, err := armor.Encode(&buf, blockType, nil)
	require.NoError(t, err)
	_, err = w.Write(body)
	require.NoError(t, err)
	require.NoError(t, w.Close())

	return buf.Bytes()
}

// packets returns the tags and contents of the packets of armored, which has to be a block of blockType: the
// packets without their headers, which gpg writes in the old format and go-crypto in the new one.
func packets(t *testing.T, armored []byte, blockType string) []packet.OpaquePacket {
	t.Helper()

	block, err := armor.Decode(bytes.NewReader(armored))
	require.NoError(t, err)
	require.Equal(t, blockType, block.Type)
	reader := packet.NewOpaqueReader(block.Body)
	var got []packet.OpaquePacket
	for {
		p, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		require.NoError(t, err)
		got = append(got, packet.OpaquePacket{Tag: p.Tag, Contents: p.Contents})
	}
}
