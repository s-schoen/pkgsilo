// End-to-end tests of the package endpoints and tools: each test drives the whole app through /api/v1 and /mcp,
// as cmd/main.go serves it, on a fresh database. The doc comment of each test lists its steps in order, each with
// the result it expects; the numbered comments in the test mark where each step starts.
package package_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	groupapi "pkgsilo/feature/group/api"
	identityapi "pkgsilo/feature/identity/api"
	packageapi "pkgsilo/feature/package/api"
	permissionapi "pkgsilo/feature/permission/api"
	repositoryapi "pkgsilo/feature/repository/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
	"pkgsilo/test/packagetest"
)

// The problem types of the package endpoints, written out independently of the code: clients tell problems apart
// by them, so a changed slug, title or status must fail these tests.
var (
	repositoryNotFound = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	packageNotFound = envelope.DefineProblemType("package-not-found", "Package not found", http.StatusNotFound)
	packageExists   = envelope.DefineProblemType("package-exists", "Package exists", http.StatusConflict)
	packageTooLarge = envelope.DefineProblemType(
		"package-too-large", "Package too large", http.StatusRequestEntityTooLarge)
	invalidPackage = envelope.DefineProblemType(
		"invalid-package", "Invalid package", http.StatusUnprocessableEntity)
	unsupportedMediaType = envelope.ProblemType{
		Type: "about:blank", Title: "Unsupported Media Type", Status: http.StatusUnsupportedMediaType,
	}
	forbidden            = envelope.ProblemType{Type: "about:blank", Title: "Forbidden", Status: http.StatusForbidden}
	distributionNotFound = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound)
	packageNotPublished = envelope.DefineProblemType(
		"package-not-published", "Package not published", http.StatusNotFound)
	invalidBody = envelope.DefineProblemType("invalid-body", "Invalid request body", http.StatusUnprocessableEntity)
)

// The tool errors of the package tools, written out independently of the code, like the problem types.
var (
	errPackageNotFound = mcpserver.DefineError("package_not_found",
		"The repository has no package with this ID, or the policies do not allow you to read it.")
	errPackageNotPublished = mcpserver.DefineError("package_not_published",
		"The package is not published in this distribution.")
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name, or the policies do not allow you to read its "+
			"distributions.")
	errForbidden = mcpserver.DefineError("forbidden", "The policies do not allow this action.")
)

// The actions that a package's allowedActions can hold, all of which the administrators group allows, written out
// independently of the code: clients rely on their names. package:publish needs a distribution in the repository,
// and package:unpublish one that holds the package.
var (
	unpublishedActions = []packageapi.PackageAction{
		"package:delete", "package:readDependencies", "package:download",
	}
	publishableActions = []packageapi.PackageAction{
		"package:delete", "package:readDependencies", "package:download", "package:publish",
	}
	allActions = []packageapi.PackageAction{
		"package:delete", "package:readDependencies", "package:download", "package:publish", "package:unpublish",
	}
)

type pkg = packageapi.PackageResponse

// createRepository creates a repository with the given name and format and returns the path of its packages.
func createRepository(api *apitest.Client, name, format string) string {
	created := api.Post("/api/v1/repositories", `{"name":"`+name+`","format":"`+format+`"}`).
		DecodeResource[repositoryapi.RepositoryResponse](http.StatusCreated)

	return "/api/v1/repositories/" + created.ID.String() + "/packages"
}

// createDistributions creates distributions with the given names in the repository whose packages are at path.
func createDistributions(api *apitest.Client, path string, names ...string) {
	for _, name := range names {
		api.Post(strings.TrimSuffix(path, "/packages")+"/distributions", `{"name":"`+name+`"}`).
			AssertStatus(http.StatusCreated)
	}
}

// upload uploads the file to the packages at path with the content type.
func upload(t *testing.T, api *apitest.Client, path, contentType string, file []byte) *apitest.Response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(file))
	req.Header.Set("Content-Type", contentType)

	return api.Do(req)
}

