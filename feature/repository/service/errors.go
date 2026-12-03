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
)

// translateError replaces repository errors with their domain errors. repository.ErrInvalidFormat stays as it
// is: the transports validate the format with FormatRules, so it reveals a bug and is answered like one.
func translateError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrRepositoryNotFound
	case errors.Is(err, repository.ErrDuplicateName):
		return ErrRepositoryNameTaken
	default:
		return err
	}
}
