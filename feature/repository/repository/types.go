package repository

import (
	"time"
	"uuid"
)

// Record is the stored form of a repository, one row of the repositories table.
type Record struct {
	ID          uuid.UUID `db:"id"`
	Name        string    `db:"name"`
	Format      string    `db:"format"`
	Description string    `db:"description"`
	// SigningKeyID is the ID of the signing key that signs the repository, nil for an unsigned one.
	SigningKeyID *uuid.UUID `db:"signing_key_id"`
	CreatedBy    uuid.UUID  `db:"created_by"`
	UpdatedBy    uuid.UUID  `db:"updated_by"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"`
}

// Update overwrites the description and the signing key of a repository record. The name and the format are
// fixed at creation.
type Update struct {
	ID          uuid.UUID
	Description string
	// SigningKeyID is nil to unlink the signing key.
	SigningKeyID *uuid.UUID
	UpdatedBy    uuid.UUID
	UpdatedAt    time.Time
}

// Patch changes some fields of a repository record: a nil field stays as it is.
type Patch struct {
	ID          uuid.UUID
	Description *string
	// SigningKeyID points to nil to unlink the signing key, and to the ID of the key to link otherwise.
	SigningKeyID **uuid.UUID
	UpdatedBy    uuid.UUID
	UpdatedAt    time.Time
}

// DistributionRecord is the stored form of a distribution of a repository, one row of the distributions table.
type DistributionRecord struct {
	RepositoryID uuid.UUID `db:"repository_id"`
	Name         string    `db:"name"`
	// MaxVersions is how many versions of each package the distribution holds at most, 0 for unlimited.
	MaxVersions int       `db:"max_versions"`
	CreatedBy   uuid.UUID `db:"created_by"`
	UpdatedBy   uuid.UUID `db:"updated_by"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// DistributionPatch changes some fields of a distribution record: a nil field stays as it is. The name is fixed at
// creation.
type DistributionPatch struct {
	RepositoryID uuid.UUID
	Name         string
	MaxVersions  *int
	UpdatedBy    uuid.UUID
	UpdatedAt    time.Time
}
