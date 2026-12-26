package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.opentelemetry.io/otel/metric"

	"pkgsilo/core/authz"
	"pkgsilo/core/database"
	"pkgsilo/core/packagefile"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/package/repository"
	repositoryservice "pkgsilo/feature/repository/service"
)

// PackageService manages the packages in the pools of repositories. Changes are attributed to the given actor.
//
// A repository that the actor may not read is reported like a missing one by every method, before anything else
// is checked, and so is a package. A package that the actor may read, but not do the method's action to, is
// reported with authz.ErrDenied. Every package that it returns holds only the fields that the actor may read, and
// the ID.
//
// Every change to what a distribution holds rebuilds the distribution's index in the change's transaction: a
// failed rebuild fails the change, and a *SigningKeyExpiredError, naming the key, reports one that the
// repository's expired key can't sign. Nothing changes then.
//
// A distribution with a limit of versions keeps only that many versions of each package, the highest ones, counted per
// name and architecture. Whenever Upload, Publish or UpdatePublications newly publishes a package into it, the same
// transaction takes the package's other versions out of it, and deletes those that no distribution holds anymore. The
// actor needs no permission for that, since the limit has it. A package that the change publishes, but that wouldn't
// be kept, fails the change with a *VersionTooOldError, and nothing changes. Packages that the change doesn't newly
// publish keep all their versions.
type PackageService interface {
	// Upload stores the package file read from body in the pool of the repository with the given ID, parsed as
	// the repository's format, publishes it into the repository's distributions with the given names, and
	// returns the new package. It reads body only after it checked that the actor may read the repository, and
	// decides package:create and package:publish on the package parsed from it, so the whole body is received
	// before those decisions.
	//
	// It returns ErrPackageTooLarge for a body larger than the largest package allowed, an *InvalidPackageError
	// for one that isn't a valid package of the repository's format, ErrDistributionNotFound for a distribution
	// that the actor may not read, as Publish does, and authz.ErrDenied if the actor may not create the package
	// or publish it into one of the distributions, each without storing anything. If the repository already has
	// a package with the same name, version and architecture, it returns that package, not created, published
	// into the distributions as well, if it has the same bytes, and ErrPackageExists otherwise; nothing is ever
	// overwritten. A new or existing package that the actor may not read is returned with only its ID. The
	// indexes of the distributions that didn't hold the package yet are rebuilt.
	Upload(ctx context.Context, actor, repositoryID uuid.UUID, body io.Reader, distributions []string) (Upload, error)
	// Get returns the package with the given ID of the repository.
	Get(ctx context.Context, actor, repositoryID, id uuid.UUID) (Package, error)
	// Dependencies returns the dependencies that the package with the given ID of the repository states, grouped by
	// kind in the order of DependencyKinds, without the kinds that it has none of. It reads them from the package's
	// file. It needs package:readDependencies, but not package:download, and reveals what the dependencies say
	// about the package, such as the name and version that an rpm provides, even if the actor may not read those
	// fields.
	Dependencies(ctx context.Context, actor, repositoryID, id uuid.UUID) ([]DependencyGroup, error)
	// Download opens the file of the package with the given ID of the repository. It needs package:download,
	// and reveals the file's name and size to an actor that may download it, even if it may not read those
	// fields. The caller closes the content.
	Download(ctx context.Context, actor, repositoryID, id uuid.UUID) (Download, error)
	// List returns the page of up to limit packages of the repository that skips the first offset, out of those
	// that the actor may read and that the filter keeps, ordered by name, then by version newest first, as the
	// repository's format compares versions, then by architecture. Only the last page can be short.
	//
	// Each filter keeps only the packages whose field it compares the actor may read too, so that it never
	// matches a hidden value: the distribution filter compares their distributions.
	List(
		ctx context.Context, actor, repositoryID uuid.UUID, filter ListFilter, offset, limit int,
	) (pagination.Page[Package], error)
	// Overview sums up the packages of all repositories, counting only the repositories and the packages that the
	// actor may read, and of a package only the fields that it may read (see Overview).
	Overview(ctx context.Context, actor uuid.UUID) (Overview, error)
	// Delete removes the package with the given ID from the repository, with its file, and rebuilds the index of
	// every distribution that held it. The file is deleted once the package is gone for good; one that can't be
	// is logged and left behind.
	Delete(ctx context.Context, actor, repositoryID, id uuid.UUID) error
	// Publish puts the package with the given ID of the repository into the repository's distribution with the
	// name, and rebuilds the distribution's index. A package that the distribution already holds stays in it,
	// and changes nothing. It returns ErrDistributionNotFound if the repository has no distribution with the
	// name, or the actor may not read the repository's distributions, and authz.ErrDenied if the actor may not
	// publish the package into it.
	Publish(ctx context.Context, actor, repositoryID, id uuid.UUID, distribution string) error
	// Unpublish takes the package with the given ID of the repository out of the repository's distribution with
	// the name, and rebuilds the distribution's index. It returns ErrDistributionNotFound like Publish,
	// authz.ErrDenied if the actor may not unpublish the package from it, and ErrPackageNotPublished if the
	// distribution doesn't hold the package.
	Unpublish(ctx context.Context, actor, repositoryID, id uuid.UUID, distribution string) error
	// UpdatePublications publishes the packages of change.Publish of the repository with the given ID into its
	// distribution change.Distribution, and takes those of change.Unpublish out of it, all in one transaction that
	// rebuilds the distribution's index once. Publish and Unpublish are such a change of one package.
	//
	// Every check runs before anything changes, with the answers of Publish and Unpublish: the repository's read,
	// each package's read, the distribution's existence, package:publish or package:unpublish on each package with
	// the distribution, and each package to unpublish being published there. A package that the distribution
	// already holds stays in it, and a change that changes nothing rebuilds nothing.
	UpdatePublications(ctx context.Context, actor, repositoryID uuid.UUID, change PublicationChange) error
}

