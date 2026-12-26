// End-to-end tests of the repository endpoints and tools: each test drives the whole app through /api/v1 and
// /mcp, as cmd/main.go serves it, on a fresh database. The doc comment of each test lists its steps in order,
// each with the result it expects; the numbered comments in the test mark where each step starts.
package repository_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	policyapi "pkgsilo/feature/policy/api"
	repositoryapi "pkgsilo/feature/repository/api"
	signingkeyapi "pkgsilo/feature/signingkey/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
)

// The problem types of the repository endpoints, written out independently of the code: clients tell
// problems apart by them, so a changed slug, title or status must fail these tests.
var (
	repositoryNotFound = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	repositoryNameTaken = envelope.DefineProblemType(
		"repository-name-taken", "Repository name taken", http.StatusConflict)
	distributionNameTaken = envelope.DefineProblemType(
		"distribution-name-taken", "Distribution name taken", http.StatusConflict)
	distributionNotFound = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound)
	signingKeyNotFound = envelope.DefineProblemType(
		"signing-key-not-found", "Signing key not found", http.StatusNotFound)
	signingKeyExpired = envelope.DefineProblemType(
		"signing-key-expired", "Signing key expired", http.StatusUnprocessableEntity)
	signingKeyInUse = envelope.DefineProblemType(
		"signing-key-in-use", "Signing key in use", http.StatusConflict)
	forbidden    = envelope.ProblemType{Type: "about:blank", Title: "Forbidden", Status: http.StatusForbidden}
	fieldsDenied = envelope.DefineProblemType("fields-denied", "Fields denied", http.StatusForbidden)
	invalidBody  = envelope.DefineProblemType("invalid-body", "Invalid request body", http.StatusUnprocessableEntity)
)

// The tool errors of the repository tools, written out independently of the code, like the problem types.
var (
	errRepositoryNameTaken = mcpserver.DefineError("repository_name_taken",
		"Another repository already has this name. Nothing was created. Choose another name, or find the "+
			"existing repository with repository_list and its name.")
	errDistributionNameTaken = mcpserver.DefineError("distribution_name_taken",
		"The repository already has a distribution with this name. Nothing was created. Choose another name, or "+
			"use the existing distribution, which repository_list_distributions lists.")
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name, or the policies do not allow you to read its "+
			"distributions. Nothing was changed. List its distributions with repository_list_distributions.")
	errSigningKeyExpired = mcpserver.DefineError("signing_key_expired",
		"The signing key that signingKeyId names has expired, so it can't sign the repository. Nothing was "+
			"changed. Extend its expiry with signingkey_update, or link another key.")
)

const repositoriesPath = "/api/v1/repositories"

type (
	repository   = repositoryapi.RepositoryResponse
	distribution = repositoryapi.DistributionResponse
)

// allActions are the actions that a repository's allowedActions can hold, all of which the administrators
// group allows, written out independently of the code: clients rely on their names.
var allActions = []repositoryapi.RepositoryAction{
	"repository:delete", "repository:update:description", "repository:update:signingKeyId",
	"repository:readDistributions", "repository:createDistribution", "repository:updateDistribution",
	"repository:deleteDistribution",
}

// createRepository creates a repository with the given name and format and returns it with its path.
func createRepository(api *apitest.Client, name, format string) (created repository, path string) {
	created = api.Post(repositoriesPath, `{"name":"`+name+`","format":"`+format+`"}`).
		DecodeResource[repository](http.StatusCreated)

	return created, repositoriesPath + "/" + created.ID.String()
}

// distributionNames returns the names of the distributions of the repository at path, in the order they are
// listed.
func distributionNames(api *apitest.Client, path string) []string {
	distributions := api.Get(path + "/distributions").DecodeCollection[distribution](http.StatusOK).Data
	names := make([]string, len(distributions))
	for i, d := range distributions {
		names[i] = d.Name.Value
	}

	return names
}

// listRepositories returns the repositories at target, the list with its query, that the client may read.
func listRepositories(api *apitest.Client, target string) []repository {
	return api.Get(target).DecodeCollection[repository](http.StatusOK).Data
}

