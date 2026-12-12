package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/database"
	"pkgsilo/core/packagefile"
	"pkgsilo/feature/index/repository"
	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
)

// pageSize is the number of packages or repositories that a build or the startup reads at once.
const pageSize = 500

// IndexService builds the indexes of distributions. It acts as the system, audit.SystemActor, since a build serves
// every client of a distribution, whatever the actor of the change that caused it may read.
type IndexService interface {
	// Rebuild builds a new version of the index of each of the distributions with the given names of the
	// repository with the given ID, from the packages published in it, signed with the key that the repository
	// links, if any, and makes it current. It runs in the transaction in ctx, so that the version commits with the
	// change that caused it, or in one of its own outside one. The builds of a distribution run one after another:
	// each locks the distribution until its transaction ends, several in the order of their names.
	//
	// It returns ErrDistributionNotFound for a name that the repository has no distribution with,
	// ErrRepositoryNotFound for a missing repository, and a *SigningKeyExpiredError for a key that expired, without
	// changing anything. The files of a version are stored before it's committed, and discarded if the transaction
	// rolls back; those of the versions past the kept ones are deleted after it commits, and a file that can't be
	// deleted is logged and left behind.
	Rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error
	// RebuildAll builds a new version of the index of every distribution of the repository with the given ID, as
	// Rebuild does, locking them as LockAll does. A distribution deleted while it waits for its lock is skipped.
	RebuildAll(ctx context.Context, repositoryID uuid.UUID) error
	// Lock locks the indexes of the distributions with the given names of the repository with the given ID until
	// the transaction in ctx ends, in the order of their names, as Rebuild does, for a change to lock them before
	// it changes what they hold. It returns ErrDistributionNotFound for a name that the repository has no
	// distribution with, such as one deleted while it waited for the lock.
	Lock(ctx context.Context, repositoryID uuid.UUID, distributions []string) error
	// LockAll locks the indexes of every distribution of the repository with the given ID, as Lock does. A
	// distribution deleted while it waits for its lock is skipped, and a missing repository has none to lock.
	LockAll(ctx context.Context, repositoryID uuid.UUID) error
	// RemoveDistribution readies the index of the distribution with the name of the repository with the given ID
	// for the distribution's deletion, which the caller runs next in the transaction in ctx, and whose cascade
	// deletes the index's rows. It locks the index as Lock does, so that the deletion waits for the builds that
	// hold the lock instead of deadlocking with them, and deletes the files of the index's versions once the
	// transaction commits: those of the versions alone, since a distribution created with the same name right
	// after builds its own under the same prefix. A file that can't be deleted is logged and left behind. It
	// returns ErrDistributionNotFound for a missing distribution.
	RemoveDistribution(ctx context.Context, repositoryID uuid.UUID, distribution string) error
	// BuildOutdated builds every distribution whose index has no version yet, or one built by an older
	// GeneratorVersion, for the start of the application, each in a transaction of its own. A build that fails,
	// such as for an expired key, is logged at error level and leaves the distribution as it was. It returns an
	// error only if the distributions can't be listed.
	BuildOutdated(ctx context.Context) error
}

type indexService struct {
	repo         repository.Repository
	files        repository.FileRepository
	tx           database.Transactor
	repositories Repositories
	packages     Packages
	signingKeys  SigningKeys
	parser       *packagefile.Parser
	logger       *slog.Logger
	tracer       trace.Tracer
	metrics      buildMetrics
	now          func() time.Time
}

// NewIndexService returns an IndexService that stores the index records in repo and the files' content in files,
// in the transactions of tx, reads repositories, packages and their files and signs through features, and parses
// the packages' files with parser. A file that it fails to delete, and failed builds at startup, are logged to
// logger. The builds are traced with tracerProvider and measured with meterProvider.
func NewIndexService(
	repo repository.Repository, files repository.FileRepository, tx database.Transactor, features Features,
	parser *packagefile.Parser, logger *slog.Logger, meterProvider metric.MeterProvider,
	tracerProvider trace.TracerProvider,
) IndexService {
	return &indexService{
		repo: repo, files: files, tx: tx, repositories: features.Repositories, packages: features.Packages,
		signingKeys: features.SigningKeys,
		parser:      parser, logger: logger, tracer: newTracer(tracerProvider), metrics: newBuildMetrics(meterProvider),
		now: time.Now,
	}
}

