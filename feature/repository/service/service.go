package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/database"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/repository/repository"
)

// RepositoryService manages repositories and their distributions. Changes are attributed to the given actor.
//
// Linking a repository to a signing key, at creation or by a change of the field, checks that the actor may
// read the key, else ErrSigningKeyNotFound, may use it, else authz.ErrDenied, and that the key hasn't expired,
// else ErrSigningKeyExpired, without writing anything. A key that the repository already links, and unlinking,
// need only the field action.
//
// A repository that the actor may not read is reported like a missing one by every method, its distributions'
// included. One that it may read, but not do the method's action to, is reported with authz.ErrDenied. Every
// repository that it returns holds only the fields that the actor may read, and the ID.
//
// Creating a distribution, and changing the signing key that a repository links, rebuild the indexes of the
// distributions they affect in the same transaction: a failed rebuild fails the change, and a
// *SigningKeyExpiredError, naming the key, reports one that the repository's expired key can't sign.
type RepositoryService interface {
	// Create stores a new repository with the given input. It returns an *authz.FieldsDeniedError, without
	// storing anything, if the actor may not set any of the fields that the input sets. A new repository
	// that the actor may not read is returned with only its ID.
	Create(ctx context.Context, actor uuid.UUID, in RepositoryInput) (Repository, error)
	// Get returns the repository with the given ID.
	Get(ctx context.Context, actor, id uuid.UUID) (Repository, error)
	// Format returns the format of the repository with the given ID, whether or not the actor may read the
	// format field. It's for the features whose objects live in a repository and depend on its format, such as
	// the packages, which a repository of the format parses: the format decides how they're handled, not what
	// the actor sees, so a transport must never reveal it.
	Format(ctx context.Context, actor, id uuid.UUID) (string, error)
	// List returns the page of up to limit repositories that skips the first offset, out of those that the
	// actor may read and that the filter keeps, ordered by creation time. Only the last page can be short.
	//
	// With a name, it keeps only the repositories whose name the actor may read too, so that the filter
	// never matches a hidden name.
	List(
		ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
	) (pagination.Page[Repository], error)
	// ReadableIDs returns the IDs of the repositories that the actor may read, ordered by creation time. It's for
	// the features that sum up what lives in the repositories, such as the overview of the packages.
	ReadableIDs(ctx context.Context, actor uuid.UUID) ([]uuid.UUID, error)
	// Replace overwrites all fields of the repository with the given ID that callers may change. It returns
	// an *authz.FieldsDeniedError, without writing anything, if the actor may not set any of the fields, even
	// to their current values.
	Replace(ctx context.Context, actor, id uuid.UUID, in RepositoryReplacement) (Repository, error)
	// Patch overwrites the fields that the patch sets of the repository with the given ID, and keeps the
	// others, even if they change concurrently. It returns an *authz.FieldsDeniedError, without writing
	// anything, if the actor may not set any of the fields that the patch sets. A patch that sets no field
	// writes nothing, so that the repository is returned as it is.
	Patch(ctx context.Context, actor, id uuid.UUID, patch RepositoryPatch) (Repository, error)
	// Delete removes the repository with the given ID, with everything in it, the files of its packages
	// included. Files that can't be removed are logged and left behind, since the repository is gone.
	Delete(ctx context.Context, actor, id uuid.UUID) error
	// CreateDistribution stores a new distribution with the given input in the repository, with an index that
	// lists no packages, and returns it. A limit of versions gets packages deleted for good, so an input that sets
	// one also needs what changing it later needs, repository:updateDistribution, else authz.ErrDenied.
	CreateDistribution(
		ctx context.Context, actor, repositoryID uuid.UUID, in DistributionInput,
	) (Distribution, error)
	// ListDistributions returns the page of up to limit distributions of the repository that skips the first
	// offset, ordered by creation time. Reading the distributions of a repository covers all of them.
	ListDistributions(
		ctx context.Context, actor, repositoryID uuid.UUID, offset, limit int,
	) (pagination.Page[Distribution], error)
	// GetDistribution returns the distribution with the given name of the repository. Reading the distributions
	// of a repository covers each of them.
	GetDistribution(ctx context.Context, actor, repositoryID uuid.UUID, name string) (Distribution, error)
	// PatchDistribution overwrites the fields that the patch sets of the distribution with the given name of the
	// repository, and returns it. It returns ErrDistributionNotFound for every distribution if the actor may not
	// read the repository's distributions, whatever else it may do. A patch that sets no field writes nothing, so
	// that the distribution is returned as it is. Changing the limit of versions removes no packages and rebuilds
	// no index.
	PatchDistribution(
		ctx context.Context, actor, repositoryID uuid.UUID, name string, patch DistributionPatch,
	) (Distribution, error)
	// DeleteDistribution removes the distribution with the given name from the repository, with its index. The
	// index's files are removed after the distribution is gone; those that can't be are logged and left behind.
	DeleteDistribution(ctx context.Context, actor, repositoryID uuid.UUID, name string) error
	// DistributionNames returns the names of the distributions of the repository that the actor may read, in
	// order: every one if it may read the repository's distributions, and none otherwise. It's for the features
	// that refer to distributions, such as the packages published in them, which report a distribution that the
	// actor may not read like a missing one.
	DistributionNames(ctx context.Context, actor, repositoryID uuid.UUID) ([]string, error)
	// VersionLimits returns the MaxVersions of those of the distributions with the given names of the repository
	// that have a limit, by name, for the package feature, which applies them when it publishes. A distribution that's
	// missing is left out like one without a limit. It takes no actor, since a limit applies to every publisher,
	// whatever it may read: the caller has checked the actor's reads. So it asks the authorizer nothing either, whose
	// queries would need a second connection inside the caller's transaction.
	VersionLimits(ctx context.Context, repositoryID uuid.UUID, distributions []string) (map[string]int, error)
	// Pullable returns the repository with the given name with the distributions that the actor may pull, for
	// the features that serve package clients, such as the indexes. Pulling doesn't need reading the
	// repository. It returns ErrRepositoryNotFound for a missing repository and for one that has no
	// distribution that the actor may pull, so that a denial looks like a missing repository.
	Pullable(ctx context.Context, actor uuid.UUID, name string) (Pullable, error)
}

