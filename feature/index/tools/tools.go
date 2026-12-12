// Package tools offers the index tools over MCP: the current index of a distribution.
package tools

import (
	"context"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/index/service"
)

// Tools offers the index tools.
type Tools struct {
	service service.ViewService
}

var _ mcpserver.Toolset = (*Tools)(nil)

// New returns the index tools, which read the indexes through svc.
func New(svc service.ViewService) *Tools {
	return &Tools{service: svc}
}

// Register adds the index tools to reg.
func (t *Tools) Register(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "index_get",
		Description: "Returns the current version of the index of a distribution of a repository: its number, " +
			"when it was built, the signing key that signed it, and its files with their sizes and SHA-256. A " +
			"distribution's index is the set of files that package clients read to learn what it holds: apt's " +
			"Release, InRelease and Packages, or rpm-md's repodata. Every change to what the distribution holds, " +
			"or to the repository's signing key, builds a new version, signed with that key, so use it to check " +
			"that a change reached the clients. Fails with repository_not_found if the repository does not exist, " +
			"or if the policies do not allow you to read it, and with distribution_not_found if it has no " +
			"distribution with the name, if the policies do not allow you to read its distributions " +
			"(repository:readDistributions), or if the distribution's index hasn't been built yet; each case " +
			"looks the same as the missing one.",
		Kind: mcpserver.Read,
	}, t.get)
}

func (t *Tools) get(ctx context.Context, actor uuid.UUID, in GetInput) (IndexOutput, error) {
	index, err := t.service.Get(ctx, actor, in.RepositoryID, in.Distribution)
	if err != nil {
		return IndexOutput{}, translateError(err)
	}

	return toIndexOutput(index), nil
}
