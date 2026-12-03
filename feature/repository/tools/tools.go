package tools

import (
	"context"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/repository/service"
)

// Tools offers the repository tools.
type Tools struct {
	service service.RepositoryService
}

var _ mcpserver.Toolset = (*Tools)(nil)

// New returns the repository tools, which manage repositories through svc.
func New(svc service.RepositoryService) *Tools {
	return &Tools{service: svc}
}

// Parts of the tools' descriptions that several tools share.
const (
	// repositoryTerm says what a repository is.
	repositoryTerm = "A repository is a named container for the packages of one format that pkgsilo hosts: deb " +
		"for APT, rpm for dnf, yum, zypper and microdnf. Its name, which clients use to find it, and its " +
		"format are fixed at creation; only its description can be changed. "
	// masking says what the output holds.
	masking = "Fields that the policies do not allow you to read are absent from the output. allowedActions " +
		"lists what the policies allow you to do to the repository, such as repository:update:description or " +
		"repository:delete, so that you can skip what would be denied. "
	// notFound says what repository_not_found means.
	notFound = "Fails with repository_not_found if the repository does not exist, or if the policies do not " +
		"allow you to read it: the two cases look the same. "
)

// Register adds the repository tools to reg.
func (t *Tools) Register(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "repository_list",
		Description: "Lists the repositories that the policies allow you to read, oldest first, one page at a " +
			"time. " + repositoryTerm + "With name, it lists only the repository with exactly that name, if the " +
			"policies allow you to read its name, so that you can find a repository by its name. " +
			mcpserver.PagingDescription + "Repositories that you may not read are left out, as if they did not " +
			"exist. " + masking,
		Kind: mcpserver.Read,
	}, t.list)
	reg.Add(mcpserver.Tool{
		Name:        "repository_get",
		Description: "Returns the repository with the given ID. " + repositoryTerm + masking + notFound,
		Kind:        mcpserver.Read,
	}, t.get)
	reg.Add(mcpserver.Tool{
		Name: "repository_create",
		Description: "Creates an empty repository and returns it. " + repositoryTerm +
			"The output holds only its id if the policies do not allow you to read it. " + masking +
			"Fails with repository_name_taken if another repository has the name, even one that you may not " +
			"read. " + mcpserver.WriteErrorsDescription,
		Kind:     mcpserver.Write,
		Additive: true,
	}, t.create)
	reg.Add(mcpserver.Tool{
		Name: "repository_update",
		Description: "Changes the description of a repository and returns it. " + repositoryTerm +
			"Leave description out to change nothing. " + masking + notFound + mcpserver.WriteErrorsDescription,
		Kind:       mcpserver.Write,
		Idempotent: true,
	}, t.update)
}

func (t *Tools) list(
	ctx context.Context, actor uuid.UUID, in ListInput,
) (mcpserver.ListOutput[RepositoryOutput], error) {
	page := in.Pagination()
	repositories, err := t.service.List(ctx, actor, in.toFilter(), page.Offset, page.Limit)
	if err != nil {
		return mcpserver.ListOutput[RepositoryOutput]{}, translateError(err)
	}

	return mcpserver.NewListOutput(repositories, page.Offset, toRepositoryOutput), nil
}

func (t *Tools) get(ctx context.Context, actor uuid.UUID, in GetInput) (RepositoryOutput, error) {
	repository, err := t.service.Get(ctx, actor, in.ID)
	if err != nil {
		return RepositoryOutput{}, translateError(err)
	}

	return toRepositoryOutput(repository), nil
}

func (t *Tools) create(ctx context.Context, actor uuid.UUID, in CreateInput) (RepositoryOutput, error) {
	repository, err := t.service.Create(ctx, actor, in.toInput())
	if err != nil {
		return RepositoryOutput{}, translateError(err)
	}

	return toRepositoryOutput(repository), nil
}

func (t *Tools) update(ctx context.Context, actor uuid.UUID, in UpdateInput) (RepositoryOutput, error) {
	repository, err := t.service.Patch(ctx, actor, in.ID, in.toPatch())
	if err != nil {
		return RepositoryOutput{}, translateError(err)
	}

	return toRepositoryOutput(repository), nil
}