// SigningKeys are the signing keys that repositories link, as the repository service needs them. The signing key
// service implements it.
type SigningKeys interface {
	// CheckUse checks that the actor may make a repository trust the signing key with the given ID. It returns
	// signingkeyservice.ErrSigningKeyNotFound for a key that doesn't exist or that the actor may not read,
	// authz.ErrDenied for one that it may not use, and signingkeyservice.ErrSigningKeyExpired for an expired one.
	CheckUse(ctx context.Context, actor, id uuid.UUID) error
}

// FileRemover removes the files that other features keep in a repository, such as its packages'. The repository
// service owns it, so that the package feature, which needs the repository service, implements it without an
// import cycle.
type FileRemover interface {
	// RemoveRepositoryFiles removes every file of the repository with the given ID. A repository without files
	// is not an error.
	RemoveRepositoryFiles(ctx context.Context, repositoryID uuid.UUID) error
}

// Indexer builds the indexes of the distributions, the files that package clients read, as the repository service
// needs it. The index feature implements it, so that it may need the repository service without an import cycle.
//
// A change locks a repository's row, if it writes it, before the indexes of its distributions, and those before it
// deletes the rows: a build that holds the lock of an index stores rows that refer to the repository and the
// distribution, which wait for a deletion of theirs, and a change of the signing key holds the repository's row
// while it rebuilds every index.
type Indexer interface {
	// Rebuild builds a new version of the index of each of the distributions with the given names of the
	// repository with the given ID, in the transaction in ctx, so that it commits with the change that caused it.
	// It returns a *SigningKeyExpiredError if the repository's signing key has expired.
	Rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error
	// RebuildAll builds a new version of the index of every distribution of the repository with the given ID, as
	// Rebuild does, skipping one that's deleted while it waits for the lock of the index.
	RebuildAll(ctx context.Context, repositoryID uuid.UUID) error
	// LockAll locks the index of every distribution of the repository with the given ID until the transaction in
	// ctx ends.
	LockAll(ctx context.Context, repositoryID uuid.UUID) error
	// RemoveDistribution locks the index of the distribution with the name of the repository with the given ID
	// for the distribution's deletion, which the caller runs next in the transaction in ctx, and removes the files
	// of every version of the index once the transaction commits. It returns ErrDistributionNotFound for a
	// missing distribution.
	RemoveDistribution(ctx context.Context, repositoryID uuid.UUID, distribution string) error
}

