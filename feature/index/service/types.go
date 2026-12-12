// Package service implements the index domain: the files that package clients read to learn what a distribution
// holds, apt's Release and Packages or rpm-md's repodata, built as a whole new version on every change, signed with
// the repository's key, and kept with the two versions before it.
package service

import (
	"context"
	"uuid"

	"pkgsilo/core/pagination"
	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
	signingkeyservice "pkgsilo/feature/signingkey/service"
)

// Kept is the number of versions of a distribution's index that are kept: the current one and the two before it,
// so that a client in the middle of an update still finds the files of the index it read.
const Kept = 3

// Features are the other features that a build reads from and signs with, each built with authz.AllowAll, since
// the index service acts as the system.
type Features struct {
	Repositories Repositories
	Packages     Packages
	SigningKeys  SigningKeys
}

// Repositories are the repositories whose distributions have indexes, as the index service needs them. The
// repository service, built to allow everything, implements it.
type Repositories interface {
	// Get returns the repository with the given ID, or repositoryservice.ErrRepositoryNotFound.
	Get(ctx context.Context, actor, id uuid.UUID) (repositoryservice.Repository, error)
	// List returns the page of up to limit repositories that skips the first offset, ordered by creation time.
	List(
		ctx context.Context, actor uuid.UUID, filter repositoryservice.ListFilter, offset, limit int,
	) (pagination.Page[repositoryservice.Repository], error)
	// DistributionNames returns the names of the distributions of the repository with the given ID, in order.
	DistributionNames(ctx context.Context, actor, repositoryID uuid.UUID) ([]string, error)
}

// Packages are the packages that the indexes list, as the index service needs them. The package service, built to
// allow everything, implements it.
type Packages interface {
	// List returns the page of up to limit packages of the repository that skips the first offset, out of those
	// that the filter keeps.
	List(
		ctx context.Context, actor, repositoryID uuid.UUID, filter packageservice.ListFilter, offset, limit int,
	) (pagination.Page[packageservice.Package], error)
	// Download opens the file of the package with the given ID of the repository. The caller closes the content.
	Download(ctx context.Context, actor, repositoryID, id uuid.UUID) (packageservice.Download, error)
}

// SigningKeys are the keys that sign the indexes of the repositories that link them, as the index service needs
// them. The signing key service, built to allow everything, implements it.
type SigningKeys interface {
	// Sign signs message with the signing key with the given ID, clearsigned and detached, or returns
	// signingkeyservice.ErrSigningKeyExpired for a key that can't sign anymore.
	Sign(ctx context.Context, actor, id uuid.UUID, message []byte) (signingkeyservice.Signature, error)
}
