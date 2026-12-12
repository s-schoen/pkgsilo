package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"time"
	"uuid"

	"pkgsilo/core/audit"
	"pkgsilo/feature/index/repository"
	repositoryservice "pkgsilo/feature/repository/service"
)

// The content types of the packages' files, as clients get them from the pool.
const (
	contentTypeDeb = "application/vnd.debian.binary-package"
	contentTypeRPM = "application/x-rpm"
)

var (
	// byHashPath matches the path of an apt index file by its SHA-256, <dir>/by-hash/SHA256/<hex>, with the
	// directory and the hash as its groups.
	byHashPath = regexp.MustCompile(`^(.+)/by-hash/SHA256/([0-9a-f]{64})$`)
	// hashNamedPath matches the path of an rpm-md metadata file named after its SHA-256, repodata/<hex>-<name>, with
	// the hash as its group.
	hashNamedPath = regexp.MustCompile(`^` + rpmDir + `([0-9a-f]{64})-[^/]+$`)
)

// ClientService serves the files that package clients read from a repository: the index files of its
// distributions, the packages' files in its pool and its public key. It decides with the actor's repository:pull
// for the distribution they belong to, and never with the package's own actions, since an index is built once for
// every client of a distribution. A repository, distribution, file or package that the actor may not pull is
// reported like a missing one.
type ClientService interface {
	// IndexFile opens the file at path, relative to the distribution's directory, of the index of the distribution
	// with the name of the repository with the name, for an actor that may pull the distribution: a file of the
	// current version by its path, such as Release, or a file of a kept version by its hash, at apt's
	// <dir>/by-hash/SHA256/<hex> or rpm-md's repodata/<hex>-<name>, which is immutable.
	//
	// It returns ErrRepositoryNotFound for a repository that the actor may pull no distribution of,
	// ErrDistributionNotFound for a distribution that it may not pull, and ErrFileNotFound for a path that no
	// file has.
	IndexFile(ctx context.Context, actor uuid.UUID, repositoryName, distribution, filePath string) (ClientFile, error)
	// PoolFile opens the file of the package with the given ID of the repository with the name, which is
	// immutable, if the filename is the package's and a kept version of the index of a distribution that the actor
	// may pull lists the package. A client that read an index before the package was unpublished from it still
	// gets the file, until the version is dropped.
	//
	// It returns ErrRepositoryNotFound for a repository that the actor may pull no distribution of, and
	// ErrPackageNotFound for any other package.
	PoolFile(ctx context.Context, actor uuid.UUID, repositoryName string, packageID uuid.UUID, filename string) (
		ClientFile, error)
	// PublicKey returns the armored public key of the signing key that the repository with the name links, for an
	// actor that may pull at least one of its distributions.
	//
	// It returns ErrRepositoryNotFound for a repository that the actor may pull no distribution of, and
	// ErrFileNotFound for an unsigned one.
	PublicKey(ctx context.Context, actor uuid.UUID, repositoryName string) (ClientFile, error)
}

type clientService struct {
	repo        repository.Repository
	files       repository.FileRepository
	pulls       Pulls
	packages    Packages
	signingKeys PublicKeys
}

// NewClientService returns a ClientService that reads the index records from repo and their content from files,
// decides pulls with deps.Pulls, and reads the packages' files and the public keys as the system through
// deps.Packages and deps.SigningKeys.
func NewClientService(
	repo repository.Repository, files repository.FileRepository, deps ClientDependencies,
) ClientService {
	return &clientService{
		repo: repo, files: files, pulls: deps.Pulls, packages: deps.Packages, signingKeys: deps.SigningKeys,
	}
}