type repositoryService struct {
	repo        repository.Repository
	tx          database.Transactor
	files       FileRemover
	indexer     Indexer
	signingKeys SigningKeys
	authorizer  authz.Authorizer
	logger      *slog.Logger
	now         func() time.Time
}

// Dependencies are what a RepositoryService works with besides its own repository.
type Dependencies struct {
	// Transactor runs the changes that rebuild indexes in one transaction with the rebuild.
	Transactor database.Transactor
	// Files removes the files of a deleted repository.
	Files FileRemover
	// Indexer rebuilds the indexes of the distributions, and removes the files of a deleted one's.
	Indexer Indexer
	// SigningKeys checks the signing keys that repositories link.
	SigningKeys SigningKeys
}

// NewRepositoryService returns a RepositoryService that stores repositories in repo, works with the other features
// through deps, in its transactions, and asks authorizer what an actor may do. Files that it fails to remove, and
// so leaves behind, are logged to logger, since the request that left them still succeeds, and so are created,
// changed and deleted repositories and distributions, with the actor.
func NewRepositoryService(
	repo repository.Repository, deps Dependencies, authorizer authz.Authorizer, logger *slog.Logger,
) RepositoryService {
	return newRepositoryService(repo, deps, authorizer, logger, time.Now)
}

func newRepositoryService(
	repo repository.Repository, deps Dependencies, authorizer authz.Authorizer, logger *slog.Logger,
	now func() time.Time,
) *repositoryService {
	return &repositoryService{
		repo: repo, tx: deps.Transactor, files: deps.Files, indexer: deps.Indexer, signingKeys: deps.SigningKeys,
		authorizer: authorizer, logger: logger, now: now,
	}
}

