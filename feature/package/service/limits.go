package service

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"pkgsilo/feature/package/repository"
)

// reasonMaxVersions is the attribute reason of the log lines about packages that a distribution's limit of versions
// removed. Those that an actor removed by hand have none.
const reasonMaxVersions = "max_versions"

// newPublications are what a change published into the distributions of a repository, to apply their limits of
// versions to.
type newPublications struct {
	repositoryID uuid.UUID
	// format is the repository's format, which compares the versions.
	format string
	// limits are the limits of the distributions that have one, by name.
	limits map[string]int
	// distributions are the names of the distributions that the change published into, in order.
	distributions []string
	// requested are the packages that the change is to publish, all of which the distributions must keep, and
	// published the IDs of those that the distributions didn't hold yet.
	requested []repository.Record
	published []uuid.UUID
}

// removal is a package that limits of versions took out of distributions.
type removal struct {
	rec repository.Record
	// distributions are the names of the distributions that it was taken out of, in order.
	distributions []string
	// deleted reports whether it was deleted from the pool, since no other distribution holds it.
	deleted bool
}

// packageKey identifies the packages that a limit counts together: the versions of one name and architecture.
type packageKey struct {
	name, architecture string
}

func keyOf(rec repository.Record) packageKey {
	return packageKey{name: rec.Name, architecture: rec.Architecture}
}

// lockToPublish locks the indexes of the distributions with the given names of the repository, before a change that
// publishes into them, and returns the limits of those that have one, by name.
//
// With a limit among them, the change may delete packages, which needs every index of the repository, as in Delete.
// Without one, it locks only those of the distributions, so that changes to others run side by side. The limits are
// read before waiting for the locks: one that's set meanwhile applies from the next publish on.
func (s *packageService) lockToPublish(
	ctx context.Context, repositoryID uuid.UUID, distributions []string,
) (map[string]int, error) {
	if len(distributions) == 0 {
		return map[string]int{}, nil
	}

	limits, err := s.repositories.VersionLimits(ctx, repositoryID, distributions)
	if err != nil {
		return nil, fmt.Errorf("get version limits: %w", err)
	}
	if len(limits) > 0 {
		if err := s.indexer.LockAll(ctx, repositoryID); err != nil {
			return nil, fmt.Errorf("lock indexes: %w", err)
		}
	}

	// After LockAll too, which skips a distribution that's gone, where Lock reports it.
	if err := s.lock(ctx, repositoryID, distributions); err != nil {
		return nil, err
	}

	return limits, nil
}

// applyLimits takes the versions past the limits out of the distributions, of the packages that the change newly
// published, and deletes those that no distribution holds anymore, their files once the transaction in ctx has
// committed. It returns what it removed, or a *VersionTooOldError if a distribution wouldn't keep a package that the
// change is to publish. The caller holds the locks of lockToPublish, and rebuilds the indexes.
func (s *packageService) applyLimits(ctx context.Context, change newPublications) ([]removal, error) {
	limited := slices.DeleteFunc(slices.Clone(change.distributions), func(distribution string) bool {
		return change.limits[distribution] == 0
	})
	if len(limited) == 0 || len(change.published) == 0 {
		return nil, nil
	}

	held, err := s.heldVersions(ctx, change, limited)
	if err != nil {
		return nil, err
	}

	removedFrom := map[uuid.UUID][]string{}
	for _, distribution := range limited {
		past := versionsPast(held, distribution, change.limits[distribution])
		if err := checkKept(change, past, distribution); err != nil {
			return nil, err
		}
		for _, rec := range past {
			removedFrom[rec.ID] = append(removedFrom[rec.ID], distribution)
		}
		if err := s.unpublishPast(ctx, change.repositoryID, distribution, past); err != nil {
			return nil, err
		}
	}

	// Only now, since a package may have been taken out of several distributions.
	return s.deleteUnheld(ctx, held, removedFrom)
}