// TestRepositories_Lifecycle takes a deb and an rpm repository through every repository endpoint:
//
//  1. Create internal, a deb repository with a description over several lines: 201 with the new repository,
//     its Location under /api/v1/repositories, its audit fields set by the server, and every action allowed,
//     through the administrators group.
//  2. Create public, an rpm repository without a description: 201, with an empty description.
//  3. List the repositories: internal, then public.
//  4. Find public by its name with ?name=: public alone. Find a name that no repository has: none.
//  5. Patch the description of public with line breaks: 200 with the description exactly as sent, the name and
//     format kept, and the update time advanced.
//  6. Replace the description of internal without one: 200 with an empty description.
//  7. Get public: the patched repository, so the change was stored.
//  8. Delete public: 204. Get and delete it again: 404 repository-not-found for both. internal remains.
func TestRepositories_Lifecycle(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create internal.
	created := api.Post(repositoriesPath, `{"name":"internal","format":"deb","description":"Team packages.\n\nNightly."}`)
	internal := created.DecodeResource[repository](http.StatusCreated)
	internalPath := repositoriesPath + "/" + internal.ID.String()
	assert.Equal(t, internalPath, created.Header().Get("Location"))
	assert.Equal(t, envelope.Visible("internal"), internal.Name)
	assert.Equal(t, envelope.Visible[repositoryapi.Format]("deb"), internal.Format)
	assert.Equal(t, envelope.Visible("Team packages.\n\nNightly."), internal.Description)
	assert.Equal(t, internal.CreatedBy, internal.UpdatedBy)
	assert.WithinDuration(t, time.Now(), internal.CreatedAt.Value, time.Minute)
	assert.Equal(t, internal.CreatedAt, internal.UpdatedAt)
	assert.Equal(t, envelope.Visible(allActions), internal.AllowedActions)

	// 2. Create public.
	public, publicPath := createRepository(api, "public", "rpm")
	assert.Equal(t, envelope.Visible[repositoryapi.Format]("rpm"), public.Format)
	assert.Equal(t, envelope.Visible(""), public.Description)

	// 3. List.
	assert.Equal(t, []repository{internal, public}, listRepositories(api, repositoriesPath))

	// 4. Find by name.
	assert.Equal(t, []repository{public}, listRepositories(api, repositoriesPath+"?name=public"))
	assert.Empty(t, listRepositories(api, repositoriesPath+"?name=missing"))

	// 5. Patch public.
	patched := api.Patch(publicPath, `{"description":"Released packages\r\n\t* stable\n"}`).
		DecodeResource[repository](http.StatusOK)
	assert.Equal(t, envelope.Visible("Released packages\r\n\t* stable\n"), patched.Description)
	assert.Equal(t, public.Name, patched.Name)
	assert.Equal(t, public.Format, patched.Format)
	assert.Equal(t, public.CreatedAt, patched.CreatedAt)
	assert.True(t, patched.UpdatedAt.Value.After(public.UpdatedAt.Value), "the update time must advance")

	// 6. Replace internal.
	replaced := api.Put(internalPath, `{}`).DecodeResource[repository](http.StatusOK)
	assert.Equal(t, envelope.Visible(""), replaced.Description)

	// 7. Get public.
	assert.Equal(t, patched, api.Get(publicPath).DecodeResource[repository](http.StatusOK))

	// 8. Delete public.
	api.Delete(publicPath).AssertNoContent()
	api.Get(publicPath).AssertProblemType(repositoryNotFound)
	api.Delete(publicPath).AssertProblemType(repositoryNotFound)
	assert.Equal(t, []repository{replaced}, listRepositories(api, repositoriesPath))
}

// TestRepositories_Constraints checks the rules of the fields that only the whole app shows:
//
//  1. Create internal, a deb repository: 201.
//  2. Create another repository named internal, as rpm: 409 repository-name-taken, since names are unique
//     across both formats.
//  3. Create a repository with an unknown format, and one with NUL in its description: 422 invalid-body.
//  4. Change the name of internal with a patch: 400, since the name is fixed at creation; internal is
//     unchanged.
func TestRepositories_Constraints(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	internal, internalPath := createRepository(api, "internal", "deb")

	// 2. Taken name.
	api.Post(repositoriesPath, `{"name":"internal","format":"rpm"}`).AssertProblemType(repositoryNameTaken)

	// 3. Invalid fields.
	api.Post(repositoriesPath, `{"name":"other","format":"apk"}`).AssertProblemType(invalidBody)
	api.Post(repositoriesPath, `{"name":"other","format":"deb","description":"a\u0000b"}`).
		AssertProblemType(invalidBody)

	// 4. Fixed name.
	api.Patch(internalPath, `{"name":"renamed"}`).AssertStatus(http.StatusBadRequest)
	assert.Equal(t, internal, api.Get(internalPath).DecodeResource[repository](http.StatusOK))
}