// Repositories are the repositories that packages live in, as the package service needs them. The repository
// service implements it.
type Repositories interface {
	// Format returns the format of the repository with the given ID, if the actor may read the repository,
	// whether or not it may read the format field. It reports a repository that the actor may not read like a
	// missing one.
	Format(ctx context.Context, actor, id uuid.UUID) (string, error)
	// DistributionNames returns the names of the distributions of the repository with the given ID that the
	// actor may read, in order, none if it may not read the repository's distributions. It reports a repository
	// that the actor may not read like a missing one.
	DistributionNames(ctx context.Context, actor, repositoryID uuid.UUID) ([]string, error)
	// ReadableIDs returns the IDs of the repositories that the actor may read, in the order to list them in.
	ReadableIDs(ctx context.Context, actor uuid.UUID) ([]uuid.UUID, error)
	// VersionLimits returns how many versions of each package the distributions with the given names of the
	// repository with the given ID keep, by name, without those that are unlimited or missing. It takes no actor,
	// since the limits don't depend on what one may read.
	VersionLimits(ctx context.Context, repositoryID uuid.UUID, distributions []string) (map[string]int, error)
}

// Indexer builds the indexes of the distributions, the files that package clients read, as the package service
// needs it. The index feature implements it, so that it may need the package service without an import cycle.
//
// A change locks the indexes of the distributions that it may change before it changes any row, and rebuilds them
// after, all in one transaction. A build stores rows that refer to the packages that it lists, which locks their
// rows: a change that deleted a package's row first, and only then waited for the lock of an index, would wait
// for a build that waits for it.
type Indexer interface {
	// Lock locks the indexes of the distributions with the given names of the repository with the given ID until
	// the transaction in ctx ends, in the order of their names. It returns ErrDistributionNotFound for a missing
	// distribution.
	Lock(ctx context.Context, repositoryID uuid.UUID, distributions []string) error
	// LockAll locks the indexes of every distribution of the repository with the given ID, as Lock does, skipping
	// one that's deleted while it waits for the lock.
	LockAll(ctx context.Context, repositoryID uuid.UUID) error
	// Rebuild builds a new version of the index of each of the distributions with the given names of the
	// repository with the given ID, in the transaction in ctx, so that it commits with the change that caused it.
	// It returns ErrDistributionNotFound for a missing distribution, and a *SigningKeyExpiredError if the
	// repository's signing key has expired.
	Rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error
}

// Dependencies are what a PackageService works with besides its own repositories.
type Dependencies struct {
	// Transactor runs the changes that rebuild indexes in one transaction with the rebuild.
	Transactor database.Transactor
	// Repositories are the repositories that the packages live in.
	Repositories Repositories
	// Indexer rebuilds the indexes of the distributions that a change touches.
	Indexer Indexer
}

type packageService struct {
	repo         repository.PackageRepository
	files        repository.FileRepository
	tx           database.Transactor
	repositories Repositories
	indexer      Indexer
	authorizer   authz.Authorizer
	parser       *packagefile.Parser
	maxSize      int64
	logger       *slog.Logger
	metrics      uploadMetrics
	now          func() time.Time
}

// NewPackageService returns a PackageService that stores package records in repo and their files in files, works
// with the other features through deps, in its transactions, asks authorizer what an actor may do, and parses
// uploads with parser. An upload is at most maxSize bytes. A file that the service fails
// to delete, and so leaves behind, is logged to logger, since the request that left it still succeeds, and so is
// every uploaded, published, unpublished and deleted package, with the actor. The uploads are measured with
// meterProvider.
func NewPackageService(
	repo repository.PackageRepository, files repository.FileRepository, deps Dependencies,
	authorizer authz.Authorizer, parser *packagefile.Parser, maxSize int64, logger *slog.Logger,
	meterProvider metric.MeterProvider,
) PackageService {
	return &packageService{
		repo: repo, files: files, tx: deps.Transactor, repositories: deps.Repositories, indexer: deps.Indexer,
		authorizer: authorizer, parser: parser, maxSize: maxSize, logger: logger,
		metrics: newUploadMetrics(meterProvider), now: time.Now,
	}
}

