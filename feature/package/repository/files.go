package repository

import (
	"context"
	"fmt"
	"io"
	"uuid"

	"pkgsilo/core/blobstore"
)

// FileRepository stores the files of packages, one per package, under the package's repository.
type FileRepository interface {
	// Put stores the file read from r for the package with the given ID of the repository, atomically: it
	// stores either all of it or nothing. An error of r is returned wrapped. It returns discard, which deletes
	// the stored file, for a caller whose later step fails, such as storing the record.
	Put(ctx context.Context, repositoryID, packageID uuid.UUID, r io.Reader) (
		discard func(context.Context) error, err error)
	// Open opens the file of the package with the given ID of the repository. The caller closes it.
	Open(ctx context.Context, repositoryID, packageID uuid.UUID) (File, error)
	// Delete deletes the file of the package with the given ID of the repository.
	Delete(ctx context.Context, repositoryID, packageID uuid.UUID) error
	// DeleteRepository deletes the files of every package of the repository. A repository without files is no
	// error.
	DeleteRepository(ctx context.Context, repositoryID uuid.UUID) error
}

// BlobFileRepository stores the files of packages in a blob store, under the key <repositoryID>/<packageID>, so
// that the files of a repository share a prefix.
type BlobFileRepository struct {
	store blobstore.Store
}

var _ FileRepository = (*BlobFileRepository)(nil)

// NewBlobFileRepository returns a BlobFileRepository that stores files in store.
func NewBlobFileRepository(store blobstore.Store) *BlobFileRepository {
	return &BlobFileRepository{store: store}
}

// Put stores the file read from r for the package with the given ID of the repository.
func (r *BlobFileRepository) Put(
	ctx context.Context, repositoryID, packageID uuid.UUID, reader io.Reader,
) (func(context.Context) error, error) {
	discard, err := r.store.Put(ctx, fileKey(repositoryID, packageID), reader)
	if err != nil {
		return nil, fmt.Errorf("put package file: %w", err)
	}

	return func(ctx context.Context) error {
		if err := discard(ctx); err != nil {
			return fmt.Errorf("discard package file: %w", translateFileError(err))
		}
		return nil
	}, nil
}

// Open opens the file of the package with the given ID of the repository.
func (r *BlobFileRepository) Open(ctx context.Context, repositoryID, packageID uuid.UUID) (File, error) {
	blob, err := r.store.Open(ctx, fileKey(repositoryID, packageID))
	if err != nil {
		return nil, fmt.Errorf("open package file: %w", translateFileError(err))
	}

	return blob, nil
}

// Delete deletes the file of the package with the given ID of the repository.
func (r *BlobFileRepository) Delete(ctx context.Context, repositoryID, packageID uuid.UUID) error {
	if err := r.store.Delete(ctx, fileKey(repositoryID, packageID)); err != nil {
		return fmt.Errorf("delete package file: %w", translateFileError(err))
	}

	return nil
}

// DeleteRepository deletes the files of every package of the repository: the prefix <repositoryID>.
func (r *BlobFileRepository) DeleteRepository(ctx context.Context, repositoryID uuid.UUID) error {
	if err := r.store.DeletePrefix(ctx, repositoryID.String()); err != nil {
		return fmt.Errorf("delete repository files: %w", translateFileError(err))
	}

	return nil
}

// fileKey returns the key of the file of a package in the blob store.
func fileKey(repositoryID, packageID uuid.UUID) string {
	return repositoryID.String() + "/" + packageID.String()
}