// detail returns the detail of the problem response.
func detail(t *testing.T, res *apitest.Response) string {
	t.Helper()
	var problem struct {
		Detail string `json:"detail"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &problem))

	return problem.Detail
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TestPackages_Upload uploads a package into a deb and an rpm repository, as admin:
//
//  1. Create the repositories internal (deb) and public (rpm).
//  2. Upload a deb into internal, as application/octet-stream: 201, with its Location, the fields read from the
//     file and the server's, in no distribution, and every action allowed but publishing, since internal has no
//     distribution.
//  3. Get it: the same package.
//  4. Download it: the same bytes, as application/vnd.debian.binary-package, an attachment with its filename,
//     with its Content-Length.
//  5. Upload an rpm with an epoch into public, as application/x-rpm: 201, with the canonical version.
//  6. Download it: the same bytes, as application/x-rpm.
func TestPackages_Upload(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create the repositories.
	internal := createRepository(api, "internal", "deb")
	public := createRepository(api, "public", "rpm")

	// 2. Upload a deb.
	deb := packagetest.Deb{Name: "hello", Version: "0:2.10-3", Architecture: "amd64", Fields: []packagetest.Field{
		{Name: "Maintainer", Value: "Jane Doe <jane@example.com>"},
		{Name: "Homepage", Value: "https://example.com/hello"},
		{Name: "Description", Value: "Says hello\n to the world."},
	}}.Build(t)
	res := upload(t, api, internal, "application/octet-stream", deb)
	hello := res.DecodeResource[pkg](http.StatusCreated)
	helloPath := internal + "/" + hello.ID.String()
	assert.Equal(t, helloPath, res.Header().Get("Location"))
	assert.Equal(t, envelope.Visible("hello"), hello.Name)
	assert.Equal(t, envelope.Visible("2.10-3"), hello.Version)
	assert.Equal(t, envelope.Visible("amd64"), hello.Architecture)
	assert.Equal(t, envelope.Visible("hello_2.10-3_amd64.deb"), hello.Filename)
	assert.Equal(t, envelope.Visible(int64(len(deb))), hello.Size)
	assert.Equal(t, envelope.Visible(sha256Hex(deb)), hello.SHA256)
	assert.Equal(t, envelope.Visible("Says hello"), hello.Summary)
	assert.Equal(t, envelope.Visible("to the world."), hello.Description)
	assert.Equal(t, envelope.Visible("Jane Doe <jane@example.com>"), hello.Maintainer)
	assert.Equal(t, envelope.Visible("https://example.com/hello"), hello.Homepage)
	assert.True(t, hello.CreatedBy.Visible)
	assert.True(t, hello.CreatedAt.Visible)
	assert.Equal(t, envelope.Visible([]string{}), hello.Distributions)
	assert.Equal(t, envelope.Visible(unpublishedActions), hello.AllowedActions)

	// 3. Get.
	assert.Equal(t, hello, api.Get(helloPath).DecodeResource[pkg](http.StatusOK))

	// 4. Download.
	file := api.Get(helloPath + "/file")
	file.AssertStatus(http.StatusOK)
	assert.Equal(t, deb, file.Body.Bytes())
	assert.Equal(t, "application/vnd.debian.binary-package", file.Header().Get("Content-Type"))
	assert.Equal(t, "attachment; filename=hello_2.10-3_amd64.deb", file.Header().Get("Content-Disposition"))
	assert.Equal(t, strconv.Itoa(len(deb)), file.Header().Get("Content-Length"))

	// 5. Upload an rpm.
	rpm := packagetest.Rpm{
		Name: "hello", Epoch: new(uint32(1)), Version: "2.10", Release: "3", Architecture: "x86_64",
	}.Build(t)
	helloRPM := upload(t, api, public, "application/x-rpm", rpm).DecodeResource[pkg](http.StatusCreated)
	assert.Equal(t, envelope.Visible("1:2.10-3"), helloRPM.Version)
	assert.Equal(t, envelope.Visible("hello-2.10-3.x86_64.rpm"), helloRPM.Filename)

	// 6. Download the rpm.
	file = api.Get(public + "/" + helloRPM.ID.String() + "/file")
	file.AssertStatus(http.StatusOK)
	assert.Equal(t, rpm, file.Body.Bytes())
	assert.Equal(t, "application/x-rpm", file.Header().Get("Content-Type"))
}

// TestPackages_Reupload uploads a package again, as admin:
//
//  1. Create internal (deb) and upload hello 1.0-1.
//  2. Upload the same bytes again, as application/vnd.debian.binary-package: 200, with the same package.
//  3. Upload other bytes for hello 0:1.0-1, which is the same version: package-exists. The package is
//     unchanged.
//  4. Upload hello 1.0-2 and hello 1.0-1 for arm64: 201 each, as new packages.
func TestPackages_Reupload(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	deb := packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t)
	hello := upload(t, api, internal, "application/octet-stream", deb).DecodeResource[pkg](http.StatusCreated)

	// 2. Same bytes.
	again := upload(t, api, internal, "application/vnd.debian.binary-package", deb).DecodeResource[pkg](http.StatusOK)
	assert.Equal(t, hello, again)

	// 3. Other bytes.
	other := packagetest.Deb{Name: "hello", Version: "0:1.0-1", Architecture: "amd64", Fields: []packagetest.Field{
		{Name: "Maintainer", Value: "Someone Else <else@example.com>"},
	}}.Build(t)
	res := upload(t, api, internal, "application/octet-stream", other)
	res.AssertProblemType(packageExists)
	assert.Equal(t, hello, api.Get(internal + "/" + hello.ID.String()).DecodeResource[pkg](http.StatusOK))
	file := api.Get(internal + "/" + hello.ID.String() + "/file")
	assert.Equal(t, deb, file.Body.Bytes())

	// 4. Other versions and architectures.
	upload(t, api, internal, "application/octet-stream", packagetest.NewDeb("hello", "1.0-2", "amd64").Build(t)).
		AssertStatus(http.StatusCreated)
	upload(t, api, internal, "application/octet-stream", packagetest.NewDeb("hello", "1.0-1", "arm64").Build(t)).
		AssertStatus(http.StatusCreated)
}

// TestPackages_Rejected uploads what isn't a package of the repository, as admin:
//
//  1. Create internal (deb) and public (rpm).
//  2. Upload an rpm into internal: invalid-package, whose detail names the deb format. Upload a deb into public:
//     invalid-package, naming the rpm format.
//  3. Upload a deb with a name that Debian forbids: invalid-package, naming the name.
//  4. Upload a body one byte larger than the largest package: package-too-large.
//  5. Upload a deb as application/x-www-form-urlencoded, which curl --data-binary sends by default: 415, whose
//     detail names the media types.
//  6. Upload into a repository that doesn't exist: repository-not-found. Get and download a package that
//     doesn't exist: package-not-found.
func TestPackages_Rejected(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create the repositories.
	internal := createRepository(api, "internal", "deb")
	public := createRepository(api, "public", "rpm")
	deb := packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t)

	// 2. Wrong format.
	res := upload(t, api, internal, "application/octet-stream", packagetest.NewRpm("hello", "1.0", "1", "noarch").Build(t))
	res.AssertProblemType(invalidPackage)
	assert.Contains(t, detail(t, res), "invalid deb package")
	res = upload(t, api, public, "application/octet-stream", deb)
	res.AssertProblemType(invalidPackage)
	assert.Contains(t, detail(t, res), "invalid rpm package")

	// 3. Bad name.
	res = upload(t, api, internal, "application/octet-stream", packagetest.NewDeb("Hello_World", "1.0", "all").Build(t))
	res.AssertProblemType(invalidPackage)
	assert.Contains(t, detail(t, res), "Hello_World")

	// 4. Too large.
	upload(t, api, internal, "application/octet-stream", make([]byte, apptest.MaxPackageSize+1)).
		AssertProblemType(packageTooLarge)

	// 5. Wrong content type.
	res = upload(t, api, internal, "application/x-www-form-urlencoded", deb)
	res.AssertProblemType(unsupportedMediaType)
	assert.Contains(t, detail(t, res), "application/octet-stream")

	// 6. Missing repository and package.
	missing := "/api/v1/repositories/" + uuid.NewV4().String() + "/packages"
	upload(t, api, missing, "application/octet-stream", deb).AssertProblemType(repositoryNotFound)
	api.Get(internal + "/" + uuid.NewV4().String()).AssertProblemType(packageNotFound)
	api.Get(internal + "/" + uuid.NewV4().String() + "/file").AssertProblemType(packageNotFound)
}

// TestPackages_ByPolicy uploads, reads and downloads packages as ada, an identity outside the administrators
// group, with policies that admin adds:
//
//  1. Create ada and internal (deb). As admin, upload bob-tools.
//  2. As ada, upload into internal: repository-not-found, since ada may read no repository.
//  3. Let ada read internal and create packages whose name starts with ada-. The permissions endpoint lists
//     package:create. Upload bob-hello: 403. Upload ada-hello: 201, with only its ID, since ada may read no
//     package.
//  4. As ada, get bob-tools: package-not-found.
//  5. Let ada read packages in internal and their names. Get ada-hello: only its name, and no action allowed.
//     Download it: 403.
//  6. Let ada download packages. Download ada-hello: 200.
func TestPackages_ByPolicy(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	internal := createRepository(api, "internal", "deb")
	repositoryID := internal[len("/api/v1/repositories/") : len(internal)-len("/packages")]
	bobTools := upload(t, api, internal, "application/octet-stream",
		packagetest.NewDeb("bob-tools", "1.0", "all").Build(t)).DecodeResource[pkg](http.StatusCreated)

	// 2. Hidden repository.
	upload(t, asAda, internal, "application/octet-stream", packagetest.NewDeb("ada-hello", "1.0", "all").Build(t)).
		AssertProblemType(repositoryNotFound)

	// 3. Create by name.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read", resource);`)
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:create", `+
		`resource in Repository::"`+repositoryID+`") when { resource.name like "ada-*" };`)
	permissions := asAda.Get("/api/v1/identities/me/permissions").
		DecodeResource[permissionapi.PermissionsResponse](http.StatusOK)
	assert.Contains(t, permissions.AllowedActions.Value, "package:create")
	upload(t, asAda, internal, "application/octet-stream", packagetest.NewDeb("bob-hello", "1.0", "all").Build(t)).
		AssertProblemType(forbidden)
	adaDeb := packagetest.NewDeb("ada-hello", "1.0", "all").Build(t)
	adaHello := upload(t, asAda, internal, "application/octet-stream", adaDeb).DecodeResource[pkg](http.StatusCreated)
	assert.Equal(t, pkg{ID: adaHello.ID}, adaHello)
	adaHelloPath := internal + "/" + adaHello.ID.String()

	// 4. Hidden package.
	asAda.Get(internal + "/" + bobTools.ID.String()).AssertProblemType(packageNotFound)

	// 5. Read.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action in [Action::"package:read", `+
		`Action::"package:read:name"], resource in Repository::"`+repositoryID+`");`)
	assert.Equal(t, pkg{
		ID: adaHello.ID, Name: envelope.Visible("ada-hello"),
		AllowedActions: envelope.Visible([]packageapi.PackageAction{}),
	}, asAda.Get(adaHelloPath).DecodeResource[pkg](http.StatusOK))
	asAda.Get(adaHelloPath + "/file").AssertProblemType(forbidden)

	// 6. Download.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:download", resource);`)
	file := asAda.Get(adaHelloPath + "/file")
	file.AssertStatus(http.StatusOK)
	assert.Equal(t, adaDeb, file.Body.Bytes())
}

