package tools

import (
	"context"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/package/service"
)

// Tools offers the package tools.
type Tools struct {
	service service.PackageService
}

var _ mcpserver.Toolset = (*Tools)(nil)

// New returns the package tools, which manage packages through svc.
func New(svc service.PackageService) *Tools {
	return &Tools{service: svc}
}

// Parts of the tools' descriptions that several tools share.
const (
	// packageTerm says what a package is, and that its file is for the HTTP API only.
	packageTerm = "A package is one binary package file, a .deb or an .rpm, in the pool of a repository of the " +
		"same format, identified within the repository by its name, version and architecture. Packages never " +
		"change: a new version is a new package. Packages are uploaded and downloaded over the HTTP API only, " +
		"since they're binary: POST /api/v1/repositories/{repositoryId}/packages with the file as the body. "
	// distributionTerm says what a distribution and a publication are.
	distributionTerm = "A distribution is a named part of a repository, such as stable or testing, that clients " +
		"install from; publishing a package into it makes the package part of it, and a distribution can hold " +
		"several versions of a package. Unpublishing or deleting a distribution keeps the package in the pool. " +
		"Every change to what a distribution holds rebuilds its index, signed with the repository's signing key, " +
		"before it answers, so that clients see it right away. "
	// limitTerm says what publishing into a distribution with a limit of versions does, and versionTooOld what
	// version_too_old means.
	limitTerm = "A distribution whose maxVersions is not 0, as repository_list_distributions shows, keeps only that " +
		"many versions of each package, the highest ones, counted per name and architecture: publishing a package " +
		"that it does not hold yet takes the older versions past the limit out of it, and deletes those for good, " +
		"with their files, that no other distribution holds. The output does not mention them. "
	versionTooOld = "version_too_old if the distribution would not keep a package to publish, since it holds enough " +
		"higher versions"
	// keyExpired says what signing_key_expired means.
	keyExpired = "signing_key_expired, naming the key, if the repository's signing key has expired, so that the " +
		"index can't be signed"
	// masking says what the output holds.
	masking = "Fields that the policies do not allow you to read are absent from the output. allowedActions " +
		"lists what the policies allow you to do to the package, such as package:download, so that you can skip " +
		"what would be denied. "
	// notFound says what the not-found errors mean.
	notFound = "Fails with repository_not_found if the repository does not exist, and with package_not_found if " +
		"it has no package with the ID; either also if the policies do not allow you to read it, which looks the " +
		"same. "
)

// Register adds the package tools to reg.
func (t *Tools) Register(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "package_list",
		Description: "Lists the packages of a repository that the policies allow you to read, one page at a time, " +
			"by name, then by version newest first, as the repository's format compares versions (so 1.10 comes " +
			"before 1.9), then by architecture. " + packageTerm + "With name or architecture, it lists only the " +
			"packages with exactly that value, among those whose name or architecture the policies allow you to " +
			"read, so that you can find the versions of a package. With distribution, it lists only the packages " +
			"published in it, among those whose distributions the policies allow you to read. " +
			mcpserver.PagingDescription +
			"Packages that you may not read are left out, as if they did not exist. " + masking +
			"Fails with repository_not_found if the repository does not exist, or if the policies do not allow " +
			"you to read it, which looks the same.",
		Kind: mcpserver.Read,
	}, t.list)
	reg.Add(mcpserver.Tool{
		Name:        "package_get",
		Description: "Returns the package with the given ID of a repository. " + packageTerm + masking + notFound,
		Kind:        mcpserver.Read,
	}, t.get)
	reg.Add(mcpserver.Tool{
		Name: "package_list_dependencies",
		Description: "Lists the dependencies that a package states, grouped by kind: the packages and capabilities " +
			"that it needs, recommends or suggests, those that it conflicts with or replaces, and those that it " +
			"provides. Use it to find out what installing a package pulls in, or why it can't be installed. " +
			packageTerm + "The dependencies are the package's own words: they aren't checked against the packages " +
			"of the repository, which package_list finds by name. The output holds all of them at once. " + notFound +
			"Fails with forbidden if the policies allow you to read the package, but not its dependencies.",
		Kind: mcpserver.Read,
	}, t.listDependencies)
	reg.Add(mcpserver.Tool{
		Name: "package_overview",
		Description: "Sums up the packages of all repositories in one call: the number of packages, their size and " +
			"how many are in no distribution, per repository, the uploads per day, and the newest packages. Use " +
			"it to answer questions such as which repository takes up the most space, instead of paging through " +
			"package_list. Every stored file counts as one package: a name in 3 versions for 2 architectures " +
			"counts 6 times. uploads counts the packages that still exist by the day of their upload, so it isn't " +
			"the growth of the repositories: deleted packages are missing. Repositories are given by their IDs; " +
			"repository_list gives their names. Only the repositories and packages that the policies allow you to " +
			"read count, and a number counts only the packages whose field behind it you may read. Fields that " +
			"the policies do not allow you to read are absent from the output, so an absent size or unpublished " +
			"is unknown, not 0.",
		Kind: mcpserver.Read,
	}, t.overview)
	reg.Add(mcpserver.Tool{
		Name: "package_delete",
		Description: "Deletes a package from the pool of a repository, with its file. It needn't be unpublished " +
			"first: the distributions that hold it are rebuilt without it. This can't be undone, and clients that " +
			"installed it can no longer fetch it. " + packageTerm + "The output is empty. " + notFound +
			"Fails with forbidden if the policies allow you to read the package, but not to delete it, and with " +
			keyExpired + "; nothing is deleted then.",
		Kind: mcpserver.Delete,
	}, t.delete)
	t.registerPublications(reg)
}