// TestRepositories_HiddenByDefault checks what an identity outside the administrators group may do to
// repositories, which is nothing:
//
//  1. Create ada with an API key, and internal: 201.
//  2. As ada, list the repositories, and find internal by its name: an empty 200 for both.
//  3. As ada, get, replace, patch and delete internal, and list, create, patch and delete its distributions:
//     the same 404 repository-not-found, to the byte, as for a repository that doesn't exist.
//  4. As ada, create a repository: 403 fields-denied pointing to name, format and description.
//  5. As admin, list the repositories: nothing was written.
func TestRepositories_HiddenByDefault(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	_, asAda := apptest.NewIdentity(api, "ada")
	_, internalPath := createRepository(api, "internal", "deb")
	repositories := listRepositories(api, repositoriesPath)
	missingPath := repositoriesPath + "/" + uuid.NewV4().String()

	// 2. List.
	assert.Empty(t, listRepositories(asAda, repositoriesPath))
	assert.Empty(t, listRepositories(asAda, repositoriesPath+"?name=internal"))

	// 3. Use internal.
	for name, send := range map[string]func(api *apitest.Client, path string) *apitest.Response{
		"get": (*apitest.Client).Get,
		"replace": func(api *apitest.Client, path string) *apitest.Response {
			return api.Put(path, `{"description":"Mine"}`)
		},
		"patch": func(api *apitest.Client, path string) *apitest.Response {
			return api.Patch(path, `{"description":"Mine"}`)
		},
		"delete": (*apitest.Client).Delete,
		"list distributions": func(api *apitest.Client, path string) *apitest.Response {
			return api.Get(path + "/distributions")
		},
		"create distribution": func(api *apitest.Client, path string) *apitest.Response {
			return api.Post(path+"/distributions", `{"name":"bookworm"}`)
		},
		"patch distribution": func(api *apitest.Client, path string) *apitest.Response {
			return api.Patch(path+"/distributions/bookworm", `{"maxVersions":5}`)
		},
		"delete distribution": func(api *apitest.Client, path string) *apitest.Response {
			return api.Delete(path + "/distributions/bookworm")
		},
	} {
		hidden := send(asAda, internalPath)
		hidden.AssertProblemType(repositoryNotFound)
		assert.Equal(t, send(asAda, missingPath).Body.String(), hidden.Body.String(), name)
	}

	// 4. Create.
	assertFieldsDenied(t, asAda.Post(repositoriesPath, `{"name":"mine","format":"deb","description":"Mine"}`),
		"#/name", "#/format", "#/description")

	// 5. Nothing written.
	assert.Equal(t, repositories, listRepositories(api, repositoriesPath))
}

// TestRepositories_NameFilterOnHiddenName checks that the name filter never matches a name that the caller may
// not read:
//
//  1. Create ada with an API key, and internal: 201.
//  2. Add a policy that lets ada read repositories, but none of their fields: 201.
//  3. As ada, list the repositories: internal, with only its ID and no allowed action.
//  4. As ada, find internal by its name: none.
//  5. Add a policy that lets ada read the names of repositories too: 201.
//  6. As ada, find internal by its name: internal, with its name.
func TestRepositories_NameFilterOnHiddenName(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	internal, _ := createRepository(api, "internal", "deb")
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`

	// 2. Allow reading repositories.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read", resource);`)

	// 3. List.
	assert.Equal(t, []repository{{
		ID: internal.ID, AllowedActions: envelope.Visible([]repositoryapi.RepositoryAction{}),
	}}, listRepositories(asAda, repositoriesPath))

	// 4. Find by name.
	assert.Empty(t, listRepositories(asAda, repositoriesPath+"?name=internal"))

	// 5. Allow reading names.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read:name", resource);`)

	// 6. Find by name.
	found := listRepositories(asAda, repositoriesPath+"?name=internal")
	if assert.Len(t, found, 1) {
		assert.Equal(t, internal.ID, found[0].ID)
		assert.Equal(t, envelope.Visible("internal"), found[0].Name)
	}
}

