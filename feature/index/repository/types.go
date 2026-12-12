package repository

import (
	"io"
	"time"
	"uuid"
)

// IndexRecord is the stored form of a distribution's index, one row of the indexes table, with what its current
// version holds that the next build needs.
type IndexRecord struct {
	RepositoryID uuid.UUID `db:"repository_id"`
	Distribution string    `db:"distribution"`
	// Current is the current version, nil before the first build.
	Current *CurrentRecord `db:"current"`
}

// CurrentRecord is the part of a distribution's current version that the next build continues from.
type CurrentRecord struct {
	ID               uuid.UUID `db:"id"`
	Number           int64     `db:"number"`
	GeneratorVersion int       `db:"generator_version"`
	ReleaseDate      time.Time `db:"release_date"`
}

// VersionRecord is the stored form of a version of a distribution's index, one row of the index_versions table,
// with its files and the packages that it lists.
type VersionRecord struct {
	ID           uuid.UUID `db:"id"`
	RepositoryID uuid.UUID `db:"repository_id"`
	Distribution string    `db:"distribution"`
	// Number counts up per distribution, from 1.
	Number int64 `db:"number"`
	// GeneratorVersion is the version of the renderer that built it.
	GeneratorVersion int `db:"generator_version"`
	// ReleaseDate is apt's Release Date, or rpm-md's timestamp.
	ReleaseDate time.Time `db:"release_date"`
	BuiltAt     time.Time `db:"built_at"`
	// SigningKeyID and Fingerprint name the key that signed the version, both nil for an unsigned one.
	SigningKeyID *uuid.UUID `db:"signing_key_id"`
	Fingerprint  *string    `db:"fingerprint"`
	// Files are the version's files, ordered by path.
	Files []FileRecord `db:"-"`
	// PackageIDs are the IDs of the packages that the version lists, in any order. GetCurrent leaves them out.
	PackageIDs []uuid.UUID `db:"-"`
}

// FileRecord is the stored form of a file of a version, one row of the index_files table.
type FileRecord struct {
	// Path is the file's path relative to the distribution's directory, such as Release or repodata/repomd.xml.
	Path string `db:"path"`
	// SHA256 is the content's SHA-256, in lowercase hex.
	SHA256      string `db:"sha256"`
	Size        int64  `db:"size"`
	ContentType string `db:"content_type"`
}

// StoredFile is a file of a kept version, as a client fetches it: with the version that holds it, whose blob
// holds its content.
type StoredFile struct {
	FileRecord

	VersionID uuid.UUID `db:"version_id"`
	BuiltAt   time.Time `db:"built_at"`
}

// GeneratorRecord is the generator version of a distribution's current index, for the builds at startup.
type GeneratorRecord struct {
	RepositoryID     uuid.UUID `db:"repository_id"`
	Distribution     string    `db:"distribution"`
	GeneratorVersion int       `db:"generator_version"`
}

// Blob is the stored content of an index file, open for reading. The caller closes it.
type Blob interface {
	io.ReadSeekCloser
	// Size returns the size of the content in bytes.
	Size() int64
}