func (s *packageService) Upload(
	ctx context.Context, actor, repositoryID uuid.UUID, body io.Reader, distributions []string,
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

	received := receivedPackage{
		repositoryID: repositoryID, id: id, format: format, sum: sum,
		distributions: slices.Compact(slices.Sorted(slices.Values(distributions))),
		discard: func(ctx context.Context) {
			if err := discard(ctx); err != nil {
				s.logger.ErrorContext(ctx, "the file of a package that wasn't stored is left behind",
					"error", err, "repository_id", repositoryID, "package_id", id)
			}
		},
	}
	upload, inserted, err := s.store(ctx, decider, actor, received)
	if !inserted {
		received.discard(ctx)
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

	names, err := s.distributionNames(ctx, actor, repositoryID)
	if err != nil {
		return Package{}, fmt.Errorf("get package: %w", err)
	}

	access, err := actions.AccessWith(decider, toResource(rec), hintContexts(names, rec.Distributions))
	if err != nil {
		return Package{}, fmt.Errorf("get package: %w", err)
	}

	return toPackage(rec, access), nil
}

func (s *packageService) Dependencies(
	ctx context.Context, actor, repositoryID, id uuid.UUID,
) ([]DependencyGroup, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("get package dependencies: %w", err)
	}

	rec, format, err := s.getReadable(ctx, decider, actor, repositoryID, id)
	if err != nil {
		return nil, fmt.Errorf("get package dependencies: %w", err)
	}

	can, err := decider.Can(actionReadDependencies, toResource(rec))
	if err != nil {
		return nil, fmt.Errorf("get package dependencies: check readDependencies: %w", err)
	}
	if !can {
		return nil, fmt.Errorf("get package dependencies: %w", authz.ErrDenied)
	}

	file, err := s.files.Open(ctx, repositoryID, id)
	if err != nil {
		return nil, fmt.Errorf("get package dependencies: %w", translateError(err))
	}
	metadata, err := s.parseFile(ctx, format, file)
	if err != nil {
		return nil, fmt.Errorf("get package dependencies: parse package: %w", err)
	}
	stated, err := metadata.Dependencies()
	if err != nil {
		return nil, fmt.Errorf("get package dependencies: %w", err)
	}

	groups := make([]DependencyGroup, len(stated))
	for i, group := range stated {
		groups[i] = DependencyGroup{Kind: string(group.Kind), Items: group.Items}
	}

	return groups, nil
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

func (s *packageService) List(
	ctx context.Context, actor, repositoryID uuid.UUID, filter ListFilter, offset, limit int,
) (pagination.Page[Package], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Package]{}, fmt.Errorf("list packages: %w", err)
	}

	// The format decides the order of the versions, not what the actor sees.
	format, err := s.repositories.Format(ctx, actor, repositoryID)
	if err != nil {
		return pagination.Page[Package]{}, fmt.Errorf("list packages: %w", translateError(err))
	}

	readable, err := s.listReadable(ctx, decider, repositoryID, filter)
	if err != nil {
		return pagination.Page[Package]{}, fmt.Errorf("list packages: %w", err)
	}

	if err := sortPackages(format, readable); err != nil {
		return pagination.Page[Package]{}, fmt.Errorf("list packages: %w", err)
	}

	names, err := s.distributionNames(ctx, actor, repositoryID)
	if err != nil {
		return pagination.Page[Package]{}, fmt.Errorf("list packages: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	packages := make([]Package, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.AccessWith(decider, toResource(rec), hintContexts(names, rec.Distributions))
		if err != nil {
			return pagination.Page[Package]{}, fmt.Errorf("list packages: %w", err)
		}
		packages[i] = toPackage(rec, access)
	}

	return pagination.Page[Package]{Items: packages, HasMore: page.HasMore}, nil
}

func (s *packageService) Delete(ctx context.Context, actor, repositoryID, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete package: %w", err)
	}

	rec, _, err := s.getReadable(ctx, decider, actor, repositoryID, id)
	if err != nil {
		return fmt.Errorf("delete package: %w", err)
	}

	can, err := decider.Can(actions.Delete(), toResource(rec))
	if err != nil {
		return fmt.Errorf("delete package: check delete: %w", err)
	}
	if !can {
		return fmt.Errorf("delete package: %w", authz.ErrDenied)
	}

	err = s.tx.Run(ctx, func(ctx context.Context) error {
		// Every distribution, since the package may be published into another one until the locks are held.
		if err := s.indexer.LockAll(ctx, repositoryID); err != nil {
			return fmt.Errorf("lock indexes: %w", err)
		}
		// Read again under the locks, for the distributions that hold the package now.
		rec, err = s.repo.Get(ctx, repositoryID, id)
		if err != nil {
			return translateError(err)
		}
		if err := s.repo.Delete(ctx, repositoryID, id); err != nil {
			return translateError(err)
		}
		s.deleteFileAfterCommit(ctx, repositoryID, id)
		return s.rebuild(ctx, repositoryID, rec.Distributions)
	})
	if err != nil {
		return fmt.Errorf("delete package: %w", err)
	}
	s.logger.InfoContext(ctx, "deleted package", append(logAttrs(actor, rec), "distributions", rec.Distributions)...)

	return nil
}

func (s *packageService) Publish(ctx context.Context, actor, repositoryID, id uuid.UUID, distribution string) error {
	change := PublicationChange{Distribution: distribution, Publish: []uuid.UUID{id}}
	if err := s.changePublications(ctx, actor, repositoryID, change); err != nil {
		return fmt.Errorf("publish package: %w", err)
	}

	return nil
}

