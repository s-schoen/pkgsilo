// Package secretbox encrypts secrets at rest under a key derived from an operator-provided secret.
//
// It's generic: it knows nothing of what it seals, so any feature that stores secrets can use it. A Box derives an
// AES-256 key from the secret with HKDF-SHA256 and seals with AES-256-GCM under a random nonce per seal. The caller
// binds each ciphertext to where it's stored with additional data, such as the ID of its row, so that a ciphertext
// moved elsewhere fails to open.
//
// A Box also has an ID, derived from the secret, that callers store with each ciphertext: a stored ID that differs
// from the Box's tells that the secret changed. Rotating the secret isn't supported yet: a ciphertext sealed under
// one secret opens only under that secret.
package secretbox

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// MinSecretLength is the least number of bytes of a secret. Hex-encoded random bytes, as from
// `openssl rand -hex 32`, then hold at least 128 bits.
const MinSecretLength = 32

const (
	// keyInfo is the HKDF info of the AES key, which separates it from any other key derived from the secret.
	keyInfo = "pkgsilo/core/secretbox aes-256-gcm v1"
	// idMessage is the constant whose HMAC under the secret is the Box's ID.
	idMessage = "pkgsilo/core/secretbox secret id v1"
	// idLength is the number of bytes of the HMAC that the ID keeps: short, since it only tells secrets apart, and
	// never a check of the secret.
	idLength = 8
)

var (
	// ErrSecretTooShort is returned by New for a secret shorter than MinSecretLength.
	ErrSecretTooShort = fmt.Errorf("secretbox: the secret must be at least %d bytes long", MinSecretLength)
	// ErrOpen is returned by Box.Open for a ciphertext that doesn't open: one sealed under another secret or with
	// other additional data, or one that was changed.
	ErrOpen = errors.New("secretbox: the ciphertext doesn't open: wrong secret, wrong additional data or tampered")
)

// Box seals and opens secrets under the key derived from one secret. It's safe for concurrent use.
type Box struct {
	aead   cipher.AEAD
	id     string
	tracer trace.Tracer
}

// New returns a Box for secret, used as raw bytes, which creates its spans with tracerProvider. It returns
// ErrSecretTooShort for a secret shorter than MinSecretLength. Its errors never hold the secret.
func New(secret []byte, tracerProvider trace.TracerProvider) (*Box, error) {
	if len(secret) < MinSecretLength {
		return nil, ErrSecretTooShort
	}

	key, err := hkdf.Key(sha256.New, secret, nil, keyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("secretbox: derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secretbox: new cipher: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("secretbox: new gcm: %w", err)
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(idMessage))

	return &Box{
		aead:   aead,
		id:     hex.EncodeToString(mac.Sum(nil)[:idLength]),
		tracer: tracerProvider.Tracer(tracerName),
	}, nil
}

// ID returns the Box's secret ID: 16 hex digits that are the same for the same secret and differ for another one.
// Store it with each ciphertext, to tell a changed secret from a broken ciphertext.
func (b *Box) ID() string {
	return b.id
}

// Seal encrypts plaintext and binds it to additionalData, which Open needs again. The result holds the nonce.
func (b *Box) Seal(ctx context.Context, plaintext, additionalData []byte) []byte {
	_, span := b.tracer.Start(ctx, sealSpanName, trace.WithAttributes(sizeKey.Int(len(plaintext))))
	defer span.End()

	// No nonce: the AEAD of cipher.NewGCMWithRandomNonce makes a random one and prepends it.
	return b.aead.Seal(nil, nil, plaintext, additionalData) //nolint:gosec // G407 can't tell the nonce is random.
}

// Open decrypts a ciphertext of Seal with the additionalData that it was sealed with. It returns ErrOpen for one
// that doesn't open.
func (b *Box) Open(ctx context.Context, ciphertext, additionalData []byte) ([]byte, error) {
	_, span := b.tracer.Start(ctx, openSpanName, trace.WithAttributes(sizeKey.Int(len(ciphertext))))
	defer span.End()

	plaintext, err := b.aead.Open(nil, nil, ciphertext, additionalData)
	if err != nil {
		span.SetStatus(codes.Error, ErrOpen.Error())

		return nil, ErrOpen
	}

	return plaintext, nil
}

const (
	// tracerName is the instrumentation scope of the Box's spans. semconv has none for encryption, so they're
	// pkgsilo's own.
	tracerName   = "pkgsilo/core/secretbox"
	sealSpanName = "pkgsilo.secretbox.seal"
	openSpanName = "pkgsilo.secretbox.open"
	// sizeKey is the size of the input, in bytes: the plaintext's for Seal, the ciphertext's for Open.
	sizeKey = attribute.Key("pkgsilo.secretbox.size")
)
