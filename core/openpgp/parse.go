package openpgp

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// The caps on what Parse reads, against hostile input. Real keys stay far below them: an RSA-4096 key with three
// subkeys and two user IDs takes 12 KiB of armored text.
const (
	// MaxArmoredSize is the most bytes of armored text.
	MaxArmoredSize = 1 << 20
	// MaxPackets is the most packets in a key, signatures included.
	MaxPackets = 4096
	// MaxUserIDs is the most user IDs of a key.
	MaxUserIDs = 64
	// MaxSubkeys is the most subkeys of a key.
	MaxSubkeys = 64
	// MaxArgon2MemoryExponent caps the memory that decrypting a key protected with Argon2 takes, at 2^16 KiB
	// (64 MiB): RFC 9580's second recommendation. The first, 2 GiB, would let one import exhaust the server.
	MaxArgon2MemoryExponent = 16
	// MaxArgon2Passes caps the passes of Argon2, at RFC 9580's second recommendation.
	MaxArgon2Passes = 3
)

var (
	// ErrInvalid is wrapped, together with one of the sentinels below, by every error of Parse about the text.
	ErrInvalid = errors.New("invalid OpenPGP key")
	// ErrLimitExceeded is wrapped by the errors for a text past one of the caps.
	ErrLimitExceeded = errors.New("limit exceeded")
	// ErrMalformed is wrapped by the errors for a text that isn't an armored OpenPGP key.
	ErrMalformed = errors.New("malformed key")
	// ErrNotOneKey is wrapped by the errors for a text with no key or several keys.
	ErrNotOneKey = errors.New("not exactly one key")
	// ErrUnsupportedVersion is wrapped by the errors for a key that isn't a v4 key, such as v3, v5 or v6.
	ErrUnsupportedVersion = errors.New("unsupported key version")
	// ErrRevoked is wrapped by the errors for a revoked key.
	ErrRevoked = errors.New("revoked key")
	// ErrNoSecretKey is wrapped by the errors for a key with no secret material for a valid key that can sign.
	ErrNoSecretKey = errors.New("no secret signing key")
	// ErrUnsupportedAlgorithm is wrapped by the errors for a signing key that isn't RSA of at least 2048 bits or
	// Ed25519.
	ErrUnsupportedAlgorithm = errors.New("unsupported algorithm")
	// ErrPassphrase is wrapped by the errors for a protected key whose passphrase is missing or wrong.
	ErrPassphrase = errors.New("wrong passphrase")
)

// invalid returns an error that wraps ErrInvalid and reason, with a text such as
// `invalid OpenPGP key: revoked key: …`.
func invalid(reason error, format string, args ...any) error {
	return fmt.Errorf("%w: %w: %s", ErrInvalid, reason, fmt.Sprintf(format, args...))
}

// minRSABits is the least size of an accepted RSA modulus: apt's sqv rejects smaller ones.
const minRSABits = 2048

// The tags of the packets that make up a key, RFC 9580 section 5.
const (
	tagSecretKey    = 5
	tagPublicKey    = 6
	tagSecretSubkey = 7
	tagUserID       = 13
	tagPublicSubkey = 14
)

// armorBegin starts every armored block.
const armorBegin = "-----BEGIN PGP "

func parse(armored, passphrase []byte) (*Key, error) {
	body, err := dearmor(armored)
	if err != nil {
		return nil, err
	}
	userIDs, err := scan(body)
	if err != nil {
		return nil, err
	}
	entity, err := pgp.ReadEntity(packet.NewReader(bytes.NewReader(body)))
	if err != nil {
		return nil, invalid(ErrMalformed, "%s", strings.TrimPrefix(err.Error(), "openpgp: "))
	}

	now := time.Now()
	if entity.Revoked(now) {
		return nil, invalid(ErrRevoked, "the key is revoked")
	}
	// The primary user ID's self-signature holds the primary key's flags and expiry. go-crypto keeps a user ID that
	// only a revocation certifies, and may pick it as the primary one.
	if selfSignature, _ := entity.PrimarySelfSignature(); selfSignature == nil {
		return nil, invalid(ErrMalformed, "the primary user ID has no self-signature")
	}
	signing, err := findSigningKey(entity, now)
	if err != nil {
		return nil, err
	}
	if err := checkAlgorithm(signing.public); err != nil {
		return nil, err
	}
	if err := decrypt(entity, passphrase); err != nil {
		return nil, err
	}

	return &Key{entity: entity, userIDs: keptUserIDs(userIDs, entity), signing: signing}, nil
}