func (s *clientService) IndexFile(
	ctx context.Context, actor uuid.UUID, repositoryName, distribution, filePath string,
) (ClientFile, error) {
	pullable, err := s.pulls.Pullable(ctx, actor, repositoryName)
	if err != nil {
		return ClientFile{}, fmt.Errorf("get index file: %w", translateError(err))
	}
	if !slices.Contains(pullable.Distributions, distribution) {
		return ClientFile{}, fmt.Errorf("get index file: %w", ErrDistributionNotFound)
	}

	f, immutable, err := s.lookup(ctx, pullable, distribution, filePath)
	if errors.Is(err, repository.ErrNotFound) {
		return ClientFile{}, fmt.Errorf("get index file: %w", ErrFileNotFound)
	}
	if err != nil {
		return ClientFile{}, fmt.Errorf("get index file: %w", err)
	}

	blob, err := s.files.Open(ctx, pullable.ID, distribution, f.VersionID, f.SHA256)
	if errors.Is(err, repository.ErrFileNotFound) {
		// The version was dropped, and its files deleted, since its record was read.
		return ClientFile{}, fmt.Errorf("get index file: %w", ErrFileNotFound)
	}
	if err != nil {
		return ClientFile{}, fmt.Errorf("get index file: %w", err)
	}

	public := false
	if immutable {
		public, err = s.anonymousMayPull(ctx, actor, repositoryName, pullable, []string{distribution})
		if err != nil {
			return ClientFile{}, errors.Join(fmt.Errorf("get index file: %w", err), closeErr(blob))
		}
	}

	file := ClientFile{
		Content: blob, ContentType: f.ContentType, SHA256: f.SHA256, Immutable: immutable, Public: public,
	}
	if immutable {
		// When the newest version that holds it was built.
		file.ModifiedAt = f.BuiltAt
	}

	return file, nil
}

func (s *clientService) PoolFile(
	ctx context.Context, actor uuid.UUID, repositoryName string, packageID uuid.UUID, filename string,
) (ClientFile, error) {
	pullable, err := s.pulls.Pullable(ctx, actor, repositoryName)
	if err != nil {
		return ClientFile{}, fmt.Errorf("get pool file: %w", translateError(err))
	}

	listedIn, err := s.repo.ListPackageDistributions(ctx, pullable.ID, packageID)
	if err != nil {
		return ClientFile{}, fmt.Errorf("get pool file: %w", err)
	}
	if !slices.ContainsFunc(listedIn, func(name string) bool { return slices.Contains(pullable.Distributions, name) }) {
		return ClientFile{}, fmt.Errorf("get pool file: %w", ErrPackageNotFound)
	}

	file, err := s.packages.Download(ctx, audit.SystemActor(), pullable.ID, packageID)
	if err != nil {
		return ClientFile{}, fmt.Errorf("get pool file: %w", translateError(err))
	}
	if file.Filename != filename {
		if err := file.Content.Close(); err != nil {
			return ClientFile{}, fmt.Errorf("get pool file: close: %w", err)
		}
		return ClientFile{}, fmt.Errorf("get pool file: %w", ErrPackageNotFound)
	}

	public, err := s.anonymousMayPull(ctx, actor, repositoryName, pullable, listedIn)
	if err != nil {
		return ClientFile{}, errors.Join(fmt.Errorf("get pool file: %w", err), closeErr(file.Content))
	}

	return ClientFile{
		Content: file.Content, ContentType: packageContentType(file.Format), ModifiedAt: file.CreatedAt,
		Immutable: true, Public: public,
	}, nil
}

func (s *clientService) PublicKey(ctx context.Context, actor uuid.UUID, repositoryName string) (ClientFile, error) {
	pullable, err := s.pulls.Pullable(ctx, actor, repositoryName)
	if err != nil {
		return ClientFile{}, fmt.Errorf("get public key: %w", translateError(err))
	}
	if pullable.SigningKeyID == nil {
		return ClientFile{}, fmt.Errorf("get public key: %w", ErrFileNotFound)
	}

	key, err := s.signingKeys.Get(ctx, audit.SystemActor(), *pullable.SigningKeyID)
	if err != nil {
		return ClientFile{}, fmt.Errorf("get public key: %w", translateError(err))
	}
	publicKey, err := visible(key.PublicKey, "publicKey")
	if err != nil {
		return ClientFile{}, fmt.Errorf("get public key: %w", err)
	}
	updatedAt, err := visible(key.UpdatedAt, "updatedAt")
	if err != nil {
		return ClientFile{}, fmt.Errorf("get public key: %w", err)
	}

	// The key changes when it's extended, and the repository's when it links another one.
	return ClientFile{
		Content: nopCloser{bytes.NewReader([]byte(publicKey))}, ContentType: contentTypeKeys,
		ModifiedAt: latest(updatedAt, pullable.UpdatedAt),
	}, nil
}

