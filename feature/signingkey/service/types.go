// Package service implements the signing key domain: the OpenPGP keys that sign repositories, which pkgsilo
// generates or imports, protects at rest and lets actors manage under the policies.
package service

import (
	"context"
	"regexp"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
	"pkgsilo/core/openpgp"
	"pkgsilo/core/rules"
)

// The origins of a signing key: whether the key existed outside pkgsilo before.
const (
	// OriginGenerated is a key that pkgsilo generated.
	OriginGenerated = "generated"
	// OriginImported is a key that was imported, and so existed outside pkgsilo before.
	OriginImported = "imported"
)

// Origins are the origins of a signing key, for the enums of the transports. Callers must not modify them.
var Origins = []string{OriginGenerated, OriginImported}

// MaxNameLength is the longest signing key name, for the descriptions of the transports that name it.
const MaxNameLength = 64

// MaxUserNameLength is the longest name of a generated key's user ID, and MaxUserEmailLength the longest email
// address, for the descriptions of the transports that name them.
const (
	MaxUserNameLength  = 128
	MaxUserEmailLength = 254
)

// namePattern is the pattern of a signing key name, that of a repository name.
var namePattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

// The rules of the signing key fields that callers set, for the inputs of every transport that sets them: the
// request bodies of the HTTP API and the arguments of the MCP tools. Callers must not modify them.
var (
	// NameRules are the rules of a signing key name, those of a repository name: 1 to MaxNameLength lowercase
	// letters and digits, optionally separated by single '.', '_' or '-'.
	NameRules = []validation.Rule{
		validation.Required,
		validation.Length(1, MaxNameLength),
		validation.Match(namePattern).
			Error("must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'"),
	}
	// DescriptionRules are the rules of a signing key description: any text, which may span lines and be
	// empty, without control characters other than tabs and line breaks. The web UI renders it as Markdown, which
	// nothing here checks.
	DescriptionRules = []validation.Rule{
		rules.NoControlCharactersExceptWhitespace,
	}
	// UserNameRules are the rules of the name in a generated key's user ID: 1 to MaxUserNameLength characters,
	// not blank, without control characters and without '<', '>', '(' and ')', which the user ID's syntax uses.
	UserNameRules = []validation.Rule{
		validation.Required,
		validation.RuneLength(1, MaxUserNameLength),
		rules.NotBlank,
		rules.NoControlCharacters,
		validation.Match(regexp.MustCompile(`^[^<>()]*$`)).Error("must not contain '<', '>', '(' or ')'"),
	}
	// UserEmailRules are the rules of the email address in a generated key's user ID: a bare address, such as
	// releases@example.org, of up to MaxUserEmailLength characters.
	UserEmailRules = []validation.Rule{
		validation.Required,
		validation.RuneLength(1, MaxUserEmailLength),
		validation.By(func(value any) error {
			indirect, _ := validation.Indirect(value)
			email, ok := indirect.(string)
			if !ok || email == "" {
				return nil
			}
			if _, err := (openpgp.GenerateParams{Name: "n", Email: email}).UserID(); err != nil {
				return errInvalidEmail
			}

			return nil
		}),
	}
	// ExpiresAtRules are the rules of the expiry of a key, a time.Time or a *time.Time, nil for never: a time in
	// the future. They hold at the time they're checked; the key's own check, when it's generated, decides.
	ExpiresAtRules = []validation.Rule{
		validation.By(func(value any) error {
			indirect, _ := validation.Indirect(value)
			expiresAt, ok := indirect.(time.Time)
			if ok && !expiresAt.After(time.Now()) {
				return errNotInFuture
			}

			return nil
		}),
	}
)

var (
	errInvalidEmail = validation.NewError("validation_is_email", "must be a valid email address")
	errNotInFuture  = validation.NewError("validation_in_future", "must be in the future")
)

// SigningKey is an OpenPGP key that signs repositories, as an actor sees it: every field but the ID is hidden
// unless the actor may read it. The authz tag of a field names its action, such as signingkey:read:name. Its
// private key is never part of it.
type SigningKey struct {
	ID uuid.UUID
	// Name is unique, and Description is stored exactly as sent, and empty when not set. Both can be changed.
	Name        authz.Field[string] `authz:"name"`
	Description authz.Field[string] `authz:"description"`
	// Fingerprint is the primary key's, 40 uppercase hex digits.
	Fingerprint authz.Field[string] `authz:"fingerprint"`
	// Algorithm is the signing key's, such as rsa4096 or ed25519.
	Algorithm authz.Field[string] `authz:"algorithm"`
	// UserIDs are the key's OpenPGP user IDs, in the key's order, which never change.
	UserIDs authz.Field[[]string] `authz:"userIds"`
	// ExpiresAt is when the key can no longer sign, nil for never.
	ExpiresAt authz.Field[*time.Time] `authz:"expiresAt"`
	// Origin is one of Origins.
	Origin authz.Field[string] `authz:"origin"`
	// PublicKey is the armored public key, as clients import it.
	PublicKey authz.Field[string] `authz:"publicKey"`
	// CreatedBy and UpdatedBy are the identities, or audit.SystemActor, that made the changes.
	CreatedBy authz.Field[uuid.UUID] `authz:"createdBy"`
	UpdatedBy authz.Field[uuid.UUID] `authz:"updatedBy"`
	CreatedAt authz.Field[time.Time] `authz:"createdAt"`
	UpdatedAt authz.Field[time.Time] `authz:"updatedAt"`
	// AllowedActions are the actions that the actor may do to the key.
	AllowedActions authz.AllowedActions
}

