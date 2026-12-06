package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"time"
	"uuid"

	"go.opentelemetry.io/otel/metric"

	"pkgsilo/core/authz"
	"pkgsilo/core/packagefile"
	"pkgsilo/feature/package/repository"
)

// PackageService manages the packages in the pools of repositories. Changes are attributed to the given actor.
//
// A repository that the actor may not read is reported like a missing one by every method, before anything else
// is checked, and so is a package. A package that the actor may read, but not do the method's action to, is
// reported with authz.ErrDenied. Every package that it returns holds only the fields that the actor may read, and
// the ID.
type PackageService interface {
	// Upload stores the package file read from body in the pool of the repository with the given ID, parsed as
	// the repository's format, and returns the new package. It reads body only after it checked that the actor
	// may read the repository, and decides package:create on the package parsed from it, so the whole body is
	// received before that decision.
	//
	// It returns ErrPackageTooLarge for a body larger than the largest package allowed, an *InvalidPackageError
	// for one that isn't a valid package of the repository's format, and authz.ErrDenied if the actor may not
	// create the package, each without storing anything. If the repository already has a package with the same
	// name, version and architecture, it returns that package, not created, if it has the same bytes, and
	// ErrPackageExists otherwise; nothing is ever overwritten. A new or existing package that the actor may not
	// read is returned with only its ID.
	Upload(ctx context.Context, actor, repositoryID uuid.UUID, body io.Reader) (Upload, error)
	// Get returns the package with the given ID of the repository.
	Get(ctx context.Context, actor, repositoryID, id uuid.UUID) (Package, error)
	// Download opens the file of the package with the given ID of the repository. It needs package:download,
	// and reveals the file's name and size to an actor that may download it, even if it may not read those
	// fields. The caller closes the content.
	Download(ctx context.Context, actor, repositoryID, id uuid.UUID) (Download, error)
}

// Repositories are the repositories that packages live in, as the package service needs them. The repository
// service implements it.
type Repositories interface {
	// Format returns the format of the repository with the given ID, if the actor may read the repository,
	// whether or not it may read the format field. It reports a repository that the actor may not read like a
	// missing one.
	Format(ctx context.Context, actor, id uuid.UUID) (string, error)
}

type packageService struct {
	repo         repository.PackageRepository
	files        repository.FileRepository
	repositories Repositories
	authorizer   authz.Authorizer
	parser       *packagefile.Parser
	maxSize      int64
	logger       *slog.Logger
	metrics      uploadMetrics
	now          func() time.Time
}

// NewPackageService returns a PackageService that stores package records in repo and their files in files, learns
// about their repositories from repositories, asks authorizer what an actor may do, and parses uploads with parser.
// An upload is at most maxSize bytes. A file that the service fails to delete, and so leaves behind, is logged to
// logger, since the request that left it still succeeds. The uploads are measured with meterProvider.
func NewPackageService(
	repo repository.PackageRepository, files repository.FileRepository, repositories Repositories,
	authorizer authz.Authorizer, parser *packagefile.Parser, maxSize int64, logger *slog.Logger,
	meterProvider metric.MeterProvider,
) PackageService {
	return &packageService{
		repo: repo, files: files, repositories: repositories, authorizer: authorizer, parser: parser,
		maxSize: maxSize, logger: logger, metrics: newUploadMetrics(meterProvider), now: time.Now,
	}
}

func (s *packageService) Upload(
	ctx context.Context, actor, repositoryID uuid.UUID, body io.Reader,
) (Upload, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Upload{}, fmt.Errorf("upload package: %w", err)
	}

	// The repository's read comes before the body is read. The format decides the parsing, not what the actor
	// sees, so the actor needn't be allowed to read it.
	format, err := s.repositories.Format(ctx, actor, repositoryID)
	if err != nil {
		return Upload{}, fmt.Errorf("upload package: %w", translateError(err))
	}

	id := uuid.NewV4()
	sum := sha256.New()
	discard, err := s.files.Put(ctx, repositoryID, id, io.TeeReader(&limitedReader{r: body, n: s.maxSize}, sum))
	if errors.Is(err, errTooLarge) {
		s.metrics.recordOutcome(ctx, format, outcomeInvalid)
		return Upload{}, fmt.Errorf("upload package: %w", ErrPackageTooLarge)
	}
	if err != nil {
		return Upload{}, fmt.Errorf("upload package: %w", err)
	}

	upload, keep, err := s.store(ctx, decider, actor, repositoryID, id, format, sum)
	if !keep {
		if discardErr := discard(ctx); discardErr != nil {
			s.logger.ErrorContext(ctx, "the file of a package that wasn't stored is left behind",
				"error", discardErr, "repository_id", repositoryID, "package_id", id)
		}
	}
	if err != nil {
		return Upload{}, fmt.Errorf("upload package: %w", err)
	}

	return upload, nil
}