func (s *repositoryService) Create(ctx context.Context, actor uuid.UUID, in RepositoryInput) (Repository, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Repository{}, fmt.Errorf("create repository: %w", err)
	}

	id := uuid.NewV4()
	// A create that leaves out the description sets only the other fields, so only those are checked.
	if err := actions.CreateFields().Only(authz.SetFields(in)...).Check(decider, toResource(id)); err != nil {
		return Repository{}, fmt.Errorf("create repository: %w", err)
	}
	if err := s.checkSigningKey(ctx, actor, nil, in.SigningKeyID); err != nil {
		return Repository{}, fmt.Errorf("create repository: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIf(decider, toResource(id))
	if err != nil {
		return Repository{}, fmt.Errorf("create repository: %w", err)
	}

	var description string
	if in.Description != nil {
		description = *in.Description
	}
	now := s.now()
	rec, err := s.repo.Insert(ctx, repository.Record{
		ID:           id,
		Name:         in.Name,
		Format:       in.Format,
		Description:  description,
		SigningKeyID: in.SigningKeyID,
		CreatedBy:    actor,
		UpdatedBy:    actor,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return Repository{}, fmt.Errorf("create repository: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "created repository", append(logAttrs(actor, rec), signingKeyAttr(rec))...)

	return toRepository.Map(rec, access), nil
}

func (s *repositoryService) Get(ctx context.Context, actor, id uuid.UUID) (Repository, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Repository{}, fmt.Errorf("get repository: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Repository{}, fmt.Errorf("get repository: %w", err)
	}

	access, err := s.access(ctx, decider, id)
	if err != nil {
		return Repository{}, fmt.Errorf("get repository: %w", err)
	}

	return toRepository.Map(rec, access), nil
}

func (s *repositoryService) Format(ctx context.Context, actor, id uuid.UUID) (string, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return "", fmt.Errorf("get repository format: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return "", fmt.Errorf("get repository format: %w", err)
	}

	return rec.Format, nil
}

func (s *repositoryService) List(
	ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
) (pagination.Page[Repository], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Repository]{}, fmt.Errorf("list repositories: %w", err)
	}

	readable, err := s.listReadable(ctx, decider, filter)
	if err != nil {
		return pagination.Page[Repository]{}, fmt.Errorf("list repositories: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	ids := make([]uuid.UUID, len(page.Items))
	for i, rec := range page.Items {
		ids[i] = rec.ID
	}
	names, err := s.repo.ListDistributionNamesOf(ctx, ids)
	if err != nil {
		return pagination.Page[Repository]{}, fmt.Errorf("list repositories: %w", err)
	}
	repositories := make([]Repository, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.AccessWith(decider, toResource(rec.ID), pullContexts(names[rec.ID]))
		if err != nil {
			return pagination.Page[Repository]{}, fmt.Errorf("list repositories: %w", err)
		}
		repositories[i] = toRepository.Map(rec, access)
	}

	return pagination.Page[Repository]{Items: repositories, HasMore: page.HasMore}, nil
}

func (s *repositoryService) ReadableIDs(ctx context.Context, actor uuid.UUID) ([]uuid.UUID, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("list readable repository IDs: %w", err)
	}

	readable, err := s.listReadable(ctx, decider, ListFilter{})
	if err != nil {
		return nil, fmt.Errorf("list readable repository IDs: %w", err)
	}

	ids := make([]uuid.UUID, len(readable))
	for i, rec := range readable {
		ids[i] = rec.ID
	}

	return ids, nil
}

func (s *repositoryService) Replace(
	ctx context.Context, actor, id uuid.UUID, in RepositoryReplacement,
) (Repository, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Repository{}, fmt.Errorf("replace repository: %w", err)
	}

	current, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Repository{}, fmt.Errorf("replace repository: %w", err)
	}

	// Replacing sets every field, so each one is checked, even if its value doesn't change.
	if err := actions.UpdateFields().Check(decider, toResource(id)); err != nil {
		return Repository{}, fmt.Errorf("replace repository: %w", err)
	}
	if err := s.checkSigningKey(ctx, actor, current.SigningKeyID, in.SigningKeyID); err != nil {
		return Repository{}, fmt.Errorf("replace repository: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := s.access(ctx, decider, id)
	if err != nil {
		return Repository{}, fmt.Errorf("replace repository: %w", err)
	}

	var rec repository.Record
	err = s.tx.Run(ctx, func(ctx context.Context) error {
		stored, changed, err := s.repo.Update(ctx, repository.Update{
			ID:           id,
			Description:  in.Description,
			SigningKeyID: in.SigningKeyID,
			UpdatedBy:    actor,
			UpdatedAt:    s.now(),
		})
		if err != nil {
			return translateError(err)
		}
		rec = stored
		return s.resign(ctx, id, changed)
	})
	if err != nil {
		return Repository{}, fmt.Errorf("replace repository: %w", err)
	}
	s.logger.InfoContext(ctx, "changed repository", append(logAttrs(actor, rec), signingKeyAttr(rec))...)

	return toRepository.Map(rec, access), nil
}

func (s *repositoryService) Patch(
	ctx context.Context, actor, id uuid.UUID, patch RepositoryPatch,
) (Repository, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Repository{}, fmt.Errorf("patch repository: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Repository{}, fmt.Errorf("patch repository: %w", err)
	}

	// Patching sets only the fields in the patch, so only those are checked.
	if err := actions.UpdateFields().Only(authz.SetFields(patch)...).Check(decider, toResource(id)); err != nil {
		return Repository{}, fmt.Errorf("patch repository: %w", err)
	}
	if patch.SigningKeyID != nil {
		if err := s.checkSigningKey(ctx, actor, rec.SigningKeyID, *patch.SigningKeyID); err != nil {
			return Repository{}, fmt.Errorf("patch repository: %w", err)
		}
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := s.access(ctx, decider, id)
	if err != nil {
		return Repository{}, fmt.Errorf("patch repository: %w", err)
	}

	if len(authz.SetFields(patch)) == 0 {
		return toRepository.Map(rec, access), nil
	}

	err = s.tx.Run(ctx, func(ctx context.Context) error {
		stored, changed, err := s.repo.Patch(ctx, repository.Patch{
			ID:           id,
			Description:  patch.Description,
			SigningKeyID: patch.SigningKeyID,
			UpdatedBy:    actor,
			UpdatedAt:    s.now(),
		})
		if err != nil {
			return translateError(err)
		}
		rec = stored
		return s.resign(ctx, id, changed)
	})
	if err != nil {
		return Repository{}, fmt.Errorf("patch repository: %w", err)
	}
	s.logger.InfoContext(ctx, "changed repository", append(logAttrs(actor, rec), signingKeyAttr(rec))...)

	return toRepository.Map(rec, access), nil
}

func (s *repositoryService) Delete(ctx context.Context, actor, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}

	rec, err := s.checkAction(ctx, decider, id, actions.Delete())
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}

	err = s.tx.Run(ctx, func(ctx context.Context) error {
		// The row, then the indexes, then the rows go, as the Indexer describes.
		if err := s.repo.Lock(ctx, id); err != nil {
			return translateError(err)
		}
		if err := s.indexer.LockAll(ctx, id); err != nil {
			return fmt.Errorf("lock indexes: %w", err)
		}
		// The rows go first, with the database's cascade, so that no package is left without its file.
		if err := s.repo.Delete(ctx, id); err != nil {
			return translateError(err)
		}
		s.tx.AfterCommit(ctx, func(ctx context.Context) {
			if err := s.files.RemoveRepositoryFiles(ctx, id); err != nil {
				s.logger.ErrorContext(ctx, "the files of a deleted repository are left behind",
					"error", err, "repository_id", id)
			}
		})
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}
	s.logger.InfoContext(ctx, "deleted repository", logAttrs(actor, rec)...)

	return nil
}

func (s *repositoryService) CreateDistribution(
	ctx context.Context, actor, repositoryID uuid.UUID, in DistributionInput,
) (Distribution, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Distribution{}, fmt.Errorf("create distribution: %w", err)
	}

	parent, err := s.checkAction(ctx, decider, repositoryID, actionCreateDistribution)
	if err != nil {
		return Distribution{}, fmt.Errorf("create distribution: %w", err)
	}
	if in.MaxVersions > 0 {
		if err := checkCan(decider, repositoryID, actionUpdateDistribution); err != nil {
			return Distribution{}, fmt.Errorf("create distribution: %w", err)
		}
	}

	now := s.now()
	var rec repository.DistributionRecord
	err = s.tx.Run(ctx, func(ctx context.Context) error {
		stored, err := s.repo.InsertDistribution(ctx, repository.DistributionRecord{
			RepositoryID: repositoryID,
			Name:         in.Name,
			MaxVersions:  in.MaxVersions,
			CreatedBy:    actor,
			UpdatedBy:    actor,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		if err != nil {
			return translateError(err)
		}
		rec = stored
		// An index without packages, so that clients can read the distribution right away.
		return s.rebuild(ctx, repositoryID, []string{in.Name})
	})
	if err != nil {
		return Distribution{}, fmt.Errorf("create distribution: %w", err)
	}
	s.logger.InfoContext(ctx, "created distribution", distributionAttrs(actor, parent, rec)...)

	return toDistribution(rec), nil
}

func (s *repositoryService) ListDistributions(
	ctx context.Context, actor, repositoryID uuid.UUID, offset, limit int,
) (pagination.Page[Distribution], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Distribution]{}, fmt.Errorf("list distributions: %w", err)
	}

	if _, err := s.checkAction(ctx, decider, repositoryID, actionReadDistributions); err != nil {
		return pagination.Page[Distribution]{}, fmt.Errorf("list distributions: %w", err)
	}

	// One record more than requested reveals whether further distributions follow. The distributions have no
	// rules of their own, so the page can be cut out in the database.
	recs, err := s.repo.ListDistributions(ctx, repositoryID, offset, limit+1)
	if err != nil {
		return pagination.Page[Distribution]{}, fmt.Errorf("list distributions: %w", err)
	}

	distributions := make([]Distribution, len(recs))
	for i, rec := range recs {
		distributions[i] = toDistribution(rec)
	}

	return pagination.FromLookahead(distributions, limit), nil
}

func (s *repositoryService) GetDistribution(
	ctx context.Context, actor, repositoryID uuid.UUID, name string,
) (Distribution, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Distribution{}, fmt.Errorf("get distribution: %w", err)
	}

	if _, err := s.checkAction(ctx, decider, repositoryID, actionReadDistributions); err != nil {
		return Distribution{}, fmt.Errorf("get distribution: %w", err)
	}

	rec, err := s.repo.GetDistribution(ctx, repositoryID, name)
	if err != nil {
		return Distribution{}, fmt.Errorf("get distribution: %w", translateError(err))
	}

	return toDistribution(rec), nil
}

func (s *repositoryService) PatchDistribution(
	ctx context.Context, actor, repositoryID uuid.UUID, name string, patch DistributionPatch,
) (Distribution, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Distribution{}, fmt.Errorf("patch distribution: %w", err)
	}

	parent, err := s.checkAction(ctx, decider, repositoryID, actionReadDistributions)
	if errors.Is(err, authz.ErrDenied) {
		// Before the action, so that the answer tells nothing about a distribution that the actor may not read.
		return Distribution{}, fmt.Errorf("patch distribution: %w", ErrDistributionNotFound)
	}
	if err != nil {
		return Distribution{}, fmt.Errorf("patch distribution: %w", err)
	}
	if err := checkCan(decider, repositoryID, actionUpdateDistribution); err != nil {
		return Distribution{}, fmt.Errorf("patch distribution: %w", err)
	}

	if patch == (DistributionPatch{}) {
		rec, err := s.repo.GetDistribution(ctx, repositoryID, name)
		if err != nil {
			return Distribution{}, fmt.Errorf("patch distribution: %w", translateError(err))
		}
		return toDistribution(rec), nil
	}

	rec, err := s.repo.PatchDistribution(ctx, repository.DistributionPatch{
		RepositoryID: repositoryID,
		Name:         name,
		MaxVersions:  patch.MaxVersions,
		UpdatedBy:    actor,
		UpdatedAt:    s.now(),
	})
	if err != nil {
		return Distribution{}, fmt.Errorf("patch distribution: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "changed distribution", distributionAttrs(actor, parent, rec)...)

	return toDistribution(rec), nil
}

func (s *repositoryService) DeleteDistribution(
	ctx context.Context, actor, repositoryID uuid.UUID, name string,
) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete distribution: %w", err)
	}

	parent, err := s.checkAction(ctx, decider, repositoryID, actionDeleteDistribution)
	if err != nil {
		return fmt.Errorf("delete distribution: %w", err)
	}

	err = s.tx.Run(ctx, func(ctx context.Context) error {
		// The index is locked before the distribution's row goes, as the Indexer describes. The index's rows go
		// with the distribution's, and its files once they're gone for good.
		if err := s.indexer.RemoveDistribution(ctx, repositoryID, name); err != nil {
			return fmt.Errorf("remove index: %w", err)
		}
		if err := s.repo.DeleteDistribution(ctx, repositoryID, name); err != nil {
			return translateError(err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete distribution: %w", err)
	}
	s.logger.InfoContext(ctx, "deleted distribution", append(logAttrs(actor, parent), "distribution", name)...)

	return nil
}

func (s *repositoryService) DistributionNames(
	ctx context.Context, actor, repositoryID uuid.UUID,
) ([]string, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("list distribution names: %w", err)
	}

	_, err = s.checkAction(ctx, decider, repositoryID, actionReadDistributions)
	if errors.Is(err, authz.ErrDenied) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list distribution names: %w", err)
	}

	names, err := s.repo.ListDistributionNames(ctx, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("list distribution names: %w", err)
	}

	return names, nil
}

func (s *repositoryService) VersionLimits(
	ctx context.Context, repositoryID uuid.UUID, distributions []string,
) (map[string]int, error) {
	limits, err := s.repo.ListVersionLimits(ctx, repositoryID, distributions)
	if err != nil {
		return nil, fmt.Errorf("list version limits: %w", err)
	}

	return limits, nil
}

func (s *repositoryService) Pullable(ctx context.Context, actor uuid.UUID, name string) (Pullable, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Pullable{}, fmt.Errorf("get pullable repository: %w", err)
	}

	rec, err := s.repo.GetByName(ctx, name)
	if err != nil {
		return Pullable{}, fmt.Errorf("get pullable repository: %w", translateError(err))
	}
	names, err := s.repo.ListDistributionNames(ctx, rec.ID)
	if err != nil {
		return Pullable{}, fmt.Errorf("get pullable repository: %w", err)
	}

	pullable := Pullable{
		ID: rec.ID, Format: rec.Format, SigningKeyID: rec.SigningKeyID, UpdatedAt: rec.UpdatedAt,
		Distributions: []string{},
	}
	for _, distribution := range names {
		can, err := decider.Can(withDistribution(actionPull, distribution), toResource(rec.ID))
		if err != nil {
			return Pullable{}, fmt.Errorf("get pullable repository: check pull: %w", err)
		}
		if can {
			pullable.Distributions = append(pullable.Distributions, distribution)
		}
	}
	if len(pullable.Distributions) == 0 {
		return Pullable{}, fmt.Errorf("get pullable repository: %w", ErrRepositoryNotFound)
	}

	return pullable, nil
}