// registerPublications adds the tools that change the distributions that packages are published in to reg.
func (t *Tools) registerPublications(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "package_publish",
		Description: "Publishes a package into a distribution of its repository, such as to promote it from " +
			"testing to stable without uploading it again. Other versions of the package in the distribution " +
			"stay, unless it has a limit of versions. " + packageTerm + distributionTerm + limitTerm +
			"Publishing it again changes nothing and succeeds. The output is empty. " + notFound +
			"Fails with distribution_not_found if the repository has no distribution with the name, or if the " +
			"policies do not allow you to read its distributions, with " +
			"forbidden if the policies do not allow you to publish the package into it, with " + versionTooOld +
			", and with " + keyExpired + "; nothing is changed then.",
		// Not Additive: a distribution's limit of versions may delete other packages.
		Kind:       mcpserver.Write,
		Idempotent: true,
	}, t.publish)
	reg.Add(mcpserver.Tool{
		Name: "package_unpublish",
		Description: "Takes a package out of a distribution of its repository, so that clients of the " +
			"distribution can no longer install it from there. " + packageTerm + distributionTerm +
			"The output is empty. " + notFound + "Fails with distribution_not_found like package_publish, with " +
			"package_not_published if the distribution does not hold the package, with forbidden if the " +
			"policies do not allow you to take the package out of it, and with " + keyExpired + "; nothing is " +
			"changed then.",
		Kind: mcpserver.Delete,
	}, t.unpublish)
	reg.Add(mcpserver.Tool{
		Name: "package_update_publications",
		Description: "Publishes packages into a distribution of their repository and takes others out of it in " +
			"one step, which rebuilds the distribution's index once, so that clients never see a state in " +
			"between, such as when replacing old versions of packages with new ones. Prefer it to several calls " +
			"of package_publish and package_unpublish for the same distribution. " + packageTerm +
			distributionTerm + limitTerm + "The limit applies to what the distribution would hold after the whole " +
			"call. Every package is checked first, as package_publish and package_unpublish check " +
			"it, and if any check fails, nothing is changed. A package that the distribution holds already " +
			"stays, and changes nothing. The output is empty. Fails with repository_not_found if the repository " +
			"does not exist, and with package_not_found if it has no package with one of the IDs; either also if " +
			"the policies do not allow you to read it, which looks the same. Fails with distribution_not_found " +
			"like package_publish, with forbidden if the policies do not allow you to publish one of the " +
			"packages into the distribution or take one out of it, with package_not_published if the " +
			"distribution does not hold a package to take out of it, with " + versionTooOld + ", and with " +
			keyExpired + ".",
		Kind: mcpserver.Write,
	}, t.updatePublications)
}

func (t *Tools) list(
	ctx context.Context, actor uuid.UUID, in ListInput,
) (mcpserver.ListOutput[PackageOutput], error) {
	page := in.Pagination()
	packages, err := t.service.List(ctx, actor, in.RepositoryID, in.toFilter(), page.Offset, page.Limit)
	if err != nil {
		return mcpserver.ListOutput[PackageOutput]{}, translateError(err)
	}

	return mcpserver.NewListOutput(packages, page.Offset, toPackageOutput), nil
}

func (t *Tools) get(ctx context.Context, actor uuid.UUID, in GetInput) (PackageOutput, error) {
	pkg, err := t.service.Get(ctx, actor, in.RepositoryID, in.ID)
	if err != nil {
		return PackageOutput{}, translateError(err)
	}

	return toPackageOutput(pkg), nil
}

func (t *Tools) listDependencies(
	ctx context.Context, actor uuid.UUID, in GetInput,
) (PackageDependenciesOutput, error) {
	groups, err := t.service.Dependencies(ctx, actor, in.RepositoryID, in.ID)
	if err != nil {
		return PackageDependenciesOutput{}, translateError(err)
	}

	return toPackageDependenciesOutput(groups), nil
}

func (t *Tools) overview(ctx context.Context, actor uuid.UUID, _ OverviewInput) (PackageOverviewOutput, error) {
	overview, err := t.service.Overview(ctx, actor)
	if err != nil {
		return PackageOverviewOutput{}, translateError(err)
	}

	return toPackageOverviewOutput(overview), nil
}

func (t *Tools) delete(ctx context.Context, actor uuid.UUID, in GetInput) (mcpserver.DoneOutput, error) {
	if err := t.service.Delete(ctx, actor, in.RepositoryID, in.ID); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}

func (t *Tools) publish(ctx context.Context, actor uuid.UUID, in PublicationInput) (mcpserver.DoneOutput, error) {
	if err := t.service.Publish(ctx, actor, in.RepositoryID, in.ID, in.Distribution); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}

func (t *Tools) unpublish(ctx context.Context, actor uuid.UUID, in PublicationInput) (mcpserver.DoneOutput, error) {
	if err := t.service.Unpublish(ctx, actor, in.RepositoryID, in.ID, in.Distribution); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}

func (t *Tools) updatePublications(
	ctx context.Context, actor uuid.UUID, in UpdatePublicationsInput,
) (mcpserver.DoneOutput, error) {
	if err := t.service.UpdatePublications(ctx, actor, in.RepositoryID, in.toChange()); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}