func (s *packageService) Get(ctx context.Context, actor, repositoryID, id uuid.UUID) (Package, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Package{}, fmt.Errorf("get package: %w", err)
	}

	rec, _, err := s.getReadable(ctx, decider, actor, repositoryID, id)
	if err != nil {
		return Package{}, fmt.Errorf("get package: %w", err)
	}

	access, err := actions.Access(decider, toResource(rec))
	if err != nil {
		return Package{}, fmt.Errorf("get package: %w", err)
	}

	return toPackage.Map(rec, access), nil
}

func (s *packageService) Download(ctx context.Context, actor, repositoryID, id uuid.UUID) (Download, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Download{}, fmt.Errorf("download package: %w", err)
	}

	rec, format, err := s.getReadable(ctx, decider, actor, repositoryID, id)
	if err != nil {
		return Download{}, fmt.Errorf("download package: %w", err)
	}

	can, err := decider.Can(actionDownload, toResource(rec))
	if err != nil {
		return Download{}, fmt.Errorf("download package: check download: %w", err)
	}
	if !can {
		return Download{}, fmt.Errorf("download package: %w", authz.ErrDenied)
	}

	file, err := s.files.Open(ctx, repositoryID, id)
	if err != nil {
		return Download{}, fmt.Errorf("download package: %w", translateError(err))
	}

	return Download{
		Filename: rec.Filename, Format: format, Size: file.Size(), CreatedAt: rec.CreatedAt, Content: file,
	}, nil
}