// access returns what the decider allows on the repository with the given ID, with repository:pull hinted with
// each of its distributions.
func (s *repositoryService) access(ctx context.Context, decider authz.Decider, id uuid.UUID) (authz.Access, error) {
	names, err := s.repo.ListDistributionNames(ctx, id)
	if err != nil {
		return authz.Access{}, fmt.Errorf("list distribution names: %w", err)
	}

	access, err := actions.AccessWith(decider, toResource(id), pullContexts(names))
	if err != nil {
		return authz.Access{}, fmt.Errorf("check access: %w", err)
	}

	return access, nil
}

// pullContexts returns the contexts to hint repository:pull with: each of the distributions with the given names.
func pullContexts(distributions []string) authz.HintContexts {
	contexts := make([]authz.Context, len(distributions))
	for i, name := range distributions {
		contexts[i] = authz.Context{contextDistribution: name}
	}

	return authz.HintContexts{actionPull.Name(): contexts}
}

// withDistribution returns repository:pull with the distribution as its context.
func withDistribution(action authz.Action, distribution string) authz.Action {
	return action.With(authz.Context{contextDistribution: distribution})
}

// resign rebuilds the index of every distribution of the repository with the given ID, if its signing key changed,
// so that they're signed with the new key, or unsigned.
func (s *repositoryService) resign(ctx context.Context, id uuid.UUID, changed bool) error {
	if !changed {
		return nil
	}
	if err := s.indexer.RebuildAll(ctx, id); err != nil {
		return fmt.Errorf("rebuild indexes: %w", err)
	}

	return nil
}