// dearmor returns the binary key that armored holds in a single armored key block.
func dearmor(armored []byte) ([]byte, error) {
	if len(armored) > MaxArmoredSize {
		return nil, invalid(ErrLimitExceeded, "the text is longer than %d bytes", MaxArmoredSize)
	}
	switch blocks := bytes.Count(armored, []byte(armorBegin)); {
	case blocks == 0:
		return nil, invalid(ErrMalformed, "the text holds no armored OpenPGP block")
	case blocks > 1:
		return nil, invalid(ErrNotOneKey, "the text holds %d armored blocks", blocks)
	}

	block, err := armor.Decode(bytes.NewReader(armored))
	if err != nil {
		return nil, invalid(ErrMalformed, "the armor doesn't decode")
	}
	switch block.Type {
	case pgp.PrivateKeyType:
	case pgp.PublicKeyType:
		return nil, invalid(ErrNoSecretKey, "the text holds a public key; a private key is needed")
	default:
		return nil, invalid(ErrMalformed, "the text holds a %q block, not a private key", block.Type)
	}
	// The armor's body is shorter than the armored text, which the cap already bounds.
	body, err := io.ReadAll(block.Body)
	if err != nil {
		return nil, invalid(ErrMalformed, "the armor doesn't decode")
	}

	return body, nil
}

// scan reads the packets of body without parsing them, to refuse what go-crypto would parse or skip: past the caps,
// not exactly one key, or a version other than 4. It returns the user IDs in the order body holds them.
func scan(body []byte) ([]string, error) {
	reader := packet.NewOpaqueReader(bytes.NewReader(body))
	var counts packetCounts
	for {
		p, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalid(ErrMalformed, "a packet doesn't parse")
		}
		if err := counts.add(p); err != nil {
			return nil, err
		}
	}
	if counts.keys == 0 {
		return nil, invalid(ErrNotOneKey, "the text holds no key")
	}

	return counts.userIDs, nil
}

// packetCounts counts the packets that scan reads.
type packetCounts struct {
	packets, keys, subkeys int
	userIDs                []string
}

// add counts p, or refuses it.
func (c *packetCounts) add(p *packet.OpaquePacket) error {
	c.packets++
	if c.packets > MaxPackets {
		return invalid(ErrLimitExceeded, "the key has more than %d packets", MaxPackets)
	}
	switch p.Tag {
	case tagSecretKey, tagPublicKey:
		return c.addKey(p)
	case tagSecretSubkey, tagPublicSubkey:
		c.subkeys++
		if c.subkeys > MaxSubkeys {
			return invalid(ErrLimitExceeded, "the key has more than %d subkeys", MaxSubkeys)
		}
	case tagUserID:
		c.userIDs = append(c.userIDs, string(p.Contents))
		if len(c.userIDs) > MaxUserIDs {
			return invalid(ErrLimitExceeded, "the key has more than %d user IDs", MaxUserIDs)
		}
	}
	if c.keys == 0 {
		return invalid(ErrMalformed, "the text doesn't start with a key")
	}

	return nil
}

// addKey counts the primary key packet p, or refuses it if it's another key or not a v4 key.
func (c *packetCounts) addKey(p *packet.OpaquePacket) error {
	c.keys++
	switch {
	case c.keys > 1:
		return invalid(ErrNotOneKey, "the text holds more than one key")
	case len(p.Contents) == 0:
		return invalid(ErrMalformed, "the key packet is empty")
	case p.Contents[0] != 4:
		return invalid(ErrUnsupportedVersion, "the key is a v%d key; only v4 keys are supported", p.Contents[0])
	}

	return nil
}

