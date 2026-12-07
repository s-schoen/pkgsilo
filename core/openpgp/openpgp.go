// Package openpgp manages the OpenPGP keys that sign repositories, over github.com/ProtonMail/go-crypto. It's a
// library of its own, used by the signing key feature, and depends on nothing else in pkgsilo.
//
// Keys generates keys and parses imported or stored ones, in spans:
//
//   - Generate makes a v4 RSA-4096 key whose primary key certifies and signs, with SHA-512 self-signatures and no
//     subkeys, under one user ID.
//   - Parse reads an armored private key, decrypts it with an optional passphrase, and validates it as a key that
//     can sign repositories: exactly one v4 key, not revoked, with secret material for a signing key of RSA of at
//     least 2048 bits or Ed25519. Expired keys parse. A key is kept as it was given, with every user ID and subkey.
//
// A Key exposes the fields that tell keys apart (fingerprint, algorithm, user IDs, expiry) and serializes itself as
// armored text: its private key unencrypted, for storing and exporting, and its public key. Parse reads a stored
// private key again.
//
// Every error about the content of an import wraps ErrInvalid and one sentinel that tells why, with a text for a
// client to read. Exported constants cap what Parse reads, against hostile input.
package openpgp

import (
	"context"
	"errors"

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
	// sizeKey is the size of the armored text that Parse reads, in bytes.
	sizeKey = attribute.Key("pkgsilo.openpgp.size")
	// fingerprintKey is the fingerprint of the key generated or parsed: public, like an ID.
	fingerprintKey = attribute.Key("pkgsilo.openpgp.fingerprint")
	// algorithmKey is the algorithm of the signing key of the key generated or parsed.
	algorithmKey = attribute.Key("pkgsilo.openpgp.algorithm")
	// invalidKey tells that the text isn't a valid signing key: an answer, not a failure of parsing.
	invalidKey = attribute.Key("pkgsilo.openpgp.invalid")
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