// addPolicy creates a policy with the given source, under a name of its own, through the client.
func addPolicy(t *testing.T, api *apitest.Client, source string) {
	t.Helper()

	body, err := json.Marshal(map[string]string{"name": uuid.NewV4().String(), "source": source})
	require.NoError(t, err)
	api.Post("/api/v1/policies", string(body)).AssertStatus(http.StatusCreated)
}

// TestPackages_Dependencies reads the dependencies of packages of both formats, over the API and the tools:
//
//  1. Create debs (deb) and rpms (rpm). As admin, upload hello, which states dependencies, and bare, which states
//     none, into debs, and toolbox into rpms.
//  2. Get the dependencies of hello: grouped by kind. Those of bare: none. Those of toolbox: grouped by kind, without
//     those on rpmlib. package_list_dependencies returns the same.
//  3. As ada, an identity outside the administrators group that may read debs, but no package in it, get the
//     dependencies of hello: package-not-found, and package_not_found from the tool.
//  4. Let ada read the packages, but none of their fields. Get toolbox: only its ID, and no action allowed. Get its
//     dependencies: 403, and forbidden from the tool, since toolbox provides itself, with the name, version and
//     architecture that ada may not read. Those of hello: 403.
//  5. Let ada read the dependencies of the packages in debs, but not download them. Get hello: only its ID, and
//     package:readDependencies allowed. Get its dependencies: the same as admin's. Those of toolbox: 403.
//  6. Get the dependencies of a package that doesn't exist: package-not-found.
func TestPackages_Dependencies(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	type dependencies = packageapi.PackageDependenciesResponse

	// 1. Upload.
	ada, asAda := apptest.NewIdentity(api, "ada")
	debs := createRepository(api, "debs", "deb")
	rpms := createRepository(api, "rpms", "rpm")
	repositoryID := debs[len("/api/v1/repositories/") : len(debs)-len("/packages")]
	helloDeb := packagetest.NewDeb("hello", "1.0", "amd64")
	helloDeb.Fields = append(helloDeb.Fields,
		packagetest.Field{Name: "Provides", Value: "greeter (= 1.0)"},
		packagetest.Field{Name: "Depends", Value: "libc6 (>= 2.34),\n default-mta | mail-transport-agent"})
	hello := upload(t, api, debs, "application/octet-stream", helloDeb.Build(t)).DecodeResource[pkg](http.StatusCreated)
	bare := upload(t, api, debs, "application/octet-stream", packagetest.NewDeb("bare", "1.0", "all").Build(t)).
		DecodeResource[pkg](http.StatusCreated)
	toolboxRPM, err := os.ReadFile(filepath.Join("..", "..", "core", "packagefile", "rpm", "testdata", "toolbox.rpm"))
	require.NoError(t, err)
	toolbox := upload(t, api, rpms, "application/octet-stream", toolboxRPM).DecodeResource[pkg](http.StatusCreated)

	// 2. Read.
	helloPath := debs + "/" + hello.ID.String() + "/dependencies"
	helloArgs := `{"repositoryId":"` + repositoryID + `","id":"` + hello.ID.String() + `"}`
	toolboxArgs := `{"repositoryId":"` + rpms[len("/api/v1/repositories/"):len(rpms)-len("/packages")] +
		`","id":"` + toolbox.ID.String() + `"}`
	want := dependencies{Dependencies: envelope.Visible([]packageapi.DependencyGroupResponse{
		{Kind: "depends", Items: []string{"libc6 (>= 2.34)", "default-mta | mail-transport-agent"}},
		{Kind: "provides", Items: []string{"greeter (= 1.0)"}},
	})}
	assert.Equal(t, want, api.Get(helloPath).DecodeResource[dependencies](http.StatusOK))
	assert.Equal(t, want, apptest.MCP(t, api).Call("package_list_dependencies", helloArgs).Decode[dependencies]())
	assert.Equal(t, dependencies{Dependencies: envelope.Visible([]packageapi.DependencyGroupResponse{})},
		api.Get(debs + "/" + bare.ID.String() + "/dependencies").DecodeResource[dependencies](http.StatusOK))
	toolboxPath := rpms + "/" + toolbox.ID.String() + "/dependencies"
	ofToolbox := api.Get(toolboxPath).DecodeResource[dependencies](http.StatusOK).Dependencies.Value
	require.NotEmpty(t, ofToolbox)
	assert.Equal(t, packageapi.DependencyGroupResponse{Kind: "requires", Items: []string{
		"/bin/sh", "/usr/bin/toolbox", "/usr/share/toolbox/data", "config(toolbox) = 2:3.1-2", "coreutils",
		"greeting < 3", "grep", "hello >= 1:2.10", "shadow-utils",
	}}, ofToolbox[0])
	assert.Equal(t, packageapi.DependencyGroupResponse{Kind: "provides", Items: []string{
		"config(toolbox) = 2:3.1-2", "toolbox = 2:3.1-2", "toolbox(x86-64) = 2:3.1-2", "toolbox-cli", "toolkit = 3.1-2",
	}}, ofToolbox[len(ofToolbox)-1])

	// 3. Hidden package.
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read", resource);`)
	asAda.Get(helloPath).AssertProblemType(packageNotFound)
	apptest.MCP(t, asAda).Call("package_list_dependencies", helloArgs).AssertToolError(errPackageNotFound)

	// 4. Masked package.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:read", resource);`)
	assert.Equal(t, pkg{ID: toolbox.ID, AllowedActions: envelope.Visible([]packageapi.PackageAction{})},
		asAda.Get(rpms + "/" + toolbox.ID.String()).DecodeResource[pkg](http.StatusOK))
	asAda.Get(toolboxPath).AssertProblemType(forbidden)
	apptest.MCP(t, asAda).Call("package_list_dependencies", toolboxArgs).AssertToolError(errForbidden)
	asAda.Get(helloPath).AssertProblemType(forbidden)

	// 5. Readable dependencies.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:readDependencies", `+
		`resource in Repository::"`+repositoryID+`");`)
	assert.Equal(t, pkg{
		ID: hello.ID, AllowedActions: envelope.Visible([]packageapi.PackageAction{"package:readDependencies"}),
	}, asAda.Get(debs + "/" + hello.ID.String()).DecodeResource[pkg](http.StatusOK))
	assert.Equal(t, want, asAda.Get(helloPath).DecodeResource[dependencies](http.StatusOK))
	assert.Equal(t, want, apptest.MCP(t, asAda).Call("package_list_dependencies", helloArgs).Decode[dependencies]())
	asAda.Get(toolboxPath).AssertProblemType(forbidden)

	// 6. Missing package.
	api.Get(debs + "/" + uuid.NewV4().String() + "/dependencies").AssertProblemType(packageNotFound)
}

