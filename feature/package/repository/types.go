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
	// Publications say who published the package into each of Distributions and when, in the same order.
	Publications []Publication `db:"publications"`
}

// Publication is the stored publication of a package in a distribution, one row of the publications table. Its
// members are tagged for JSON with the names that publicationsColumn gives them.
type Publication struct {
	Distribution string `db:"distribution" json:"distribution"`
	// CreatedBy and CreatedAt are nil for a publication from before they were recorded.
	CreatedBy *uuid.UUID `db:"created_by" json:"createdBy"`
	CreatedAt *time.Time `db:"created_at" json:"createdAt"`
}

// Attribution says who publishes packages and when. A distribution that already holds a package keeps the
// attribution of its publication.
type Attribution struct {
	CreatedBy uuid.UUID
	CreatedAt time.Time
}

// PublicationChange changes which packages of a repository one of its distributions holds. No ID may be in both
// lists.
type PublicationChange struct {
	RepositoryID uuid.UUID
	Distribution string
	// Publish are the IDs of the packages to publish into the distribution, attributed to Attribution, and
	// Unpublish those to take out of it.
	Publish, Unpublish []uuid.UUID
	Attribution        Attribution
}

// ChangedPublications are the IDs of the packages that a PublicationChange really published and unpublished, each
// once and in the order of the change: without those that the distribution held already.
type ChangedPublications struct {
	Published, Unpublished []uuid.UUID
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
