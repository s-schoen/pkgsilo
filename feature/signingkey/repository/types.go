package repository

import (
	"time"
	"uuid"
)

// Record is the stored form of a signing key, one row of the signing_keys table.
type Record struct {
	ID          uuid.UUID `db:"id"`
	Name        string    `db:"name"`
	Description string    `db:"description"`
	Fingerprint string    `db:"fingerprint"`
	Algorithm   string    `db:"algorithm"`
	// UserIDs is scanned through row, since database/sql can't scan an array into a slice.
	UserIDs   []string   `db:"-"`
	ExpiresAt *time.Time `db:"expires_at"`
	Origin    string     `db:"origin"`
	PublicKey string     `db:"public_key"`
	// SealedPrivateKey is the armored private key as the service sealed it, and SecretID the ID of the secret it
	// was sealed under. The repository stores both as they are.
	SealedPrivateKey []byte    `db:"sealed_private_key"`
	SecretID         string    `db:"secret_id"`
	CreatedBy        uuid.UUID `db:"created_by"`
	UpdatedBy        uuid.UUID `db:"updated_by"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}

// Update overwrites the name and the description of a signing key record, and its key material if Key is set.
// Everything else comes from the key.
type Update struct {
	ID          uuid.UUID
	Name        string
	Description string
	// Key is nil to keep the key material as it is.
	Key       *KeyMaterial
	UpdatedBy uuid.UUID
	UpdatedAt time.Time
}

// Patch changes some fields of a signing key record: a nil field stays as it is.
type Patch struct {
	ID          uuid.UUID
	Name        *string
	Description *string
	Key         *KeyMaterial
	UpdatedBy   uuid.UUID
	UpdatedAt   time.Time
}

// Written is a record as Update or Patch stored it, with the name and the description that the write replaced. They
// come from the row that it wrote to, so that they hold what others changed since the caller read the record.
type Written struct {
	Record

	OldName        string
	OldDescription string
}

// KeyMaterial is what changing the expiry of a key rewrites: its self-signatures change, and with them its public
// key, its sealed private key and its expiry, nil for never. Its fingerprint, algorithm and user IDs stay.
type KeyMaterial struct {
	ExpiresAt        *time.Time
	PublicKey        string
	SealedPrivateKey []byte
	SecretID         string
}