// TestPackages_MCP lists, gets, publishes and deletes packages through the package tools, as admin:
//
//  1. Create internal (deb) with the distribution stable, and upload hello 1.9 and hello 1.10 over the API.
//  2. List them with package_list, one per page: hello 1.10, then hello 1.9, as the API returns them.
//  3. Publish hello 1.9 into stable with package_publish, twice: empty output each time. Get it with
//     package_get: the package in stable, as the API returns it, with every action allowed.
//  4. List with distribution=stable: only hello 1.9.
//  5. Publish it into unstable: distribution_not_found. Take it out of stable with package_unpublish: empty
//     output. Again: package_not_published.
//  6. Delete it with package_delete. Get it: package_not_found. List: only hello 1.10.
func TestPackages_MCP(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	mcp := apptest.MCP(t, api)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	createDistributions(api, internal, "stable")
	repositoryID := internal[len("/api/v1/repositories/") : len(internal)-len("/packages")]
	hello19 := upload(t, api, internal, "application/octet-stream",
		packagetest.NewDeb("hello", "1.9", "amd64").Build(t)).DecodeResource[pkg](http.StatusCreated)
	hello110 := upload(t, api, internal, "application/octet-stream",
		packagetest.NewDeb("hello", "1.10", "amd64").Build(t)).DecodeResource[pkg](http.StatusCreated)

	// 2. List.
	type page = mcpserver.ListOutput[pkg]
	first := mcp.Call("package_list", `{"repositoryId":"`+repositoryID+`","limit":1}`).Decode[page]()
	assert.Equal(t, page{Items: []pkg{hello110}, NextOffset: new(1)}, first)
	second := mcp.Call("package_list", `{"repositoryId":"`+repositoryID+`","offset":1,"limit":1}`).Decode[page]()
	assert.Equal(t, page{Items: []pkg{hello19}}, second)

	// 3. Publish.
	helloArgs := `{"repositoryId":"` + repositoryID + `","id":"` + hello19.ID.String() + `"}`
	stableArgs := `{"repositoryId":"` + repositoryID + `","id":"` + hello19.ID.String() + `","distribution":"stable"}`
	mcp.Call("package_publish", stableArgs).AssertOutput(`{}`)
	mcp.Call("package_publish", stableArgs).AssertOutput(`{}`)
	published := mcp.Call("package_get", helloArgs).Decode[pkg]()
	assert.Equal(t, api.Get(internal + "/" + hello19.ID.String()).DecodeResource[pkg](http.StatusOK), published)
	assert.Equal(t, envelope.Visible([]string{"stable"}), published.Distributions)
	assert.Equal(t, envelope.Visible(allActions), published.AllowedActions)

	// 4. List a distribution.
	assert.Equal(t, page{Items: []pkg{published}},
		mcp.Call("package_list", `{"repositoryId":"`+repositoryID+`","distribution":"stable"}`).Decode[page]())

	// 5. Unpublish.
	mcp.Call("package_publish", strings.Replace(stableArgs, "stable", "unstable", 1)).
		AssertToolError(errDistributionNotFound)
	mcp.Call("package_unpublish", stableArgs).AssertOutput(`{}`)
	mcp.Call("package_unpublish", stableArgs).AssertToolError(errPackageNotPublished)

	// 6. Delete.
	mcp.Call("package_delete", helloArgs).AssertOutput(`{}`)
	mcp.Call("package_get", helloArgs).AssertToolError(errPackageNotFound)
	assert.Equal(t, page{Items: []pkg{hello110}},
		mcp.Call("package_list", `{"repositoryId":"`+repositoryID+`"}`).Decode[page]())
}

// ids returns the IDs of the packages, in order.
func ids(packages []pkg) []uuid.UUID {
	ids := make([]uuid.UUID, len(packages))
	for i, p := range packages {
		ids[i] = p.ID
	}

	return ids
}

// TestPackages_List lists the packages of a repository, as admin:
//
//  1. Create internal (deb) and public (rpm). Upload into internal hello 1.9-1, hello 1.10-1 for amd64 and
//     arm64, hello 1:0.1, hello 1.10~rc1-1 and bye 2.0, and into public hello 1.10-1.
//  2. List internal: bye, then hello 1:0.1, 1.10-1 amd64, 1.10-1 arm64, 1.10~rc1-1 and 1.9-1, as dpkg orders
//     versions, without public's package.
//  3. List it two at a time: the same order, with the next offset on every page but the last.
//  4. List with name=hello: every hello. With architecture=arm64: hello 1.10-1 arm64. With both name=bye and
//     architecture=arm64: nothing.
//  5. List public: its hello. List a repository that doesn't exist: repository-not-found.
func TestPackages_List(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	public := createRepository(api, "public", "rpm")
	uploadDeb := func(name, version, architecture string) uuid.UUID {
		return upload(t, api, internal, "application/octet-stream",
			packagetest.NewDeb(name, version, architecture).Build(t)).DecodeResource[pkg](http.StatusCreated).ID
	}
	hello19 := uploadDeb("hello", "1.9-1", "amd64")
	hello110 := uploadDeb("hello", "1.10-1", "amd64")
	hello110ARM := uploadDeb("hello", "1.10-1", "arm64")
	helloEpoch := uploadDeb("hello", "1:0.1", "amd64")
	helloRC := uploadDeb("hello", "1.10~rc1-1", "amd64")
	bye := uploadDeb("bye", "2.0", "all")
	publicHello := upload(t, api, public, "application/octet-stream",
		packagetest.NewRpm("hello", "1.10", "1", "x86_64").Build(t)).DecodeResource[pkg](http.StatusCreated).ID

	// 2. List.
	want := []uuid.UUID{bye, helloEpoch, hello110, hello110ARM, helloRC, hello19}
	all := api.Get(internal).DecodeCollection[pkg](http.StatusOK)
	assert.Equal(t, want, ids(all.Data))
	assert.Equal(t, envelope.Visible(unpublishedActions), all.Data[0].AllowedActions)

	// 3. Pages.
	for offset := 0; offset < len(want); offset += 2 {
		page := api.Get(internal + "?limit=2&offset=" + strconv.Itoa(offset)).DecodeCollection[pkg](http.StatusOK)
		assert.Equal(t, want[offset:offset+2], ids(page.Data), "offset %d", offset)
		if offset+2 < len(want) {
			assert.Equal(t, new(offset+2), page.Pagination.NextOffset, "offset %d", offset)
		} else {
			assert.Nil(t, page.Pagination.NextOffset, "the last page")
		}
	}

	// 4. Filters.
	assert.Equal(t, want[1:], ids(api.Get(internal + "?name=hello").DecodeCollection[pkg](http.StatusOK).Data))
	assert.Equal(t, []uuid.UUID{hello110ARM},
		ids(api.Get(internal + "?architecture=arm64").DecodeCollection[pkg](http.StatusOK).Data))
	assert.Empty(t, api.Get(internal + "?name=bye&architecture=arm64").DecodeCollection[pkg](http.StatusOK).Data)

	// 5. Other repositories.
	assert.Equal(t, []uuid.UUID{publicHello}, ids(api.Get(public).DecodeCollection[pkg](http.StatusOK).Data))
	api.Get("/api/v1/repositories/" + uuid.NewV4().String() + "/packages").AssertProblemType(repositoryNotFound)
}

