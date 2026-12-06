package api

import (
	"net/http"

	"pkgsilo/core/envelope"
	"pkgsilo/core/openapi"
)

// Docs describes the package endpoints of Routes in the OpenAPI document, for Routes mounted under the path of a
// repository with the parameter repositoryID.
func Docs() openapi.Section {
	repositoryID := openapi.PathID(repositoryIDParam, "The ID of the repository.")
	packageID := openapi.PathID(packageIDParam, "The ID of the package.")

	return openapi.Section{
		Name: "Packages",
		Description: "A package is one binary package file, a .deb or an .rpm, in the pool of a repository of the " +
			"same format. It's identified within its repository by its name, version and architecture, read from " +
			"the file, and never changes: a new version is a new package. Fields that the policies don't allow the " +
			"caller to read are absent from a response. Packages can't be uploaded or downloaded over MCP.",
		Operations: []openapi.Operation{
			{
				Method: http.MethodGet, Pattern: "/", ID: "listPackages", Summary: "List packages",
				Description: "Lists the packages of a repository that the caller may read, by name, then by version " +
					"newest first, as the repository's format compares versions (so 1.10 comes before 1.9), then by " +
					"architecture. The others are left out, as if they didn't exist. With name or architecture, it " +
					"lists only the packages with exactly that value, among those whose name or architecture the " +
					"caller may read.",
				Parameters: []openapi.Parameter{
					repositoryID,
					openapi.QueryString(nameParam, "The exact name of the packages to list, such as hello."),
					openapi.QueryString(architectureParam,
						"The exact architecture of the packages to list, such as amd64 or noarch."),
				},
				Responses: []openapi.Response{openapi.Collection[PackageResponse]("A page of packages.")},
				Problems:  []envelope.ProblemType{repositoryNotFoundType},
			},
			{
				Method: http.MethodPost, Pattern: "/", ID: "uploadPackage", Summary: "Upload a package",
				Description: "Uploads a package file into the pool of a repository, as the raw request body, such " +
					"as with `curl -H 'Content-Type: application/octet-stream' --data-binary @hello_1.0-1_amd64.deb`. " +
					"The file is parsed as the repository's format. Uploading the same bytes again answers 200 with " +
					"the existing package, so that a retry succeeds; other bytes with the same name, version and " +
					"architecture answer 409, since a package is never overwritten. The whole body is received " +
					"before the policies decide on the package parsed from it.",
				Parameters: []openapi.Parameter{repositoryID},
				Body:       openapi.RawBody("The package file.", uploadMediaTypes...),
				Responses: []openapi.Response{
					openapi.Created[PackageResponse]("The new package."),
					openapi.Resource[PackageResponse]("The package, which the repository has with the same bytes."),
				},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageExistsType, packageTooLargeType,
					invalidPackageType,
				},
			},
			{
				Method: http.MethodGet, Pattern: "/{packageID}", ID: "getPackage", Summary: "Get a package",
				Description: "Returns a package of a repository. One that the caller may not read is answered like a " +
					"missing one.",
				Parameters: []openapi.Parameter{repositoryID, packageID},
				Responses:  []openapi.Response{openapi.Resource[PackageResponse]("The package.")},
				Problems:   []envelope.ProblemType{repositoryNotFoundType, packageNotFoundType},
			},
			{
				Method: http.MethodDelete, Pattern: "/{packageID}", ID: "deletePackage", Summary: "Delete a package",
				Description: "Deletes a package from the pool of a repository, with its file. It needn't be " +
					"unpublished first. This can't be undone.",
				Parameters: []openapi.Parameter{repositoryID, packageID},
				Responses:  []openapi.Response{openapi.NoContent("The package is deleted.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType,
				},
			},
			{
				Method: http.MethodGet, Pattern: "/{packageID}/file", ID: "downloadPackage",
				Summary:     "Download a package",
				Description: "Returns the file of a package, as an attachment with its filename.",
				Parameters:  []openapi.Parameter{repositoryID, packageID},
				Responses:   []openapi.Response{openapi.File("The package file.", debMediaType, rpmMediaType)},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType,
				},
			},
		},
	}
}