func (s *indexService) Rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	if len(distributions) == 0 {
		return nil
	}

	err := s.buildLocked(ctx, repositoryID, func(ctx context.Context) ([]repository.IndexRecord, error) {
		return s.repo.Lock(ctx, repositoryID, distributions)
	})
	if err != nil {
		return fmt.Errorf("rebuild index: %w", err)
	}

	return nil
}

func (s *indexService) RebuildAll(ctx context.Context, repositoryID uuid.UUID) error {
	err := s.buildLocked(ctx, repositoryID, func(ctx context.Context) ([]repository.IndexRecord, error) {
		return s.repo.LockAll(ctx, repositoryID)
	})
	if err != nil {
		return fmt.Errorf("rebuild all indexes: %w", err)
	}

	return nil
}

func (s *indexService) Lock(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	if len(distributions) == 0 {
		return nil
	}
	if _, err := s.repo.Lock(ctx, repositoryID, distributions); err != nil {
		return fmt.Errorf("lock indexes: %w", translateError(err))
	}

	return nil
}

func (s *indexService) LockAll(ctx context.Context, repositoryID uuid.UUID) error {
	if _, err := s.repo.LockAll(ctx, repositoryID); err != nil {
		return fmt.Errorf("lock all indexes: %w", translateError(err))
	}

	return nil
}

func (s *indexService) RemoveDistribution(ctx context.Context, repositoryID uuid.UUID, distribution string) error {
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		if _, err := s.repo.Lock(ctx, repositoryID, []string{distribution}); err != nil {
			return translateError(err)
		}
		// Under the lock, so that no build adds a version.
		ids, err := s.repo.ListVersionIDs(ctx, repositoryID, distribution)
		if err != nil {
			return fmt.Errorf("list versions: %w", err)
		}
		s.tx.AfterCommit(ctx, func(ctx context.Context) {
			for _, id := range ids {
				if err := s.files.DeleteVersion(ctx, repositoryID, distribution, id); err != nil {
					s.logger.ErrorContext(ctx, "the files of a deleted distribution's index version are left behind",
						"error", err, "repository_id", repositoryID, "distribution", distribution, "version_id", id)
				}
			}
		})
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove distribution index: %w", err)
	}

	return nil
}

func (s *indexService) BuildOutdated(ctx context.Context) error {
	current, err := s.repo.ListGeneratorVersions(ctx)
	if err != nil {
		return fmt.Errorf("build outdated indexes: %w", err)
	}
	built := make(map[repository.GeneratorRecord]bool, len(current))
	for _, rec := range current {
		built[rec] = true
	}

	for offset := 0; ; offset += pageSize {
		page, err := s.repositories.List(ctx, audit.SystemActor(), repositoryservice.ListFilter{}, offset, pageSize)
		if err != nil {
			return fmt.Errorf("build outdated indexes: list repositories: %w", translateError(err))
		}
		for _, repo := range page.Items {
			if err := s.buildOutdated(ctx, repo, built); err != nil {
				return fmt.Errorf("build outdated indexes: %w", err)
			}
		}
		if !page.HasMore {
			return nil
		}
	}
}

// buildLocked builds a new version of each of the indexes of the repository with the given ID that lock locks, in
// the order that lock returns them, in the transaction in ctx or one of its own.
func (s *indexService) buildLocked(
	ctx context.Context, repositoryID uuid.UUID, lock func(context.Context) ([]repository.IndexRecord, error),
) error {
	//nolint:wrapcheck // The callers wrap it.
	return s.tx.Run(ctx, func(ctx context.Context) error {
		indexes, err := lock(ctx)
		if err != nil {
			return translateError(err)
		}
		if len(indexes) == 0 {
			return nil
		}
		// The repository is read under the lock, so that a build that waited for one that changed the signing key
		// signs with the new key.
		target, err := s.target(ctx, repositoryID)
		if err != nil {
			return err
		}
		for _, index := range indexes {
			if err := s.build(ctx, target, index); err != nil {
				return fmt.Errorf("distribution %s: %w", index.Distribution, err)
			}
		}
		return nil
	})
}