// rebuild rebuilds the indexes of the distributions with the given names of the repository with the given ID.
func (s *repositoryService) rebuild(ctx context.Context, repositoryID uuid.UUID, distributions []string) error {
	if err := s.indexer.Rebuild(ctx, repositoryID, distributions); err != nil {
		return fmt.Errorf("rebuild indexes: %w", err)
	}

	return nil
}

// checkSigningKey checks that the actor may link the repository, which links current, to next: nil unlinks, and
// keeping current links nothing new, so both need only the field action, which the caller checked. Any other key
// is checked by the signing key feature.
func (s *repositoryService) checkSigningKey(ctx context.Context, actor uuid.UUID, current, next *uuid.UUID) error {
	if next == nil || (current != nil && *current == *next) {
		return nil
	}
	if err := s.signingKeys.CheckUse(ctx, actor, *next); err != nil {
		return translateError(err)
	}

	return nil
}

// logAttrs returns the attributes of a log line about the repository of rec that the actor changed: the name tells
// which repository it was even after it's gone, which the request log can't.
func logAttrs(actor uuid.UUID, rec repository.Record) []any {
	return []any{"identity_id", actor.String(), "repository_id", rec.ID.String(), "name", rec.Name}
}

// distributionAttrs returns the attributes of a log line about the distribution of rec, in the repository of parent,
// that the actor created or changed.
func distributionAttrs(actor uuid.UUID, parent repository.Record, rec repository.DistributionRecord) []any {
	return append(logAttrs(actor, parent), "distribution", rec.Name, "max_versions", rec.MaxVersions)
}

