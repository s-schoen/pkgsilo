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
	"strconv"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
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
	forbidden = envelope.ProblemType{Type: "about:blank", Title: "Forbidden", Status: http.StatusForbidden}
)

// The tool errors of the package tools, written out independently of the code, like the problem types.
var errPackageNotFound = mcpserver.DefineError("package_not_found",
	"The repository has no package with this ID, or the policies do not allow you to read it.")

// allActions are the actions that a package's allowedActions can hold, all of which the administrators group
// allows, written out independently of the code: clients rely on their names.
var allActions = []packageapi.PackageAction{"package:delete", "package:download"}

type pkg = packageapi.PackageResponse

// createRepository creates a repository with the given name and format and returns the path of its packages.
func createRepository(api *apitest.Client, name, format string) string {
	created := api.Post("/api/v1/repositories", `{"name":"`+name+`","format":"`+format+`"}`).
		DecodeResource[repositoryapi.RepositoryResponse](http.StatusCreated)

	return "/api/v1/repositories/" + created.ID.String() + "/packages"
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
//     file and the server's, and every action allowed.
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
	assert.Equal(t, envelope.Visible(allActions), hello.AllowedActions)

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

// TestPackages_MCP gets a package through the package tools, as admin:
//
//  1. Create internal (deb) and upload hello over the API.
//  2. Get it with package_get: the package, as the API returns it.
//  3. Get a package that doesn't exist: package_not_found.
func TestPackages_MCP(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	mcp := apptest.MCP(t, api)

	// 1. Upload.
	internal := createRepository(api, "internal", "deb")
	repositoryID := internal[len("/api/v1/repositories/") : len(internal)-len("/packages")]
	hello := upload(t, api, internal, "application/octet-stream",
		packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t)).DecodeResource[pkg](http.StatusCreated)

	// 2. Get.
	got := mcp.Call("package_get", `{"repositoryId":"`+repositoryID+`","id":"`+hello.ID.String()+`"}`).Decode[pkg]()
	assert.Equal(t, hello, got)

	// 3. Missing.
	mcp.Call("package_get", `{"repositoryId":"`+repositoryID+`","id":"`+uuid.NewV4().String()+`"}`).
		AssertToolError(errPackageNotFound)
}