// anonymousMayPull reports whether the anonymous principal may pull one of the distributions of the repository,
// whose pullable the actor got, so that a file of them may be kept in shared caches.
func (s *clientService) anonymousMayPull(
	ctx context.Context, actor uuid.UUID, repositoryName string, pullable repositoryservice.Pullable,
	distributions []string,
) (bool, error) {
	if actor != audit.AnonymousActor() {
		var err error
		pullable, err = s.pulls.Pullable(ctx, audit.AnonymousActor(), repositoryName)
		if errors.Is(err, repositoryservice.ErrRepositoryNotFound) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("check anonymous pull: %w", err)
		}
	}

	return slices.ContainsFunc(distributions, func(name string) bool {
		return slices.Contains(pullable.Distributions, name)
	}), nil
}

// closeErr closes the file, and returns the error of that, if any, for a request that fails after opening it.
func closeErr(file io.Closer) error {
	if err := file.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}

	return nil
}

// lookup returns the file at the path of the distribution of the repository, and whether its path names its
// content, or repository.ErrNotFound. A path that names a hash finds the file among the kept versions, and only
// if its own path fits the one asked for, so that one file isn't served under another's name.
func (s *clientService) lookup(
	ctx context.Context, pullable repositoryservice.Pullable, distribution, filePath string,
) (repository.StoredFile, bool, error) {
	sha256, fits, ok := namedHash(pullable.Format, filePath)
	if !ok {
		f, err := s.repo.GetCurrentFile(ctx, pullable.ID, distribution, filePath)
		if err != nil {
			return repository.StoredFile{}, false, fmt.Errorf("lookup: %w", err)
		}
		return f, false, nil
	}

	f, err := s.repo.GetFileByHash(ctx, pullable.ID, distribution, sha256)
	if err != nil {
		return repository.StoredFile{}, false, fmt.Errorf("lookup by hash: %w", err)
	}
	if !fits(f.Path) {
		return repository.StoredFile{}, false, fmt.Errorf("lookup by hash: %w", repository.ErrNotFound)
	}

	return f, true, nil
}

// namedHash returns the SHA-256 that the path of an index file of the format names, with whether the path of a
// file with that hash fits it: apt's by-hash path the files of its directory, and an rpm-md hash-named path the
// file at that path. It returns false for a path that names no hash.
func namedHash(format, filePath string) (sha256 string, fits func(string) bool, ok bool) {
	switch format {
	case repositoryservice.FormatDeb:
		if m := byHashPath.FindStringSubmatch(filePath); m != nil {
			return m[2], func(p string) bool { return path.Dir(p) == m[1] }, true
		}
	case repositoryservice.FormatRPM:
		if m := hashNamedPath.FindStringSubmatch(filePath); m != nil {
			return m[1], func(p string) bool { return p == filePath }, true
		}
	}

	return "", nil, false
}

// packageContentType returns the content type of a package's file of the format.
func packageContentType(format string) string {
	if format == repositoryservice.FormatRPM {
		return contentTypeRPM
	}

	return contentTypeDeb
}

// latest returns the later of the times.
func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}

// nopCloser is a ReadSeeker whose Close does nothing.
type nopCloser struct {
	io.ReadSeeker
}

func (nopCloser) Close() error {
	return nil
}
