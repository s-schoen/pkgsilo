package api

import (
	"net/http"

	"pkgsilo/core/envelope"
	"pkgsilo/core/openapi"
)

// Docs describes the index endpoint of ViewHandler.Routes in the OpenAPI document, for Routes mounted at the path
// of a distribution's index, with the parameters repositoryID and name. The files under /repos, which package
// clients read, are not part of the API.
func Docs() openapi.Section {
	return openapi.Section{
		Name: "Indexes",
		Description: "A distribution's index is the set of files that package clients read to learn what it holds: " +
			"apt's Release, InRelease and Packages, or rpm-md's repodata. Every change to what the distribution " +
			"holds, or to the repository's signing key, builds a new version of it, signed with that key, and " +
			"clients read the files under /repos/{repositoryName}/dists/{distribution}/.",
		Operations: []openapi.Operation{
			{
				Method: http.MethodGet, Pattern: "/", ID: "getDistributionIndex", Summary: "Get a distribution's index",
				Description: "Returns the current version of a distribution's index: its number, when it was built, " +
					"the signing key that signed it and its files. It needs repository:readDistributions; a caller " +
					"that may read the repository but not its distributions gets 404 distribution-not-found, as for " +
					"a missing distribution, and so does a distribution whose index hasn't been built yet.",
				Parameters: []openapi.Parameter{
					openapi.PathID(repositoryIDParam, "The ID of the repository."),
					openapi.PathString(distributionNameParam, "The name of the distribution."),
				},
				Responses: []openapi.Response{openapi.Resource[IndexResponse]("The current index version.")},
				Problems:  []envelope.ProblemType{repositoryNotFoundType, distributionNotFoundType},
			},
		},
	}
}
