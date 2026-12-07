package openpgp

import (
	"bytes"
	"crypto"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// signatureHash is the hash of every signature a Key makes: sqv rejects SHA-1, and SHA-512 is what every client
// accepts for RSA and Ed25519 alike.
const signatureHash = crypto.SHA512

var (
	// ErrKeyExpired is wrapped by the errors of signing with a key whose expiry has passed.
	ErrKeyExpired = errors.New("key expired")
	// ErrCannotSign is wrapped by the errors of signing with a key that holds no usable secret material for its
	// signing key.
	ErrCannotSign = errors.New("key can't sign")
)

// signer returns the private key that signs for k at now, or an error that wraps ErrKeyExpired or ErrCannotSign.
func (k *Key) signer(now time.Time) (*packet.PrivateKey, error) {
	private := k.signing.private
	if !hasSecret(private) || private.Encrypted {
		return nil, fmt.Errorf("%w: the signing key holds no decrypted secret key material", ErrCannotSign)
	}
	if expiresAt := k.ExpiresAt(); expiresAt != nil && !expiresAt.After(now) {
		return nil, fmt.Errorf("%w: the key expired at %s", ErrKeyExpired, expiresAt.Format(time.RFC3339))
	}

	return private, nil
}

// signConfig returns the configuration of a signature made at now.
func signConfig(now time.Time) *packet.Config {
	return &packet.Config{DefaultHash: signatureHash, Time: func() time.Time { return now }}
}

// clearsignMessage returns message clearsigned by key, as InRelease holds it, and as gpg --clearsign makes it: the
// line break that ends message belongs to the armor and isn't signed, so that no blank line precedes the
// signature, and the text ends with a line break.
func clearsignMessage(key *Key, message []byte, now time.Time) ([]byte, error) {
	private, err := key.signer(now)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	w, err := clearsign.Encode(&buf, private, signConfig(now))
	if err != nil {
		return nil, fmt.Errorf("clearsign: %w", err)
	}
	if _, err := w.Write(bytes.TrimSuffix(message, []byte("\n"))); err != nil {
		return nil, fmt.Errorf("clearsign: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("clearsign: %w", err)
	}

	return withChecksum(buf.Bytes())
}

// signatureBegin starts the armored signature of a clearsigned message.
const signatureBegin = "-----BEGIN PGP SIGNATURE-----"

// withChecksum returns the clearsigned message signed with its signature armored again, with the CRC24 checksum
// that go-crypto's clearsign leaves out, and a final line break: gpgv fails on an armor without a checksum whose
// base64 isn't padded, while it reports the signature good.
func withChecksum(signed []byte) ([]byte, error) {
	start := bytes.LastIndex(signed, []byte(signatureBegin))
	if start < 0 {
		return nil, errors.New("clearsign: no signature")
	}
	block, err := armor.Decode(bytes.NewReader(signed[start:]))
	if err != nil {
		return nil, fmt.Errorf("clearsign: decode signature: %w", err)
	}

	buf := bytes.NewBuffer(slices.Clip(signed[:start]))
	w, err := armor.Encode(buf, pgp.SignatureType, nil)
	if err != nil {
		return nil, fmt.Errorf("armor signature: %w", err)
	}
	if _, err := io.Copy(w, block.Body); err != nil {
		return nil, fmt.Errorf("armor signature: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("armor signature: %w", err)
	}
	buf.WriteByte('\n')

	return buf.Bytes(), nil
}

// detachSign returns an armored detached signature of message by key, of the binary type, as Release.gpg and
// repomd.xml.asc hold it. It signs with key's own signing key, where go-crypto's DetachSign would pick one itself.
func detachSign(key *Key, message []byte, now time.Time) ([]byte, error) {
	private, err := key.signer(now)
	if err != nil {
		return nil, err
	}
	config := signConfig(now)
	public := &private.PublicKey
	signature := &packet.Signature{
		Version:      public.Version,
		SigType:      packet.SigTypeBinary,
		PubKeyAlgo:   public.PubKeyAlgo,
		Hash:         signatureHash,
		CreationTime: now,
		IssuerKeyId:  &public.KeyId,
		// Sign sets the issuer's key version and fingerprint.
	}
	h, err := signature.PrepareSign(config)
	if err != nil {
		return nil, fmt.Errorf("detach-sign: %w", err)
	}
	h.Write(message)
	if err := signature.Sign(h, private, config); err != nil {
		return nil, fmt.Errorf("detach-sign: %w", err)
	}

	var buf bytes.Buffer
	w, err := armor.Encode(&buf, pgp.SignatureType, nil)
	if err != nil {
		return nil, fmt.Errorf("armor signature: %w", err)
	}
	if err := signature.Serialize(w); err != nil {
		return nil, fmt.Errorf("serialize signature: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("armor signature: %w", err)
	}
	buf.WriteByte('\n')

	return buf.Bytes(), nil
}