func (s *packageService) Unpublish(
	ctx context.Context, actor, repositoryID, id uuid.UUID, distribution string,
) error {
	change := PublicationChange{Distribution: distribution, Unpublish: []uuid.UUID{id}}
	if err := s.changePublications(ctx, actor, repositoryID, change); err != nil {
		return fmt.Errorf("unpublish package: %w", err)
	}

	return nil
}

func (s *packageService) UpdatePublications(
	ctx context.Context, actor, repositoryID uuid.UUID, change PublicationChange,
) error {
	if err := s.changePublications(ctx, actor, repositoryID, change); err != nil {
		return fmt.Errorf("update publications: %w", err)
	}

	return nil
}

// deleteFileAfterCommit deletes the file of the package once the transaction in ctx, which deleted its record, has
// committed. The record goes first, so that no package is left without its file.
func (s *packageService) deleteFileAfterCommit(ctx context.Context, repositoryID, id uuid.UUID) {
	s.tx.AfterCommit(ctx, func(ctx context.Context) {
		if err := s.files.Delete(ctx, repositoryID, id); err != nil {
			s.logger.ErrorContext(ctx, "the file of a deleted package is left behind",
				"error", err, "repository_id", repositoryID, "package_id", id)
		}
	})
}

// changePublications is UpdatePublications, which Publish and Unpublish share.
func (s *packageService) changePublications(
	ctx context.Context, actor, repositoryID uuid.UUID, change PublicationChange,
) error {
	publish, unpublish := distinct(change.Publish), distinct(change.Unpublish)
	if slices.ContainsFunc(unpublish, func(id uuid.UUID) bool { return slices.Contains(publish, id) }) {
		// The transports reject it with UnpublishRules.
		return errors.New("a package is both published and unpublished")
	}

	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return err //nolint:wrapcheck // The callers wrap it.
	}

	format, err := s.repositories.Format(ctx, actor, repositoryID)
	if err != nil {
		return translateError(err)
	}
	toPublish, toUnpublish, err := s.readablePublications(ctx, decider, repositoryID, publish, unpublish)
	if err != nil {
		return err
	}

	err = s.checkPublications(ctx, decider, actor, repositoryID, change.Distribution, toPublish, toUnpublish)
	if err != nil {
		return err
	}

	if len(publish) == 0 && len(unpublish) == 0 {
		return nil
	}

	changed, removals, err := s.writePublications(ctx, decider, format, toPublish, repository.PublicationChange{
		RepositoryID: repositoryID,
		Distribution: change.Distribution,
		Publish:      publish,
		Unpublish:    unpublish,
		Attribution:  repository.Attribution{CreatedBy: actor, CreatedAt: s.now()},
	})
	if err != nil {
		return err
	}
	s.logPublications(ctx, actor, change.Distribution, changed, slices.Concat(toPublish, toUnpublish))
	s.logRemovals(ctx, actor, removals)

	return nil
}

// writePublications stores the change, whose packages to publish have the records of toPublish and the format,
// applies the distribution's limit of versions, and rebuilds the distribution's index if it changed what the
// distribution holds, in one transaction. It returns what it changed, and what the limit removed. The caller checked
// the change with the decider, which here only decides what an error may name.
func (s *packageService) writePublications(
	ctx context.Context, decider authz.Decider, format string, toPublish []repository.Record,
	change repository.PublicationChange,
) (repository.ChangedPublications, []removal, error) {
	var (
		changed  repository.ChangedPublications
		removals []removal
	)
	distributions := []string{change.Distribution}
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		limits, err := s.lockChange(ctx, change)
		if err != nil {
			return err
		}
		stored, err := s.repo.ChangePublications(ctx, change)
		if err != nil {
			return translateError(err)
		}
		changed = stored
		if len(changed.Published) == 0 && len(changed.Unpublished) == 0 {
			return nil
		}
		removals, err = s.applyLimits(ctx, newPublications{
			decider: decider, repositoryID: change.RepositoryID, format: format, limits: limits,
			distributions: distributions, requested: toPublish, published: changed.Published,
		})
		if err != nil {
			return err
		}
		return s.rebuild(ctx, change.RepositoryID, distributions)
	})
	if err != nil {
		return repository.ChangedPublications{}, nil, err //nolint:wrapcheck // The callers wrap it.
	}

	return changed, removals, nil
}

// lockChange locks the indexes that the change needs, as lockToPublish does if it publishes anything, and returns
// the distribution's limit of versions.
func (s *packageService) lockChange(
	ctx context.Context, change repository.PublicationChange,
) (map[string]int, error) {
	distributions := []string{change.Distribution}
	if len(change.Publish) == 0 {
		// Unpublishing applies no limit.
		return nil, s.lock(ctx, change.RepositoryID, distributions)
	}

	return s.lockToPublish(ctx, change.RepositoryID, distributions)
}

// logPublications logs each package that a change published into the distribution or took out of it, for the
// actor. recs hold the records of all of them.
func (s *packageService) logPublications(
	ctx context.Context, actor uuid.UUID, distribution string, changed repository.ChangedPublications,
	recs []repository.Record,
) {
	for _, rec := range recs {
		switch {
		case slices.Contains(changed.Published, rec.ID):
			s.logPublished(ctx, actor, rec, distribution)
		case slices.Contains(changed.Unpublished, rec.ID):
			s.logger.InfoContext(ctx, "unpublished package",
				append(logAttrs(actor, rec), "distribution", distribution)...)
		}
	}
}

