package policy_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	packageapi "pkgsilo/feature/package/api"
	repositoryapi "pkgsilo/feature/repository/api"
	signingkeyapi "pkgsilo/feature/signingkey/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
	"pkgsilo/test/packagetest"
)

// The end-to-end tests of the web UI's policy templates: each creates policies from the files that the UI's unit test
// pins (ui/src/features/policies/utils/policy-templates.test.ts) and uses them as the clients do, since valid Cedar
// can still permit too little for a client to work.

// The problem types that the clients of the templates' policies get, written out independently of the code.
var (
	repositoryNotFound = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	packageNotFound = envelope.DefineProblemType("package-not-found", "Package not found", http.StatusNotFound)
)

const repositoriesPath = "/api/v1/repositories"

// The IDs that stand for the objects in the pinned files.
const (
	templateRepositoryID = "0198c5a2-0000-7000-8000-000000000001"
	templateIdentityID   = "0198c5a2-0000-7000-8000-000000000002"
	templateGroupID      = "0198c5a2-0000-7000-8000-000000000003"
)

// templateIDs are the IDs of the objects that a policy from a template is for. A template names an identity or a
// group, or neither.
type templateIDs struct {
	repository, identity uuid.UUID
	group                string
}

// addTemplate creates the policy of the pinned file with the given name, without its extension, for the objects.
func addTemplate(t *testing.T, api *apitest.Client, name string, ids templateIDs) {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", "templates", name+".cedar"))
	require.NoError(t, err)

	replacer := strings.NewReplacer(templateRepositoryID, ids.repository.String(),
		templateIdentityID, ids.identity.String(), templateGroupID, ids.group)
	addPolicy(t, api, uuid.NewV4().String(), replacer.Replace(string(source)))
}

// templateRepository is a signed deb repository for the policies of the templates.
type templateRepository struct {
	id   uuid.UUID
	name string
}

// pkgs returns the path of the repository's packages.
func (r templateRepository) pkgs() string {
	return repositoriesPath + "/" + r.id.String() + "/packages"
}

// addDistributions creates the distributions in the repository through the client.
func (r templateRepository) addDistributions(api *apitest.Client, names ...string) {
	for _, name := range names {
		api.Post(repositoriesPath+"/"+r.id.String()+"/distributions", `{"name":"`+name+`"}`).
			AssertStatus(http.StatusCreated)
	}
}

// upload uploads the deb into the distributions as pkgsilo-publish does.
func (r templateRepository) upload(
	t *testing.T, client *apitest.Client, deb []byte, distributions ...string,
) *apitest.Response {
	t.Helper()
	target := r.pkgs() + "?distribution=" + strings.Join(distributions, "&distribution=")
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, bytes.NewReader(deb))
	req.Header.Set("Content-Type", "application/octet-stream")

	return client.Do(req)
}

// addSigningKey imports the fixture key rsa2048.asc of core/openpgp, which is faster than generating one, and
// returns its ID.
func addSigningKey(t *testing.T, api *apitest.Client) uuid.UUID {
	t.Helper()
	privateKey, err := os.ReadFile(filepath.Join("..", "..", "core", "openpgp", "testdata", "rsa2048.asc"))
	require.NoError(t, err)
	body, err := json.Marshal(map[string]string{"name": "releases", "privateKey": string(privateKey)})
	require.NoError(t, err)

	return api.Post("/api/v1/signing-keys/import", string(body)).
		DecodeResource[signingkeyapi.SigningKeyResponse](http.StatusCreated).ID
}

// addRepository creates a deb repository, signed with the key, with the distributions stable, testing and unstable.
func addRepository(api *apitest.Client, name string, signingKeyID uuid.UUID) templateRepository {
	created := api.Post(repositoriesPath,
		`{"name":"`+name+`","format":"deb","signingKeyId":"`+signingKeyID.String()+`"}`).
		DecodeResource[repositoryapi.RepositoryResponse](http.StatusCreated)
	repo := templateRepository{id: created.ID, name: name}
	repo.addDistributions(api, "stable", "testing", "unstable")

	return repo
}

// addPackage uploads a package named like the distribution into it, as the client, and returns its path in the
// pool that apt reads.
func (r templateRepository) addPackage(t *testing.T, api *apitest.Client, distribution string) string {
	t.Helper()
	deb := packagetest.NewDeb("in-"+distribution, "1.0-1", "amd64").Build(t)
	created := r.upload(t, api, deb, distribution).DecodeResource[packageapi.PackageResponse](http.StatusCreated)

	return "/repos/" + r.name + "/pool/" + created.ID.String() + "/in-" + distribution + "_1.0-1_amd64.deb"
}

// inRelease returns the path of the distribution's index.
func (r templateRepository) inRelease(distribution string) string {
	return "/repos/" + r.name + "/dists/" + distribution + "/InRelease"
}

// packageClient returns a client that sends api's API key as the password of Basic authentication, as apt does.
func packageClient(api *apitest.Client) *apitest.Client {
	credentials := base64.StdEncoding.EncodeToString([]byte("token:" + api.Header().Get("X-Api-Key")))

	return api.Anonymous().WithHeader("Authorization", "Basic "+credentials)
}

