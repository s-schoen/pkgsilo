package api

import (
	"net/http"

	"pkgsilo/core/envelope"
	"pkgsilo/core/openapi"
	"pkgsilo/core/request"
)

// linkingDescription describes the checks of linking a repository to a signing key, for the operations that do.
const linkingDescription = " Linking a signing key other than the current one needs signingkey:use on the key " +
	"(403 without it), and the key must be readable (404 signing-key-not-found otherwise) and not expired (422 " +
	"signing-key-expired). Keeping the current key or unlinking needs only the field action. Clients need the " +
	"new key's public key before the repository is signed with it. A change of the key re-signs the index of " +
	"every distribution with the new key, or leaves it unsigned, before it answers."

// Docs describes the repository endpoints of Routes in the OpenAPI document.
func Docs() openapi.Section {
	id := openapi.PathID("id", "The ID of the repository.")
	name := openapi.PathString("name", "The name of the distribution.")
	// writeProblems are the problems of a request that changes a repository.
	writeProblems := []envelope.ProblemType{
		envelope.ForbiddenProblem, request.FieldsDeniedType, repositoryNotFoundType, signingKeyNotFoundType,
		signingKeyExpiredType,
	}

	return openapi.Section{
		Name: "Repositories",
		Description: "A repository is a named container for the packages of one format, deb or rpm, that pkgsilo " +
			"hosts. Its name and format are fixed at creation. A distribution is a named part of a repository " +
			"with a metadata index of its own, an APT suite or an RPM directory with its own repodata, which " +
			"clients configure together with the repository. Fields that the policies don't allow the caller to " +
			"read are absent from a response.",
		Operations: []openapi.Operation{
			{
				Method: http.MethodGet, Pattern: "/", ID: "listRepositories", Summary: "List repositories",
				Description: "Lists the repositories that the caller may read, oldest first. The others are left " +
					"out, as if they didn't exist. With name, it lists only the repository with exactly that name, " +
					"if the caller may read its name.",
				Parameters: []openapi.Parameter{
					openapi.QueryString(nameParam, "The exact name of the repository to list."),
				},
				Responses: []openapi.Response{openapi.Collection[RepositoryResponse]("A page of repositories.")},
			},
			{
				Method: http.MethodPost, Pattern: "/", ID: "createRepository", Summary: "Create a repository",
				Description: "Creates an empty repository, signed with the signing key that signingKeyId names, if " +
					"any." + linkingDescription,
				Body:      openapi.JSONBody[CreateRepositoryRequest]("The new repository."),
				Responses: []openapi.Response{openapi.Created[RepositoryResponse]("The new repository.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, request.FieldsDeniedType, repositoryNameTakenType,
					signingKeyNotFoundType, signingKeyExpiredType,
				},
			},
			{
				Method: http.MethodGet, Pattern: "/{id}", ID: "getRepository", Summary: "Get a repository",
				Description: "Returns a repository. One that the caller may not read is answered like a missing one.",
				Parameters:  []openapi.Parameter{id},
				Responses:   []openapi.Response{openapi.Resource[RepositoryResponse]("The repository.")},
				Problems:    []envelope.ProblemType{repositoryNotFoundType},
			},
			{
				Method: http.MethodPut, Pattern: "/{id}", ID: "replaceRepository", Summary: "Replace a repository",
				Description: "Sets every settable field of a repository: its description and its signing key, which " +
					"an absent or null signingKeyId unlinks." + linkingDescription,
				Parameters: []openapi.Parameter{id},
				Body:       openapi.JSONBody[ReplaceRepositoryRequest]("The fields of the repository."),
				Responses:  []openapi.Response{openapi.Resource[RepositoryResponse]("The changed repository.")},
				Problems:   writeProblems,
			},
			{
				Method: http.MethodPatch, Pattern: "/{id}", ID: "patchRepository", Summary: "Change a repository",
				Description: "Changes the fields of a repository that the JSON Merge Patch sets, and keeps the " +
					"others. A null signingKeyId unlinks the signing key." + linkingDescription,
				Parameters: []openapi.Parameter{id},
				Body:       openapi.MergePatchBody[PatchRepositoryRequest]("The fields to change."),
				Responses:  []openapi.Response{openapi.Resource[RepositoryResponse]("The changed repository.")},
				Problems:   writeProblems,
			},
			{
				Method: http.MethodDelete, Pattern: "/{id}", ID: "deleteRepository", Summary: "Delete a repository",
				Description: "Deletes a repository with everything in it. This can't be undone.",
				Parameters:  []openapi.Parameter{id},
				Responses:   []openapi.Response{openapi.NoContent("The repository is deleted.")},
				Problems:    []envelope.ProblemType{envelope.ForbiddenProblem, repositoryNotFoundType},
			},
			{
				Method: http.MethodGet, Pattern: "/{id}/distributions", ID: "listRepositoryDistributions",
				Summary:     "List repository distributions",
				Description: "Lists the distributions of a repository, oldest first.",
				Parameters:  []openapi.Parameter{id},
				Responses:   []openapi.Response{openapi.Collection[DistributionResponse]("A page of distributions.")},
				Problems:    []envelope.ProblemType{envelope.ForbiddenProblem, repositoryNotFoundType},
			},
			{
				Method: http.MethodPost, Pattern: "/{id}/distributions", ID: "createRepositoryDistribution",
				Summary: "Create a repository distribution",
				Description: "Creates an empty distribution in a repository, with an index that lists no packages, " +
					"signed with the repository's signing key, so that clients can read it right away. It needs " +
					"repository:createDistribution on the repository, and repository:updateDistribution too if " +
					"maxVersions isn't 0, since a limit gets packages deleted. If the signing key has expired, it " +
					"answers 422 signing-key-expired, naming the key, and creates nothing.",
				Parameters: []openapi.Parameter{id},
				Body:       openapi.JSONBody[CreateDistributionRequest]("The new distribution."),
				Responses:  []openapi.Response{openapi.Created[DistributionResponse]("The new distribution.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, distributionNameTakenType,
					signingKeyExpiredType,
				},
			},
			{
				Method: http.MethodGet, Pattern: "/{id}/distributions/{name}", ID: "getRepositoryDistribution",
				Summary:     "Get a repository distribution",
				Description: "Returns a distribution of a repository.",
				Parameters:  []openapi.Parameter{id, name},
				Responses:   []openapi.Response{openapi.Resource[DistributionResponse]("The distribution.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, distributionNotFoundType,
				},
			},
			{
				Method: http.MethodPatch, Pattern: "/{id}/distributions/{name}", ID: "patchRepositoryDistribution",
				Summary: "Change a repository distribution",
				Description: "Changes the fields of a distribution that the JSON Merge Patch sets, and keeps the " +
					"others. It needs repository:updateDistribution on the repository. If the caller may not read " +
					"the repository's distributions, it answers like for a missing one. A change of maxVersions " +
					"removes no packages by itself.",
				Parameters: []openapi.Parameter{id, name},
				Body:       openapi.MergePatchBody[PatchDistributionRequest]("The fields to change."),
				Responses:  []openapi.Response{openapi.Resource[DistributionResponse]("The changed distribution.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, distributionNotFoundType,
				},
			},
			{
				Method: http.MethodDelete, Pattern: "/{id}/distributions/{name}", ID: "deleteRepositoryDistribution",
				Summary:     "Delete a repository distribution",
				Description: "Deletes a distribution of a repository, with its index. This can't be undone.",
				Parameters:  []openapi.Parameter{id, name},
				Responses:   []openapi.Response{openapi.NoContent("The distribution is deleted.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, repositoryNotFoundType, distributionNotFoundType,
				},
			},
		},
	}
}