// logPublished logs that the actor published the package of rec into each of the distributions, one line each, so
// that an upload into a distribution is found like any other publication.
func (s *packageService) logPublished(
	ctx context.Context, actor uuid.UUID, rec repository.Record, distributions ...string,
) {
	for _, distribution := range distributions {
		s.logger.InfoContext(ctx, "published package", append(logAttrs(actor, rec), "distribution", distribution)...)
	}
}

// logAttrs returns the attributes of a log line about the package of rec that the actor changed: the name, version
// and architecture tell which package it was even after it's gone, which the request log can't.
func logAttrs(actor uuid.UUID, rec repository.Record) []any {
	return []any{
		"identity_id", actor.String(), "repository_id", rec.RepositoryID.String(), "package_id", rec.ID.String(),
		"name", rec.Name, "version", rec.Version, "architecture", rec.Architecture,
	}
}

// readablePublications returns the records of the packages with the IDs of publish and of unpublish of the
// repository, checking that the decider allows reading each package, in that order. The caller checked the
// repository's read.
func (s *packageService) readablePublications(
	ctx context.Context, decider authz.Decider, repositoryID uuid.UUID, publish, unpublish []uuid.UUID,
) (toPublish, toUnpublish []repository.Record, err error) {
	records := func(ids []uuid.UUID) ([]repository.Record, error) {
		recs := make([]repository.Record, len(ids))
		for i, id := range ids {
			rec, err := s.getReadableRecord(ctx, decider, repositoryID, id)
			if err != nil {
				return nil, err
			}
			recs[i] = rec
		}
		return recs, nil
	}
	if toPublish, err = records(publish); err != nil {
		return nil, nil, err
	}
	if toUnpublish, err = records(unpublish); err != nil {
		return nil, nil, err
	}

	return toPublish, toUnpublish, nil
}

// checkPublications checks that the repository has the distribution, as far as the actor may read its
// distributions, that the decider allows publishing each of toPublish into it and taking each of toUnpublish out
// of it, and that it holds each of toUnpublish, in that order.
func (s *packageService) checkPublications(
	ctx context.Context, decider authz.Decider, actor, repositoryID uuid.UUID, distribution string,
	toPublish, toUnpublish []repository.Record,
) error {
	names, err := s.distributionNames(ctx, actor, repositoryID)
	if err != nil {
		return err
	}
	if !slices.Contains(names, distribution) {
		return ErrDistributionNotFound
	}

	decisions := []struct {
		action authz.Action
		recs   []repository.Record
	}{
		{withDistribution(actionPublish, distribution), toPublish},
		{withDistribution(actionUnpublish, distribution), toUnpublish},
	}
	for _, d := range decisions {
		for _, rec := range d.recs {
			can, err := decider.Can(d.action, toResource(rec))
			if err != nil {
				return fmt.Errorf("check %s: %w", d.action.Name(), err)
			}
			if !can {
				return authz.ErrDenied
			}
		}
	}

	for _, rec := range toUnpublish {
		if !slices.Contains(rec.Distributions, distribution) {
			return ErrPackageNotPublished
		}
	}

	return nil
}

// receivedPackage is the file of an upload, stored for the package with the ID in the repository, whose bytes
// have the SHA-256 sum, to be parsed as the format and published into the distributions, each once and in order.
// discard discards the file, and logs a failure.
type receivedPackage struct {
	repositoryID, id uuid.UUID
	format           string
	sum              hash.Hash
	distributions    []string
	discard          func(ctx context.Context)
}

