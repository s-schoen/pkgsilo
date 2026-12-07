package openpgp

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// ErrCannotCertify is wrapped by the errors of changing the expiry of a key whose primary key holds no secret
// material, such as a GnuPG stub, so that it can't re-issue its self-signatures.
var ErrCannotCertify = errors.New("key can't certify")

// changeExpiry returns a copy of key that expires at expiresAt, or never for nil. It re-issues, at now, the
// self-signature of every unrevoked user ID and the binding signature of every unrevoked subkey that signs, with
// the new expiry and SHA-512; older self-signatures stay. Encryption subkeys are untouched, and so is the
// fingerprint. It returns an error that wraps ErrInvalidExpiry for an expiry that isn't in the future, or
// ErrCannotCertify.
func changeExpiry(key *Key, expiresAt *time.Time, now time.Time) (*Key, error) {
	if expiresAt != nil && !expiresAt.After(now) {
		return nil, fmt.Errorf("%w: the expiry isn't in the future", ErrInvalidExpiry)
	}
	if !hasSecret(key.entity.PrivateKey) || key.entity.PrivateKey.Encrypted {
		return nil, fmt.Errorf("%w: the primary key holds no decrypted secret key material", ErrCannotCertify)
	}

	// The self-signatures are re-issued on a copy, so that key stays as it is.
	armored, err := key.PrivateKey()
	if err != nil {
		return nil, err
	}
	changed, err := parse(armored, nil)
	if err != nil {
		return nil, fmt.Errorf("copy key: %w", err)
	}
	// A key's times have a precision of seconds.
	now = time.Unix(now.Unix(), 0)
	if err := reissue(changed, expiresAt, now); err != nil {
		return nil, err
	}

	// Parsing the result again picks the new self-signatures as go-crypto and clients do: the newest of each.
	armored, err = changed.PrivateKey()
	if err != nil {
		return nil, err
	}
	result, err := parse(armored, nil)
	if err != nil {
		return nil, fmt.Errorf("parse changed key: %w", err)
	}

	return result, nil
}

// reissue re-issues key's self-signatures in place, as changeExpiry describes.
func reissue(key *Key, expiresAt *time.Time, now time.Time) error {
	if err := reissueUserIDs(key, expiresAt, now); err != nil {
		return err
	}

	return reissueSubkeys(key.entity, expiresAt, now)
}

// reissueUserIDs re-issues the self-signature of every unrevoked user ID of key.
func reissueUserIDs(key *Key, expiresAt *time.Time, now time.Time) error {
	entity := key.entity
	primaryLifetime, err := lifetime(entity.PrimaryKey.CreationTime, expiresAt)
	if err != nil {
		return err
	}
	for _, name := range key.userIDs {
		identity := entity.Identities[name]
		if identity.Revoked(now) {
			continue
		}
		signature := renewed(identity.SelfSignature, primaryLifetime, now)
		if err := signature.SignUserId(name, entity.PrimaryKey, entity.PrivateKey, signConfig(now)); err != nil {
			return fmt.Errorf("re-sign user ID: %w", err)
		}
		identity.SelfSignature = signature
		identity.Signatures = append(identity.Signatures, signature)
	}

	return nil
}

// reissueSubkeys re-issues the binding signature of every unrevoked subkey of entity that signs.
func reissueSubkeys(entity *pgp.Entity, expiresAt *time.Time, now time.Time) error {
	for i := range entity.Subkeys {
		subkey := &entity.Subkeys[i]
		if !signs(subkey.Sig, subkey.PublicKey) || subkey.Revoked(now) {
			continue
		}
		subkeyLifetime, err := lifetime(subkey.PublicKey.CreationTime, expiresAt)
		if err != nil {
			return err
		}
		signature := renewed(subkey.Sig, subkeyLifetime, now)
		if err := keepEmbeddedSignature(signature.EmbeddedSignature); err != nil {
			return err
		}
		if err := signature.SignKey(subkey.PublicKey, entity.PrivateKey, signConfig(now)); err != nil {
			return fmt.Errorf("re-sign subkey binding: %w", err)
		}
		subkey.Sig = signature
	}

	return nil
}

// renewed returns a copy of the self-signature old for re-signing at now with keyLifetime: its flags, preferences
// and embedded signature stay, its signature expiry goes, and its hash becomes SHA-512, since old keys' SHA-1
// self-signatures fail sqv. Its creation time lies past old's, so that it's the newest.
func renewed(old *packet.Signature, keyLifetime uint32, now time.Time) *packet.Signature {
	signature := *old
	signature.CreationTime = now
	if !now.After(old.CreationTime) {
		signature.CreationTime = old.CreationTime.Add(time.Second)
	}
	signature.KeyLifetimeSecs = &keyLifetime
	signature.SigLifetimeSecs = nil
	signature.Hash = signatureHash
	signature.Notations = slices.Clone(old.Notations)

	return &signature
}

// keepEmbeddedSignature makes the parsed embedded signature, the back signature of a signing subkey, serialize with
// its unhashed subpackets, as Serialize does: a binding signature serializes its embedded signature's body, which
// reads those only from what Serialize sets. The back signature itself stays valid, since it signs only the keys.
func keepEmbeddedSignature(embedded *packet.Signature) error {
	if embedded == nil {
		return nil
	}
	if err := embedded.Serialize(io.Discard); err != nil {
		return fmt.Errorf("serialize embedded signature: %w", err)
	}

	return nil
}
