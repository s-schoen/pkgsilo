// Package service implements the package domain: the binary package files, .deb or .rpm, that are uploaded into
// the pool of a repository of their format, and the rules for managing them.
package service

import (
	"io"
	"slices"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
)

// Package is a binary package file in the pool of a repository, as an actor sees it: every field but the ID is
// hidden unless the actor may read it. The authz tag of a field names its action, such as package:read:name.
// Packages are immutable, so every field is fixed at the upload.
type Package struct {
	ID uuid.UUID
	// Name, Version and Architecture identify the package within its repository. Version is in its format's
	// canonical form, without an epoch of 0 unless a deb's upstream version holds a colon.
	Name         authz.Field[string] `authz:"name"`
	Version      authz.Field[string] `authz:"version"`
	Architecture authz.Field[string] `authz:"architecture"`
	// Filename is the name of the file, derived from the package's metadata, since an upload carries none.
	Filename authz.Field[string] `authz:"filename"`
	// Size is the size of the file in bytes, and SHA256 its SHA-256 in lowercase hex.
	Size   authz.Field[int64]  `authz:"size"`
	SHA256 authz.Field[string] `authz:"sha256"`
	// Summary, Description, Maintainer and Homepage are what the package states, empty if it doesn't.
	Summary     authz.Field[string] `authz:"summary"`
	Description authz.Field[string] `authz:"description"`
	Maintainer  authz.Field[string] `authz:"maintainer"`
	Homepage    authz.Field[string] `authz:"homepage"`
	// Distributions are the names of the distributions of the repository that the package is published in, in
	// order.
	Distributions authz.Field[[]string] `authz:"distributions"`
	// CreatedBy is the identity that uploaded the package, and CreatedAt is when.
	CreatedBy authz.Field[uuid.UUID] `authz:"createdBy"`
	CreatedAt authz.Field[time.Time] `authz:"createdAt"`
	// AllowedActions are the actions that the actor may do to the package.
	AllowedActions authz.AllowedActions
}

// Upload is the outcome of an upload: the package, and whether the upload created it or found it with the same
// bytes.
type Upload struct {
	Package Package
	// Created is false when the repository already had the package with the same bytes.
	Created bool
}

// Download is the file of a package, open for reading. The caller closes Content.
type Download struct {
	// Filename is the name of the file.
	Filename string
	// Format is the format of the package, that of its repository: deb or rpm.
	Format string
	// Size is the size of the file in bytes.
	Size int64
	// CreatedAt is when the package was uploaded, the file's modification time.
	CreatedAt time.Time
	// Content is the content of the file.
	Content Content
}

// Content is the content of a package's file, open for reading, sequentially or at offsets, as a parser reads it.
type Content interface {
	io.ReadSeekCloser
	io.ReaderAt
}

// ListFilter narrows the packages that List returns. Its zero value lists every package of the repository that the
// actor may read.
type ListFilter struct {
	// Name, if set, keeps only the packages with exactly this name, if the actor may read their names.
	Name *string
	// Architecture, if set, keeps only the packages with exactly this architecture, if the actor may read their
	// architectures.
	Architecture *string
	// Distribution, if set, keeps only the packages published in the distribution with exactly this name, if the
	// actor may read their distributions.
	Distribution *string
}

// PublicationChange changes which packages of a repository one of its distributions holds, in one step.
type PublicationChange struct {
	// Distribution is the name of the distribution.
	Distribution string
	// Publish are the IDs of the packages to publish into the distribution, and Unpublish those to take out of
	// it. An ID may be listed twice, but not in both. Callers validate them with PublishRules and UnpublishRules.
	Publish, Unpublish []uuid.UUID
}

// PublishRules returns the rules of the IDs of the packages to publish in a change whose packages to unpublish are
// unpublish, for the inputs of every transport that changes publications: at least one ID, unless unpublish holds
// one. Callers must not modify them.
func PublishRules(unpublish []uuid.UUID) []validation.Rule {
	return []validation.Rule{
		validation.When(len(unpublish) == 0, validation.Required.Error("must hold an ID, unless unpublish does")),
	}
}

// UnpublishRules returns the rules of the IDs of the packages to unpublish in a change whose packages to publish
// are publish: at least one ID, unless publish holds one, and none that publish holds too.
func UnpublishRules(publish []uuid.UUID) []validation.Rule {
	return []validation.Rule{
		validation.When(len(publish) == 0, validation.Required.Error("must hold an ID, unless publish does")),
		validation.By(func(value any) error {
			unpublish, _ := value.([]uuid.UUID)
			if slices.ContainsFunc(unpublish, func(id uuid.UUID) bool { return slices.Contains(publish, id) }) {
				return errPublishedAndUnpublished
			}
			return nil
		}),
	}
}

// errPublishedAndUnpublished is the validation error of a package that a change both publishes and unpublishes.
var errPublishedAndUnpublished = validation.NewError("validation_published_and_unpublished",
	"must not hold an ID that publish holds too")
