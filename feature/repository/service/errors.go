package service

import (
	"errors"

	"pkgsilo/feature/repository/repository"
)

var (
	// ErrRepositoryNotFound is returned when no repository has the requested ID, or the actor may not read it.
	ErrRepositoryNotFound = errors.New("repository not found")
	// ErrRepositoryNameTaken is returned when another repository already has the name.
	ErrRepositoryNameTaken = errors.New("repository name already taken")
	// ErrDistributionNameTaken is returned when the repository already has a distribution with the name.
	ErrDistributionNameTaken = errors.New("distribution name already taken")
	// ErrDistributionNotFound is returned when the repository has no distribution with the name.
	ErrDistributionNotFound = errors.New("distribution not found")
)

// translateError replaces repository errors with their domain errors. repository.ErrInvalidFormat stays as it
// is: the transports validate the format with FormatRules, so it reveals a bug and is answered like one.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrRepositoryNotFound
	case errors.Is(err, repository.ErrDuplicateName):
		return ErrRepositoryNameTaken
	case errors.Is(err, repository.ErrDuplicateDistributionName):
		return ErrDistributionNameTaken
	case errors.Is(err, repository.ErrDistributionNotFound):
		return ErrDistributionNotFound
	default:
		return err
	}
}
