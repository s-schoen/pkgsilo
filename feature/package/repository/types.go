package repository

import (
	"io"
	"time"
	"uuid"
)

// Record is the stored form of a package, one row of the packages table.
type Record struct {
	ID           uuid.UUID `db:"id"`
	RepositoryID uuid.UUID `db:"repository_id"`
	Name         string    `db:"name"`
	Version      string    `db:"version"`
	Architecture string    `db:"architecture"`
	Filename     string    `db:"filename"`
	Size         int64     `db:"size"`
	SHA256       string    `db:"sha256"`
	Summary      string    `db:"summary"`
	Description  string    `db:"description"`
	Maintainer   string    `db:"maintainer"`
	Homepage     string    `db:"homepage"`
	CreatedBy    uuid.UUID `db:"created_by"`
	CreatedAt    time.Time `db:"created_at"`
	// Distributions are the names of the distributions of the repository that the package is published in, in
	// order.
	Distributions []string `db:"distributions"`
}

// OverviewRecord is what an overview of the packages of all repositories needs of a package.
type OverviewRecord struct {
	ID           uuid.UUID `db:"id"`
	RepositoryID uuid.UUID `db:"repository_id"`
	Name         string    `db:"name"`
	Version      string    `db:"version"`
	Architecture string    `db:"architecture"`
	Size         int64     `db:"size"`
	CreatedBy    uuid.UUID `db:"created_by"`
	CreatedAt    time.Time `db:"created_at"`
	// Published reports whether any distribution of the repository holds the package.
	Published bool `db:"published"`
}

// File is the stored file of a package, open for reading. The caller closes it.
type File interface {
	io.ReadSeekCloser
	io.ReaderAt
	// Size returns the size of the file in bytes.
	Size() int64
}