// store parses the received file and stores its record, published into the distributions, if the decider allows
// creating it and publishing it into each of them. It reports whether it inserted the record, as insert does.
func (s *packageService) store(
	ctx context.Context, decider authz.Decider, actor uuid.UUID, received receivedPackage,
) (Upload, bool, error) {
	metadata, size, err := s.parse(ctx, received.repositoryID, received.id, received.format)
	if err != nil {
		return Upload{}, false, err
	}

	rec := repository.Record{
		ID:            received.id,
		RepositoryID:  received.repositoryID,
		Name:          metadata.Name,
		Version:       metadata.Version,
		Architecture:  metadata.Architecture,
		Filename:      metadata.Filename,
		Size:          size,
		SHA256:        hex.EncodeToString(received.sum.Sum(nil)),
		Summary:       metadata.Summary,
		Description:   metadata.Description,
		Maintainer:    metadata.Maintainer,
		Homepage:      metadata.Homepage,
		CreatedBy:     actor,
		CreatedAt:     s.now(),
		Distributions: received.distributions,
	}
	resource := toResource(rec)
	can, err := decider.Can(actionCreate, resource)
	if err != nil {
		return Upload{}, false, fmt.Errorf("check create: %w", err)
	}
	if !can {
		s.metrics.recordOutcome(ctx, received.format, outcomeDenied)
		return Upload{}, false, authz.ErrDenied
	}

	names, err := s.distributionNames(ctx, actor, received.repositoryID)
	if err != nil {
		return Upload{}, false, err
	}
	if err := s.checkUploadPublish(ctx, decider, resource, names, received.distributions, received.format); err != nil {
		return Upload{}, false, err
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIfWith(decider, resource, hintContexts(names, rec.Distributions))
	if err != nil {
		return Upload{}, false, fmt.Errorf("check access: %w", err)
	}

	return s.insert(ctx, decider, received, rec, names, access)
}

// insert inserts the record of the received file, or publishes the package that the repository has with the same
// bytes into its distributions, applies the limits of versions of the distributions that didn't hold the package
// yet, and rebuilds their indexes, all in one transaction. names are the distributions that the actor may read, and
// access what it may do to the new package. It reports whether it inserted the record: if so, the file stays, or is
// discarded if the transaction rolls back; otherwise the caller discards it.
func (s *packageService) insert(
	ctx context.Context, decider authz.Decider, received receivedPackage, rec repository.Record, names []string,
	access authz.Access,
) (Upload, bool, error) {
	var (
		upload    Upload
		published []string
		removals  []removal
	)
	inserted := false
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		limits, err := s.lockToPublish(ctx, rec.RepositoryID, rec.Distributions)
		if err != nil {
			return err
		}
		stored, err := s.repo.Insert(ctx, rec)
		switch {
		case errors.Is(err, repository.ErrDuplicate):
			// Also the loser of two identical uploads that race.
			upload, published, err = s.existing(ctx, decider, rec, received.format, names)
			if err != nil {
				return err
			}
			// The package that the repository has, not the new one that is discarded for it.
			rec.ID = upload.Package.ID
		case err != nil:
			return translateError(err)
		default:
			inserted, published = true, rec.Distributions
			s.tx.AfterRollback(ctx, received.discard)
			upload = Upload{Package: toPackage(stored, access), Created: true}
		}
		removals, err = s.applyLimits(ctx, newPublications{
			decider: decider, repositoryID: rec.RepositoryID, format: received.format, limits: limits,
			distributions: published, requested: []repository.Record{rec}, published: []uuid.UUID{rec.ID},
		})
		if err != nil {
			return err
		}
		return s.rebuild(ctx, rec.RepositoryID, published)
	})
	if errors.Is(err, ErrVersionTooOld) {
		s.metrics.recordOutcome(ctx, received.format, outcomeConflict)
	}
	if err != nil {
		return Upload{}, inserted, fmt.Errorf("store package: %w", err)
	}

	o := outcomeExisting
	if upload.Created {
		o = outcomeCreated
		s.logger.InfoContext(ctx, "uploaded package", logAttrs(rec.CreatedBy, rec)...)
	}
	s.logPublished(ctx, rec.CreatedBy, rec, published...)
	s.logRemovals(ctx, rec.CreatedBy, removals)
	s.metrics.recordOutcome(ctx, received.format, o)

	return upload, inserted, nil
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

	metadata, err := s.parseFile(ctx, format, file)
	if errors.Is(err, packagefile.ErrInvalid) {
		s.metrics.recordOutcome(ctx, format, outcomeInvalid)
		return packagefile.Metadata{}, 0, &InvalidPackageError{Reason: err.Error()}
	}
	if err != nil {
		return packagefile.Metadata{}, 0, fmt.Errorf("parse package: %w", err)
	}

	return metadata, size, nil
}

// parseFile returns the metadata of the file, parsed as the format, and closes the file. It returns an error of the
// parser as it is, since its text is the reason that an *InvalidPackageError gives a client.
func (s *packageService) parseFile(
	ctx context.Context, format string, file repository.File,
) (packagefile.Metadata, error) {
	metadata, err := s.parser.Parse(ctx, format, file, file.Size())
	if closeErr := file.Close(); closeErr != nil && err == nil {
		err = fmt.Errorf("close the file: %w", closeErr)
	}

	return metadata, err
}

// existing returns the package of the repository with the name, version and architecture of rec, the package
// of an upload that the repository already has, published into the distributions of rec as well, if it has the
// same bytes as rec, and the names of the distributions that didn't hold it yet. It returns ErrPackageExists
// otherwise. names are the names of the distributions that the actor may read.
func (s *packageService) existing(
	ctx context.Context, decider authz.Decider, rec repository.Record, format string, names []string,
) (Upload, []string, error) {
	existing, err := s.repo.GetByIdentity(ctx, rec.RepositoryID, rec.Name, rec.Version, rec.Architecture)
	if errors.Is(err, repository.ErrNotFound) {
		// Deleted since the insert failed: still a conflict, which a retry resolves.
		s.metrics.recordOutcome(ctx, format, outcomeConflict)
		return Upload{}, nil, ErrPackageExists
	}
	if err != nil {
		return Upload{}, nil, fmt.Errorf("get existing package: %w", translateError(err))
	}
	if existing.SHA256 != rec.SHA256 {
		s.metrics.recordOutcome(ctx, format, outcomeConflict)
		return Upload{}, nil, ErrPackageExists
	}

	// Publishing writes to the existing package, so its own decisions count, not those of the new one.
	resource := toResource(existing)
	if err := s.checkUploadPublish(ctx, decider, resource, names, rec.Distributions, format); err != nil {
		return Upload{}, nil, err
	}
	existing.Distributions = slices.Compact(slices.Sorted(slices.Values(
		slices.Concat(existing.Distributions, rec.Distributions))))

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIfWith(decider, resource, hintContexts(names, existing.Distributions))
	if err != nil {
		return Upload{}, nil, fmt.Errorf("check access: %w", err)
	}

	var published []repository.Publication
	if len(rec.Distributions) > 0 {
		// The upload publishes it, so its actor and time do too.
		attribution := repository.Attribution{CreatedBy: rec.CreatedBy, CreatedAt: rec.CreatedAt}
		published, err = s.repo.Publish(ctx, rec.RepositoryID, existing.ID, rec.Distributions, attribution)
		if errors.Is(err, repository.ErrNotFound) {
			// Deleted since it was read, as above.
			s.metrics.recordOutcome(ctx, format, outcomeConflict)
			return Upload{}, nil, ErrPackageExists
		}
		if err != nil {
			return Upload{}, nil, fmt.Errorf("publish existing package: %w", translateError(err))
		}
		existing.Publications = withPublications(existing.Publications, published)
	}

	return Upload{Package: toPackage(existing, access)}, distributionsOf(published), nil
}