// buildOutdated builds the distributions of the repository whose current version isn't one of built, the
// distributions with their generator versions, logging the builds that fail.
func (s *indexService) buildOutdated(
	ctx context.Context, repo repositoryservice.Repository, built map[repository.GeneratorRecord]bool,
) error {
	format, err := visible(repo.Format, "format")
	if err != nil {
		return err
	}
	names, err := s.repositories.DistributionNames(ctx, audit.SystemActor(), repo.ID)
	if err != nil {
		return fmt.Errorf("list distributions: %w", translateError(err))
	}

	generator := GeneratorVersion(format)
	for _, name := range names {
		key := repository.GeneratorRecord{RepositoryID: repo.ID, Distribution: name, GeneratorVersion: generator}
		if built[key] {
			continue
		}
		if err := s.Rebuild(ctx, repo.ID, []string{name}); err != nil {
			s.logger.ErrorContext(ctx, "the index of a distribution failed to build at startup, and stays as it was",
				"error", err, "repository_id", repo.ID, "distribution", name)
		}
	}

	return nil
}

// target is what a build needs of its repository.
type target struct {
	id           uuid.UUID
	name         string
	format       string
	signingKeyID *uuid.UUID
}

// target returns what a build needs of the repository with the given ID.
func (s *indexService) target(ctx context.Context, repositoryID uuid.UUID) (target, error) {
	repo, err := s.repositories.Get(ctx, audit.SystemActor(), repositoryID)
	if err != nil {
		return target{}, translateError(err)
	}
	name, err := visible(repo.Name, "name")
	if err != nil {
		return target{}, err
	}
	format, err := visible(repo.Format, "format")
	if err != nil {
		return target{}, err
	}
	signingKeyID, err := visible(repo.SigningKeyID, "signingKeyId")
	if err != nil {
		return target{}, err
	}

	return target{id: repositoryID, name: name, format: format, signingKeyID: signingKeyID}, nil
}

// build builds a new version of the locked index of a distribution of the target, in the span
// pkgsilo.index.build, and measures it.
func (s *indexService) build(ctx context.Context, t target, index repository.IndexRecord) (err error) {
	ctx, span := s.tracer.Start(ctx, buildSpanName, trace.WithAttributes(
		repositoryIDKey.String(t.id.String()), distributionKey.String(index.Distribution), formatKey.String(t.format),
	))
	defer span.End()
	start := time.Now()
	defer func() {
		o := outcomeBuilt
		if err != nil {
			o = outcomeFailed
			span.SetStatus(codes.Error, err.Error())
		}
		s.metrics.record(ctx, t.format, o, time.Since(start))
	}()

	packages, err := s.publishedPackages(ctx, t, index.Distribution)
	if err != nil {
		return err
	}
	span.SetAttributes(packagesKey.Int(len(packages)))

	version := repository.VersionRecord{
		ID: uuid.NewV4(), RepositoryID: t.id, Distribution: index.Distribution, Number: 1,
		GeneratorVersion: GeneratorVersion(t.format), BuiltAt: s.now(),
	}
	in := renderInput{
		repository: t.name, format: t.format, distribution: index.Distribution, now: version.BuiltAt,
		packages: packages,
	}
	if index.Current != nil {
		version.Number = index.Current.Number + 1
		in.previousDate = index.Current.ReleaseDate
	}
	in.number = version.Number

	files, err := s.render(ctx, t, in, &version)
	if err != nil {
		return err
	}
	for _, p := range packages {
		version.PackageIDs = append(version.PackageIDs, p.ID)
	}

	return s.store(ctx, version, files)
}

// render renders and signs the index of in, and sets the release date and the signing key of version.
func (s *indexService) render(
	ctx context.Context, t target, in renderInput, version *repository.VersionRecord,
) ([]indexFile, error) {
	out, err := render(in)
	if err != nil {
		return nil, err
	}
	version.ReleaseDate = out.releaseDate
	if t.signingKeyID == nil {
		return out.files, nil
	}

	signature, err := s.signingKeys.Sign(ctx, audit.SystemActor(), *t.signingKeyID, out.signed)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", translateSignError(err, *t.signingKeyID))
	}
	version.SigningKeyID, version.Fingerprint = t.signingKeyID, &signature.Fingerprint

	return append(out.files,
		signatureFiles(t.format, signature.Clearsigned, signature.Detached, signature.PublicKey)...), nil
}

