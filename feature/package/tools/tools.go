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

// New returns the package tools, which inspect packages through svc.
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
		Name:        "package_get",
		Description: "Returns the package with the given ID of a repository. " + packageTerm + masking + notFound,
		Kind:        mcpserver.Read,
	}, t.get)
}

func (t *Tools) get(ctx context.Context, actor uuid.UUID, in GetInput) (PackageOutput, error) {
	pkg, err := t.service.Get(ctx, actor, in.RepositoryID, in.ID)
	if err != nil {
		return PackageOutput{}, translateError(err)
	}

	return toPackageOutput(pkg), nil
}
