package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/feature/package/repository"
)

// The fields of a package that the overview decides on: those that it counts by for every readable package, and
// those that it shows of the latest ones.
var (
	overviewCountFields  = actions.ReadFields().Only("size", "distributions", "createdAt")
	overviewLatestFields = actions.ReadFields().Only("name", "version", "architecture", "createdBy")
)

func (s *packageService) Overview(ctx context.Context, actor uuid.UUID) (Overview, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Overview{}, fmt.Errorf("get package overview: %w", err)
	}

	repositoryIDs, err := s.repositories.ReadableIDs(ctx, actor)
	if err != nil {
		return Overview{}, fmt.Errorf("get package overview: list repositories: %w", translateError(err))
	}

	recs, err := s.repo.ListOverview(ctx)
	if err != nil {
		return Overview{}, fmt.Errorf("get package overview: load packages: %w", translateError(err))
	}

	counts := newOverviewCounts(repositoryIDs, s.now())
	recs = slices.DeleteFunc(recs, func(rec repository.OverviewRecord) bool {
		return counts.repositories[rec.RepositoryID] == nil
	})
	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, overviewResource)
	if err != nil {
		return Overview{}, fmt.Errorf("get package overview: check package reads: %w", err)
	}
	for _, rec := range readable {
		// A decision can't be canceled.
		if err := ctx.Err(); err != nil {
			return Overview{}, fmt.Errorf("get package overview: %w", err)
		}
		fields, err := overviewCountFields.Readable(decider, overviewResource(rec))
		if err != nil {
			return Overview{}, fmt.Errorf("get package overview: %w", err)
		}
		counts.add(rec, fields)
	}

	latest, err := latestPackages(decider, counts.dated)
	if err != nil {
		return Overview{}, fmt.Errorf("get package overview: %w", err)
	}

	return Overview{Repositories: counts.overviews(repositoryIDs), Uploads: counts.uploadDays(), Latest: latest}, nil
}

// overviewCounts are the numbers of an overview while its packages are counted.
type overviewCounts struct {
	repositories map[uuid.UUID]*RepositoryOverview
	// uploads are the numbers of packages by the start of their UTC day, for the days from first to today.
	uploads      map[time.Time]int
	first, today time.Time
	// dated are the packages whose upload time the actor may read.
	dated []repository.OverviewRecord
}

// newOverviewCounts returns the counts of an overview at the time now of the repositories with the given IDs, which
// have no packages yet.
func newOverviewCounts(repositoryIDs []uuid.UUID, now time.Time) *overviewCounts {
	today := utcDay(now)
	c := &overviewCounts{
		repositories: make(map[uuid.UUID]*RepositoryOverview, len(repositoryIDs)),
		uploads:      map[time.Time]int{},
		first:        time.Date(today.Year(), today.Month()-11, 1, 0, 0, 0, 0, time.UTC),
		today:        today,
	}
	for _, id := range repositoryIDs {
		c.repositories[id] = &RepositoryOverview{RepositoryID: id}
	}

	return c
}

// add counts a package that the actor may read, in a repository that it may read, by its readable fields.
func (c *overviewCounts) add(rec repository.OverviewRecord, fields authz.ReadableFields) {
	r := c.repositories[rec.RepositoryID]
	r.Packages++
	if size, ok := fields.Reveal("size", rec.Size).Get(); ok {
		r.Size = authz.Visible(r.Size.Value + size)
	}
	if published, ok := fields.Reveal("distributions", rec.Published).Get(); ok {
		unpublished := r.Unpublished.Value
		if !published {
			unpublished++
		}
		r.Unpublished = authz.Visible(unpublished)
	}
	if createdAt, ok := fields.Reveal("createdAt", rec.CreatedAt).Get(); ok {
		c.dated = append(c.dated, rec)
		if day := utcDay(createdAt); !day.Before(c.first) && !day.After(c.today) {
			c.uploads[day]++
		}
	}
}

// overviews returns the overviews of the repositories with the given IDs, in their order. The numbers of one without
// readable packages are 0 rather than hidden.
func (c *overviewCounts) overviews(repositoryIDs []uuid.UUID) []RepositoryOverview {
	overviews := make([]RepositoryOverview, len(repositoryIDs))
	for i, id := range repositoryIDs {
		overviews[i] = *c.repositories[id]
		if overviews[i].Packages == 0 {
			overviews[i].Size = authz.Visible(int64(0))
			overviews[i].Unpublished = authz.Visible(0)
		}
	}

	return overviews
}

// uploadDays returns the days with uploads, oldest first.
func (c *overviewCounts) uploadDays() []UploadDay {
	days := make([]UploadDay, 0, len(c.uploads))
	for day, packages := range c.uploads {
		days = append(days, UploadDay{Date: day, Packages: packages})
	}
	slices.SortFunc(days, func(a, b UploadDay) int { return a.Date.Compare(b.Date) })

	return days
}

// latestPackages returns the newest of the packages, whose upload times the actor may read, newest first, with the
// fields that the decider allows reading. Packages uploaded at the same time are ordered by their ID, so that the
// order is the same on every request.
func latestPackages(decider authz.Decider, dated []repository.OverviewRecord) ([]LatestPackage, error) {
	slices.SortFunc(dated, func(a, b repository.OverviewRecord) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), a.ID.Compare(b.ID))
	})

	latest := make([]LatestPackage, min(len(dated), MaxLatestPackages))
	for i := range latest {
		rec := dated[i]
		fields, err := overviewLatestFields.Readable(decider, overviewResource(rec))
		if err != nil {
			return nil, fmt.Errorf("latest packages: %w", err)
		}
		latest[i] = LatestPackage{
			ID:           rec.ID,
			RepositoryID: rec.RepositoryID,
			Name:         fields.Reveal("name", rec.Name),
			Version:      fields.Reveal("version", rec.Version),
			Architecture: fields.Reveal("architecture", rec.Architecture),
			CreatedBy:    fields.Reveal("createdBy", rec.CreatedBy),
			CreatedAt:    rec.CreatedAt,
		}
	}

	return latest, nil
}

// utcDay returns the start of the UTC day of t.
func utcDay(t time.Time) time.Time {
	return t.UTC().Truncate(24 * time.Hour)
}

// overviewResource returns the package of an overview record as a resource of decisions, like toResource.
func overviewResource(rec repository.OverviewRecord) authz.Resource {
	return toResource(repository.Record{
		ID: rec.ID, RepositoryID: rec.RepositoryID, Name: rec.Name, Version: rec.Version,
		Architecture: rec.Architecture,
	})
}
