// Package service implements the index domain: the files that package clients read to learn what a distribution
// holds, apt's Release and Packages or rpm-md's repodata, built as a whole new version on every change, signed with
// the repository's key, and kept with the two versions before it.
package service

import (
	"context"
	"io"
	"time"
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

// ClientDependencies are what a ClientService decides with and reads from besides the index records.
type ClientDependencies struct {
	// Pulls decides what the actor may pull: the repository service built with the application's authorizer.
	Pulls Pulls
	// Packages and SigningKeys are read as the system: the services built with authz.AllowAll.
	Packages    Packages
	SigningKeys PublicKeys
}

// Pulls are the repositories that package clients pull from, as the client service needs them. The repository
// service, built with the application's authorizer, implements it.
type Pulls interface {
	// Pullable returns the repository with the name with the distributions that the actor may pull, or
	// repositoryservice.ErrRepositoryNotFound for a missing one and one that the actor may pull no distribution
	// of.
	Pullable(ctx context.Context, actor uuid.UUID, name string) (repositoryservice.Pullable, error)
}

// PublicKeys are the signing keys whose public keys clients import, as the client service needs them. The signing
// key service, built to allow everything, implements it.
type PublicKeys interface {
	// Get returns the signing key with the given ID, or signingkeyservice.ErrSigningKeyNotFound.
	Get(ctx context.Context, actor, id uuid.UUID) (signingkeyservice.SigningKey, error)
}

// Distributions are the distributions whose indexes the view service shows, as it needs them. The repository
// service, built with the application's authorizer, implements it.
type Distributions interface {
	// GetDistribution returns the distribution with the name of the repository with the given ID, for an actor
	// that may read the repository's distributions. It returns repositoryservice.ErrRepositoryNotFound for a
	// repository that is missing or that the actor may not read, authz.ErrDenied for one whose distributions it
	// may not read, and repositoryservice.ErrDistributionNotFound for a missing distribution.
	GetDistribution(
		ctx context.Context, actor, repositoryID uuid.UUID, name string,
	) (repositoryservice.Distribution, error)
}

// Index is the current version of a distribution's index, as the users of the API see it.
type Index struct {
	// Version counts the versions of the distribution's index up, from 1.
	Version int64
	BuiltAt time.Time
	// SigningKeyID and Fingerprint name the key that signed the version, both nil for an unsigned one.
	SigningKeyID *uuid.UUID
	Fingerprint  *string
	// Files are the files that clients read, ordered by path.
	Files []IndexFile
}

// IndexFile is a file of an index version.
type IndexFile struct {
	// Path is relative to the distribution's directory, such as Release or repodata/repomd.xml.
	Path string
	Size int64
	// SHA256 is the content's SHA-256, in lowercase hex.
	SHA256 string
}

// ClientFile is a file that a package client fetches, open for reading. The caller closes Content.
type ClientFile struct {
	Content     io.ReadSeekCloser
	ContentType string
	// ModifiedAt is when the file last changed, such as when its package was uploaded, or the zero time for an
	// index file whose content changes at its path, such as Release: HTTP has times to the second, which can't
	// tell apart the versions built within one second, so a client that asked whether its copy of the older one
	// changed since would keep it.
	ModifiedAt time.Time
	// SHA256 is the content's SHA-256, in lowercase hex, for an index file, which tells its versions apart, and
	// empty for any other file.
	SHA256 string
	// Immutable is true for a file whose path names its content, such as by its hash or its package's ID, so
	// that the file at the path never changes.
	Immutable bool
	// Public is true for an Immutable file that the anonymous principal may pull too, whoever asked for it, so
	// that shared caches may keep it. It's false for every other file.
	Public bool
}
