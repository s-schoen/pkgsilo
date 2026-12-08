// Package openpgp manages the OpenPGP keys that sign repositories, over github.com/ProtonMail/go-crypto. It's a
// library of its own, used by the signing key feature, and depends on nothing else in pkgsilo.
//
// Keys generates keys and parses imported or stored ones, in spans:
//
//   - Generate makes a v4 RSA-4096 key whose primary key certifies and signs, with SHA-512 self-signatures and no
//     subkeys, under one user ID.
//   - Parse reads an armored private key, decrypts it with an optional passphrase, and validates it as a key that
//     can sign repositories: exactly one v4 key, not revoked, with a self-signed primary user ID and secret material
//     for a signing key of RSA of at least 2048 bits or Ed25519. Expired keys parse. A key is kept as it was given,
//     with every user ID and subkey.
//
// A Key exposes the fields that tell keys apart (fingerprint, algorithm, user IDs, expiry) and serializes itself as
// armored text: its private key unencrypted, for storing and exporting, and its public key. Parse reads a stored
// private key again.
//
// Keys also uses keys, in spans:
//
//   - Clearsign and DetachSign sign with SHA-512 by the key's signing key, its primary key or a subkey, as gpg
//     --clearsign and gpg --armor --detach-sign do: what InRelease, Release.gpg and repomd.xml.asc hold. An expired
//     key signs nothing.
//   - ChangeExpiry returns a copy of a key with a new expiry under the same fingerprint, re-issuing the
//     self-signatures of its user IDs and of its signing subkey. Clients need the refreshed public key.
//
// Every error about the content of an import wraps ErrInvalid and one sentinel that tells why, with a text for a
// client to read. Exported constants cap what Parse reads, against hostile input.
package openpgp

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	// tracerName is the instrumentation scope of the spans of Keys. semconv has none for OpenPGP, so they're
	// pkgsilo's own.
	tracerName       = "pkgsilo/core/openpgp"
	generateSpanName = "pkgsilo.openpgp.generate"
	parseSpanName    = "pkgsilo.openpgp.parse"
	signSpanName     = "pkgsilo.openpgp.sign"
	expirySpanName   = "pkgsilo.openpgp.change_expiry"
	// sizeKey is the size of the armored text that Parse reads, in bytes.
	sizeKey = attribute.Key("pkgsilo.openpgp.size")
	// fingerprintKey is the fingerprint of the key generated or parsed: public, like an ID.
	fingerprintKey = attribute.Key("pkgsilo.openpgp.fingerprint")
	// algorithmKey is the algorithm of the signing key of the key generated or parsed.
	algorithmKey = attribute.Key("pkgsilo.openpgp.algorithm")
	// signatureKey is the kind of signature made: signatureClearsigned or signatureDetached.
	signatureKey = attribute.Key("pkgsilo.openpgp.signature")
	// expiresAtKey is the expiry a key is changed to, in RFC 3339, or never.
	expiresAtKey = attribute.Key("pkgsilo.openpgp.expires_at")
	// invalidKey tells that the text isn't a valid signing key: an answer, not a failure of parsing.
	invalidKey = attribute.Key("pkgsilo.openpgp.invalid")
)

// The values of signatureKey.
const (
	signatureClearsigned = "clearsigned"
	signatureDetached    = "detached"
)

// Keys generates and parses keys, in spans.
type Keys struct {
	tracer trace.Tracer
}

// NewKeys returns Keys whose spans come from tracerProvider.
func NewKeys(tracerProvider trace.TracerProvider) *Keys {
	return &Keys{tracer: tracerProvider.Tracer(tracerName)}
}

// Generate makes a key for params in the span pkgsilo.openpgp.generate. It takes a few seconds, which ctx can't
// cut short. It returns an error that wraps ErrInvalidUserID or ErrInvalidExpiry for params it refuses.
func (k *Keys) Generate(ctx context.Context, params GenerateParams) (*Key, error) {
	_, span := k.tracer.Start(ctx, generateSpanName)
	defer span.End()

	key, err := generate(params)
	if err != nil {
		if errors.Is(err, ErrInvalidUserID) || errors.Is(err, ErrInvalidExpiry) {
			span.SetAttributes(invalidKey.Bool(true))
		} else {
			span.SetStatus(codes.Error, err.Error())
		}

		return nil, err
	}
	span.SetAttributes(fingerprintKey.String(key.Fingerprint()), algorithmKey.String(key.Algorithm()))

	return key, nil
}

