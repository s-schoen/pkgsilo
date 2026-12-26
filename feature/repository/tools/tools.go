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

// New returns the repository tools, which manage repositories and their distributions through svc.
func New(svc service.RepositoryService) *Tools {
	return &Tools{service: svc}
}

// Parts of the tools' descriptions that several tools share.
const (
	// repositoryTerm says what a repository is.
	repositoryTerm = "A repository is a named container for the packages of one format that pkgsilo hosts: deb " +
		"for APT, rpm for dnf, yum, zypper and microdnf. Its name, which clients use to find it, and its " +
		"format are fixed at creation; its description and the signing key that signs it can be changed. "
	// distributionTerm says what a distribution is.
	distributionTerm = "A distribution is a named part of a repository with a metadata index of its own: an APT " +
		"suite such as bookworm or stable under dists/<name>/, or an RPM directory with its own repodata/. A " +
		"client configures a repository together with one of its distributions. Its name is unique within its " +
		"repository and fixed at creation. "
	// limitTerm says what the limit of versions of a distribution leads to.
	limitTerm = "maxVersions limits how many versions of each package the distribution holds, counted per name " +
		"and architecture; 0 means unlimited. Whenever a package is newly published into the distribution, only " +
		"the highest versions of that package stay: the older ones past the limit are unpublished, and deleted " +
		"for good, with their files, if no other distribution holds them. Setting or changing the limit removes " +
		"nothing by itself. "
	// masking says what the output holds.
	masking = "Fields that the policies do not allow you to read are absent from the output. allowedActions " +
		"lists what the policies allow you to do to the repository, such as repository:update:description or " +
		"repository:delete, so that you can skip what would be denied. "
	// signingKeyErrors says what the errors of linking a signing key mean.
	signingKeyErrors = "Fails with signing_key_not_found if the signing key that signingKeyId names does not " +
		"exist or the policies do not allow you to read it, with forbidden if they allow you to read it but not " +
		"to use it (signingkey:use), and with signing_key_expired if it has expired; nothing is written then. " +
		"A change of the key re-signs the index of every distribution with the new key, or leaves it unsigned. "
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
			"read. " + signingKeyErrors + mcpserver.WriteErrorsDescription,
		Kind:     mcpserver.Write,
		Additive: true,
	}, t.create)
	reg.Add(mcpserver.Tool{
		Name: "repository_update",
		Description: "Changes the description of a repository, or the signing key that signs it, and returns it. " +
			repositoryTerm + "Leave a member out to keep it. " + masking + notFound + signingKeyErrors +
			mcpserver.WriteErrorsDescription,
		Kind:       mcpserver.Write,
		Idempotent: true,
	}, t.update)
	t.registerDistributions(reg)
}

// registerDistributions adds the tools that list and change the distributions of a repository to reg.
func (t *Tools) registerDistributions(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "repository_list_distributions",
		Description: "Lists the distributions of a repository, oldest first, one page at a time. " +
			distributionTerm + mcpserver.PagingDescription + notFound +
			"Fails with forbidden if the policies allow you to read the repository, but not its distributions.",
		Kind: mcpserver.Read,
	}, t.listDistributions)
	reg.Add(mcpserver.Tool{
		Name: "repository_create_distribution",
		Description: "Creates an empty distribution in a repository, with an index that lists no packages, signed " +
			"with the repository's signing key, so that clients can read it right away, and returns it. " +
			distributionTerm + limitTerm + notFound + "Fails with distribution_name_taken if the repository already has a " +
			"distribution with the name, with forbidden if the policies allow you to read the repository, but not " +
			"to create distributions in it, or, with a maxVersions other than 0, not to update them " +
			"(repository:updateDistribution), and with signing_key_expired, naming the key, if the repository's " +
			"signing key has expired; nothing is created then.",
		Kind:     mcpserver.Write,
		Additive: true,
	}, t.createDistribution)
	reg.Add(mcpserver.Tool{
		Name: "repository_update_distribution",
		Description: "Changes the limit of versions of a distribution of a repository, and returns the " +
			"distribution. " + distributionTerm + limitTerm + "So lowering the limit gets older versions deleted " +
			"later, when their package is next published, which can't be undone. Leave a member out to keep it. " +
			notFound + "Fails with distribution_not_found if the repository has no distribution with the name, or if " +
			"the policies do not allow you to read its distributions, and with forbidden if they allow you to read " +
			"them, but not to update them (repository:updateDistribution); nothing is changed then.",
		Kind:       mcpserver.Write,
		Idempotent: true,
	}, t.updateDistribution)
	reg.Add(mcpserver.Tool{
		Name: "repository_delete_distribution",
		Description: "Deletes a distribution of a repository, so that clients configured with it no longer find " +
			"it. This can't be undone. " + distributionTerm + "The output is empty. " + notFound +
			"Fails with distribution_not_found if the repository has no distribution with the name, and with " +
			"forbidden if the policies allow you to read the repository, but not to delete its distributions; " +
			"nothing is deleted then.",
		Kind: mcpserver.Delete,
	}, t.deleteDistribution)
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

func (t *Tools) listDistributions(
	ctx context.Context, actor uuid.UUID, in ListDistributionsInput,
) (mcpserver.ListOutput[DistributionOutput], error) {
	page := in.Pagination()
	distributions, err := t.service.ListDistributions(ctx, actor, in.RepositoryID, page.Offset, page.Limit)
	if err != nil {
		return mcpserver.ListOutput[DistributionOutput]{}, translateError(err)
	}

	return mcpserver.NewListOutput(distributions, page.Offset, toDistributionOutput), nil
}

func (t *Tools) createDistribution(
	ctx context.Context, actor uuid.UUID, in DistributionInput,
) (DistributionOutput, error) {
	distribution, err := t.service.CreateDistribution(ctx, actor, in.RepositoryID, in.toInput())
	if err != nil {
		return DistributionOutput{}, translateError(err)
	}

	return toDistributionOutput(distribution), nil
}

func (t *Tools) updateDistribution(
	ctx context.Context, actor uuid.UUID, in UpdateDistributionInput,
) (DistributionOutput, error) {
	distribution, err := t.service.PatchDistribution(ctx, actor, in.RepositoryID, in.Name, in.toPatch())
	if err != nil {
		return DistributionOutput{}, translateError(err)
	}

	return toDistributionOutput(distribution), nil
}

func (t *Tools) deleteDistribution(
	ctx context.Context, actor uuid.UUID, in DeleteDistributionInput,
) (mcpserver.DoneOutput, error) {
	if err := t.service.DeleteDistribution(ctx, actor, in.RepositoryID, in.Name); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}