// withPublications returns the publications with those of published, which are new, added, in the order of the
// distributions. It doesn't modify publications.
func withPublications(publications, published []repository.Publication) []repository.Publication {
	return slices.SortedFunc(slices.Values(slices.Concat(publications, published)),
		func(a, b repository.Publication) int { return strings.Compare(a.Distribution, b.Distribution) })
}

// distributionsOf returns the names of the distributions of the publications, in their order.
func distributionsOf(publications []repository.Publication) []string {
	names := make([]string, len(publications))
	for i, p := range publications {
		names[i] = p.Distribution
	}

	return names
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

	rec, err := s.getReadableRecord(ctx, decider, repositoryID, id)
	if err != nil {
		return repository.Record{}, "", err
	}

	return rec, format, nil
}

// getReadableRecord returns the record of the package with the given ID of the repository, and reports one that
// the decider doesn't allow to read like a missing one. The caller checked the repository's read.
func (s *packageService) getReadableRecord(
	ctx context.Context, decider authz.Decider, repositoryID, id uuid.UUID,
) (repository.Record, error) {
	rec, err := s.repo.Get(ctx, repositoryID, id)
	if err != nil {
		return repository.Record{}, translateError(err)
	}

	can, err := decider.Can(actions.Read(), toResource(rec))
	if err != nil {
		return repository.Record{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.Record{}, ErrPackageNotFound
	}

	return rec, nil
}

// listReadable returns the records of the packages of the repository that the decider allows to read and that
// the filter keeps, in no particular order. It checks every package, so that the time it takes doesn't depend on
// where the hidden rows sit. With a filter, it checks the filtered field of every readable package too, and only
// then compares it, so that the time doesn't depend on whether the value exists either.
func (s *packageService) listReadable(
	ctx context.Context, decider authz.Decider, repositoryID uuid.UUID, filter ListFilter,
) ([]repository.Record, error) {
	recs, err := s.repo.ListAll(ctx, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", translateError(err))
	}

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, toResource)
	if err != nil {
		return nil, fmt.Errorf("check package reads: %w", err)
	}

	fieldFilters := []struct {
		value   *string
		action  authz.Action
		matches func(rec repository.Record, value string) bool
	}{
		{filter.Name, actionReadName, func(rec repository.Record, value string) bool {
			return rec.Name == value
		}},
		{filter.Architecture, actionReadArchitecture, func(rec repository.Record, value string) bool {
			return rec.Architecture == value
		}},
		{filter.Distribution, actionReadDistributions, func(rec repository.Record, value string) bool {
			return slices.Contains(rec.Distributions, value)
		}},
	}
	for _, f := range fieldFilters {
		if f.value == nil {
			continue
		}
		// The filter compares the field, so the actor must be allowed to read it.
		readable, err = authz.Filter(ctx, decider, f.action, readable, toResource)
		if err != nil {
			return nil, fmt.Errorf("check package field reads: %w", err)
		}
		readable = slices.DeleteFunc(readable, func(rec repository.Record) bool {
			return !f.matches(rec, *f.value)
		})
	}

	return readable, nil
}

// sortPackages sorts the records of packages of the format by name, then by version newest first, as the format
// compares versions, then by architecture. Versions that compare equal but are written differently, such as 1.0
// and 1.00, are sorted by their text, so that the order is the same on every request.
func sortPackages(format string, recs []repository.Record) error {
	versions := make(map[string]packagefile.Version, len(recs))
	for _, rec := range recs {
		if _, ok := versions[rec.Version]; ok {
			continue
		}
		v, err := packagefile.ParseVersion(format, rec.Version)
		if err != nil {
			return fmt.Errorf("parse the version of package %s: %w", rec.ID, err)
		}
		versions[rec.Version] = v
	}

	slices.SortFunc(recs, func(a, b repository.Record) int {
		return cmp.Or(
			strings.Compare(a.Name, b.Name),
			versions[b.Version].Compare(versions[a.Version]),
			strings.Compare(a.Architecture, b.Architecture),
			strings.Compare(a.Version, b.Version),
		)
	})

	return nil
}

// lock locks the indexes of the distributions with the given names of the repository, before a change to what
// they hold.
func (s *packageService) lock(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	if len(distributions) == 0 {
		return nil
	}
	if err := s.indexer.Lock(ctx, repositoryID, distributions); err != nil {
		return fmt.Errorf("lock indexes: %w", err)
	}

	return nil
}