// Parse reads the armored private key in armored, decrypting it with passphrase if it's protected, in the span
// pkgsilo.openpgp.parse. Use it for imports and for stored keys alike; a stored key needs no passphrase. An error
// about the text wraps ErrInvalid and the sentinel that tells why; the span then tells that the key is invalid, but
// its status stays unset, since an invalid key is an answer.
func (k *Keys) Parse(ctx context.Context, armored, passphrase []byte) (*Key, error) {
	_, span := k.tracer.Start(ctx, parseSpanName, trace.WithAttributes(sizeKey.Int(len(armored))))
	defer span.End()

	key, err := parse(armored, passphrase)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			span.SetAttributes(invalidKey.Bool(true))
		} else {
			span.SetStatus(codes.Error, err.Error())
		}

		return nil, err
	}
	span.SetAttributes(fingerprintKey.String(key.Fingerprint()), algorithmKey.String(key.Algorithm()))

	return key, nil
}

// Clearsign returns message clearsigned by key with SHA-512, as InRelease holds it, in the span
// pkgsilo.openpgp.sign. It returns an error that wraps ErrKeyExpired or ErrCannotSign for a key that can't sign.
func (k *Keys) Clearsign(ctx context.Context, key *Key, message []byte) ([]byte, error) {
	return k.sign(ctx, key, signatureClearsigned, func(now time.Time) ([]byte, error) {
		return clearsignMessage(key, message, now)
	})
}

// DetachSign returns an armored detached signature of message by key with SHA-512, as Release.gpg and
// repomd.xml.asc hold it, in the span pkgsilo.openpgp.sign. It returns an error that wraps ErrKeyExpired or
// ErrCannotSign for a key that can't sign.
func (k *Keys) DetachSign(ctx context.Context, key *Key, message []byte) ([]byte, error) {
	return k.sign(ctx, key, signatureDetached, func(now time.Time) ([]byte, error) {
		return detachSign(key, message, now)
	})
}

// ChangeExpiry returns a copy of key that expires at expiresAt, or never for nil, under the same fingerprint, in the
// span pkgsilo.openpgp.change_expiry. It re-issues the self-signature of every user ID and, if a subkey signs, that
// subkey's binding signature; other subkeys are untouched. It returns an error that wraps ErrInvalidExpiry for an
// expiry that isn't in the future, or ErrCannotCertify for a key whose primary key holds no secret material.
func (k *Keys) ChangeExpiry(ctx context.Context, key *Key, expiresAt *time.Time) (*Key, error) {
	expires := "never"
	if expiresAt != nil {
		expires = expiresAt.UTC().Format(time.RFC3339)
	}
	_, span := k.tracer.Start(ctx, expirySpanName, trace.WithAttributes(
		fingerprintKey.String(key.Fingerprint()),
		expiresAtKey.String(expires),
	))
	defer span.End()

	changed, err := changeExpiry(key, expiresAt, time.Now())
	if err != nil {
		if errors.Is(err, ErrInvalidExpiry) || errors.Is(err, ErrCannotCertify) {
			span.SetAttributes(invalidKey.Bool(true))
		} else {
			span.SetStatus(codes.Error, err.Error())
		}

		return nil, err
	}

	return changed, nil
}

// sign returns what sign makes at now with key, in the span pkgsilo.openpgp.sign for a signature of kind.
func (k *Keys) sign(
	ctx context.Context, key *Key, kind string, sign func(now time.Time) ([]byte, error),
) ([]byte, error) {
	_, span := k.tracer.Start(ctx, signSpanName, trace.WithAttributes(
		signatureKey.String(kind),
		fingerprintKey.String(key.Fingerprint()),
		algorithmKey.String(key.Algorithm()),
	))
	defer span.End()

	signature, err := sign(time.Now())
	if err != nil {
		span.SetStatus(codes.Error, err.Error())

		return nil, err
	}

	return signature, nil
}