// store writes the files of the version as blobs, then stores the version and makes it current. It discards the
// blobs at once if it fails, and later if the transaction rolls back, and deletes those of the versions past the
// kept ones after the transaction commits.
func (s *indexService) store(ctx context.Context, version repository.VersionRecord, files []indexFile) error {
	var discards []func(context.Context) error
	discardAll := func(ctx context.Context) {
		for _, discard := range discards {
			if err := discard(ctx); err != nil {
				s.logger.ErrorContext(ctx, "a file of an index version that wasn't stored is left behind",
					"error", err, "repository_id", version.RepositoryID, "distribution", version.Distribution,
					"version_id", version.ID)
			}
		}
	}

	written := map[string]bool{}
	for _, f := range files {
		version.Files = append(version.Files, repository.FileRecord{
			Path: f.Path, SHA256: f.SHA256, Size: int64(len(f.Content)), ContentType: f.ContentType,
		})
		// Files with the same content share their blob.
		if written[f.SHA256] {
			continue
		}
		discard, err := s.files.Put(ctx, version.RepositoryID, version.Distribution, version.ID, f.SHA256,
			bytes.NewReader(f.Content))
		if err != nil {
			discardAll(ctx)
			return fmt.Errorf("store file %s: %w", f.Path, err)
		}
		written[f.SHA256] = true
		discards = append(discards, discard)
	}

	deleted, err := s.repo.InsertVersion(ctx, version, Kept)
	if err != nil {
		discardAll(ctx)
		return fmt.Errorf("store version: %w", translateError(err))
	}

	s.tx.AfterRollback(ctx, discardAll)
	s.tx.AfterCommit(ctx, func(ctx context.Context) {
		for _, id := range deleted {
			if err := s.files.DeleteVersion(ctx, version.RepositoryID, version.Distribution, id); err != nil {
				s.logger.ErrorContext(ctx, "the files of a dropped index version are left behind",
					"error", err, "repository_id", version.RepositoryID, "distribution", version.Distribution,
					"version_id", id)
			}
		}
	})

	return nil
}

// publishedPackages returns the packages published in the distribution of the target, with their files parsed.
func (s *indexService) publishedPackages(
	ctx context.Context, t target, distribution string,
) ([]parsedPackage, error) {
	var packages []parsedPackage
	filter := packageservice.ListFilter{Distribution: &distribution}
	for offset := 0; ; offset += pageSize {
		page, err := s.packages.List(ctx, audit.SystemActor(), t.id, filter, offset, pageSize)
		if err != nil {
			return nil, fmt.Errorf("list packages: %w", translateError(err))
		}
		for _, p := range page.Items {
			parsed, err := s.parsePackage(ctx, t, p)
			if err != nil {
				return nil, fmt.Errorf("package %s: %w", p.ID, err)
			}
			packages = append(packages, parsed)
		}
		if !page.HasMore {
			return packages, nil
		}
	}
}

// parsePackage returns the package of the target with its file parsed as the target's format.
func (s *indexService) parsePackage(ctx context.Context, t target, p packageservice.Package) (parsedPackage, error) {
	sha256, err := visible(p.SHA256, "sha256")
	if err != nil {
		return parsedPackage{}, err
	}
	parsed := parsedPackage{ID: p.ID, SHA256: sha256}

	file, err := s.packages.Download(ctx, audit.SystemActor(), t.id, p.ID)
	if err != nil {
		return parsedPackage{}, fmt.Errorf("open file: %w", translateError(err))
	}
	parsed.Filename, parsed.Size, parsed.CreatedAt = file.Filename, file.Size, file.CreatedAt
	parsed.Metadata, err = s.parser.Parse(ctx, t.format, file.Content, file.Size)
	if closeErr := file.Content.Close(); closeErr != nil {
		err = errors.Join(err, fmt.Errorf("close file: %w", closeErr))
	}
	if err != nil {
		return parsedPackage{}, fmt.Errorf("parse file: %w", err)
	}

	return parsed, nil
}

// visible returns the value of a field that the system may read, which every field is: a hidden one is a bug of
// the wiring, a service that doesn't allow everything.
func visible[T any](field authz.Field[T], name string) (T, error) {
	value, ok := field.Get()
	if !ok {
		var zero T
		return zero, fmt.Errorf("the field %s is hidden from the system", name)
	}

	return value, nil
}