// signingKeyAttr returns the attribute of a log line that names the signing key of the repository of rec, or none
// for an unsigned one: clients trust what it signs, so the log tells who linked and unlinked it.
func signingKeyAttr(rec repository.Record) slog.Attr {
	id := "none"
	if rec.SigningKeyID != nil {
		id = rec.SigningKeyID.String()
	}

	return slog.String("signing_key_id", id)
}

// checkAction checks that the decider allows reading the repository with the given ID and the action on it, and
// returns its record. It reports a repository that it doesn't allow to read like a missing one, and a denied action
// with authz.ErrDenied.
func (s *repositoryService) checkAction(
	ctx context.Context, decider authz.Decider, id uuid.UUID, action authz.Action,
) (repository.Record, error) {
	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return repository.Record{}, err
	}

	if err := checkCan(decider, id, action); err != nil {
		return repository.Record{}, err
	}

	return rec, nil
}

// checkCan checks that the decider allows the action on the repository with the given ID, whose read the caller
// checked, and reports a denial with authz.ErrDenied.
func checkCan(decider authz.Decider, id uuid.UUID, action authz.Action) error {
	can, err := decider.Can(action, toResource(id))
	if err != nil {
		return fmt.Errorf("check action: %w", err)
	}
	if !can {
		return authz.ErrDenied
	}

	return nil
}

