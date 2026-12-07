package openpgp

import (
	"crypto"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// generatedRSABits is the size of a generated key's RSA modulus. go-crypto's default is 2048, which apt's sqv
// policy cuts off in 2030.
const generatedRSABits = 4096

var (
	// ErrInvalidUserID is wrapped by the errors of Generate for a name or an email that can't form a user ID.
	ErrInvalidUserID = errors.New("invalid user ID")
	// ErrInvalidExpiry is wrapped by the errors of Generate for an expiry that isn't in the future, or lies past
	// what a key can hold.
	ErrInvalidExpiry = errors.New("invalid expiry")
)

// GenerateParams describe a key to generate.
type GenerateParams struct {
	// Name is the user ID's name: required, without control characters and without `<`, `>`, `(` and `)`.
	Name string
	// Email is the user ID's email address, if not empty: a bare address, such as `releases@example.org`.
	Email string
	// ExpiresAt is when the key expires, nil for never. It's cut to the second, and has to lie in the future.
	ExpiresAt *time.Time
}

// UserID returns the user ID that params make, `Name <Email>` or `Name`, or an error that wraps ErrInvalidUserID.
func (p GenerateParams) UserID() (string, error) {
	if err := validateName(p.Name); err != nil {
		return "", err
	}
	if p.Email == "" {
		return p.Name, nil
	}
	if err := validateEmail(p.Email); err != nil {
		return "", err
	}

	return p.Name + " <" + p.Email + ">", nil
}

func validateName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("%w: the name is empty", ErrInvalidUserID)
	case !utf8.ValidString(name):
		return fmt.Errorf("%w: the name isn't valid UTF-8", ErrInvalidUserID)
	case strings.ContainsFunc(name, unicode.IsControl):
		return fmt.Errorf("%w: the name contains a control character", ErrInvalidUserID)
	case strings.ContainsAny(name, "<>()"):
		return fmt.Errorf("%w: the name contains one of <, >, ( and )", ErrInvalidUserID)
	}

	return nil
}

func validateEmail(email string) error {
	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email ||
		strings.ContainsFunc(email, unicode.IsControl) || strings.ContainsAny(email, "<>()") {
		return fmt.Errorf("%w: the email isn't a valid address", ErrInvalidUserID)
	}

	return nil
}

// lifetime returns the seconds from created to expiresAt, 0 for never, or an error that wraps ErrInvalidExpiry.
func lifetime(created time.Time, expiresAt *time.Time) (uint32, error) {
	if expiresAt == nil {
		return 0, nil
	}
	seconds := expiresAt.Unix() - created.Unix()
	switch {
	case seconds <= 0:
		return 0, fmt.Errorf("%w: the expiry isn't in the future", ErrInvalidExpiry)
	case seconds > math.MaxUint32:
		return 0, fmt.Errorf("%w: the expiry lies more than %d years ahead", ErrInvalidExpiry, math.MaxUint32/(365*24*3600))
	}

	return uint32(seconds), nil
}

func generate(params GenerateParams) (*Key, error) {
	if _, err := params.UserID(); err != nil {
		return nil, err
	}
	// A key's times have a precision of seconds.
	created := time.Unix(time.Now().Unix(), 0)
	keyLifetime, err := lifetime(created, params.ExpiresAt)
	if err != nil {
		return nil, err
	}

	config := &packet.Config{
		Algorithm:       packet.PubKeyAlgoRSA,
		RSABits:         generatedRSABits,
		DefaultHash:     crypto.SHA512,
		KeyLifetimeSecs: keyLifetime,
		Time:            func() time.Time { return created },
	}
	entity, err := pgp.NewEntity(params.Name, "", params.Email, config)
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	// NewEntity always adds an encryption subkey, which a repository's key has no use for.
	entity.Subkeys = nil

	// The entity has a single identity, so its order is the map's.
	return newKey(entity, slices.Collect(maps.Keys(entity.Identities))), nil
}
