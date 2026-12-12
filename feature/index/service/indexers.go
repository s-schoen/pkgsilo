package service

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
)

// PackageIndexer is the index service as the package service needs it, with the package service's errors.
type PackageIndexer struct {
	indexes IndexService
}

var _ packageservice.Indexer = (*PackageIndexer)(nil)

// NewPackageIndexer returns a PackageIndexer that builds with indexes.
func NewPackageIndexer(indexes IndexService) *PackageIndexer {
	return &PackageIndexer{indexes: indexes}
}

// Lock locks the indexes of the distributions with the given names of the repository with the given ID.
func (i *PackageIndexer) Lock(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	return toPackageError(i.indexes.Lock(ctx, repositoryID, distributions))
}

// LockAll locks the indexes of every distribution of the repository with the given ID.
func (i *PackageIndexer) LockAll(ctx context.Context, repositoryID uuid.UUID) error {
	return toPackageError(i.indexes.LockAll(ctx, repositoryID))
}

// Rebuild builds the indexes of the distributions with the given names of the repository with the given ID.
func (i *PackageIndexer) Rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	return toPackageError(i.indexes.Rebuild(ctx, repositoryID, distributions))
}

// RepositoryIndexer is the index service as the repository service needs it, with the repository service's
// errors.
type RepositoryIndexer struct {
	indexes IndexService
}

var _ repositoryservice.Indexer = (*RepositoryIndexer)(nil)

// NewRepositoryIndexer returns a RepositoryIndexer that builds with indexes.
func NewRepositoryIndexer(indexes IndexService) *RepositoryIndexer {
	return &RepositoryIndexer{indexes: indexes}
}

// Rebuild builds the indexes of the distributions with the given names of the repository with the given ID.
func (i *RepositoryIndexer) Rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	return toRepositoryError(i.indexes.Rebuild(ctx, repositoryID, distributions))
}

// RebuildAll builds the index of every distribution of the repository with the given ID.
func (i *RepositoryIndexer) RebuildAll(ctx context.Context, repositoryID uuid.UUID) error {
	return toRepositoryError(i.indexes.RebuildAll(ctx, repositoryID))
}

// LockAll locks the indexes of every distribution of the repository with the given ID.
func (i *RepositoryIndexer) LockAll(ctx context.Context, repositoryID uuid.UUID) error {
	return toRepositoryError(i.indexes.LockAll(ctx, repositoryID))
}

// RemoveDistribution locks the index of the distribution with the name of the repository with the given ID for
// its deletion, and deletes the index's files once the deletion commits.
func (i *RepositoryIndexer) RemoveDistribution(ctx context.Context, repositoryID uuid.UUID, distribution string) error {
	return toRepositoryError(i.indexes.RemoveDistribution(ctx, repositoryID, distribution))
}

// toPackageError replaces the index service's errors with those of the package service, and wraps the others.
func toPackageError(err error) error {
	if err == nil {
		return nil
	}
	if expired, ok := errors.AsType[*SigningKeyExpiredError](err); ok {
		return &packageservice.SigningKeyExpiredError{SigningKeyID: expired.SigningKeyID}
	}
	switch {
	case errors.Is(err, ErrDistributionNotFound):
		return packageservice.ErrDistributionNotFound
	case errors.Is(err, ErrRepositoryNotFound):
		return packageservice.ErrRepositoryNotFound
	default:
		return fmt.Errorf("index: %w", err)
	}
}

// toRepositoryError replaces the index service's errors with those of the repository service, and wraps the
// others.
func toRepositoryError(err error) error {
	if err == nil {
		return nil
	}
	if expired, ok := errors.AsType[*SigningKeyExpiredError](err); ok {
		return &repositoryservice.SigningKeyExpiredError{SigningKeyID: expired.SigningKeyID}
	}
	switch {
	case errors.Is(err, ErrDistributionNotFound):
		return repositoryservice.ErrDistributionNotFound
	case errors.Is(err, ErrRepositoryNotFound):
		return repositoryservice.ErrRepositoryNotFound
	default:
		return fmt.Errorf("index: %w", err)
	}
}