// getReadable returns the record of the repository with the given ID. It reports a repository that the
// decider doesn't allow to read like a missing one, so that every endpoint hides it before checking anything
// else.
func (s *repositoryService) getReadable(
	ctx context.Context, decider authz.Decider, id uuid.UUID,
) (repository.Record, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil {
		return repository.Record{}, translateError(err)
	}

	can, err := decider.Can(actions.Read(), toResource(id))
	if err != nil {
		return repository.Record{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.Record{}, ErrRepositoryNotFound
	}

	return rec, nil
}

// listReadable returns the records of the repositories that the decider allows to read and that the filter
// keeps, ordered by creation time. It checks every repository, so that the time it takes doesn't depend on
// where the hidden rows sit. With a name, it checks the name of every readable repository too, and only then
// compares it, so that the time doesn't depend on whether the name exists either.
func (s *repositoryService) listReadable(
	ctx context.Context, decider authz.Decider, filter ListFilter,
) ([]repository.Record, error) {
	recs, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("load repositories: %w", err)
	}

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, repositoryResource)
	if err != nil {
		return nil, fmt.Errorf("check repository reads: %w", err)
	}

	if filter.Name == nil {
		return readable, nil
	}

	// The filter compares the name, so the actor must be allowed to read it.
	readable, err = authz.Filter(ctx, decider, actionReadName, readable, repositoryResource)
	if err != nil {
		return nil, fmt.Errorf("check repository name reads: %w", err)
	}

	// Filtering ListAll's records keeps its order.
	return slices.DeleteFunc(readable, func(rec repository.Record) bool {
		return rec.Name != *filter.Name
	}), nil
}

// repositoryResource returns the repository of a record as a resource of decisions.
func repositoryResource(rec repository.Record) authz.Resource {
	return toResource(rec.ID)
}

// toResource returns the repository with the given ID as a resource of a decision. A repository is a member
// of no group and has no owner.
func toResource(id uuid.UUID) authz.Resource {
	return authz.Resource{Type: actions.Type(), ID: id}
}

// toRepository builds the repository of a record, with its ID and the fields that the actor may read. Every
// other field stays hidden.
var toRepository = authz.NewMapper[repository.Record, Repository](actions)

func toDistribution(rec repository.DistributionRecord) Distribution {
	return Distribution{
		Name:        rec.Name,
		MaxVersions: rec.MaxVersions,
		CreatedBy:   rec.CreatedBy,
		UpdatedBy:   rec.UpdatedBy,
		CreatedAt:   rec.CreatedAt,
		UpdatedAt:   rec.UpdatedAt,
	}
}