// keptUserIDs returns those of scanned that entity kept, once each, in order: go-crypto drops a user ID that the
// primary key neither certifies nor revokes, and keeps one of the same name only once.
func keptUserIDs(scanned []string, entity *pgp.Entity) []string {
	kept := make([]string, 0, len(entity.Identities))
	for _, name := range scanned {
		if _, ok := entity.Identities[name]; ok && !slices.Contains(kept, name) {
			kept = append(kept, name)
		}
	}

	return kept
}

// findSigningKey returns the key that signs: the valid signing subkey with secret material whose binding signature
// is the newest, the first of a tie, or else the primary key if it signs and has secret material. Unlike
// go-crypto's Entity.SigningKey, it ignores expiry, since an expired key parses, and passes over keys without secret
// material.
func findSigningKey(entity *pgp.Entity, now time.Time) (signingKey, error) {
	var found *pgp.Subkey
	for i := range entity.Subkeys {
		subkey := &entity.Subkeys[i]
		if subkeySigns(subkey, now) && (found == nil || subkey.Sig.CreationTime.After(found.Sig.CreationTime)) {
			found = subkey
		}
	}
	if found != nil {
		return signingKey{public: found.PublicKey, private: found.PrivateKey, selfSignature: found.Sig}, nil
	}

	selfSignature, _ := entity.PrimarySelfSignature()
	if selfSignature != nil && signs(selfSignature, entity.PrimaryKey) && hasSecret(entity.PrivateKey) {
		return signingKey{public: entity.PrimaryKey, private: entity.PrivateKey, selfSignature: selfSignature}, nil
	}

	return signingKey{}, invalid(ErrNoSecretKey, "the key holds no secret key material for a valid key that can sign")
}

// subkeySigns tells whether subkey can sign, unrevoked, with secret material.
func subkeySigns(subkey *pgp.Subkey, now time.Time) bool {
	return signs(subkey.Sig, subkey.PublicKey) && !subkey.Revoked(now) && hasSecret(subkey.PrivateKey)
}

// signs tells whether key's algorithm and its self-signature's flags let it sign.
func signs(selfSignature *packet.Signature, key *packet.PublicKey) bool {
	return selfSignature.FlagsValid && selfSignature.FlagSign && key.PubKeyAlgo.CanSign()
}

// hasSecret tells whether key holds secret material, possibly encrypted: neither missing nor a GnuPG stub.
func hasSecret(key *packet.PrivateKey) bool {
	return key != nil && !key.Dummy()
}

// checkAlgorithm refuses a signing key that isn't RSA of at least minRSABits bits or Ed25519: DSA, ElGamal, the NIST
// and Brainpool curves and Ed448 fail on some client.
func checkAlgorithm(key *packet.PublicKey) error {
	name := algorithmName(key)
	switch key.PubKeyAlgo {
	case packet.PubKeyAlgoRSA, packet.PubKeyAlgoRSASignOnly:
		if bits, err := key.BitLength(); err == nil && bits >= minRSABits {
			return nil
		}
	case packet.PubKeyAlgoEd25519:
		return nil
	case packet.PubKeyAlgoEdDSA:
		if curve, err := key.Curve(); err == nil && curve == packet.Curve25519 {
			return nil
		}
	default:
	}

	return invalid(ErrUnsupportedAlgorithm,
		"the signing key is %s; only RSA of at least %d bits and Ed25519 are supported", name, minRSABits)
}

// algorithmName returns the name of key's algorithm, such as rsa4096, ed25519, dsa2048 or ecdsa-p256.
func algorithmName(key *packet.PublicKey) string {
	bits, _ := key.BitLength()
	switch key.PubKeyAlgo {
	case packet.PubKeyAlgoRSA, packet.PubKeyAlgoRSASignOnly, packet.PubKeyAlgoRSAEncryptOnly:
		return fmt.Sprintf("rsa%d", bits)
	case packet.PubKeyAlgoDSA:
		return fmt.Sprintf("dsa%d", bits)
	case packet.PubKeyAlgoElGamal:
		return fmt.Sprintf("elgamal%d", bits)
	case packet.PubKeyAlgoEd25519:
		return "ed25519"
	case packet.PubKeyAlgoEd448:
		return "ed448"
	case packet.PubKeyAlgoEdDSA, packet.PubKeyAlgoECDSA:
		return curveAlgorithmName(key)
	default:
		return fmt.Sprintf("algorithm %d", key.PubKeyAlgo)
	}
}