// TestPackages_ListByPolicy lists and deletes packages as ada, an identity outside the administrators group, with
// policies that admin adds:
//
//  1. Create ada and internal (deb). As admin, upload ada-hello, ada-tools and bob-tools, each for all and
//     amd64.
//  2. As ada, list internal: repository-not-found, since ada may read no repository.
//  3. Let ada read internal and its packages except bob's, and the names of ada's packages. List: ada's
//     packages, by name and architecture, without bob-tools. Each holds only its name and no allowed action.
//  4. List with name=ada-tools: ada-tools for all and amd64. Let ada read bob-tools too: listing with
//     name=bob-tools finds nothing, since ada may read its package but not its name.
//  5. List with architecture=amd64: nothing, since ada may read no architecture.
//  6. Delete ada-hello: 403. Let ada delete ada's packages. Delete ada-hello for all: 204. Delete bob-tools: 403.
func TestPackages_ListByPolicy(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	internal := createRepository(api, "internal", "deb")
	repositoryID := internal[len("/api/v1/repositories/") : len(internal)-len("/packages")]
	uploaded := map[string]uuid.UUID{}
	for _, name := range []string{"ada-hello", "ada-tools", "bob-tools"} {
		for _, architecture := range []string{"all", "amd64"} {
			uploaded[name+" "+architecture] = upload(t, api, internal, "application/octet-stream",
				packagetest.NewDeb(name, "1.0", architecture).Build(t)).DecodeResource[pkg](http.StatusCreated).ID
		}
	}

	// 2. Hidden repository.
	asAda.Get(internal).AssertProblemType(repositoryNotFound)

	// 3. Read.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read", resource);`)
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:read", `+
		`resource in Repository::"`+repositoryID+`") unless { resource.name like "bob-*" };`)
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:read:name", `+
		`resource) when { resource.name like "ada-*" };`)
	got := asAda.Get(internal).DecodeCollection[pkg](http.StatusOK).Data
	assert.Equal(t, []uuid.UUID{
		uploaded["ada-hello all"], uploaded["ada-hello amd64"], uploaded["ada-tools all"], uploaded["ada-tools amd64"],
	}, ids(got))
	assert.Equal(t, pkg{
		ID: uploaded["ada-hello all"], Name: envelope.Visible("ada-hello"),
		AllowedActions: envelope.Visible([]packageapi.PackageAction{}),
	}, got[0])

	// 4. Name filter.
	assert.Equal(t, []uuid.UUID{uploaded["ada-tools all"], uploaded["ada-tools amd64"]},
		ids(asAda.Get(internal + "?name=ada-tools").DecodeCollection[pkg](http.StatusOK).Data))
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:read", `+
		`resource) when { resource.name == "bob-tools" };`)
	assert.Len(t, asAda.Get(internal).DecodeCollection[pkg](http.StatusOK).Data, 6, "bob-tools is readable")
	assert.Empty(t, asAda.Get(internal + "?name=bob-tools").DecodeCollection[pkg](http.StatusOK).Data)

	// 5. Architecture filter.
	assert.Empty(t, asAda.Get(internal + "?architecture=amd64").DecodeCollection[pkg](http.StatusOK).Data)

	// 6. Delete.
	adaHelloPath := internal + "/" + uploaded["ada-hello all"].String()
	asAda.Delete(adaHelloPath).AssertProblemType(forbidden)
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:delete", `+
		`resource) when { resource.name like "ada-*" };`)
	asAda.Delete(adaHelloPath).AssertNoContent()
	asAda.Delete(internal + "/" + uploaded["bob-tools all"].String()).AssertProblemType(forbidden)
}

// TestPackages_Delete deletes packages and a repository, as admin, and checks the storage directory:
//
//  1. Create internal and other (deb). Upload hello and bye into internal, and hello into other: each has its
//     file at <repositoryID>/<packageID> in the storage directory.
//  2. Delete internal's hello: 204. Get it and download it: package-not-found. Its file is gone, and bye's
//     stays. Delete it again: package-not-found.
//  3. Delete internal: 204. Its packages and their files are gone, other's hello and its file stay.
func TestPackages_Delete(t *testing.T) {
	t.Parallel()
	api, storageDir := apptest.NewWithStorage(t)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	other := createRepository(api, "other", "deb")
	uploadDeb := func(path, name string) string {
		id := upload(t, api, path, "application/octet-stream",
			packagetest.NewDeb(name, "1.0", "all").Build(t)).DecodeResource[pkg](http.StatusCreated).ID

		return path + "/" + id.String()
	}
	helloPath, byePath, otherHelloPath := uploadDeb(internal, "hello"), uploadDeb(internal, "bye"),
		uploadDeb(other, "hello")
	// file returns the path of the file of the package at path in the storage directory.
	file := func(path string) string {
		repositoryID, packageID, _ := strings.Cut(strings.TrimPrefix(path, "/api/v1/repositories/"), "/packages/")
		return filepath.Join(storageDir, repositoryID, packageID)
	}
	for _, path := range []string{helloPath, byePath, otherHelloPath} {
		assert.FileExists(t, file(path))
	}

	// 2. Delete a package.
	api.Delete(helloPath).AssertNoContent()
	api.Get(helloPath).AssertProblemType(packageNotFound)
	api.Get(helloPath + "/file").AssertProblemType(packageNotFound)
	assert.NoFileExists(t, file(helloPath))
	assert.FileExists(t, file(byePath))
	api.Delete(helloPath).AssertProblemType(packageNotFound)

	// 3. Delete the repository.
	api.Delete(strings.TrimSuffix(internal, "/packages")).AssertNoContent()
	api.Get(byePath).AssertProblemType(repositoryNotFound)
	assert.NoDirExists(t, filepath.Dir(file(byePath)))
	api.Get(otherHelloPath).AssertStatus(http.StatusOK)
	assert.FileExists(t, file(otherHelloPath))
}

// publishersOf returns who published the package at path into each of its distributions, as the client sees it, and
// checks that each publication has a time.
func publishersOf(t *testing.T, api *apitest.Client, path string) map[string]uuid.UUID {
	t.Helper()

	publishers := map[string]uuid.UUID{}
	for _, p := range api.Get(path).DecodeResource[pkg](http.StatusOK).Publications.Value {
		require.NotNil(t, p.CreatedBy, p.Distribution)
		require.NotNil(t, p.CreatedAt, p.Distribution)
		assert.WithinDuration(t, time.Now(), *p.CreatedAt, time.Minute)
		publishers[p.Distribution] = *p.CreatedBy
	}

	return publishers
}

