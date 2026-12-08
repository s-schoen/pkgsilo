package openpgp

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// Key is a parsed or generated OpenPGP key whose private key material is decrypted, held in memory only.
type Key struct {
	entity *pgp.Entity
	// userIDs are the names of entity's identities, in the order the key holds them, which entity's map loses.
	userIDs []string
	// signing is the key that signs: the primary key or one of its subkeys.
	signing signingKey
}

// signingKey is the primary key or a subkey that signs, with the self-signature that binds it.
type signingKey struct {
	public  *packet.PublicKey
	private *packet.PrivateKey
	// selfSignature holds its flags and lifetime: the primary user ID's self-signature for the primary key, the
	// binding signature for a subkey.
	selfSignature *packet.Signature
}

func newKey(entity *pgp.Entity, userIDs []string) *Key {
	selfSignature, _ := entity.PrimarySelfSignature()

	return &Key{
		entity:  entity,
		userIDs: userIDs,
		signing: signingKey{public: entity.PrimaryKey, private: entity.PrivateKey, selfSignature: selfSignature},
	}
}

// Fingerprint returns the primary key's fingerprint as 40 uppercase hex digits, as gpg prints it and as apt's
// Signed-By takes it.
func (k *Key) Fingerprint() string {
	return fmt.Sprintf("%X", k.entity.PrimaryKey.Fingerprint)
}

// Algorithm returns the signing key's algorithm, such as rsa4096, rsa2048 or ed25519.
func (k *Key) Algorithm() string {
	return algorithmName(k.signing.public)
}

// UserIDs returns the key's user IDs, in the order the key holds them.
func (k *Key) UserIDs() []string {
	return slices.Clone(k.userIDs)
}

// ExpiresAt returns when the key can no longer sign, the earlier of the primary key's and the signing key's expiry,
// or nil for never. An expired key returns a time in the past.
func (k *Key) ExpiresAt() *time.Time {
	primarySignature, _ := k.entity.PrimarySelfSignature()
	expiresAt := expiry(k.entity.PrimaryKey, primarySignature)
	if k.signing.public != k.entity.PrimaryKey {
		if subkey := expiry(k.signing.public, k.signing.selfSignature); subkey != nil &&
			(expiresAt == nil || subkey.Before(*expiresAt)) {
			expiresAt = subkey
		}
	}

	return expiresAt
}

// expiry returns when key expires by its self-signature, or nil for never.
func expiry(key *packet.PublicKey, selfSignature *packet.Signature) *time.Time {
	if selfSignature == nil || selfSignature.KeyLifetimeSecs == nil || *selfSignature.KeyLifetimeSecs == 0 {
		return nil
	}

	return new(key.CreationTime.Add(time.Duration(*selfSignature.KeyLifetimeSecs) * time.Second).UTC())
}

// PrivateKey returns the key, with its private key material unencrypted, as armored text: for storing it, sealed,
// and for exporting it. It holds every user ID and subkey the key holds, with their signatures as they are.
func (k *Key) PrivateKey() ([]byte, error) {
	return armorPackets(pgp.PrivateKeyType, k.packets(true))
}

// PublicKey returns the key's public key as armored text, as clients import it.
func (k *Key) PublicKey() ([]byte, error) {
	return armorPackets(pgp.PublicKeyType, k.packets(false))
}

// serializer is a packet.
type serializer interface {
	Serialize(w io.Writer) error
}

// packets returns the key's packets like go-crypto's SerializePrivateWithoutSigning, for private, or Serialize,
// neither of which re-signs, but with its user IDs in order, and a primary key or subkey without private key
// material as a public key packet, as RFC 9580 lets a secret key hold them, where go-crypto fails or panics.
func (k *Key) packets(private bool) []serializer {
	e := k.entity
	var packets []serializer
	if private && e.PrivateKey != nil {
		packets = append(packets, e.PrivateKey)
	} else {
		packets = append(packets, e.PrimaryKey)
	}
	packets = appendSignatures(packets, e.Revocations)
	packets = appendSignatures(packets, e.Signatures)
	for _, name := range k.userIDs {
		identity := e.Identities[name]
		packets = append(packets, identity.UserId)
		packets = appendSignatures(packets, identity.Signatures)
	}
	for _, subkey := range e.Subkeys {
		if private && subkey.PrivateKey != nil {
			packets = append(packets, subkey.PrivateKey)
		} else {
			packets = append(packets, subkey.PublicKey)
		}
		packets = appendSignatures(packets, subkey.Revocations)
		packets = append(packets, subkey.Sig)
	}

	return packets
}

func appendSignatures(packets []serializer, signatures []*packet.Signature) []serializer {
	for _, signature := range signatures {
		packets = append(packets, signature)
	}

	return packets
}

// armorPackets returns packets serialized in an armored block of blockType.
func armorPackets(blockType string, packets []serializer) ([]byte, error) {
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, blockType, nil)
	if err != nil {
		return nil, fmt.Errorf("armor %s: %w", strings.ToLower(blockType), err)
	}
	for _, p := range packets {
		if err := p.Serialize(w); err != nil {
			return nil, fmt.Errorf("serialize %s: %w", strings.ToLower(blockType), err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("armor %s: %w", strings.ToLower(blockType), err)
	}
	buf.WriteByte('\n')

	return buf.Bytes(), nil
}