// curveAlgorithmName returns the name of the algorithm of an EdDSA or ECDSA key, which its curve tells.
func curveAlgorithmName(key *packet.PublicKey) string {
	curve, err := key.Curve()
	switch {
	case err != nil:
		return fmt.Sprintf("algorithm %d", key.PubKeyAlgo)
	case curve == packet.Curve25519:
		return "ed25519"
	case curve == packet.Curve448:
		return "ed448"
	default:
		return "ecdsa-" + strings.ToLower(string(curve))
	}
}

// decrypt decrypts entity's protected private keys with passphrase, after checking that none takes more memory or
// time to unlock than the caps allow.
func decrypt(entity *pgp.Entity, passphrase []byte) error {
	var encrypted []*packet.PrivateKey
	for _, key := range append([]*packet.PrivateKey{entity.PrivateKey}, subkeyPrivateKeys(entity)...) {
		if hasSecret(key) && key.Encrypted {
			encrypted = append(encrypted, key)
		}
	}
	if len(encrypted) == 0 {
		return nil
	}
	for _, key := range encrypted {
		if err := checkS2KCost(key); err != nil {
			return err
		}
	}
	if len(passphrase) == 0 {
		return invalid(ErrPassphrase, "the key is protected by a passphrase, and none was given")
	}
	if err := entity.DecryptPrivateKeys(passphrase); err != nil {
		return invalid(ErrPassphrase, "the passphrase doesn't decrypt the key")
	}

	return nil
}

func subkeyPrivateKeys(entity *pgp.Entity) []*packet.PrivateKey {
	keys := make([]*packet.PrivateKey, 0, len(entity.Subkeys))
	for _, subkey := range entity.Subkeys {
		keys = append(keys, subkey.PrivateKey)
	}

	return keys
}

// The S2K usage octets and the Argon2 specifier, RFC 9580 sections 3.7.1.4 and 5.5.3.
const (
	s2kUsageAEAD     = 253
	s2kModeArgon2    = 4
	argon2SaltLength = 16
)

// checkS2KCost refuses a v4 private key protected with Argon2 parameters past MaxArgon2MemoryExponent or
// MaxArgon2Passes. go-crypto keeps the parameters to itself, so it reads them from the serialized packet: past the
// public key's fields come the usage octet, the cipher, the AEAD mode for usage 253, then the S2K specifier.
func checkS2KCost(key *packet.PrivateKey) error {
	private, err := packetContents(key.Serialize)
	if err != nil {
		return invalid(ErrMalformed, "a private key doesn't serialize")
	}
	public, err := packetContents(key.PublicKey.Serialize)
	if err != nil {
		return invalid(ErrMalformed, "a public key doesn't serialize")
	}

	if len(private) <= len(public) {
		return invalid(ErrMalformed, "a private key packet is truncated")
	}
	specifier := len(public) + 2
	if private[len(public)] == s2kUsageAEAD {
		specifier++
	}
	if len(private) <= specifier || private[specifier] != s2kModeArgon2 {
		return nil
	}
	params := private[specifier+1+argon2SaltLength:]
	if len(params) < 3 {
		return invalid(ErrMalformed, "the Argon2 parameters are truncated")
	}
	if passes, memoryExponent := params[0], params[2]; passes > MaxArgon2Passes ||
		memoryExponent > MaxArgon2MemoryExponent {
		return invalid(ErrLimitExceeded,
			"the key's Argon2 protection takes more than %d passes or %d MiB; remove or weaken its passphrase",
			MaxArgon2Passes, 1<<MaxArgon2MemoryExponent>>10)
	}

	return nil
}

// packetContents returns the contents of the packet that serialize writes, without its header.
func packetContents(serialize func(io.Writer) error) ([]byte, error) {
	var buf bytes.Buffer
	if err := serialize(&buf); err != nil {
		return nil, err
	}
	p, err := packet.NewOpaqueReader(&buf).Next()
	if err != nil {
		return nil, fmt.Errorf("read packet: %w", err)
	}

	return p.Contents, nil
}
