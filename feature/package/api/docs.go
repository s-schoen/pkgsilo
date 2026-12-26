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
	distribution := openapi.PathString(distributionNameParam, "The name of the distribution.")

	return openapi.Section{
		Name: "Packages",
		Description: "A package is one binary package file, a .deb or an .rpm, in the pool of a repository of the " +
			"same format. It's identified within its repository by its name, version and architecture, read from " +
			"the file, and never changes: a new version is a new package. Fields that the policies don't allow the " +
			"caller to read are absent from a response. Packages can't be uploaded or downloaded over MCP. A " +
			"package is published into any number of the repository's distributions, and stays in the pool when " +
			"it's taken out of them or they're deleted. A distribution can hold several versions of a package. Every " +
			"change to what a distribution holds rebuilds its index, signed with the repository's signing key, " +
			"before it answers, so that clients see it right away. If that key has expired, the change answers 422 " +
			"signing-key-expired, naming the key, and nothing changes: extend the key, or unlink it from the " +
			"repository. A distribution whose maxVersions isn't 0 keeps only that many versions of each package, the " +
			"highest ones as the repository's format compares them, counted per name and architecture: whenever a " +
			"package is newly published into it, the older versions past the limit are taken out of it, and deleted " +
			"for good, with their files, if no other distribution holds them. The caller needs no permission for " +
			"that, and the response doesn't mention it. A package that the distribution wouldn't keep answers 409 " +
			"version-too-old, whose members name, version, distribution and maxVersions name the package, the " +
			"distribution and its limit, and nothing changes. A name or version that the policies don't allow the " +
			"caller to read is absent from it.",
		Operations: []openapi.Operation{
			{
				Method: http.MethodGet, Pattern: "/", ID: "listPackages", Summary: "List packages",
				Description: "Lists the packages of a repository that the caller may read, by name, then by version " +
					"newest first, as the repository's format compares versions (so 1.10 comes before 1.9), then by " +
					"architecture. The others are left out, as if they didn't exist. With name, architecture or " +
					"distribution, it lists only the packages with exactly that value, or published in that " +
					"distribution, among those whose name, architecture or distributions the caller may read.",
				Parameters: []openapi.Parameter{
					repositoryID,
					openapi.QueryString(nameParam, "The exact name of the packages to list, such as hello."),
					openapi.QueryString(architectureParam,
						"The exact architecture of the packages to list, such as amd64 or noarch."),
					openapi.QueryString(distributionParam,
						"The name of the distribution whose packages to list, such as stable."),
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
					"architecture answer 409, since a package is never overwritten. Each distribution given is one " +
					"that the package is published into, the existing one's too; if any is missing, or the caller " +
					"may not publish into it, nothing is stored. A distribution with a limit of versions removes the " +
					"older ones past it; if any of the distributions wouldn't keep the package itself, nothing is " +
					"stored either, and the upload answers 409 version-too-old. The whole body is received before the " +
					"policies decide on the package parsed from it. The body may take any time to arrive, but one that stops " +
					"arriving for 15 seconds, or breaks off, is answered with 400.",
				Parameters: []openapi.Parameter{
					repositoryID,
					openapi.QueryStrings(distributionParam,
						"The name of a distribution of the repository to publish the package into, once for each, "+
							"such as ?distribution=stable&distribution=testing."),
				},
				Body: openapi.RawBody("The package file.", uploadMediaTypes...),
				Responses: []openapi.Response{
					openapi.Created[PackageResponse]("The new package."),
					openapi.Resource[PackageResponse]("The package, which the repository has with the same bytes."),
				},
				Problems: []envelope.ProblemType{
					envelope.BadRequestProblem, envelope.ForbiddenProblem, repositoryNotFoundType,
					distributionNotFoundType, packageExistsType, versionTooOldType, packageTooLargeType,
					invalidPackageType, signingKeyExpiredType,
				},
			},
			{
				Method: http.MethodPost, Pattern: "/publications", ID: "updatePublications",
				Summary: "Publish and unpublish packages",
				Description: "Publishes packages into a distribution of the repository and takes others out of it in " +
					"one step, which rebuilds the distribution's index once, so that clients never see a state " +
					"in between, such as when replacing old versions with new ones. Every package is checked " +
					"first, as publishPackage and unpublishPackage check it: if any is missing, may not be read, " +
					"published or unpublished, or isn't published in the distribution to take it out of, the " +
					"request answers as those routes do, and nothing changes. A package that the distribution " +
					"holds already stays, and changes nothing. If the distribution has a limit of versions, the older " +
					"versions past it of the packages that it didn't hold yet are removed. The limit applies to what " +
					"the distribution would hold after the whole request: if it wouldn't keep one of the packages to " +
					"publish, the request answers 409 version-too-old, and nothing changes. A distribution that the " +
					"caller may not read is answered like a missing one.",
				Parameters: []openapi.Parameter{repositoryID},
				Body:       openapi.JSONBody[UpdatePublicationsRequest]("The distribution and the packages to change."),
				Responses: []openapi.Response{
					openapi.NoContent("The distribution holds the packages to publish, and none to unpublish."),
				},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType, distributionNotFoundType,
					packageNotPublishedType, versionTooOldType, signingKeyExpiredType,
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
				Method: http.MethodGet, Pattern: "/{packageID}/dependencies", ID: "getPackageDependencies",
				Summary: "Get the dependencies of a package",
				Description: "Returns the dependencies that a package states, such as the packages that it needs and " +
					"those it conflicts with, read from its file. They aren't checked against the packages of the " +
					"repository. They need the action package:readDependencies, since they can reveal fields of the " +
					"package that the caller may not read: an rpm provides its own name and version.",
				Parameters: []openapi.Parameter{repositoryID, packageID},
				Responses: []openapi.Response{
					openapi.Resource[PackageDependenciesResponse]("The dependencies of the package."),
				},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType,
				},
			},
			{
				Method: http.MethodDelete, Pattern: "/{packageID}", ID: "deletePackage", Summary: "Delete a package",
				Description: "Deletes a package from the pool of a repository, with its file. It needn't be " +
					"unpublished first: the distributions that hold it are rebuilt without it. This can't be undone.",
				Parameters: []openapi.Parameter{repositoryID, packageID},
				Responses:  []openapi.Response{openapi.NoContent("The package is deleted.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType, signingKeyExpiredType,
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
			{
				Method: http.MethodPut, Pattern: "/{packageID}/distributions/{name}", ID: "publishPackage",
				Summary: "Publish a package",
				Description: "Publishes a package into a distribution of its repository. Publishing it again " +
					"changes nothing. Other versions of the package in the distribution stay, unless it has a limit " +
					"of versions: then the older ones past the limit are removed, and a package that it wouldn't " +
					"keep answers 409 version-too-old. A distribution that the caller may not read is answered like " +
					"a missing one. The request has no body.",
				Parameters: []openapi.Parameter{repositoryID, packageID, distribution},
				Responses:  []openapi.Response{openapi.NoContent("The distribution holds the package.")},
				Problems: []envelope.ProblemType{
					envelope.BadRequestProblem, envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType,
					distributionNotFoundType, versionTooOldType, signingKeyExpiredType,
				},
			},
			{
				Method: http.MethodDelete, Pattern: "/{packageID}/distributions/{name}", ID: "unpublishPackage",
				Summary: "Unpublish a package",
				Description: "Takes a package out of a distribution of its repository. It stays in the pool, and " +
					"in its other distributions. A distribution that the caller may not read is answered like a " +
					"missing one.",
				Parameters: []openapi.Parameter{repositoryID, packageID, distribution},
				Responses:  []openapi.Response{openapi.NoContent("The package is taken out of the distribution.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, packageNotFoundType, distributionNotFoundType,
					packageNotPublishedType, signingKeyExpiredType,
				},
			},
		},
	}
}

// OverviewDocs describes the endpoint of OverviewRoutes in the OpenAPI document.
func OverviewDocs() openapi.Section {
	return openapi.Section{
		Name: "Package overview",
		Description: "The packages of all repositories in numbers. They count only what the caller may read, so they " +
			"match the lists of repositories and packages. Every stored file counts as one package: a name in 3 " +
			"versions for 2 architectures counts 6 times.",
		Operations: []openapi.Operation{
			{
				Method: http.MethodGet, Pattern: "/overview", ID: "getPackageOverview",
				Summary: "Get the package overview",
				Description: "Returns the number and size of the packages of each repository, the uploads per day and " +
					"the newest packages, out of the repositories and packages that the caller may read. A number " +
					"counts only the packages whose field behind it the caller may read, and is absent if a " +
					"repository has readable packages, but the caller may read that field of none of them.",
				Responses: []openapi.Response{openapi.Resource[PackageOverviewResponse]("The package overview.")},
			},
		},
	}
}