// TestPackages_Publishers tells who published a package into which distribution:
//
//  1. As admin, create ada, who may do everything, and internal (deb) with the distributions stable and testing.
//     Upload hello 1.0 into testing: published by admin.
//  2. As ada, publish it into stable, and into testing again: stable by ada, testing still by admin. MCP and the list
//     tell the same.
//  3. As admin, unpublish it from stable and publish it again: stable by admin.
//  4. As ada, upload the same bytes into testing and stable after unpublishing it from testing: 200, testing by ada,
//     stable still by admin.
//  5. Forbid ada reading distributions: neither distributions nor publications.
func TestPackages_Publishers(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Upload.
	admin := api.Get("/api/v1/identities/me").DecodeResource[identityapi.IdentityResponse](http.StatusOK).ID
	ada, asAda := apptest.NewIdentity(api, "ada")
	addPolicy(t, api, `permit (principal == Identity::"`+ada.ID.String()+`", action, resource);`)
	internal := createRepository(api, "internal", "deb")
	createDistributions(api, internal, "stable", "testing")
	deb := packagetest.NewDeb("hello", "1.0", "amd64").Build(t)
	path := internal + "/" + upload(t, api, internal+"?distribution=testing", "application/octet-stream", deb).
		DecodeResource[pkg](http.StatusCreated).ID.String()
	assert.Equal(t, map[string]uuid.UUID{"testing": admin}, publishersOf(t, api, path))

	// 2. Publish as another identity.
	asAda.Put(path+"/distributions/stable", "").AssertNoContent()
	asAda.Put(path+"/distributions/testing", "").AssertNoContent()
	assert.Equal(t, map[string]uuid.UUID{"stable": ada.ID, "testing": admin}, publishersOf(t, api, path))
	got := api.Get(path).DecodeResource[pkg](http.StatusOK)
	assert.Equal(t, []pkg{got}, api.Get(internal).DecodeCollection[pkg](http.StatusOK).Data)
	repositoryID := internal[len("/api/v1/repositories/") : len(internal)-len("/packages")]
	assert.Equal(t, got, apptest.MCP(t, api).
		Call("package_get", `{"repositoryId":"`+repositoryID+`","id":"`+got.ID.String()+`"}`).Decode[pkg]())

	// 3. Unpublish and publish again.
	api.Delete(path + "/distributions/stable").AssertNoContent()
	api.Put(path+"/distributions/stable", "").AssertNoContent()
	assert.Equal(t, map[string]uuid.UUID{"stable": admin, "testing": admin}, publishersOf(t, api, path))

	// 4. Upload again.
	api.Delete(path + "/distributions/testing").AssertNoContent()
	again := upload(t, asAda, internal+"?distribution=testing&distribution=stable", "application/octet-stream", deb).
		DecodeResource[pkg](http.StatusOK)
	assert.Equal(t, map[string]uuid.UUID{"stable": admin, "testing": ada.ID}, publishersOf(t, api, path))
	assert.Equal(t, api.Get(path).DecodeResource[pkg](http.StatusOK), again)

	// 5. Hide the distributions.
	addPolicy(t, api, `forbid (principal == Identity::"`+ada.ID.String()+
		`", action == Action::"package:read:distributions", resource);`)
	hidden := asAda.Get(path).DecodeResource[pkg](http.StatusOK)
	assert.False(t, hidden.Distributions.Visible)
	assert.False(t, hidden.Publications.Visible)
}

// distributionsOf returns the distributions of the package at path, as the client sees them.
func distributionsOf(api *apitest.Client, path string) envelope.Field[[]string] {
	return api.Get(path).DecodeResource[pkg](http.StatusOK).Distributions
}

// TestPackages_Publish publishes packages into distributions and takes them out, as admin:
//
//  1. Create internal (deb) with the distributions stable and testing, and upload hello 1.0: in no
//     distribution, with package:publish allowed but not package:unpublish.
//  2. Publish it into testing, twice: 204 each. Get it: in testing, with every action allowed.
//  3. Publish it into stable: 204. Get it: in stable and testing, in order.
//  4. Upload hello 1.1 into testing and testing again: 201, in testing. List with distribution=testing: hello 1.1
//     and 1.0. With distribution=stable: hello 1.0.
//  5. Take hello 1.0 out of testing: 204. Again: package-not-published. Get it: in stable.
//  6. Publish into unstable, take out of unstable, and upload bye into stable and unstable: distribution-not-found
//     each. bye isn't stored.
//  7. Upload hello 1.1 again, the same bytes, into stable: 200, in stable and testing.
//  8. Delete testing: 204. hello 1.1 stays, in stable only. Delete hello 1.0, which is published: 204.
func TestPackages_Publish(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	createDistributions(api, internal, "stable", "testing")
	hello := upload(t, api, internal, "application/octet-stream",
		packagetest.NewDeb("hello", "1.0", "amd64").Build(t)).DecodeResource[pkg](http.StatusCreated)
	helloPath := internal + "/" + hello.ID.String()
	assert.Equal(t, envelope.Visible([]string{}), hello.Distributions)
	assert.Equal(t, envelope.Visible(publishableActions), hello.AllowedActions)

	// 2. Publish.
	api.Put(helloPath+"/distributions/testing", "").AssertNoContent()
	api.Put(helloPath+"/distributions/testing", "").AssertNoContent()
	got := api.Get(helloPath).DecodeResource[pkg](http.StatusOK)
	assert.Equal(t, envelope.Visible([]string{"testing"}), got.Distributions)
	assert.Equal(t, envelope.Visible(allActions), got.AllowedActions)

	// 3. Publish into another.
	api.Put(helloPath+"/distributions/stable", "").AssertNoContent()
	assert.Equal(t, envelope.Visible([]string{"stable", "testing"}), distributionsOf(api, helloPath))

	// 4. Upload into a distribution.
	deb11 := packagetest.NewDeb("hello", "1.1", "amd64").Build(t)
	hello11 := upload(t, api, internal+"?distribution=testing&distribution=testing", "application/octet-stream",
		deb11).DecodeResource[pkg](http.StatusCreated)
	hello11Path := internal + "/" + hello11.ID.String()
	assert.Equal(t, envelope.Visible([]string{"testing"}), hello11.Distributions)
	assert.Equal(t, []uuid.UUID{hello11.ID, hello.ID},
		ids(api.Get(internal + "?distribution=testing").DecodeCollection[pkg](http.StatusOK).Data))
	assert.Equal(t, []uuid.UUID{hello.ID},
		ids(api.Get(internal + "?distribution=stable").DecodeCollection[pkg](http.StatusOK).Data))

	// 5. Unpublish.
	api.Delete(helloPath + "/distributions/testing").AssertNoContent()
	api.Delete(helloPath + "/distributions/testing").AssertProblemType(packageNotPublished)
	assert.Equal(t, envelope.Visible([]string{"stable"}), distributionsOf(api, helloPath))

	// 6. Missing distributions.
	api.Put(helloPath+"/distributions/unstable", "").AssertProblemType(distributionNotFound)
	api.Delete(helloPath + "/distributions/unstable").AssertProblemType(distributionNotFound)
	upload(t, api, internal+"?distribution=stable&distribution=unstable", "application/octet-stream",
		packagetest.NewDeb("bye", "1.0", "all").Build(t)).AssertProblemType(distributionNotFound)
	assert.Empty(t, api.Get(internal + "?name=bye").DecodeCollection[pkg](http.StatusOK).Data)

	// 7. Upload again.
	again := upload(t, api, internal+"?distribution=stable", "application/octet-stream", deb11).
		DecodeResource[pkg](http.StatusOK)
	assert.Equal(t, hello11.ID, again.ID)
	assert.Equal(t, envelope.Visible([]string{"stable", "testing"}), again.Distributions)
	assert.Equal(t, again, api.Get(hello11Path).DecodeResource[pkg](http.StatusOK))

	// 8. Delete a distribution, and a published package.
	api.Delete(strings.TrimSuffix(internal, "/packages") + "/distributions/testing").AssertNoContent()
	assert.Equal(t, envelope.Visible([]string{"stable"}), distributionsOf(api, hello11Path))
	api.Delete(helloPath).AssertNoContent()
	assert.Equal(t, []uuid.UUID{hello11.ID},
		ids(api.Get(internal + "?distribution=stable").DecodeCollection[pkg](http.StatusOK).Data))
}

