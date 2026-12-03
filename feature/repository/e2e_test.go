// End-to-end tests of the repository endpoints and tools: each test drives the whole app through /api/v1 and
// /mcp, as cmd/main.go serves it, on a fresh database. The doc comment of each test lists its steps in order,
// each with the result it expects; the numbered comments in the test mark where each step starts.
package repository_test

import (
	"encoding/json/v2"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	repositoryapi "pkgsilo/feature/repository/api"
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
	fieldsDenied = envelope.DefineProblemType("fields-denied", "Fields denied", http.StatusForbidden)
	invalidBody  = envelope.DefineProblemType("invalid-body", "Invalid request body", http.StatusUnprocessableEntity)
)

// The tool errors of the repository tools, written out independently of the code, like the problem types.
var errRepositoryNameTaken = mcpserver.DefineError("repository_name_taken",
	"Another repository already has this name. Nothing was created. Choose another name, or find the existing "+
		"repository with repository_list and its name.")

const repositoriesPath = "/api/v1/repositories"

type repository = repositoryapi.RepositoryResponse

// allActions are the actions that a repository's allowedActions can hold, all of which the administrators
// group allows, written out independently of the code: clients rely on their names.
var allActions = []repositoryapi.RepositoryAction{"repository:delete", "repository:update:description"}

// createRepository creates a repository with the given name and format and returns it with its path.
func createRepository(api *apitest.Client, name, format string) (created repository, path string) {
	created = api.Post(repositoriesPath, `{"name":"`+name+`","format":"`+format+`"}`).
		DecodeResource[repository](http.StatusCreated)

	return created, repositoriesPath + "/" + created.ID.String()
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
//  3. As ada, get, replace, patch and delete internal: the same 404 repository-not-found, to the byte, as for a
//     repository that doesn't exist.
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

// TestRepositories_MCP creates and describes repositories through the repository tools, as admin:
//
//  1. Create internal, a deb repository, and public, an rpm repository without a description, with
//     repository_create: each with its audit fields set by the server, as the API returns it.
//  2. Create another repository named internal: repository_name_taken.
//  3. Find public with repository_list and its name: public alone, without a nextOffset.
//  4. Change the description of public with repository_update, over several lines: public with the
//     description exactly as sent, as the API returns it.
//  5. Get public with repository_get: the updated repository.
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
}