// TestTemplates_Valid creates a policy from every pinned file, as admin: each passes the validation. No file is
// missing: three templates for one, several and all distributions, two of them for an identity and for a group.
func TestTemplates_Valid(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	repo := addRepository(api, "internal", addSigningKey(t, api))
	ada, _ := apptest.NewIdentity(api, "ada")
	ids := templateIDs{repository: repo.id, identity: ada.ID, group: addGroup(api, "builders")}

	files, err := filepath.Glob(filepath.Join("testdata", "templates", "*.cedar"))
	require.NoError(t, err)
	assert.Len(t, files, 15)
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".cedar")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			addTemplate(t, api.For(t), name, ids)
		})
	}
}

// TestTemplates_Publish publishes as pkgsilo-publish does, with the policy for CI and one distribution:
//
//  1. Create the repositories internal and other. Permit build-bot to publish to internal, into stable.
//  2. As build-bot, find internal by its name: only internal, with its ID and name. Find other: nothing.
//  3. Upload hello into stable: 201, with only its ID. Upload the same file again: 200, the same. As admin, hello
//     is in stable.
//  4. Upload another package into testing, and into stable and testing: 403 each, and internal holds only hello.
//  5. List the packages: none. Get, download, publish by ID, unpublish and delete hello: 404 package-not-found
//     each, and hello is still in stable.
func TestTemplates_Publish(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	key := addSigningKey(t, api)
	internal := addRepository(api, "internal", key)
	addRepository(api, "other", key)
	bot, asBot := apptest.NewIdentity(api, "build-bot")
	addTemplate(t, api, "publish-identity-one", templateIDs{repository: internal.id, identity: bot.ID})

	// 2. Find the repository.
	assertFinds(t, asBot, internal)
	assert.Empty(t, repositoriesNamed(asBot, "other"))

	// 3. Upload.
	deb := packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t)
	hello := internal.upload(t, asBot, deb, "stable").DecodeResource[packageapi.PackageResponse](http.StatusCreated)
	assert.Equal(t, packageapi.PackageResponse{ID: hello.ID}, hello)
	again := internal.upload(t, asBot, deb, "stable").DecodeResource[packageapi.PackageResponse](http.StatusOK)
	assert.Equal(t, hello, again)
	helloPath := internal.pkgs() + "/" + hello.ID.String()
	assertPublished := func() {
		t.Helper()
		got := api.Get(helloPath).DecodeResource[packageapi.PackageResponse](http.StatusOK)
		assert.Equal(t, envelope.Visible([]string{"stable"}), got.Distributions)
	}
	assertPublished()

	// 4. Other distributions.
	goodbye := packagetest.NewDeb("goodbye", "1.0-1", "amd64").Build(t)
	internal.upload(t, asBot, goodbye, "testing").AssertProblemType(forbidden)
	internal.upload(t, asBot, goodbye, "stable", "testing").AssertProblemType(forbidden)
	assert.Len(t, api.Get(internal.pkgs()).DecodeCollection[packageapi.PackageResponse](http.StatusOK).Data, 1)

	// 5. Nothing else.
	assert.Empty(t, asBot.Get(internal.pkgs()).DecodeCollection[packageapi.PackageResponse](http.StatusOK).Data)
	asBot.Get(helloPath).AssertProblemType(packageNotFound)
	asBot.Get(helloPath + "/file").AssertProblemType(packageNotFound)
	asBot.Put(helloPath+"/distributions/stable", "").AssertProblemType(packageNotFound)
	asBot.Delete(helloPath + "/distributions/stable").AssertProblemType(packageNotFound)
	asBot.Delete(helloPath).AssertProblemType(packageNotFound)
	assertPublished()
}

// repositoriesNamed returns the repositories that the client finds by the name, as pkgsilo-publish does.
func repositoriesNamed(client *apitest.Client, name string) []repositoryapi.RepositoryResponse {
	return client.Get(repositoriesPath + "?name=" + name).
		DecodeCollection[repositoryapi.RepositoryResponse](http.StatusOK).Data
}

// assertFinds asserts that the client finds the repository, and only it, by its name.
func assertFinds(t *testing.T, client *apitest.Client, repo templateRepository) {
	t.Helper()
	found := repositoriesNamed(client, repo.name)
	require.Len(t, found, 1)
	assert.Equal(t, repo.id, found[0].ID)
	assert.Equal(t, envelope.Visible(repo.name), found[0].Name)
}