// TestRepositories_Distributions takes the distributions of two repositories through every distribution
// endpoint:
//
//  1. Create internal, a deb repository, and public, an rpm repository: 201.
//  2. List the distributions of internal: none.
//  3. Create bookworm in internal: 201 with the distribution, its Location under the distributions of
//     internal, and its audit fields set by the server. Get it through the Location: the created
//     distribution.
//  4. Create bookworm in internal again: 409 distribution-name-taken. Create one with an invalid name: 422
//     invalid-body.
//  5. Create bookworm in public: 201, since a name is unique only within its repository.
//  6. Create trixie and sid in internal, and list them in pages: bookworm and trixie with a next offset, then
//     sid.
//  7. Delete trixie: 204, and bookworm and sid remain. Get it and delete it again: 404
//     distribution-not-found for each.
//  8. List, create, get, patch and delete the distributions of a repository that doesn't exist, and of one whose ID
//     isn't a UUID: 404 repository-not-found for each.
//  9. Delete internal, which still has distributions: 204. Its distributions answer 404 repository-not-found,
//     and those of public remain.
func TestRepositories_Distributions(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create the repositories.
	internal, internalPath := createRepository(api, "internal", "deb")
	_, publicPath := createRepository(api, "public", "rpm")
	distributionsPath := internalPath + "/distributions"

	// 2. List none.
	assert.Empty(t, distributionNames(api, internalPath))

	// 3. Create bookworm.
	created := api.Post(distributionsPath, `{"name":"bookworm"}`)
	bookworm := created.DecodeResource[distribution](http.StatusCreated)
	assert.Equal(t, distributionsPath+"/bookworm", created.Header().Get("Location"))
	assert.Equal(t, envelope.Visible("bookworm"), bookworm.Name)
	assert.Equal(t, internal.CreatedBy, bookworm.CreatedBy, "the change is attributed to the caller")
	assert.WithinDuration(t, time.Now(), bookworm.CreatedAt.Value, time.Minute)
	assert.Equal(t, bookworm, api.Get(created.Header().Get("Location")).DecodeResource[distribution](http.StatusOK))

	// 4. Taken and invalid names.
	api.Post(distributionsPath, `{"name":"bookworm"}`).AssertProblemType(distributionNameTaken)
	api.Post(distributionsPath, `{"name":"Bookworm"}`).AssertProblemType(invalidBody)

	// 5. The same name in public.
	api.Post(publicPath+"/distributions", `{"name":"bookworm"}`).AssertStatus(http.StatusCreated)

	// 6. Create more and list them in pages.
	for _, name := range []string{"trixie", "sid"} {
		api.Post(distributionsPath, `{"name":"`+name+`"}`).AssertStatus(http.StatusCreated)
	}
	first := api.Get(distributionsPath + "?limit=2").DecodeCollection[distribution](http.StatusOK)
	if assert.Len(t, first.Data, 2) {
		assert.Equal(t, bookworm, first.Data[0], "distributions are listed in the order they were created")
		assert.Equal(t, envelope.Visible("trixie"), first.Data[1].Name)
	}
	assert.Equal(t, envelope.Pagination{Offset: 0, Limit: 2, NextOffset: new(2)}, first.Pagination)
	last := api.Get(distributionsPath + "?offset=2&limit=2").DecodeCollection[distribution](http.StatusOK)
	if assert.Len(t, last.Data, 1) {
		assert.Equal(t, envelope.Visible("sid"), last.Data[0].Name)
	}
	assert.Equal(t, envelope.Pagination{Offset: 2, Limit: 2}, last.Pagination)

	// 7. Delete trixie.
	api.Delete(distributionsPath + "/trixie").AssertNoContent()
	assert.Equal(t, []string{"bookworm", "sid"}, distributionNames(api, internalPath))
	api.Get(distributionsPath + "/trixie").AssertProblemType(distributionNotFound)
	api.Delete(distributionsPath + "/trixie").AssertProblemType(distributionNotFound)

	// 8. A missing repository.
	for _, missingPath := range []string{repositoriesPath + "/" + uuid.NewV4().String(), repositoriesPath + "/x"} {
		api.Get(missingPath + "/distributions").AssertProblemType(repositoryNotFound)
		api.Post(missingPath+"/distributions", `{"name":"bookworm"}`).AssertProblemType(repositoryNotFound)
		api.Get(missingPath + "/distributions/bookworm").AssertProblemType(repositoryNotFound)
		api.Patch(missingPath+"/distributions/bookworm", `{"maxVersions":5}`).AssertProblemType(repositoryNotFound)
		api.Delete(missingPath + "/distributions/bookworm").AssertProblemType(repositoryNotFound)
	}

	// 9. Delete internal.
	api.Delete(internalPath).AssertNoContent()
	api.Get(distributionsPath).AssertProblemType(repositoryNotFound)
	assert.Equal(t, []string{"bookworm"}, distributionNames(api, publicPath))
}

