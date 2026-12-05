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
	CreatedBy   uuid.UUID `db:"created_by"`
	UpdatedBy   uuid.UUID `db:"updated_by"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// Update overwrites the description of a repository record. The name and the format are fixed at
// creation.
type Update struct {
	ID          uuid.UUID
	Description string
	UpdatedBy   uuid.UUID
	UpdatedAt   time.Time
}

// Patch changes some fields of a repository record: a nil field stays as it is.
type Patch struct {
	ID          uuid.UUID
	Description *string
	UpdatedBy   uuid.UUID
	UpdatedAt   time.Time
}

// DistributionRecord is the stored form of a distribution of a repository, one row of the distributions table.
type DistributionRecord struct {
	RepositoryID uuid.UUID `db:"repository_id"`
	Name         string    `db:"name"`
	CreatedBy    uuid.UUID `db:"created_by"`
	CreatedAt    time.Time `db:"created_at"`
}