// heldVersions returns every version that any of the distributions holds of the packages that the change newly
// published, the only ones that it cleans up, sorted by sortPackages.
func (s *packageService) heldVersions(
	ctx context.Context, change newPublications, distributions []string,
) ([]repository.Record, error) {
	affected := map[packageKey]bool{}
	var names []string
	for _, rec := range change.requested {
		if slices.Contains(change.published, rec.ID) {
			affected[keyOf(rec)] = true
			names = append(names, rec.Name)
		}
	}
	slices.Sort(names)

	held, err := s.repo.ListPublished(ctx, change.repositoryID, distributions, slices.Compact(names))
	if err != nil {
		return nil, fmt.Errorf("load published versions: %w", translateError(err))
	}
	held = slices.DeleteFunc(held, func(rec repository.Record) bool { return !affected[keyOf(rec)] })
	if err := sortPackages(change.format, held); err != nil {
		return nil, err
	}

	return held, nil
}

// versionsPast returns those of the packages held, sorted by sortPackages, that the distribution holds past its
// limit: all but the first ones of each name and architecture.
func versionsPast(held []repository.Record, distribution string, limit int) []repository.Record {
	var past []repository.Record
	count := map[packageKey]int{}
	for _, rec := range held {
		if !slices.Contains(rec.Distributions, distribution) {
			continue
		}
		count[keyOf(rec)]++
		if count[keyOf(rec)] > limit {
			past = append(past, rec)
		}
	}

	return past
}

// checkKept checks that none of past, the packages past the limit of the distribution, is one that the change is to
// publish, whether or not the distribution held it already.
func checkKept(change newPublications, past []repository.Record, distribution string) error {
	for _, rec := range past {
		if slices.ContainsFunc(change.requested, func(r repository.Record) bool { return r.ID == rec.ID }) {
			return &VersionTooOldError{
				Name: rec.Name, Version: rec.Version, Distribution: distribution,
				MaxVersions: change.limits[distribution],
			}
		}
	}

	return nil
}

// unpublishPast takes the packages of past out of the distribution. Under the locks, the distribution holds every one
// of them, so an error is unexpected and isn't translated.
func (s *packageService) unpublishPast(
	ctx context.Context, repositoryID uuid.UUID, distribution string, past []repository.Record,
) error {
	if len(past) == 0 {
		return nil
	}

	ids := make([]uuid.UUID, len(past))
	for i, rec := range past {
		ids[i] = rec.ID
	}
	_, err := s.repo.ChangePublications(ctx, repository.PublicationChange{
		RepositoryID: repositoryID, Distribution: distribution, Unpublish: ids,
	})
	if err != nil {
		return fmt.Errorf("unpublish versions past the limit of %s: %w", distribution, err)
	}

	return nil
}

// deleteUnheld deletes those of the packages held that were taken out of every distribution that held them.
// removedFrom holds the names of the distributions that each was taken out of, by ID. It returns the removal of every
// package in removedFrom, in the order of held.
func (s *packageService) deleteUnheld(
	ctx context.Context, held []repository.Record, removedFrom map[uuid.UUID][]string,
) ([]removal, error) {
	var removals []removal
	for _, rec := range held {
		distributions := removedFrom[rec.ID]
		if len(distributions) == 0 {
			continue
		}
		deleted := len(distributions) == len(rec.Distributions)
		if deleted {
			if err := s.repo.Delete(ctx, rec.RepositoryID, rec.ID); err != nil {
				return nil, fmt.Errorf("delete version past the limit: %w", err)
			}
			s.deleteFileAfterCommit(ctx, rec.RepositoryID, rec.ID)
		}
		removals = append(removals, removal{rec: rec, distributions: distributions, deleted: deleted})
	}

	return removals, nil
}

// logRemovals logs each package that limits of versions removed when the actor published, like one removed by hand,
// but with the reason.
func (s *packageService) logRemovals(ctx context.Context, actor uuid.UUID, removals []removal) {
	for _, r := range removals {
		for _, distribution := range r.distributions {
			s.logger.InfoContext(ctx, "unpublished package",
				append(logAttrs(actor, r.rec), "distribution", distribution, "reason", reasonMaxVersions)...)
		}
		if r.deleted {
			s.logger.InfoContext(ctx, "deleted package",
				append(logAttrs(actor, r.rec), "distributions", r.distributions, "reason", reasonMaxVersions)...)
		}
	}
}