// TestRepositories_MaxVersions takes the limit of versions of a distribution through its endpoints, as an identity
// that gets the actions it needs one by one:
//
//  1. Create ada with an API key, internal with the distribution bookworm without a limit: 201 with 0, and trixie
//     with a limit of 3: 201 with 3, last changed by the creator at its creation.
//  2. As ada, who may read repositories and create and update their distributions, but not read them, patch the
//     limit of bookworm, patch nothing, and patch a distribution that doesn't exist: 404 distribution-not-found for
//     each, and nothing was written.
//  3. Let ada read the distributions. As ada, patch the limit of bookworm: 200 with the new limit, changed by ada,
//     and the creation kept. Get it as admin: the patched distribution.
//  4. As ada, patch nothing: 200 with the distribution as it is.
//  5. As ada, turn the limit off with 0: 200 with 0.
//  6. As ada, patch a negative limit, null and one that's too high: 422 invalid-body for each. Patch a distribution
//     that doesn't exist: 404 distribution-not-found.
//  7. Forbid ada to update distributions. As ada, patch the limit of bookworm: 403 Forbidden. Create sid with a limit:
//     403 too, and nothing was created. Create it without one, and with 0: 201 for both.
func TestRepositories_MaxVersions(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	_, internalPath := createRepository(api, "internal", "deb")
	distributionsPath := internalPath + "/distributions"
	bookwormPath := distributionsPath + "/bookworm"
	bookworm := api.Post(distributionsPath, `{"name":"bookworm"}`).DecodeResource[distribution](http.StatusCreated)
	assert.Equal(t, envelope.Visible(0), bookworm.MaxVersions)
	trixie := api.Post(distributionsPath, `{"name":"trixie","maxVersions":3}`).
		DecodeResource[distribution](http.StatusCreated)
	assert.Equal(t, envelope.Visible(3), trixie.MaxVersions)
	assert.Equal(t, trixie.CreatedBy, trixie.UpdatedBy)
	assert.Equal(t, trixie.CreatedAt, trixie.UpdatedAt)

	// 2. Without reading the distributions.
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action in [Action::"repository:read", `+
		`Action::"repository:createDistribution", Action::"repository:updateDistribution"], resource);`)
	asAda.Patch(bookwormPath, `{"maxVersions":5}`).AssertProblemType(distributionNotFound)
	asAda.Patch(bookwormPath, `{}`).AssertProblemType(distributionNotFound)
	asAda.Patch(distributionsPath+"/sid", `{"maxVersions":5}`).AssertProblemType(distributionNotFound)
	assert.Equal(t, bookworm, api.Get(bookwormPath).DecodeResource[distribution](http.StatusOK))

	// 3. With reading them.
	addPolicy(t, api,
		`permit (principal == `+adaPrincipal+`, action == Action::"repository:readDistributions", resource);`)
	patched := asAda.Patch(bookwormPath, `{"maxVersions":5}`).DecodeResource[distribution](http.StatusOK)
	assert.Equal(t, envelope.Visible(5), patched.MaxVersions)
	assert.Equal(t, envelope.Visible(ada.ID), patched.UpdatedBy)
	assert.True(t, patched.UpdatedAt.Value.After(bookworm.UpdatedAt.Value))
	assert.Equal(t, bookworm.CreatedBy, patched.CreatedBy)
	assert.Equal(t, bookworm.CreatedAt, patched.CreatedAt)
	assert.Equal(t, patched, api.Get(bookwormPath).DecodeResource[distribution](http.StatusOK))

	// 4. An empty patch.
	assert.Equal(t, patched, asAda.Patch(bookwormPath, `{}`).DecodeResource[distribution](http.StatusOK))

	// 5. No limit.
	assert.Equal(t, envelope.Visible(0),
		asAda.Patch(bookwormPath, `{"maxVersions":0}`).DecodeResource[distribution](http.StatusOK).MaxVersions)

	// 6. Invalid limits and a missing distribution.
	for _, limit := range []string{"-1", "null", "2147483648"} {
		asAda.Patch(bookwormPath, `{"maxVersions":`+limit+`}`).AssertProblemType(invalidBody)
	}
	asAda.Patch(distributionsPath+"/sid", `{"maxVersions":5}`).AssertProblemType(distributionNotFound)

	// 7. Without updating distributions.
	addPolicy(t, api,
		`forbid (principal == `+adaPrincipal+`, action == Action::"repository:updateDistribution", resource);`)
	asAda.Patch(bookwormPath, `{"maxVersions":5}`).AssertProblemType(forbidden)
	asAda.Post(distributionsPath, `{"name":"sid","maxVersions":1}`).AssertProblemType(forbidden)
	assert.Equal(t, []string{"bookworm", "trixie"}, distributionNames(api, internalPath))
	asAda.Post(distributionsPath, `{"name":"sid"}`).AssertStatus(http.StatusCreated)
	asAda.Post(distributionsPath, `{"name":"forky","maxVersions":0}`).AssertStatus(http.StatusCreated)
}

// TestRepositories_DistributionsByPolicy checks that the distributions of a repository need actions of their
// own, beyond reading the repository:
//
//  1. Create ada with an API key, and internal with the distribution bookworm: 201.
//  2. Add a policy that lets ada read repositories: 201. As ada, get internal: no action on its distributions
//     is allowed.
//  3. As ada, list, create, get and delete the distributions of internal: 403 Forbidden for each, and nothing
//     was written.
//  4. Add a policy that lets ada read the distributions of repositories: 201. As ada, get internal:
//     repository:readDistributions is allowed. List its distributions: bookworm. Get bookworm: 200.
func TestRepositories_DistributionsByPolicy(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	_, internalPath := createRepository(api, "internal", "deb")
	distributionsPath := internalPath + "/distributions"
	api.Post(distributionsPath, `{"name":"bookworm"}`).AssertStatus(http.StatusCreated)
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`

	// 2. Allow reading repositories.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read", resource);`)
	assert.Equal(t, envelope.Visible([]repositoryapi.RepositoryAction{}),
		asAda.Get(internalPath).DecodeResource[repository](http.StatusOK).AllowedActions)

	// 3. Use the distributions.
	asAda.Get(distributionsPath).AssertProblemType(forbidden)
	asAda.Post(distributionsPath, `{"name":"trixie"}`).AssertProblemType(forbidden)
	asAda.Get(distributionsPath + "/bookworm").AssertProblemType(forbidden)
	asAda.Delete(distributionsPath + "/bookworm").AssertProblemType(forbidden)
	assert.Equal(t, []string{"bookworm"}, distributionNames(api, internalPath))

	// 4. Allow reading distributions.
	addPolicy(t, api,
		`permit (principal == `+adaPrincipal+`, action == Action::"repository:readDistributions", resource);`)
	assert.Equal(t, envelope.Visible([]repositoryapi.RepositoryAction{"repository:readDistributions"}),
		asAda.Get(internalPath).DecodeResource[repository](http.StatusOK).AllowedActions)
	assert.Equal(t, []string{"bookworm"}, distributionNames(asAda, internalPath))
	asAda.Get(distributionsPath + "/bookworm").AssertStatus(http.StatusOK)
}