// TestPackages_UpdatePublications publishes and unpublishes several packages of a distribution in one step, as
// admin:
//
//  1. Create internal (deb) with the distributions stable and testing. Upload hello 1.0 into testing, and hello
//     1.1 into the pool.
//  2. Publish both into stable: 204. Both are in stable, hello 1.0 in testing too. Again: 204.
//  3. Send no IDs: 422 invalid-body. Send hello 1.1 in both lists: 422 invalid-body.
//  4. Publish hello 1.1 into testing and unpublish a missing package: package-not-found. Into unstable:
//     distribution-not-found. Unpublish hello 1.0 and hello 1.1 from testing, which doesn't hold 1.1:
//     package-not-published. Nothing changed: hello 1.1 is in stable only, hello 1.0 in stable and testing.
//  5. With package_update_publications, publish hello 1.1 into testing and unpublish hello 1.0 from it: empty
//     output. hello 1.0 is in stable only, hello 1.1 in stable and testing. Again: package_not_published.
func TestPackages_UpdatePublications(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	createDistributions(api, internal, "stable", "testing")
	hello10 := upload(t, api, internal+"?distribution=testing", "application/octet-stream",
		packagetest.NewDeb("hello", "1.0", "amd64").Build(t)).DecodeResource[pkg](http.StatusCreated).ID.String()
	hello11 := upload(t, api, internal, "application/octet-stream",
		packagetest.NewDeb("hello", "1.1", "amd64").Build(t)).DecodeResource[pkg](http.StatusCreated).ID.String()
	publications := internal + "/publications"
	assertDistributions := func(hello10Distributions, hello11Distributions []string) {
		t.Helper()
		assert.Equal(t, envelope.Visible(hello10Distributions), distributionsOf(api, internal+"/"+hello10))
		assert.Equal(t, envelope.Visible(hello11Distributions), distributionsOf(api, internal+"/"+hello11))
	}

	// 2. Publish both.
	both := `{"distribution":"stable","publish":["` + hello10 + `","` + hello11 + `"]}`
	api.Post(publications, both).AssertNoContent()
	assertDistributions([]string{"stable", "testing"}, []string{"stable"})
	api.Post(publications, both).AssertNoContent()

	// 3. Invalid.
	api.Post(publications, `{"distribution":"stable"}`).AssertProblemType(invalidBody)
	api.Post(publications, `{"distribution":"stable","publish":["`+hello11+`"],"unpublish":["`+hello11+`"]}`).
		AssertProblemType(invalidBody)

	// 4. Nothing changes.
	api.Post(publications, `{"distribution":"testing","publish":["`+hello11+`"],"unpublish":["`+
		uuid.NewV4().String()+`"]}`).AssertProblemType(packageNotFound)
	api.Post(publications, `{"distribution":"unstable","publish":["`+hello11+`"]}`).
		AssertProblemType(distributionNotFound)
	api.Post(publications, `{"distribution":"testing","unpublish":["`+hello10+`","`+hello11+`"]}`).
		AssertProblemType(packageNotPublished)
	assertDistributions([]string{"stable", "testing"}, []string{"stable"})

	// 5. MCP.
	mcp := apptest.MCP(t, api)
	repositoryID := internal[len("/api/v1/repositories/") : len(internal)-len("/packages")]
	args := `{"repositoryId":"` + repositoryID + `","distribution":"testing","publish":["` + hello11 +
		`"],"unpublish":["` + hello10 + `"]}`
	mcp.Call("package_update_publications", args).AssertOutput(`{}`)
	assertDistributions([]string{"stable"}, []string{"stable", "testing"})
	mcp.Call("package_update_publications", args).AssertToolError(errPackageNotPublished)
}

// TestPackages_PublishByPolicy publishes packages as ada, an identity outside the administrators group, in the
// group ci, with policies that admin adds:
//
//  1. Create ada, the group ci with ada as its member, and internal (deb) with the distributions stable and
//     testing. As admin, upload hello 1.0 and hello 1.1~rc1.
//  2. Let ada read internal and its packages with their distributions, and let ci publish packages of internal
//     into testing only. The permissions endpoint lists package:publish. Get hello 1.0: package:publish allowed.
//     Publish it into testing: distribution-not-found, since ada may not read internal's distributions.
//  3. Let ada read internal's distributions. Publish hello 1.0 into testing: 204. Into stable: 403.
//  4. Let ci publish into stable too, but forbid publishing release candidates into stable. Publish hello 1.0
//     into stable: 204. hello 1.1~rc1 into stable: 403, into testing: 204.
//  5. Let ada unpublish from stable only. Get hello 1.0, in stable and testing: package:publish and
//     package:unpublish allowed. Get hello 1.1~rc1, in testing: only package:publish. Take hello 1.1~rc1 out of
//     testing: 403. Take hello 1.0 out of stable: 204.
//  6. Let ada create packages. Upload hello 1.2~rc1 into stable: 403, and nothing is stored. Into testing: 201.
func TestPackages_PublishByPolicy(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	ci := api.Post("/api/v1/groups", `{"name":"ci"}`).DecodeResource[groupapi.GroupResponse](http.StatusCreated)
	api.Put("/api/v1/groups/"+ci.ID.String()+"/members/"+ada.ID.String(), "").AssertNoContent()
	ciPrincipal := `Group::"` + ci.ID.String() + `"`
	internal := createRepository(api, "internal", "deb")
	repository := strings.TrimSuffix(internal, "/packages")
	inInternal := `resource in Repository::"` + strings.TrimPrefix(repository, "/api/v1/repositories/") + `"`
	createDistributions(api, internal, "stable", "testing")
	uploadDeb := func(version string) string {
		id := upload(t, api, internal, "application/octet-stream",
			packagetest.NewDeb("hello", version, "all").Build(t)).DecodeResource[pkg](http.StatusCreated).ID
		return internal + "/" + id.String()
	}
	hello, helloRC := uploadDeb("1.0"), uploadDeb("1.1~rc1")

	// 2. Publish into testing, without reading the distributions.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action in [Action::"repository:read", `+
		`Action::"package:read", Action::"package:read:distributions"], resource);`)
	addPolicy(t, api, `permit (principal in `+ciPrincipal+`, action == Action::"package:publish", `+inInternal+
		`) when { context.distribution == "testing" };`)
	permissions := asAda.Get("/api/v1/identities/me/permissions").
		DecodeResource[permissionapi.PermissionsResponse](http.StatusOK)
	assert.Contains(t, permissions.AllowedActions.Value, "package:publish")
	assert.Equal(t, envelope.Visible([]packageapi.PackageAction{}),
		asAda.Get(hello).DecodeResource[pkg](http.StatusOK).AllowedActions,
		"without reading the distributions, there is none to publish into")
	asAda.Put(hello+"/distributions/testing", "").AssertProblemType(distributionNotFound)

	// 3. Read the distributions.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:readDistributions", `+
		`resource);`)
	assert.Equal(t, envelope.Visible([]packageapi.PackageAction{"package:publish"}),
		asAda.Get(hello).DecodeResource[pkg](http.StatusOK).AllowedActions)
	asAda.Put(hello+"/distributions/testing", "").AssertNoContent()
	asAda.Put(hello+"/distributions/stable", "").AssertProblemType(forbidden)

	// 4. Stable without release candidates.
	addPolicy(t, api, `permit (principal in `+ciPrincipal+`, action == Action::"package:publish", `+inInternal+
		`) when { context.distribution == "stable" };`)
	addPolicy(t, api, `forbid (principal, action == Action::"package:publish", resource) `+
		`when { context.distribution == "stable" && resource.version like "*~rc*" };`)
	asAda.Put(hello+"/distributions/stable", "").AssertNoContent()
	asAda.Put(helloRC+"/distributions/stable", "").AssertProblemType(forbidden)
	asAda.Put(helloRC+"/distributions/testing", "").AssertNoContent()

	// 5. Unpublish from stable.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:unpublish", resource) `+
		`when { context.distribution == "stable" };`)
	got := asAda.Get(hello).DecodeResource[pkg](http.StatusOK)
	assert.Equal(t, envelope.Visible([]string{"stable", "testing"}), got.Distributions)
	assert.Equal(t, envelope.Visible([]packageapi.PackageAction{"package:publish", "package:unpublish"}),
		got.AllowedActions)
	assert.Equal(t, envelope.Visible([]packageapi.PackageAction{"package:publish"}),
		asAda.Get(helloRC).DecodeResource[pkg](http.StatusOK).AllowedActions)
	asAda.Delete(helloRC + "/distributions/testing").AssertProblemType(forbidden)
	asAda.Delete(hello + "/distributions/stable").AssertNoContent()

	// 6. Upload into a distribution.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"package:create", resource);`)
	rc := packagetest.NewDeb("hello", "1.2~rc1", "all").Build(t)
	upload(t, asAda, internal+"?distribution=stable", "application/octet-stream", rc).AssertProblemType(forbidden)
	assert.Len(t, api.Get(internal).DecodeCollection[pkg](http.StatusOK).Data, 2, "nothing is stored")
	created := upload(t, asAda, internal+"?distribution=testing", "application/octet-stream", rc).
		DecodeResource[pkg](http.StatusCreated)
	assert.Equal(t, envelope.Visible([]string{"testing"}), created.Distributions)
}