// rebuild rebuilds the indexes of the distributions with the given names of the repository, after a change to
// what they hold.
func (s *packageService) rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	if len(distributions) == 0 {
		return nil
	}
	if err := s.indexer.Rebuild(ctx, repositoryID, distributions); err != nil {
		return fmt.Errorf("rebuild indexes: %w", err)
	}

	return nil
}

// distributionNames returns the names of the distributions of the repository that the actor may read.
func (s *packageService) distributionNames(ctx context.Context, actor, repositoryID uuid.UUID) ([]string, error) {
	names, err := s.repositories.DistributionNames(ctx, actor, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("list distributions: %w", translateError(err))
	}

	return names, nil
}

// checkPublish checks that names, the distributions that the actor may read, hold each of distributions, and
// then that the decider allows publishing the resource into each of them. It reports a distribution that names
// lacks with ErrDistributionNotFound, before deciding anything, and a denial with authz.ErrDenied.
func checkPublish(decider authz.Decider, resource authz.Resource, names, distributions []string) error {
	for _, distribution := range distributions {
		if !slices.Contains(names, distribution) {
			return ErrDistributionNotFound
		}
	}

	for _, distribution := range distributions {
		can, err := decider.Can(withDistribution(actionPublish, distribution), resource)
		if err != nil {
			return fmt.Errorf("check publish: %w", err)
		}
		if !can {
			return authz.ErrDenied
		}
	}

	return nil
}

// checkUploadPublish checks that the package of an upload of the format, the resource, may be published into the
// distributions, like checkPublish, and counts a denied upload.
func (s *packageService) checkUploadPublish(
	ctx context.Context, decider authz.Decider, resource authz.Resource, names, distributions []string, format string,
) error {
	err := checkPublish(decider, resource, names, distributions)
	if errors.Is(err, authz.ErrDenied) {
		s.metrics.recordOutcome(ctx, format, outcomeDenied)
	}

	return err
}

// hintContexts returns the contexts to hint package:publish and package:unpublish with, for a package published
// in the distributions of published: package:publish with each of names, the distributions that the actor may
// read, and package:unpublish with each of those that hold the package.
func hintContexts(names, published []string) authz.HintContexts {
	contexts := authz.HintContexts{}
	for _, name := range names {
		contexts[actionPublish.Name()] = append(contexts[actionPublish.Name()], authz.Context{contextDistribution: name})
		if slices.Contains(published, name) {
			contexts[actionUnpublish.Name()] = append(contexts[actionUnpublish.Name()],
				authz.Context{contextDistribution: name})
		}
	}

	return contexts
}

// distinct returns the IDs each once, in their first order.
func distinct(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}

	return out
}

// withDistribution returns package:publish or package:unpublish with the distribution as its context.
func withDistribution(action authz.Action, distribution string) authz.Action {
	return action.With(authz.Context{contextDistribution: distribution})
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

// toPackage builds the package of a record, with its ID, the fields that the actor may read and what it may do.
// Every other field stays hidden, and so do the publications if the distributions, which they name, are hidden. It's
// built by hand, since the publications are translated.
func toPackage(rec repository.Record, access authz.Access) Package {
	publications := make([]Publication, len(rec.Publications))
	for i, p := range rec.Publications {
		publications[i] = Publication{Distribution: p.Distribution, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt}
	}

	fields := access.Fields()
	pkg := Package{
		ID:             rec.ID,
		Name:           fields.Reveal("name", rec.Name),
		Version:        fields.Reveal("version", rec.Version),
		Architecture:   fields.Reveal("architecture", rec.Architecture),
		Filename:       fields.Reveal("filename", rec.Filename),
		Size:           fields.Reveal("size", rec.Size),
		SHA256:         fields.Reveal("sha256", rec.SHA256),
		Summary:        fields.Reveal("summary", rec.Summary),
		Description:    fields.Reveal("description", rec.Description),
		Maintainer:     fields.Reveal("maintainer", rec.Maintainer),
		Homepage:       fields.Reveal("homepage", rec.Homepage),
		Distributions:  fields.Reveal("distributions", rec.Distributions),
		CreatedBy:      fields.Reveal("createdBy", rec.CreatedBy),
		CreatedAt:      fields.Reveal("createdAt", rec.CreatedAt),
		AllowedActions: access.AllowedActions(),
	}
	if pkg.Distributions.Visible {
		pkg.Publications = fields.Reveal("publications", publications)
	}

	return pkg
}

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

// RepositoryFiles removes the files of the packages of deleted repositories, for the repository service. It's apart
// from PackageService, which needs the repository service to be built.
type RepositoryFiles struct {
	files repository.FileRepository
}

var _ repositoryservice.FileRemover = (*RepositoryFiles)(nil)

// NewRepositoryFiles returns a RepositoryFiles that removes the files from files.
func NewRepositoryFiles(files repository.FileRepository) *RepositoryFiles {
	return &RepositoryFiles{files: files}
}

// RemoveRepositoryFiles removes the files of every package of the repository with the given ID.
func (f *RepositoryFiles) RemoveRepositoryFiles(ctx context.Context, repositoryID uuid.UUID) error {
	if err := f.files.DeleteRepository(ctx, repositoryID); err != nil {
		return fmt.Errorf("remove repository files: %w", err)
	}

	return nil
}
