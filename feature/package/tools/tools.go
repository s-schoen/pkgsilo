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
			"read, so that you can find the versions of a package. " + mcpserver.PagingDescription +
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
		Name: "package_delete",
		Description: "Deletes a package from the pool of a repository, with its file. It needn't be unpublished " +
			"first. This can't be undone, and clients that installed it can no longer fetch it. " + packageTerm +
			"The output is empty. " + notFound + "Fails with forbidden if the policies allow you to read the " +
			"package, but not to delete it; nothing is deleted then.",
		Kind: mcpserver.Delete,
	}, t.delete)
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

func (t *Tools) delete(ctx context.Context, actor uuid.UUID, in GetInput) (mcpserver.DoneOutput, error) {
	if err := t.service.Delete(ctx, actor, in.RepositoryID, in.ID); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}