// GenerateInput holds the fields set by callers when generating a signing key. The authz tag of a field names its
// action, such as signingkey:create:name.
type GenerateInput struct {
	Name string `authz:"name"`
	// Description is nil for a key without one, which is stored with the empty description.
	Description *string `authz:"description"`
	// UserID makes the key's single user ID, the field userIds.
	UserID UserIDInput `authz:"userIds"`
	// ExpiresAt is nil for a key that never expires.
	ExpiresAt *time.Time `authz:"expiresAt"`
}

// ImportInput holds what callers send when importing a signing key: the fields that they set, and the key.
type ImportInput struct {
	Name string
	// Description is nil for a key without one, which is stored with the empty description.
	Description *string
	// PrivateKey is the armored private key, as gpg --export-secret-keys --armor writes it.
	PrivateKey []byte
	// Passphrase decrypts PrivateKey if it's protected, and is empty otherwise. It's used once, and never stored.
	Passphrase []byte
}

// importFields are the fields that an ImportInput sets, tagged like those of GenerateInput: the private key and
// the passphrase aren't fields.
type importFields struct {
	Name        string  `authz:"name"`
	Description *string `authz:"description"`
}

// UserIDInput makes the user ID of a generated key: `Name <Email>`, or Name without an email.
type UserIDInput struct {
	Name string
	// Email is nil for a user ID without one.
	Email *string
}

// SigningKeyReplacement holds the signing key fields set by callers when replacing a signing key: everything else
// comes from the key. The authz tag of a field names its action, such as signingkey:update:name.
type SigningKeyReplacement struct {
	Name        string `authz:"name"`
	Description string `authz:"description"`
	// ExpiresAt is nil for a key that never expires. A new expiry must be in the future; the key's current one is
	// kept, even if it has passed.
	ExpiresAt *time.Time `authz:"expiresAt"`
}

// SigningKeyPatch holds the signing key fields that a caller changes when patching a signing key. A nil field
// stays as it is. Its members are tagged like those of SigningKeyReplacement.
type SigningKeyPatch struct {
	Name        *string `authz:"name"`
	Description *string `authz:"description"`
	// ExpiresAt points to nil to make the key never expire, and to an expiry like that of SigningKeyReplacement
	// otherwise.
	ExpiresAt **time.Time `authz:"expiresAt"`
}

// ListFilter narrows the signing keys that List returns. Its zero value lists every signing key that the actor
// may read.
type ListFilter struct {
	// Name, if set, keeps only the signing key with exactly this name, if the actor may read its name.
	Name *string
}

// Keys generates, parses and changes OpenPGP keys: core/openpgp's Keys, or a mock in tests, which generates fixed
// keys, since an RSA-4096 key takes seconds.
type Keys interface {
	// Generate makes a key for params, or returns an error that wraps openpgp.ErrInvalidUserID or
	// openpgp.ErrInvalidExpiry for params it refuses.
	Generate(ctx context.Context, params openpgp.GenerateParams) (*openpgp.Key, error)
	// Parse reads an armored private key, decrypting it with passphrase if it's protected, or returns an error
	// that wraps openpgp.ErrInvalid, with a text that says why, for one that can't sign repositories.
	Parse(ctx context.Context, armored, passphrase []byte) (*openpgp.Key, error)
	// ChangeExpiry returns a copy of key that expires at expiresAt, or never for nil, under the same fingerprint,
	// or an error that wraps openpgp.ErrInvalidExpiry for an expiry that isn't in the future, or
	// openpgp.ErrCannotCertify for a key whose primary key holds no secret material.
	ChangeExpiry(ctx context.Context, key *openpgp.Key, expiresAt *time.Time) (*openpgp.Key, error)
	// Clearsign returns message clearsigned by key, or an error that wraps openpgp.ErrKeyExpired for a key whose
	// signing key expired.
	Clearsign(ctx context.Context, key *openpgp.Key, message []byte) ([]byte, error)
	// DetachSign returns an armored detached signature of message by key, or an error that wraps
	// openpgp.ErrKeyExpired for a key whose signing key expired.
	DetachSign(ctx context.Context, key *openpgp.Key, message []byte) ([]byte, error)
}

// Signature is a message signed by a signing key, as Sign returns it.
type Signature struct {
	// Clearsigned is the message clearsigned, as apt's InRelease holds it.
	Clearsigned []byte
	// Detached is the armored detached signature of the message, as apt's Release.gpg and rpm-md's repomd.xml.asc
	// hold it.
	Detached []byte
	// Fingerprint is the fingerprint of the key that signed.
	Fingerprint string
	// PublicKey is the key's armored public key, which clients verify the signatures with.
	PublicKey []byte
}

// SecretBox seals the private keys at rest and opens them again: core/secretbox's Box, or a KMS later.
type SecretBox interface {
	// ID returns the ID of the secret that the box seals under, stored with each ciphertext.
	ID() string
	// Seal encrypts plaintext and binds it to additionalData, which Open needs again.
	Seal(ctx context.Context, plaintext, additionalData []byte) []byte
	// Open decrypts a ciphertext of Seal with the additionalData that it was sealed with.
	Open(ctx context.Context, ciphertext, additionalData []byte) ([]byte, error)
}
