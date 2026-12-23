package repository

import (
	"context"
	"fmt"

	"pkgsilo/core/blobstore"
)

// StorageRepository reaches the storage of the files, such as the packages.
type StorageRepository interface {
	// Check verifies that the storage accepts writes. It returns an error once ctx ends, even if the storage hangs.
	Check(ctx context.Context) error
}

// BlobStorageRepository reaches the storage in a blob store.
type BlobStorageRepository struct {
	store blobstore.Store
}

var _ StorageRepository = (*BlobStorageRepository)(nil)

// NewBlobStorageRepository returns a BlobStorageRepository that reaches store.
func NewBlobStorageRepository(store blobstore.Store) *BlobStorageRepository {
	return &BlobStorageRepository{store: store}
}

// Check verifies that the storage accepts writes.
func (r *BlobStorageRepository) Check(ctx context.Context) error {
	if err := r.store.Check(ctx); err != nil {
		return fmt.Errorf("check blob store: %w", err)
	}

	return nil
}