// TestTemplates_PublishVariants uploads one package into stable and testing at once, with the policies for CI, for
// an identity and for the member of a group. In each case, the identity finds the repository by its name, and the
// upload answers 201. An upload into unstable answers 403 with a policy for several distributions, stable and
// testing, and 201 with one for all of them.
func TestTemplates_PublishVariants(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	key := addSigningKey(t, api)

	for _, tt := range []struct {
		template string
		unstable bool
	}{
		{template: "publish-identity-several"},
		{template: "publish-identity-all", unstable: true},
		{template: "publish-group-several"},
		{template: "publish-group-all", unstable: true},
	} {
		t.Run(tt.template, func(t *testing.T) {
			t.Parallel()
			api := api.For(t)
			repo := addRepository(api, tt.template, key)
			bot, asBot := apptest.NewIdentity(api, tt.template)
			addTemplate(t, api, tt.template, templateIDs{
				repository: repo.id, identity: bot.ID, group: addGroup(api, tt.template, bot.ID),
			})

			assertFinds(t, asBot, repo)
			repo.upload(t, asBot, packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t), "stable", "testing").
				AssertStatus(http.StatusCreated)
			unstable := repo.upload(t, asBot, packagetest.NewDeb("goodbye", "1.0-1", "amd64").Build(t), "unstable")
			if tt.unstable {
				unstable.AssertStatus(http.StatusCreated)
			} else {
				unstable.AssertProblemType(forbidden)
			}
		})
	}
}

// TestTemplates_Pull reads distributions as apt does, with an API key and the policies for pulling, for an identity
// and for the member of a group. In each case:
//
//  1. Create a repository with a package in each of stable, testing and unstable, and the policy.
//  2. Fetch the public key, and the InRelease and the package of each distribution that the policy names: 200. Those
//     of the others: 404.
//  3. Over the API, the identity doesn't find the repository: the list is empty, and getting it answers 404
//     repository-not-found.
func TestTemplates_Pull(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	key := addSigningKey(t, api)

	for _, tt := range []struct {
		template         string
		readable, denied []string
	}{
		{"pull-identity-one", []string{"stable"}, []string{"testing", "unstable"}},
		{"pull-identity-several", []string{"stable", "testing"}, []string{"unstable"}},
		{"pull-identity-all", []string{"stable", "testing", "unstable"}, nil},
		{"pull-group-one", []string{"stable"}, []string{"testing", "unstable"}},
		{"pull-group-several", []string{"stable", "testing"}, []string{"unstable"}},
		{"pull-group-all", []string{"stable", "testing", "unstable"}, nil},
	} {
		t.Run(tt.template, func(t *testing.T) {
			t.Parallel()
			api := api.For(t)

			// 1. Create.
			repo := addRepository(api, tt.template, key)
			web, asWeb := apptest.NewIdentity(api, tt.template)
			addTemplate(t, api, tt.template, templateIDs{
				repository: repo.id, identity: web.ID, group: addGroup(api, tt.template, web.ID),
			})

			// 2. Fetch.
			apt := packageClient(asWeb)
			apt.Get("/repos/" + repo.name + "/key.asc").AssertStatus(http.StatusOK)
			for _, distribution := range tt.readable {
				pkg := repo.addPackage(t, api, distribution)
				apt.Get(repo.inRelease(distribution)).AssertStatus(http.StatusOK)
				apt.Get(pkg).AssertStatus(http.StatusOK)
			}
			for _, distribution := range tt.denied {
				pkg := repo.addPackage(t, api, distribution)
				apt.Get(repo.inRelease(distribution)).AssertStatus(http.StatusNotFound)
				apt.Get(pkg).AssertStatus(http.StatusNotFound)
			}

			// 3. The API.
			assert.Empty(t, repositoriesNamed(asWeb, repo.name))
			asWeb.Get(repositoriesPath + "/" + repo.id.String()).AssertProblemType(repositoryNotFound)
		})
	}
}

// TestTemplates_Public reads distributions without credentials, with the policies that make them public. In each
// case:
//
//  1. Create a repository with a package in each of stable, testing and unstable, and the policy. Then create the
//     distribution later, with a package too.
//  2. Without credentials, fetch the public key, and the InRelease and the package of each distribution that the
//     policy names, among them later if it names all: 200. Those of the others: 401.
func TestTemplates_Public(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	key := addSigningKey(t, api)

	for _, tt := range []struct {
		template         string
		readable, denied []string
	}{
		{"public-one", []string{"stable"}, []string{"testing", "unstable", "later"}},
		{"public-several", []string{"stable", "testing"}, []string{"unstable", "later"}},
		{"public-all", []string{"stable", "testing", "unstable", "later"}, nil},
	} {
		t.Run(tt.template, func(t *testing.T) {
			t.Parallel()
			api := api.For(t)

			// 1. Create.
			repo := addRepository(api, tt.template, key)
			addTemplate(t, api, tt.template, templateIDs{repository: repo.id})
			repo.addDistributions(api, "later")

			// 2. Fetch.
			anonymous := api.Anonymous()
			anonymous.Get("/repos/" + repo.name + "/key.asc").AssertStatus(http.StatusOK)
			for _, distribution := range tt.readable {
				pkg := repo.addPackage(t, api, distribution)
				anonymous.Get(repo.inRelease(distribution)).AssertStatus(http.StatusOK)
				anonymous.Get(pkg).AssertStatus(http.StatusOK)
			}
			for _, distribution := range tt.denied {
				pkg := repo.addPackage(t, api, distribution)
				anonymous.Get(repo.inRelease(distribution)).AssertStatus(http.StatusUnauthorized)
				anonymous.Get(pkg).AssertStatus(http.StatusUnauthorized)
			}
		})
	}
}
