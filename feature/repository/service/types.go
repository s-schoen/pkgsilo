// Package service implements the repository domain: the named containers for the packages of one format that
// pkgsilo hosts, their distributions, and the rules for managing them.
package service

import (
	"math"
	"regexp"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"pkgsilo/core/authz"
	"pkgsilo/core/rules"
)

// The formats of a repository: the package format that it holds, which decides the layout that clients read.
const (
	// FormatDeb is a repository of .deb packages, which APT reads.
	FormatDeb = "deb"
	// FormatRPM is a repository of .rpm packages in the rpm-md layout, which dnf, yum, zypper and microdnf
	// read.
	FormatRPM = "rpm"
)

// Formats are the formats of a repository, for the enums of the transports. Callers must not modify them.
var Formats = []string{FormatDeb, FormatRPM}

// MaxNameLength is the longest repository name, for the descriptions of the transports that name it.
const MaxNameLength = 64

// MaxMaxVersions is the highest limit of versions that a distribution can have, for the descriptions of the
// transports that name it: the largest value of its column.
const MaxMaxVersions = math.MaxInt32

// namePattern is the pattern of a username, so that a name fits into URLs and the files of clients.
var namePattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

// The rules of the repository fields that callers set, for the inputs of every transport that sets them: the
// request bodies of the HTTP API and the arguments of the MCP tools. Callers must not modify them.
var (
	// NameRules are the rules of a repository name: 1 to MaxNameLength lowercase letters and digits,
	// optionally separated by single '.', '_' or '-'.
	NameRules = []validation.Rule{
		validation.Required,
		validation.Length(1, MaxNameLength),
		validation.Match(namePattern).
			Error("must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'"),
	}
	// FormatRules are the rules of a repository format: one of Formats.
	FormatRules = []validation.Rule{
		validation.Required,
		validation.In(FormatDeb, FormatRPM).Error("must be one of deb and rpm"),
	}
	// DistributionNameRules are the rules of a distribution name, which are those of a repository name.
	DistributionNameRules = NameRules
	// MaxVersionsRules are the rules of a distribution's limit of versions: 0, which means unlimited, to
	// MaxMaxVersions.
	MaxVersionsRules = []validation.Rule{
		validation.Min(0),
		validation.Max(MaxMaxVersions),
	}
	// DescriptionRules are the rules of a repository description: any text, which may span lines and be
	// empty, without control characters other than tabs and line breaks. The web UI renders it as Markdown, which
	// nothing here checks.
	DescriptionRules = []validation.Rule{
		rules.NoControlCharactersExceptWhitespace,
	}
)

// Repository is a named container for the packages of one format, as an actor sees it: every field but the ID
// is hidden unless the actor may read it. The authz tag of a field names its action, such as
// repository:read:name.
type Repository struct {
	ID uuid.UUID
	// Name and Format are fixed at creation.
	Name   authz.Field[string] `authz:"name"`
	Format authz.Field[string] `authz:"format"`
	// Description is stored exactly as sent, and empty when not set.
	Description authz.Field[string] `authz:"description"`
	// SigningKeyID is the ID of the signing key that signs the repository, nil for an unsigned one. Clients need
	// the key's refreshed public key after it changes.
	SigningKeyID authz.Field[*uuid.UUID] `authz:"signingKeyId"`
	// CreatedBy and UpdatedBy are the identities, or audit.SystemActor, that made the changes.
	CreatedBy authz.Field[uuid.UUID] `authz:"createdBy"`
	UpdatedBy authz.Field[uuid.UUID] `authz:"updatedBy"`
	CreatedAt authz.Field[time.Time] `authz:"createdAt"`
	UpdatedAt authz.Field[time.Time] `authz:"updatedAt"`
	// AllowedActions are the actions that the actor may do to the repository.
	AllowedActions authz.AllowedActions
}

// RepositoryInput holds the repository fields set by callers when creating a repository. The authz tag of a
// field names its action, such as repository:create:name.
type RepositoryInput struct {
	Name   string `authz:"name"`
	Format string `authz:"format"`
	// Description is nil for a repository without one, which is stored with the empty description.
	Description *string `authz:"description"`
	// SigningKeyID is nil for an unsigned repository, and the ID of the signing key to link otherwise.
	SigningKeyID *uuid.UUID `authz:"signingKeyId"`
}

// RepositoryReplacement holds the repository fields set by callers when replacing a repository: the name and
// the format are fixed at creation. The authz tag of a field names its action, such as
// repository:update:description.
type RepositoryReplacement struct {
	Description string `authz:"description"`
	// SigningKeyID is nil to unlink the signing key, and the ID of the signing key to link otherwise.
	SigningKeyID *uuid.UUID `authz:"signingKeyId"`
}

// RepositoryPatch holds the repository fields that a caller changes when patching a repository. A nil field
// stays as it is. Its members are tagged like those of RepositoryReplacement.
type RepositoryPatch struct {
	Description *string `authz:"description"`
	// SigningKeyID points to nil to unlink the signing key, and to the ID of the signing key to link otherwise.
	SigningKeyID **uuid.UUID `authz:"signingKeyId"`
}

// ListFilter narrows the repositories that List returns. Its zero value lists every repository that the actor
// may read.
type ListFilter struct {
	// Name, if set, keeps only the repository with exactly this name, if the actor may read its name.
	Name *string
}

// Distribution is a named part of a repository with a metadata index of its own: an APT suite under
// dists/<name>/, or an RPM directory with its own repodata/. Its name is unique within its repository and fixed
// at creation.
type Distribution struct {
	Name string
	// MaxVersions is how many versions of each package the distribution holds at most, 0 for unlimited.
	MaxVersions int
	// CreatedBy and UpdatedBy are the identities, or audit.SystemActor, that made the changes.
	CreatedBy uuid.UUID
	UpdatedBy uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// DistributionInput holds the distribution fields set by callers when creating a distribution.
type DistributionInput struct {
	Name string
	// MaxVersions is 0 for a distribution without a limit.
	MaxVersions int
}

// DistributionPatch holds the distribution fields that a caller changes when patching a distribution. A nil field
// stays as it is.
type DistributionPatch struct {
	MaxVersions *int
}

// Pullable is a repository as the features that serve package clients need it, for an actor that may pull at least
// one of its distributions.
type Pullable struct {
	ID     uuid.UUID
	Format string
	// SigningKeyID is the ID of the signing key that signs the repository, nil for an unsigned one.
	SigningKeyID *uuid.UUID
	// UpdatedAt is when the repository last changed, such as the signing key that it links.
	UpdatedAt time.Time
	// Distributions are the names of the distributions that the actor may pull, in order, at least one.
	Distributions []string
}