// TestPackages_Overview reads the package overview as admin and as ada, an identity outside the administrators group:
//
//  1. Create ada, internal with the distribution stable, other and empty (deb). Upload hello 1.0, published into
//     stable, and hello 2.0 into internal, and bye into other.
//  2. As admin: every repository in the order of creation, with its numbers, 0 for empty; the three uploads; the
//     latest packages, newest first, with every field. package_overview returns the same.
//  3. As ada, who may read nothing: empty lists.
//  4. Let ada read internal and its packages with their names and upload times: only internal, without its size and
//     unpublished packages, its two uploads, and its packages with only their names. package_overview returns the
//     same.
func TestPackages_Overview(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	const overviewPath = "/api/v1/packages/overview"
	overviewOf := func(client *apitest.Client) packageapi.PackageOverviewResponse {
		return client.Get(overviewPath).DecodeResource[packageapi.PackageOverviewResponse](http.StatusOK)
	}
	repositoryIDOf := func(path string) uuid.UUID {
		return uuid.MustParse(strings.TrimSuffix(strings.TrimPrefix(path, "/api/v1/repositories/"), "/packages"))
	}

	// 1. Create.
	ada, asAda := apptest.NewIdentity(api, "ada")
	internal := createRepository(api, "internal", "deb")
	other := createRepository(api, "other", "deb")
	empty := createRepository(api, "empty", "deb")
	createDistributions(api, internal, "stable")
	uploadDeb := func(path, name, version string) pkg {
		return upload(t, api, path, "application/octet-stream", packagetest.NewDeb(name, version, "all").Build(t)).
			DecodeResource[pkg](http.StatusCreated)
	}
	hello1 := uploadDeb(internal+"?distribution=stable", "hello", "1.0")
	hello2 := uploadDeb(internal, "hello", "2.0")
	bye := uploadDeb(other, "bye", "1.0")

	// 2. As admin.
	latestOf := func(path string, p pkg) packageapi.LatestPackageResponse {
		return packageapi.LatestPackageResponse{
			ID: p.ID, RepositoryID: repositoryIDOf(path), Name: p.Name, Version: p.Version,
			Architecture: p.Architecture, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt.Value,
		}
	}
	got := overviewOf(api)
	assert.Equal(t, []packageapi.RepositoryOverviewResponse{
		{
			RepositoryID: repositoryIDOf(internal), Packages: 2,
			Size: envelope.Visible(hello1.Size.Value + hello2.Size.Value), Unpublished: envelope.Visible(1),
		},
		{RepositoryID: repositoryIDOf(other), Packages: 1, Size: bye.Size, Unpublished: envelope.Visible(1)},
		{RepositoryID: repositoryIDOf(empty), Size: envelope.Visible(int64(0)), Unpublished: envelope.Visible(0)},
	}, got.Repositories.Value)
	assert.Equal(t, 3, uploadsIn(got))
	assert.Equal(t, []packageapi.LatestPackageResponse{
		latestOf(other, bye), latestOf(internal, hello2), latestOf(internal, hello1),
	}, got.Latest.Value)
	assert.Equal(t, got,
		apptest.MCP(t, api).Call("package_overview", `{}`).Decode[packageapi.PackageOverviewResponse]())

	// 3. As ada, without a policy.
	assert.Equal(t, packageapi.PackageOverviewResponse{
		Repositories: envelope.Visible([]packageapi.RepositoryOverviewResponse{}),
		Uploads:      envelope.Visible([]packageapi.UploadDayResponse{}),
		Latest:       envelope.Visible([]packageapi.LatestPackageResponse{}),
	}, overviewOf(asAda))

	// 4. As ada, who may read internal.
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	internalResource := `Repository::"` + repositoryIDOf(internal).String() + `"`
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action == Action::"repository:read", `+
		`resource == `+internalResource+`);`)
	// Of every package, so that only the hidden repository hides bye.
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action in [Action::"package:read", `+
		`Action::"package:read:name", Action::"package:read:createdAt"], resource);`)
	got = overviewOf(asAda)
	assert.Equal(t, []packageapi.RepositoryOverviewResponse{{RepositoryID: repositoryIDOf(internal), Packages: 2}},
		got.Repositories.Value)
	assert.Equal(t, 2, uploadsIn(got))
	nameOnly := func(p pkg) packageapi.LatestPackageResponse {
		return packageapi.LatestPackageResponse{
			ID: p.ID, RepositoryID: repositoryIDOf(internal), Name: p.Name, CreatedAt: p.CreatedAt.Value,
		}
	}
	assert.Equal(t, []packageapi.LatestPackageResponse{nameOnly(hello2), nameOnly(hello1)}, got.Latest.Value)
	assert.Equal(t, got,
		apptest.MCP(t, asAda).Call("package_overview", `{}`).Decode[packageapi.PackageOverviewResponse]())
}

// uploadsIn returns the number of uploads of all days of the overview.
func uploadsIn(overview packageapi.PackageOverviewResponse) int {
	n := 0
	for _, day := range overview.Uploads.Value {
		n += day.Packages
	}

	return n
}
