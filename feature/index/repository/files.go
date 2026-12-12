package repository

import (
	"context"
	"fmt"
	"io"
	"uuid"

	"pkgsilo/core/blobstore"
)

// FileRepository stores the content of index files, under the version that holds them.
type FileRepository interface {
	// Put stores the content read from r of the file with the SHA-256 of the version with the given ID of the
	// distribution of the repository, atomically. It returns discard, which deletes the stored content, for a
	// caller whose later step fails, such as storing the version.
	Put(ctx context.Context, repositoryID uuid.UUID, distribution string, versionID uuid.UUID, sha256 string,
		r io.Reader) (discard func(context.Context) error, err error)
	// Open opens the content of the file with the SHA-256 of the version with the given ID of the distribution of
	// the repository, or returns ErrFileNotFound. The caller closes it.
	Open(ctx context.Context, repositoryID uuid.UUID, distribution string, versionID uuid.UUID, sha256 string) (
		Blob, error)
	// DeleteVersion deletes the content of every file of the version with the given ID of the distribution of the
	// repository. A version without files is no error.
	DeleteVersion(ctx context.Context, repositoryID uuid.UUID, distribution string, versionID uuid.UUID) error
	// DeleteDistribution deletes the content of every file of every version of the distribution of the
	// repository. A distribution without files is no error.
	DeleteDistribution(ctx context.Context, repositoryID uuid.UUID, distribution string) error
}

// BlobFileRepository stores the content of index files in a blob store, under the key
// <repositoryID>/index/<distribution>/<versionID>/<sha256>, so that the files of a version, of a distribution and
// of a repository each share a prefix, and versions share no blob: deleting one can't touch another's. The
// repository's prefix is that of the packages' files too, which go with it.
type BlobFileRepository struct {
	store blobstore.Store
}

var _ FileRepository = (*BlobFileRepository)(nil)

// NewBlobFileRepository returns a BlobFileRepository that stores the content in store.
func NewBlobFileRepository(store blobstore.Store) *BlobFileRepository {
	return &BlobFileRepository{store: store}
}

// Put stores the content of a file of a version.
func (r *BlobFileRepository) Put(
	ctx context.Context, repositoryID uuid.UUID, distribution string, versionID uuid.UUID, sha256 string,
	reader io.Reader,
) (func(context.Context) error, error) {
	discard, err := r.store.Put(ctx, versionPrefix(repositoryID, distribution, versionID)+"/"+sha256, reader)
	if err != nil {
		return nil, fmt.Errorf("put index file: %w", err)
	}

	return func(ctx context.Context) error {
		if err := discard(ctx); err != nil {
			return fmt.Errorf("discard index file: %w", translateFileError(err))
		}
		return nil
	}, nil
}

// Open opens the content of a file of a version.
func (r *BlobFileRepository) Open(
	ctx context.Context, repositoryID uuid.UUID, distribution string, versionID uuid.UUID, sha256 string,
) (Blob, error) {
	blob, err := r.store.Open(ctx, versionPrefix(repositoryID, distribution, versionID)+"/"+sha256)
	if err != nil {
		return nil, fmt.Errorf("open index file: %w", translateFileError(err))
	}

	return blob, nil
}

// DeleteVersion deletes the content of the files of a version: its prefix.
func (r *BlobFileRepository) DeleteVersion(
	ctx context.Context, repositoryID uuid.UUID, distribution string, versionID uuid.UUID,
) error {
	if err := r.store.DeletePrefix(ctx, versionPrefix(repositoryID, distribution, versionID)); err != nil {
		return fmt.Errorf("delete index version files: %w", translateFileError(err))
	}

	return nil
}

// DeleteDistribution deletes the content of the files of every version of a distribution: its prefix.
func (r *BlobFileRepository) DeleteDistribution(
	ctx context.Context, repositoryID uuid.UUID, distribution string,
) error {
	if err := r.store.DeletePrefix(ctx, distributionPrefix(repositoryID, distribution)); err != nil {
		return fmt.Errorf("delete index distribution files: %w", translateFileError(err))
	}

	return nil
}

// distributionPrefix returns the prefix of the keys of a distribution's index files.
func distributionPrefix(repositoryID uuid.UUID, distribution string) string {
	return repositoryID.String() + "/index/" + distribution
}

// versionPrefix returns the prefix of the keys of a version's files.
func versionPrefix(repositoryID uuid.UUID, distribution string, versionID uuid.UUID) string {
	return distributionPrefix(repositoryID, distribution) + "/" + versionID.String()
}
