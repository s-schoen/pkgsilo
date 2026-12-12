package service

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/feature/index/repository"
)

// ViewService shows the indexes of distributions to the users of the API, as their policies allow: what a
// distribution's clients read, without its content.
type ViewService interface {
	// Get returns the current version of the index of the distribution with the name of the repository with the
	// given ID, for an actor that may read the repository's distributions.
	//
	// It returns ErrRepositoryNotFound for a repository that is missing or that the actor may not read,
	// ErrDistributionNotFound for a distribution that is missing or whose repository's distributions the actor
	// may not read, and ErrIndexNotFound for a distribution whose index hasn't been built yet.
	Get(ctx context.Context, actor, repositoryID uuid.UUID, distribution string) (Index, error)
}

type viewService struct {
	repo          repository.Repository
	distributions Distributions
}

// NewViewService returns a ViewService that reads the index records from repo and decides with distributions,
// built with the application's authorizer.
func NewViewService(repo repository.Repository, distributions Distributions) ViewService {
	return &viewService{repo: repo, distributions: distributions}
}

func (s *viewService) Get(ctx context.Context, actor, repositoryID uuid.UUID, distribution string) (Index, error) {
	if _, err := s.distributions.GetDistribution(ctx, actor, repositoryID, distribution); err != nil {
		// A repository whose distributions the actor may not read hides them, like a missing one.
		if errors.Is(err, authz.ErrDenied) {
			return Index{}, fmt.Errorf("get index: %w", ErrDistributionNotFound)
		}
		return Index{}, fmt.Errorf("get index: %w", translateError(err))
	}

	rec, err := s.repo.GetCurrent(ctx, repositoryID, distribution)
	if errors.Is(err, repository.ErrNotFound) {
		return Index{}, fmt.Errorf("get index: %w", ErrIndexNotFound)
	}
	if err != nil {
		return Index{}, fmt.Errorf("get index: %w", err)
	}

	return toIndex(rec), nil
}

func toIndex(rec repository.VersionRecord) Index {
	files := make([]IndexFile, len(rec.Files))
	for i, f := range rec.Files {
		files[i] = IndexFile{Path: f.Path, Size: f.Size, SHA256: f.SHA256}
	}

	return Index{
		Version: rec.Number, BuiltAt: rec.BuiltAt, SigningKeyID: rec.SigningKeyID, Fingerprint: rec.Fingerprint,
		Files: files,
	}
}