// store parses the file stored for the package with the given ID, whose bytes have the SHA-256 sum, and stores
// its record, if the decider allows creating it. It reports whether the file is kept: only if the package is new.
func (s *packageService) store(
	ctx context.Context, decider authz.Decider, actor, repositoryID, id uuid.UUID, format string, sum hash.Hash,
) (Upload, bool, error) {
	metadata, size, err := s.parse(ctx, repositoryID, id, format)
	if err != nil {
		return Upload{}, false, err
	}

	rec := repository.Record{
		ID:           id,
		RepositoryID: repositoryID,
		Name:         metadata.Name,
		Version:      metadata.Version,
		Architecture: metadata.Architecture,
		Filename:     metadata.Filename,
		Size:         size,
		SHA256:       hex.EncodeToString(sum.Sum(nil)),
		Summary:      metadata.Summary,
		Description:  metadata.Description,
		Maintainer:   metadata.Maintainer,
		Homepage:     metadata.Homepage,
		CreatedBy:    actor,
		CreatedAt:    s.now(),
	}
	resource := toResource(rec)
	can, err := decider.Can(actionCreate, resource)
	if err != nil {
		return Upload{}, false, fmt.Errorf("check create: %w", err)
	}
	if !can {
		s.metrics.recordOutcome(ctx, format, outcomeDenied)
		return Upload{}, false, authz.ErrDenied
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIf(decider, resource)
	if err != nil {
		return Upload{}, false, fmt.Errorf("check access: %w", err)
	}

	stored, err := s.repo.Insert(ctx, rec)
	if errors.Is(err, repository.ErrDuplicate) {
		// Also the loser of two identical uploads that race.
		upload, err := s.existing(ctx, decider, rec, format)
		return upload, false, err
	}
	if err != nil {
		return Upload{}, false, translateError(err)
	}

	s.metrics.recordOutcome(ctx, format, outcomeCreated)

	return Upload{Package: toPackage.Map(stored, access), Created: true}, true, nil
}

// parse returns the metadata of the file stored for the package with the given ID, parsed as the format, and the
// file's size, which it records. It returns an *InvalidPackageError for a file that isn't a valid package of the
// format.
func (s *packageService) parse(
	ctx context.Context, repositoryID, id uuid.UUID, format string,
) (packagefile.Metadata, int64, error) {
	file, err := s.files.Open(ctx, repositoryID, id)
	if err != nil {
		return packagefile.Metadata{}, 0, fmt.Errorf("open the received file: %w", err)
	}
	size := file.Size()
	s.metrics.recordSize(ctx, format, size)

	metadata, err := s.parser.Parse(ctx, format, file, size)
	if closeErr := file.Close(); closeErr != nil && err == nil {
		err = fmt.Errorf("close the received file: %w", closeErr)
	}
	if errors.Is(err, packagefile.ErrInvalid) {
		s.metrics.recordOutcome(ctx, format, outcomeInvalid)
		return packagefile.Metadata{}, 0, &InvalidPackageError{Reason: err.Error()}
	}
	if err != nil {
		return packagefile.Metadata{}, 0, fmt.Errorf("parse package: %w", err)
	}

	return metadata, size, nil
}

// existing returns the package of the repository with the name, version and architecture of rec, the package
// of an upload that the repository already has, if it has the same bytes as rec. It returns ErrPackageExists
// otherwise.
func (s *packageService) existing(
	ctx context.Context, decider authz.Decider, rec repository.Record, format string,
) (Upload, error) {
	existing, err := s.repo.GetByIdentity(ctx, rec.RepositoryID, rec.Name, rec.Version, rec.Architecture)
	if errors.Is(err, repository.ErrNotFound) {
		// Deleted since the insert failed: still a conflict, which a retry resolves.
		s.metrics.recordOutcome(ctx, format, outcomeConflict)
		return Upload{}, ErrPackageExists
	}
	if err != nil {
		return Upload{}, fmt.Errorf("get existing package: %w", translateError(err))
	}
	if existing.SHA256 != rec.SHA256 {
		s.metrics.recordOutcome(ctx, format, outcomeConflict)
		return Upload{}, ErrPackageExists
	}

	access, err := actions.AccessIf(decider, toResource(existing))
	if err != nil {
		return Upload{}, fmt.Errorf("check access: %w", err)
	}
	s.metrics.recordOutcome(ctx, format, outcomeExisting)

	return Upload{Package: toPackage.Map(existing, access)}, nil
}

// getReadable returns the record of the package with the given ID of the repository, and the repository's
// format. It reports a repository that the actor may not read like a missing one, and so a package that the
// decider doesn't allow to read, so that every endpoint hides them before checking anything else.
func (s *packageService) getReadable(
	ctx context.Context, decider authz.Decider, actor, repositoryID, id uuid.UUID,
) (repository.Record, string, error) {
	format, err := s.repositories.Format(ctx, actor, repositoryID)
	if err != nil {
		return repository.Record{}, "", translateError(err)
	}

	rec, err := s.repo.Get(ctx, repositoryID, id)
	if err != nil {
		return repository.Record{}, "", translateError(err)
	}

	can, err := decider.Can(actions.Read(), toResource(rec))
	if err != nil {
		return repository.Record{}, "", fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.Record{}, "", ErrPackageNotFound
	}

	return rec, format, nil
}

// toResource returns the package of a record as a resource of decisions: in its repository, with its name,
// version and architecture.
func toResource(rec repository.Record) authz.Resource {
	return actions.Resource(rec.ID, rec.RepositoryID, map[string]string{
		attributeName:         rec.Name,
		attributeVersion:      rec.Version,
		attributeArchitecture: rec.Architecture,
	})
}

// toPackage builds the package of a record, with its ID and the fields that the actor may read. Every other
// field stays hidden.
var toPackage = authz.NewMapper[repository.Record, Package](actions)

// errTooLarge is the error of a limitedReader past its limit.
var errTooLarge = errors.New("body exceeds the limit")

// limitedReader reads from r, and fails with errTooLarge once r holds more than n further bytes.
type limitedReader struct {
	r io.Reader
	n int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		// Only to tell whether r ends here.
		var probe [1]byte
		n, err := l.r.Read(probe[:])
		if n > 0 {
			return 0, errTooLarge
		}
		return 0, err //nolint:wrapcheck // io.EOF must stay as it is.
	}

	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)

	return n, err //nolint:wrapcheck // io.EOF must stay as it is.
}