// addPolicy creates a policy with the given source, under a name of its own, through the client.
func addPolicy(t *testing.T, api *apitest.Client, source string) {
	t.Helper()

	body, err := json.Marshal(map[string]string{"name": uuid.NewV4().String(), "source": source})
	require.NoError(t, err)
	api.Post("/api/v1/policies", string(body)).AssertStatus(http.StatusCreated)
}

// assertFieldsDenied asserts a fields-denied problem that points to the given members of the request body,
// in that order.
func assertFieldsDenied(t *testing.T, resp *apitest.Response, pointers ...string) {
	t.Helper()
	resp.AssertProblemType(fieldsDenied)

	var problem struct {
		Errors []envelope.ValidationError `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &problem))
	got := make([]string, len(problem.Errors))
	for i, err := range problem.Errors {
		got[i] = err.Pointer
	}
	assert.Equal(t, pointers, got)
}

// repositoryPage is the output of repository_list.
type repositoryPage struct {
	Items      []repository `json:"items"`
	NextOffset *int         `json:"nextOffset"`
}

// distributionPage is the output of repository_list_distributions.
type distributionPage struct {
	Items      []distribution `json:"items"`
	NextOffset *int           `json:"nextOffset"`
}

// TestRepositories_MCP creates and describes repositories through the repository tools, as admin:
//
//  1. Create internal, a deb repository, and public, an rpm repository without a description, with
//     repository_create: each with its audit fields set by the server, as the API returns it.
//  2. Create another repository named internal: repository_name_taken.
//  3. Find public with repository_list and its name: public alone, without a nextOffset.
//  4. Change the description of public with repository_update, over several lines: public with the
//     description exactly as sent, as the API returns it.
//  5. Get public with repository_get: the updated repository.
//  6. Create bookworm in public with repository_create_distribution and a limit of 3 versions: bookworm with the
//     limit, as the API lists it. Create it
//     again: distribution_name_taken.
//  7. List the distributions of public with repository_list_distributions and a limit of 1: bookworm, without
//     a nextOffset.
//  8. Change the limit of bookworm with repository_update_distribution: bookworm with the new limit, as the API
//     returns it. Turn the limit off with 0: bookworm without a limit.
//  9. Delete bookworm with repository_delete_distribution: an empty output, and public has no distributions.
//     Delete it again, and change its limit: distribution_not_found for both.
func TestRepositories_MCP(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	mcp := apptest.MCP(t, api)

	// 1. Create.
	internal := mcp.Call("repository_create", `{"name":"internal","format":"deb","description":"Team packages."}`).
		Decode[repository]()
	assert.Equal(t, envelope.Visible("internal"), internal.Name)
	assert.Equal(t, envelope.Visible[repositoryapi.Format]("deb"), internal.Format)
	assert.Equal(t, envelope.Visible("Team packages."), internal.Description)
	assert.Equal(t, internal.CreatedAt, internal.UpdatedAt)
	internalPath := repositoriesPath + "/" + internal.ID.String()
	assert.Equal(t, internal, api.Get(internalPath).DecodeResource[repository](http.StatusOK))
	public := mcp.Call("repository_create", `{"name":"public","format":"rpm"}`).Decode[repository]()
	assert.Equal(t, envelope.Visible[repositoryapi.Format]("rpm"), public.Format)
	assert.Equal(t, envelope.Visible(""), public.Description)

	// 2. Taken name.
	mcp.Call("repository_create", `{"name":"internal","format":"rpm"}`).AssertToolError(errRepositoryNameTaken)

	// 3. Find by name.
	found := mcp.Call("repository_list", `{"name":"public"}`).Decode[repositoryPage]()
	assert.Equal(t, []repository{public}, found.Items)
	assert.Nil(t, found.NextOffset)

	// 4. Update.
	args := `{"id":"` + public.ID.String() + `","description":"Released packages\r\n\t* stable\n"}`
	updated := mcp.Call("repository_update", args).Decode[repository]()
	assert.Equal(t, envelope.Visible("Released packages\r\n\t* stable\n"), updated.Description)
	publicPath := repositoriesPath + "/" + public.ID.String()
	assert.Equal(t, updated, api.Get(publicPath).DecodeResource[repository](http.StatusOK))

	// 5. Get.
	assert.Equal(t, updated, mcp.Call("repository_get", `{"id":"`+public.ID.String()+`"}`).Decode[repository]())

	// 6. Create a distribution.
	distributionArgs := `{"repositoryId":"` + public.ID.String() + `","name":"bookworm"}`
	limitArgs := func(limit string) string {
		return `{"repositoryId":"` + public.ID.String() + `","name":"bookworm","maxVersions":` + limit + `}`
	}
	bookworm := mcp.Call("repository_create_distribution", limitArgs("3")).Decode[distribution]()
	assert.Equal(t, envelope.Visible("bookworm"), bookworm.Name)
	assert.Equal(t, envelope.Visible(3), bookworm.MaxVersions)
	assert.Equal(t, []distribution{bookworm},
		api.Get(publicPath + "/distributions").DecodeCollection[distribution](http.StatusOK).Data)
	mcp.Call("repository_create_distribution", distributionArgs).AssertToolError(errDistributionNameTaken)

	// 7. List the distributions.
	listed := mcp.Call("repository_list_distributions", `{"repositoryId":"`+public.ID.String()+`","limit":1}`).
		Decode[distributionPage]()
	assert.Equal(t, []distribution{bookworm}, listed.Items)
	assert.Nil(t, listed.NextOffset)

	// 8. Change the limit.
	limited := mcp.Call("repository_update_distribution", limitArgs("5")).Decode[distribution]()
	assert.Equal(t, envelope.Visible(5), limited.MaxVersions)
	assert.Equal(t, bookworm.CreatedAt, limited.CreatedAt)
	assert.Equal(t, limited, api.Get(publicPath + "/distributions/bookworm").DecodeResource[distribution](http.StatusOK))
	assert.Equal(t, envelope.Visible(0),
		mcp.Call("repository_update_distribution", limitArgs("0")).Decode[distribution]().MaxVersions)

	// 9. Delete the distribution.
	mcp.Call("repository_delete_distribution", distributionArgs).AssertOutput(`{}`)
	assert.Empty(t, distributionNames(api, publicPath))
	mcp.Call("repository_delete_distribution", distributionArgs).AssertToolError(errDistributionNotFound)
	mcp.Call("repository_update_distribution", limitArgs("5")).AssertToolError(errDistributionNotFound)
}

const signingKeysPath = "/api/v1/signing-keys"

// importSigningKey imports the fixture key of core/openpgp with the given file name under the given name, which
// is faster than generating one, and returns its ID.
func importSigningKey(t *testing.T, api *apitest.Client, name, file string) uuid.UUID {
	t.Helper()

	privateKey, err := os.ReadFile(filepath.Join("..", "..", "core", "openpgp", "testdata", file))
	require.NoError(t, err)
	body, err := json.Marshal(map[string]string{"name": name, "privateKey": string(privateKey)})
	require.NoError(t, err)
	return api.Post(signingKeysPath+"/import", string(body)).
		DecodeResource[signingkeyapi.SigningKeyResponse](http.StatusCreated).ID
}

// TestRepositories_SigningKey links repositories to signing keys, as admin and as an identity outside the
// administrators group:
//
//  1. Import releases, other and expired, an expired key, as admin.
//  2. Create internal linked to releases: 201 with its signingKeyId. Get it: the same. Create public without a
//     key: a null signingKeyId.
//  3. Link public to expired with a patch: 422 signing-key-expired, and with repository_update:
//     signing_key_expired. public stays unsigned.
//  4. Delete releases, which internal links: 409 signing-key-in-use. releases remains.
//  5. As ada, allowed to read repositories with their fields and update them: link internal to other, which ada
//     may not read: 404 signing-key-not-found. Allowed to read signing keys: 403 forbidden. Allowed to use them
//     too: 200, linked to other. Replace it with other again and the description changed, after the use was
//     taken away: 200, since the key doesn't change.
//  6. Unlink internal with a patch of null: 200 with a null signingKeyId. Link it to releases, then replace it
//     without a signingKeyId: 200, unlinked.
//  7. Link public to releases, then delete public: 204, and releases remains. Delete releases: 204, since no
//     repository links it any more.
func TestRepositories_SigningKey(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Import.
	releases := importSigningKey(t, api, "releases", "rsa2048.asc")
	other := importSigningKey(t, api, "other", "ed25519.asc")
	expired := importSigningKey(t, api, "expired", "expired.asc")
	releasesKeyPath := signingKeysPath + "/" + releases.String()

	// 2. Create linked.
	internal := api.Post(repositoriesPath, `{"name":"internal","format":"deb","signingKeyId":"`+releases.String()+`"}`).
		DecodeResource[repository](http.StatusCreated)
	assert.Equal(t, envelope.Visible(&releases), internal.SigningKeyID)
	internalPath := repositoriesPath + "/" + internal.ID.String()
	assert.Equal(t, internal, api.Get(internalPath).DecodeResource[repository](http.StatusOK))
	public, publicPath := createRepository(api, "public", "rpm")
	assert.Equal(t, envelope.Visible[*uuid.UUID](nil), public.SigningKeyID)

	// 3. Expired.
	api.Patch(publicPath, `{"signingKeyId":"`+expired.String()+`"}`).AssertProblemType(signingKeyExpired)
	apptest.MCP(t, api).Call("repository_update", `{"id":"`+public.ID.String()+`","signingKeyId":"`+
		expired.String()+`"}`).AssertToolError(errSigningKeyExpired)
	assert.Equal(t, public, api.Get(publicPath).DecodeResource[repository](http.StatusOK))

	// 4. Delete a linked key.
	api.Delete(releasesKeyPath).AssertProblemType(signingKeyInUse)
	api.Get(releasesKeyPath).AssertStatus(http.StatusOK)

	// 5. As ada.
	ada, asAda := apptest.NewIdentity(api, "ada")
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, `+
		`action in [Action::"repository:read", Action::"repository:readFields", Action::"repository:update"], `+
		`resource);`)
	linkOther := `{"signingKeyId":"` + other.String() + `"}`
	asAda.Patch(internalPath, linkOther).AssertProblemType(signingKeyNotFound)
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"signingkey:read", resource);`)
	asAda.Patch(internalPath, linkOther).AssertProblemType(forbidden)
	usePolicy := policyID(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"signingkey:use", resource);`)
	linked := asAda.Patch(internalPath, linkOther).DecodeResource[repository](http.StatusOK)
	assert.Equal(t, envelope.Visible(&other), linked.SigningKeyID)
	api.Delete("/api/v1/policies/" + usePolicy).AssertStatus(http.StatusNoContent)
	kept := asAda.Put(internalPath, `{"description":"Kept","signingKeyId":"`+other.String()+`"}`).
		DecodeResource[repository](http.StatusOK)
	assert.Equal(t, envelope.Visible(&other), kept.SigningKeyID)
	assert.Equal(t, envelope.Visible("Kept"), kept.Description)

	// 6. Unlink.
	unlinked := api.Patch(internalPath, `{"signingKeyId":null}`).DecodeResource[repository](http.StatusOK)
	assert.Equal(t, envelope.Visible[*uuid.UUID](nil), unlinked.SigningKeyID)
	api.Patch(internalPath, `{"signingKeyId":"`+releases.String()+`"}`).AssertStatus(http.StatusOK)
	replaced := api.Put(internalPath, `{"description":"Unsigned"}`).DecodeResource[repository](http.StatusOK)
	assert.Equal(t, envelope.Visible[*uuid.UUID](nil), replaced.SigningKeyID)

	// 7. Delete a linked repository.
	api.Patch(publicPath, `{"signingKeyId":"`+releases.String()+`"}`).AssertStatus(http.StatusOK)
	api.Delete(publicPath).AssertStatus(http.StatusNoContent)
	api.Get(releasesKeyPath).AssertStatus(http.StatusOK)
	api.Delete(releasesKeyPath).AssertStatus(http.StatusNoContent)
}

// policyID creates a policy with the given source, like addPolicy, and returns its ID, so that the test can delete
// it.
func policyID(t *testing.T, api *apitest.Client, source string) string {
	t.Helper()

	body, err := json.Marshal(map[string]string{"name": uuid.NewV4().String(), "source": source})
	require.NoError(t, err)
	return api.Post("/api/v1/policies", string(body)).
		DecodeResource[policyapi.PolicyResponse](http.StatusCreated).ID.String()
}
