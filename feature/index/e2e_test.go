// End-to-end tests of the indexes: each test drives the whole app through /api/v1 and /mcp, as cmd/main.go serves
// it, on a fresh database, and reads the indexes that the changes built from the database and the storage, or as
// package clients do, under /repos. The doc
// comment of each test lists its steps in order, each with the result it expects; the numbered comments in the
// test mark where each step starts.
package index_test

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	indexapi "pkgsilo/feature/index/api"
	"pkgsilo/feature/index/repository"
	packageapi "pkgsilo/feature/package/api"
	repositoryapi "pkgsilo/feature/repository/api"
	signingkeyapi "pkgsilo/feature/signingkey/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
	"pkgsilo/test/packagetest"
)

// signingKeyExpired is the problem type of a change whose index the repository's expired key can't sign, written
// out independently of the code: clients tell problems apart by it.
var signingKeyExpired = envelope.DefineProblemType(
	"signing-key-expired", "Signing key expired", http.StatusUnprocessableEntity)

// forbidden is the problem of a change that the policies don't allow.
var forbidden = envelope.ProblemType{Type: "about:blank", Title: "Forbidden", Status: http.StatusForbidden}

const (
	repositoriesPath = "/api/v1/repositories"
	signingKeysPath  = "/api/v1/signing-keys"
)

// testRepository is a repository that a test created, with the paths of its distributions and packages.
type testRepository struct {
	id                  uuid.UUID
	distributions, pkgs string
}

// createRepository creates a repository of the format with the given name, linked to the signing key if it's not
// nil.
func createRepository(api *apitest.Client, name, format string, signingKeyID *uuid.UUID) testRepository {
	body := `{"name":"` + name + `","format":"` + format + `"}`
	if signingKeyID != nil {
		body = `{"name":"` + name + `","format":"` + format + `","signingKeyId":"` + signingKeyID.String() + `"}`
	}
	created := api.Post(repositoriesPath, body).DecodeResource[repositoryapi.RepositoryResponse](http.StatusCreated)
	path := repositoriesPath + "/" + created.ID.String()

	return testRepository{id: created.ID, distributions: path + "/distributions", pkgs: path + "/packages"}
}

// upload uploads a deb with the name into the repository, published into stable, and returns the response.
func upload(t *testing.T, api *apitest.Client, repo testRepository, name string) *apitest.Response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, repo.pkgs+"?distribution=stable",
		bytes.NewReader(packagetest.NewDeb(name, "1.0-1", "amd64").Build(t)))
	req.Header.Set("Content-Type", "application/vnd.debian.binary-package")

	return api.Do(req)
}

// importSigningKey imports the fixture key rsa2048.asc of core/openpgp, which is faster than generating one, and
// returns it.
func importSigningKey(t *testing.T, api *apitest.Client) signingkeyapi.SigningKeyResponse {
	t.Helper()
	privateKey, err := os.ReadFile(filepath.Join("..", "..", "core", "openpgp", "testdata", "rsa2048.asc"))
	require.NoError(t, err)
	body, err := json.Marshal(map[string]string{"name": "releases", "privateKey": string(privateKey)})
	require.NoError(t, err)

	return api.Post(signingKeysPath+"/import", string(body)).
		DecodeResource[signingkeyapi.SigningKeyResponse](http.StatusCreated)
}

// indexes reads the current index versions of the distributions of a repository, as the index feature stores
// them, and the packages that they list.
type indexes struct {
	t    *testing.T
	db   *sqlx.DB
	repo repository.Repository
	id   uuid.UUID
}

// current returns the current version of the distribution's index.
func (ix indexes) current(distribution string) repository.VersionRecord {
	ix.t.Helper()
	version, err := ix.repo.GetCurrent(ix.t.Context(), ix.id, distribution)
	require.NoError(ix.t, err)

	return version
}

// listed returns the IDs of the packages that the current version of the distribution's index lists.
func (ix indexes) listed(distribution string) []uuid.UUID {
	ix.t.Helper()
	ids := []uuid.UUID{}
	require.NoError(ix.t, ix.db.SelectContext(ix.t.Context(), &ids, `
		SELECT p.package_id FROM index_version_packages p
		JOIN indexes i ON i.current_version_id = p.version_id
		WHERE i.repository_id = $1 AND i.distribution = $2
		ORDER BY p.package_id`, ix.id, distribution))

	return ids
}

// TestIndexes_RebuiltOnChange changes what the distributions of a repository hold, as admin, and reads their
// indexes after each change:
//
//  1. Create the deb repository internal and its distribution stable: stable's index is version 1, unsigned,
//     and lists nothing.
//  2. Upload hello into stable: version 2, which lists hello.
//  3. Publish hello into stable again: 204, and still version 2, since nothing changed.
//  4. Create testing: version 1. Publish hello into testing: version 2, which lists hello. stable stays at 2.
//  5. Unpublish hello from stable: version 3, which lists nothing.
//  6. Import a signing key and link internal to it: stable is version 4 and testing version 3, both signed with
//     the key.
//  7. Delete hello: testing is version 4, which lists nothing. stable, which didn't hold it, stays at 4.
func TestIndexes_RebuiltOnChange(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)

	// 1. Create.
	internal := createRepository(api, "internal", "deb", nil)
	ix := indexes{t: t, db: db, repo: repository.NewPostgresRepository(db), id: internal.id}
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	stable := ix.current("stable")
	assert.Equal(t, int64(1), stable.Number)
	assert.Nil(t, stable.SigningKeyID)
	assert.Empty(t, ix.listed("stable"))

	// 2. Upload.
	hello := upload(t, api, internal, "hello").DecodeResource[packageapi.PackageResponse](http.StatusCreated)
	assert.Equal(t, int64(2), ix.current("stable").Number)
	assert.Equal(t, []uuid.UUID{hello.ID}, ix.listed("stable"))

	// 3. Publish again.
	helloPath := internal.pkgs + "/" + hello.ID.String()
	api.Put(helloPath+"/distributions/stable", "").AssertNoContent()
	assert.Equal(t, int64(2), ix.current("stable").Number)

	// 4. Publish into testing.
	api.Post(internal.distributions, `{"name":"testing"}`).AssertStatus(http.StatusCreated)
	assert.Equal(t, int64(1), ix.current("testing").Number)
	api.Put(helloPath+"/distributions/testing", "").AssertNoContent()
	assert.Equal(t, int64(2), ix.current("testing").Number)
	assert.Equal(t, []uuid.UUID{hello.ID}, ix.listed("testing"))
	assert.Equal(t, int64(2), ix.current("stable").Number)

	// 5. Unpublish.
	api.Delete(helloPath + "/distributions/stable").AssertNoContent()
	assert.Equal(t, int64(3), ix.current("stable").Number)
	assert.Empty(t, ix.listed("stable"))

	// 6. Link a key.
	key := importSigningKey(t, api)
	api.Patch(repositoriesPath+"/"+internal.id.String(), `{"signingKeyId":"`+key.ID.String()+`"}`).
		AssertStatus(http.StatusOK)
	for distribution, number := range map[string]int64{"stable": 4, "testing": 3} {
		version := ix.current(distribution)
		assert.Equal(t, number, version.Number, distribution)
		assert.Equal(t, &key.ID, version.SigningKeyID, distribution)
		assert.Equal(t, key.Fingerprint.Value, *version.Fingerprint, distribution)
	}

	// 7. Delete.
	api.Delete(helloPath).AssertNoContent()
	assert.Equal(t, int64(4), ix.current("testing").Number)
	assert.Empty(t, ix.listed("testing"))
	assert.Equal(t, int64(4), ix.current("stable").Number)
}

// TestIndexes_UpdatePublications changes which packages a distribution holds in one step, and checks that it
// builds one index version, or none if a check fails:
//
//  1. Create the deb repository internal and its distribution stable: version 1. Upload alpha, beta and gamma
//     into the pool, and delta into stable: version 2, which lists delta.
//  2. As admin, publish alpha, beta and gamma into stable and unpublish delta, in one request: 204, and stable is
//     version 3, which lists alpha, beta and gamma.
//  3. Create ada, who may read internal, its distributions and its packages, and publish and unpublish them, but
//     not publish epsilon. Upload epsilon and zeta into the pool. As ada, publish zeta and epsilon and unpublish
//     alpha: 403. stable stays at version 3 with alpha, beta and gamma, and zeta is in no distribution.
func TestIndexes_UpdatePublications(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)

	// 1. Create.
	internal := createRepository(api, "internal", "deb", nil)
	ix := indexes{t: t, db: db, repo: repository.NewPostgresRepository(db), id: internal.id}
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	alpha, beta, gamma := uploadToPool(t, api, internal, "alpha"), uploadToPool(t, api, internal, "beta"),
		uploadToPool(t, api, internal, "gamma")
	upload(t, api, internal, "delta").AssertStatus(http.StatusCreated)
	assert.Equal(t, int64(2), ix.current("stable").Number)
	delta := ix.listed("stable")
	require.Len(t, delta, 1)
	publications := internal.pkgs + "/publications"

	// 2. One step.
	api.Post(publications, `{"distribution":"stable","publish":["`+alpha.String()+`","`+beta.String()+`","`+
		gamma.String()+`"],"unpublish":["`+delta[0].String()+`"]}`).AssertNoContent()
	assert.Equal(t, int64(3), ix.current("stable").Number)
	want := []uuid.UUID{alpha, beta, gamma}
	slices.SortFunc(want, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	assert.Equal(t, want, ix.listed("stable"))

	// 3. One denied.
	ada, asAda := apptest.NewIdentity(api, "ada")
	addPolicy(t, api, `permit (principal == Identity::"`+ada.ID.String()+`", action in [`+
		`Action::"repository:read", Action::"repository:readDistributions", Action::"package:read", `+
		`Action::"package:read:distributions", Action::"package:publish", Action::"package:unpublish"], resource);`)
	addPolicy(t, api, `forbid (principal, action == Action::"package:publish", resource) `+
		`when { resource.name == "epsilon" };`)
	epsilon, zeta := uploadToPool(t, api, internal, "epsilon"), uploadToPool(t, api, internal, "zeta")
	asAda.Post(publications, `{"distribution":"stable","publish":["`+zeta.String()+`","`+epsilon.String()+
		`"],"unpublish":["`+alpha.String()+`"]}`).AssertProblemType(forbidden)
	assert.Equal(t, int64(3), ix.current("stable").Number)
	assert.Equal(t, want, ix.listed("stable"))
	got := api.Get(internal.pkgs + "/" + zeta.String()).DecodeResource[packageapi.PackageResponse](http.StatusOK)
	assert.Equal(t, envelope.Visible([]string{}), got.Distributions)
}

// uploadToPool uploads a deb with the name into the pool of the repository, published nowhere, and returns its ID.
func uploadToPool(t *testing.T, api *apitest.Client, repo testRepository, name string) uuid.UUID {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, repo.pkgs,
		bytes.NewReader(packagetest.NewDeb(name, "1.0-1", "amd64").Build(t)))
	req.Header.Set("Content-Type", "application/vnd.debian.binary-package")

	return api.Do(req).DecodeResource[packageapi.PackageResponse](http.StatusCreated).ID
}

// TestIndexes_SigningKeyExpired lets the signing key of a repository expire, as admin, and checks that nothing
// that would rebuild an index changes until the key is extended:
//
//  1. Import the signing key releases. Create internal linked to it, and its distribution stable. Upload hello
//     into stable: version 2.
//  2. Let releases expire.
//  3. Create the distribution testing: 422 signing-key-expired, naming releases, and internal has no testing.
//  4. Upload goodbye into stable: 422, and internal holds only hello.
//  5. Unpublish hello from stable: 422, and hello stays in stable. Delete hello: 422, and with package_delete:
//     signing_key_expired, naming releases; hello remains. stable stays at version 2.
//  6. Extend releases by a year. Delete hello: 204, and stable is version 3, listing nothing.
func TestIndexes_SigningKeyExpired(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)

	// 1. Create.
	key := importSigningKey(t, api)
	internal := createRepository(api, "internal", "deb", &key.ID)
	ix := indexes{t: t, db: db, repo: repository.NewPostgresRepository(db), id: internal.id}
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	hello := upload(t, api, internal, "hello").DecodeResource[packageapi.PackageResponse](http.StatusCreated)
	helloPath := internal.pkgs + "/" + hello.ID.String()
	assert.Equal(t, int64(2), ix.current("stable").Number)

	// 2. Expire. The API takes no expiry in the past.
	_, err := db.ExecContext(t.Context(),
		`UPDATE signing_keys SET expires_at = now() - interval '1 hour' WHERE id = $1`, key.ID)
	require.NoError(t, err)
	assertExpired := func(res *apitest.Response) {
		t.Helper()
		res.AssertProblemType(signingKeyExpired)
		assert.Contains(t, detail(t, res), key.ID.String(), "the problem names the key")
	}

	// 3. Create a distribution.
	assertExpired(api.Post(internal.distributions, `{"name":"testing"}`))
	api.Get(internal.distributions + "/testing").AssertStatus(http.StatusNotFound)

	// 4. Upload.
	assertExpired(upload(t, api, internal, "goodbye"))
	listed := api.Get(internal.pkgs).DecodeCollection[packageapi.PackageResponse](http.StatusOK).Data
	require.Len(t, listed, 1)
	assert.Equal(t, hello.ID, listed[0].ID)

	// 5. Unpublish and delete.
	assertExpired(api.Delete(helloPath + "/distributions/stable"))
	got := api.Get(helloPath).DecodeResource[packageapi.PackageResponse](http.StatusOK)
	assert.Equal(t, envelope.Visible([]string{"stable"}), got.Distributions)
	assertExpired(api.Delete(helloPath))
	apptest.MCP(t, api).
		Call("package_delete", `{"repositoryId":"`+internal.id.String()+`","id":"`+hello.ID.String()+`"}`).
		AssertToolError(mcpserver.DefineError("signing_key_expired",
			"The signing key "+key.ID.String()+" that signs the repository has expired, so it can't sign the "+
				"indexes that this call would rebuild. Nothing was changed. Extend its expiry with "+
				"signingkey_update, or unlink it from the repository with the REST API's PATCH "+
				"/api/v1/repositories/{id}."))
	api.Get(helloPath).AssertStatus(http.StatusOK)
	assert.Equal(t, int64(2), ix.current("stable").Number)

	// 6. Extend.
	inAYear := time.Now().Add(365 * 24 * time.Hour).UTC().Truncate(time.Second)
	api.Patch(signingKeysPath+"/"+key.ID.String(), `{"expiresAt":"`+inAYear.Format(time.RFC3339)+`"}`).
		AssertStatus(http.StatusOK)
	api.Delete(helloPath).AssertNoContent()
	assert.Equal(t, int64(3), ix.current("stable").Number)
	assert.Empty(t, ix.listed("stable"))
}

// TestIndexes_DistributionDeleted deletes a distribution, as admin, and checks that the files of its index go with
// it:
//
//  1. Create internal and its distribution stable, and upload hello into stable: stable's index files are
//     stored.
//  2. Delete stable: 204, and its index files are gone. hello's file remains.
func TestIndexes_DistributionDeleted(t *testing.T) {
	t.Parallel()
	api, storageDir := apptest.NewWithStorage(t)

	// 1. Create.
	internal := createRepository(api, "internal", "deb", nil)
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	hello := upload(t, api, internal, "hello").DecodeResource[packageapi.PackageResponse](http.StatusCreated)
	indexDir := filepath.Join(storageDir, internal.id.String(), "index", "stable")
	assert.NotEmpty(t, filesIn(t, indexDir))

	// 2. Delete.
	api.Delete(internal.distributions + "/stable").AssertNoContent()
	assert.Empty(t, filesIn(t, indexDir))
	assert.FileExists(t, filepath.Join(storageDir, internal.id.String(), hello.ID.String()))
}

// filesIn returns the paths of the files in the directory and below it, none if it doesn't exist. The blob store
// may leave a directory behind empty, which holds no blob.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == dir {
			return filepath.SkipDir
		}
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	require.NoError(t, err)

	return files
}

// The problems of the index endpoint, which are the repository feature's, and the tool errors of index_get,
// written out independently of the code.
var (
	repositoryNotFound = envelope.DefineProblemType(
		"repository-not-found", "Repository not found", http.StatusNotFound)
	distributionNotFound = envelope.DefineProblemType(
		"distribution-not-found", "Distribution not found", http.StatusNotFound)
	errDistributionNotFound = mcpserver.DefineError("distribution_not_found",
		"The repository has no distribution with this name, or the policies do not allow you to read its "+
			"distributions. List them with repository_list_distributions.")
)

// TestIndexes_Get reads the current index of a distribution through the API and MCP after a publish:
//
//  1. Import a signing key and create the deb repository shown linked to it, with the distribution stable, and
//     upload hello into stable.
//  2. As admin, get stable's index: version 2, signed with the key, with the files of the version that the
//     database holds, among them InRelease, whose size and SHA-256 are those that clients fetch.
//  3. Create ada, who may read shown but not its distributions: her request answers 404 distribution-not-found,
//     like a missing distribution's. A missing repository answers 404 repository-not-found.
//  4. Over MCP, index_get answers like the API, and distribution_not_found for a missing distribution.
func TestIndexes_Get(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)

	// 1. Create.
	key := importSigningKey(t, api)
	shown := createRepository(api, "shown", "deb", &key.ID)
	api.Post(shown.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	upload(t, api, shown, "hello").AssertStatus(http.StatusCreated)
	ix := indexes{t: t, db: db, repo: repository.NewPostgresRepository(db), id: shown.id}
	stored := ix.current("stable")

	// 2. Get.
	indexPath := shown.distributions + "/stable/index"
	index := api.Get(indexPath).DecodeResource[indexapi.IndexResponse](http.StatusOK)
	assert.Equal(t, envelope.Visible(int64(2)), index.Version)
	assert.Equal(t, envelope.Visible(&key.ID), index.SigningKeyID)
	assert.Equal(t, envelope.Visible(&key.Fingerprint.Value), index.Fingerprint)
	assert.WithinDuration(t, stored.BuiltAt, index.BuiltAt.Value, time.Microsecond)
	files := make([]indexapi.IndexFileResponse, len(stored.Files))
	for i, f := range stored.Files {
		files[i] = indexapi.IndexFileResponse{Path: f.Path, Size: f.Size, SHA256: f.SHA256}
	}
	assert.Equal(t, files, index.Files.Value)
	inRelease := fetch(t, basicClient(api), "/repos/shown/dists/stable/InRelease", "text/plain; charset=utf-8",
		noCache)
	sum := sha256.Sum256(inRelease)
	assert.Contains(t, index.Files.Value, indexapi.IndexFileResponse{
		Path: "InRelease", Size: int64(len(inRelease)), SHA256: hex.EncodeToString(sum[:]),
	})

	// 3. Not found.
	ada, asAda := apptest.NewIdentity(api, "ada")
	addPolicy(t, api, `permit (principal == Identity::"`+ada.ID.String()+`", action == Action::"repository:read", `+
		`resource == Repository::"`+shown.id.String()+`");`)
	asAda.Get(indexPath).AssertProblemType(distributionNotFound)
	api.Get(shown.distributions + "/unstable/index").AssertProblemType(distributionNotFound)
	api.Get(repositoriesPath + "/" + uuid.NewV4().String() + "/distributions/stable/index").
		AssertProblemType(repositoryNotFound)

	// 4. MCP.
	mcp := apptest.MCP(t, api)
	got := mcp.Call("index_get", `{"repositoryId":"`+shown.id.String()+`","distribution":"stable"}`).
		Decode[indexapi.IndexResponse]()
	assert.Equal(t, index, got)
	mcp.Call("index_get", `{"repositoryId":"`+shown.id.String()+`","distribution":"unstable"}`).
		AssertToolError(errDistributionNotFound)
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

// basicClient returns a client without the credentials of api that sends api's API key as the password of Basic
// authentication, as apt and dnf do, with any username.
func basicClient(api *apitest.Client) *apitest.Client {
	credentials := base64.StdEncoding.EncodeToString([]byte("token:" + api.Header().Get("X-Api-Key")))

	return api.Anonymous().WithHeader("Authorization", "Basic "+credentials)
}

// fetch fetches the file at the path with the client and asserts a 200 with the content type, the caching and a
// validator to revalidate it with: an index file's ETag, or a Last-Modified.
func fetch(t *testing.T, client *apitest.Client, path, contentType, cacheControl string) []byte {
	t.Helper()
	resp := client.Get(path)
	resp.AssertStatus(http.StatusOK)
	assert.Equal(t, contentType, resp.Header().Get("Content-Type"), path)
	assert.Equal(t, cacheControl, resp.Header().Get("Cache-Control"), path)
	assert.True(t, resp.Header().Get("ETag") != "" || resp.Header().Get("Last-Modified") != "", "a validator: %s",
		path)

	return resp.Body.Bytes()
}

// gunzip returns the content of the gzip file.
func gunzip(t *testing.T, content []byte) string {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(content))
	require.NoError(t, err)
	out, err := io.ReadAll(r)
	require.NoError(t, err)

	return string(out)
}

// match returns the first group of the pattern's first match in s, failing the test without one.
func match(t *testing.T, pattern, s string) string {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(s)
	require.NotNil(t, m, "no match of %s in:\n%s", pattern, s)

	return m[1]
}

const (
	noCache   = "no-cache"
	immutable = "private, max-age=31536000, immutable"
)

// TestRepos_Deb reads a signed deb repository under /repos as apt does, with an API key as the password of Basic
// authentication:
//
//  1. Import a signing key and create the deb repository internal linked to it, with the distribution stable.
//     Upload hello into stable.
//  2. Fetch dists/stable/InRelease: 200, clearsigned, uncached, listing main/binary-amd64/Packages.gz with its
//     SHA-256.
//  3. Fetch that Packages.gz by hash: 200, immutable, with that SHA-256, and a stanza for hello whose Filename is
//     in the pool.
//  4. Fetch hello from the pool: 200, immutable, the uploaded file. With HEAD: 200 without the body.
//  5. Fetch key.asc: 200, the key's public key.
//  6. Without credentials, fetch InRelease: 401. As an identity that no policy lets pull, fetch InRelease, hello
//     and key.asc: 404. Fetch a missing distribution, file and package as admin: 404.
func TestRepos_Deb(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	client := basicClient(api)

	// 1. Create.
	key := importSigningKey(t, api)
	internal := createRepository(api, "internal", "deb", &key.ID)
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	deb := packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, internal.pkgs+"?distribution=stable",
		bytes.NewReader(deb))
	req.Header.Set("Content-Type", "application/vnd.debian.binary-package")
	hello := api.Do(req).DecodeResource[packageapi.PackageResponse](http.StatusCreated)

	// 2. InRelease.
	const dists = "/repos/internal/dists/stable/"
	inRelease := string(fetch(t, client, dists+"InRelease", "text/plain; charset=utf-8", noCache))
	assert.True(t, strings.HasPrefix(inRelease, "-----BEGIN PGP SIGNED MESSAGE-----\n"), inRelease)
	packagesHash := match(t, `(?m)^ ([0-9a-f]{64}) +\d+ main/binary-amd64/Packages\.gz$`, inRelease)

	// 3. Packages by hash.
	packagesGz := fetch(t, client, dists+"main/binary-amd64/by-hash/SHA256/"+packagesHash, "application/gzip",
		immutable)
	sum := sha256.Sum256(packagesGz)
	assert.Equal(t, packagesHash, hex.EncodeToString(sum[:]))
	packages := gunzip(t, packagesGz)
	assert.Contains(t, packages, "Package: hello\n")
	filename := match(t, `(?m)^Filename: (pool/\S+)$`, packages)
	assert.Equal(t, "pool/"+hello.ID.String()+"/hello_1.0-1_amd64.deb", filename)

	// 4. The package.
	assert.Equal(t, deb, fetch(t, client, "/repos/internal/"+filename, "application/vnd.debian.binary-package",
		immutable))
	head := client.Send(http.MethodHead, "/repos/internal/"+filename, "")
	head.AssertStatus(http.StatusOK)
	assert.Empty(t, head.Body.Bytes())
	assert.Equal(t, strconv.Itoa(len(deb)), head.Header().Get("Content-Length"))

	// 5. The key.
	assert.Equal(t, key.PublicKey.Value, string(fetch(t, client, "/repos/internal/key.asc", "application/pgp-keys",
		noCache)))

	// 6. Denied and missing.
	api.Anonymous().Get(dists + "InRelease").AssertProblem(envelope.UnauthorizedProblem.New(envelope.Occurrence{}))
	_, ada := apptest.NewIdentity(api, "ada")
	notFound := envelope.NotFoundProblem.New(envelope.Occurrence{Detail: "The repository has no such file."})
	for _, path := range []string{dists + "InRelease", "/repos/internal/" + filename, "/repos/internal/key.asc"} {
		ada.Get(path).AssertProblem(notFound)
	}
	for _, path := range []string{
		"/repos/internal/dists/testing/InRelease", dists + "Release.gz", "/repos/internal/pool/" +
			uuid.NewV4().String() + "/hello_1.0-1_amd64.deb", "/repos/other/key.asc",
	} {
		client.Get(path).AssertProblem(notFound)
	}
}

// TestRepos_RPM reads an unsigned rpm repository under /repos as dnf and yum do, with an API key as the password of
// Basic authentication:
//
//  1. Create the rpm repository el, with the distribution el9. Upload hello into el9.
//  2. Fetch dists/el9/repodata/repomd.xml: 200, uncached, naming primary by its hash. repomd.xml.asc: 404, since
//     el is unsigned, and so is key.asc.
//  3. Fetch that primary: 200, immutable, locating hello at ../../pool/.
//  4. Fetch hello at that location relative to dists/el9/, unresolved, as yum sends it: 200, the uploaded file.
func TestRepos_RPM(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	client := basicClient(api)

	// 1. Create.
	el := createRepository(api, "el", "rpm", nil)
	api.Post(el.distributions, `{"name":"el9"}`).AssertStatus(http.StatusCreated)
	rpm := packagetest.NewRpm("hello", "1.0", "1", "x86_64").Build(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, el.pkgs+"?distribution=el9",
		bytes.NewReader(rpm))
	req.Header.Set("Content-Type", "application/x-rpm")
	hello := api.Do(req).DecodeResource[packageapi.PackageResponse](http.StatusCreated)

	// 2. repomd.xml.
	const dists = "/repos/el/dists/el9/"
	repomd := string(fetch(t, client, dists+"repodata/repomd.xml", "application/xml", noCache))
	primaryPath := match(t, `<location href="(repodata/[0-9a-f]{64}-primary\.xml\.gz)"/>`, repomd)
	notFound := envelope.NotFoundProblem.New(envelope.Occurrence{Detail: "The repository has no such file."})
	client.Get(dists + "repodata/repomd.xml.asc").AssertProblem(notFound)
	client.Get("/repos/el/key.asc").AssertProblem(notFound)

	// 3. primary.
	primary := gunzip(t, fetch(t, client, dists+primaryPath, "application/gzip", immutable))
	location := match(t, `<location href="(\.\./\.\./pool/[^"]+)"/>`, primary)
	assert.Equal(t, "../../pool/"+hello.ID.String()+"/hello-1.0-1.x86_64.rpm", location)

	// 4. The package.
	assert.Equal(t, rpm, fetch(t, client, dists+location, "application/x-rpm", immutable))
}

// uploadInto uploads a deb with the name into the repository, published into the distribution, and returns it.
func uploadInto(t *testing.T, api *apitest.Client, repo testRepository, name, distribution string) []byte {
	t.Helper()
	deb := packagetest.NewDeb(name, "1.0-1", "amd64").Build(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, repo.pkgs+"?distribution="+distribution,
		bytes.NewReader(deb))
	req.Header.Set("Content-Type", "application/vnd.debian.binary-package")
	api.Do(req).AssertStatus(http.StatusCreated)

	return deb
}

// addPolicy creates a policy with the given source, under a name of its own, through the client.
func addPolicy(t *testing.T, api *apitest.Client, source string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"name": uuid.NewV4().String(), "source": source})
	require.NoError(t, err)
	api.Post("/api/v1/policies", string(body)).AssertStatus(http.StatusCreated)
}

// assertChallenged asserts that the response is a 401 that challenges for Basic authentication, as EL7 yum and
// zypper need it before they send their credentials.
func assertChallenged(t *testing.T, resp *apitest.Response) {
	t.Helper()
	resp.AssertProblem(envelope.UnauthorizedProblem.New(envelope.Occurrence{}))
	assert.Contains(t, resp.Header().Values("WWW-Authenticate"), `Basic realm="pkgsilo"`)
}

// TestRepos_Anonymous reads a deb repository whose distribution stable a policy makes public, without credentials,
// and its private distribution testing with Basic authentication, as a package client does:
//
//  1. Import a signing key and create the deb repository mixed linked to it, with the distributions stable and
//     testing. Upload hello into stable and world into testing. Permit the anonymous principal repository:pull
//     on mixed, for stable only.
//  2. Without credentials, fetch stable's InRelease: 200, uncached. Its Packages.gz by hash and hello from the pool:
//     200, immutable and public. key.asc: 200.
//  3. Without credentials, fetch testing's InRelease, world from the pool, a missing file of stable and a missing
//     repository's key.asc: 401, challenging for Basic.
//  4. With Basic authentication, fetch testing's InRelease: 200; its Packages.gz by hash: immutable but private,
//     since the anonymous principal may not pull it. stable's Packages.gz by hash: public.
//  5. With a wrong API key, fetch stable's InRelease: 401, rather than anonymous access.
//  6. Permit the anonymous principal everything that the schema lets a policy permit it. Without credentials, the
//     API, MCP and the current session: 401.
func TestRepos_Anonymous(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	client := basicClient(api)
	anonymous := api.Anonymous()

	// 1. Create.
	key := importSigningKey(t, api)
	mixed := createRepository(api, "mixed", "deb", &key.ID)
	api.Post(mixed.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	api.Post(mixed.distributions, `{"name":"testing"}`).AssertStatus(http.StatusCreated)
	hello := uploadInto(t, api, mixed, "hello", "stable")
	uploadInto(t, api, mixed, "world", "testing")
	addPolicy(t, api, `permit (principal == Anonymous::"anonymous", action == Action::"repository:pull",
		resource == Repository::"`+mixed.id.String()+`") when { context.distribution == "stable" };`)

	// 2. The public distribution.
	const stable, private = "/repos/mixed/dists/stable/", "/repos/mixed/dists/testing/"
	const public = "public, max-age=31536000, immutable"
	inRelease := string(fetch(t, anonymous, stable+"InRelease", "text/plain; charset=utf-8", noCache))
	stableHash := match(t, `(?m)^ ([0-9a-f]{64}) +\d+ main/binary-amd64/Packages\.gz$`, inRelease)
	packages := gunzip(t, fetch(t, anonymous, stable+"main/binary-amd64/by-hash/SHA256/"+stableHash,
		"application/gzip", public))
	helloPath := "/repos/mixed/" + match(t, `(?m)^Filename: (pool/\S+)$`, packages)
	assert.Equal(t, hello, fetch(t, anonymous, helloPath, "application/vnd.debian.binary-package", public))
	assert.Equal(t, key.PublicKey.Value, string(fetch(t, anonymous, "/repos/mixed/key.asc", "application/pgp-keys",
		noCache)))

	// 3. The private distribution and missing files.
	testingRelease := string(fetch(t, client, private+"InRelease", "text/plain; charset=utf-8", noCache))
	testingHash := match(t, `(?m)^ ([0-9a-f]{64}) +\d+ main/binary-amd64/Packages\.gz$`, testingRelease)
	worldPath := "/repos/mixed/" + match(t, `(?m)^Filename: (pool/\S+)$`,
		gunzip(t, client.Get(private+"main/binary-amd64/by-hash/SHA256/"+testingHash).Body.Bytes()))
	for _, path := range []string{
		private + "InRelease", worldPath, stable + "Release.gz", "/repos/other/key.asc",
	} {
		assertChallenged(t, anonymous.Get(path))
	}

	// 4. With Basic authentication.
	fetch(t, client, private+"main/binary-amd64/by-hash/SHA256/"+testingHash, "application/gzip", immutable)
	fetch(t, client, stable+"main/binary-amd64/by-hash/SHA256/"+stableHash, "application/gzip", public)

	// 5. A wrong API key.
	wrong := base64.StdEncoding.EncodeToString([]byte("token:wrong"))
	assertChallenged(t, anonymous.WithHeader("Authorization", "Basic "+wrong).Get(stable+"InRelease"))

	// 6. Nothing else.
	addPolicy(t, api, `permit (principal is Anonymous, action, resource);`)
	unauthorized := envelope.UnauthorizedProblem.New(envelope.Occurrence{})
	for _, path := range []string{
		repositoriesPath, repositoriesPath + "/" + mixed.id.String(), "/api/v1/identities", "/api/v1/sessions/current",
	} {
		anonymous.Get(path).AssertProblem(unauthorized)
	}
	anonymous.Post("/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`).AssertProblem(unauthorized)
}

// TestRepos_VersionLimit uploads past the limit of a distribution and reads it as apt does:
//
//  1. Import a signing key and create the deb repository internal linked to it, with testing, which keeps 1 version,
//     and stable. Upload hello 1.0-1 into testing and stable, and bye 1.0-1 into testing.
//  2. Let the key expire. Upload bye 2.0-1 into testing: 422 signing-key-expired. testing and the pool are as
//     before. Extend the key.
//  3. Upload hello 2.0-1 and bye 2.0-1 into testing: its index lists only 2.0-1 of each, and stable's still
//     hello 1.0-1. hello 1.0-1 can be fetched from the pool, and bye 1.0-1 answers 404.
func TestRepos_VersionLimit(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)
	client := basicClient(api)
	notFound := envelope.NotFoundProblem.New(envelope.Occurrence{Detail: "The repository has no such file."})

	// 1. Create.
	key := importSigningKey(t, api)
	internal := createRepository(api, "internal", "deb", &key.ID)
	api.Post(internal.distributions, `{"name":"testing","maxVersions":1}`).AssertStatus(http.StatusCreated)
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	put := func(name, version, query string) *apitest.Response {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, internal.pkgs+query,
			bytes.NewReader(packagetest.NewDeb(name, version, "amd64").Build(t)))
		req.Header.Set("Content-Type", "application/vnd.debian.binary-package")
		return api.Do(req)
	}
	// listed returns the paths of the packages that the distribution's index lists.
	listed := func(distribution string) []string {
		t.Helper()
		dists := "/repos/internal/dists/" + distribution + "/"
		inRelease := string(fetch(t, client, dists+"InRelease", "text/plain; charset=utf-8", noCache))
		hash := match(t, `(?m)^ ([0-9a-f]{64}) +\d+ main/binary-amd64/Packages\.gz$`, inRelease)
		packages := gunzip(t, fetch(t, client, dists+"main/binary-amd64/by-hash/SHA256/"+hash, "application/gzip",
			immutable))
		var paths []string
		for _, found := range regexp.MustCompile(`(?m)^Filename: (pool/\S+)$`).FindAllStringSubmatch(packages, -1) {
			paths = append(paths, found[1])
		}
		return paths
	}
	pool := func(res *apitest.Response, filename string) string {
		t.Helper()
		return "pool/" + res.DecodeResource[packageapi.PackageResponse](http.StatusCreated).ID.String() + "/" + filename
	}
	hello1 := pool(put("hello", "1.0-1", "?distribution=testing&distribution=stable"), "hello_1.0-1_amd64.deb")
	bye1 := pool(put("bye", "1.0-1", "?distribution=testing"), "bye_1.0-1_amd64.deb")
	assert.ElementsMatch(t, []string{hello1, bye1}, listed("testing"))

	// 2. A failed rebuild.
	_, err := db.ExecContext(t.Context(),
		`UPDATE signing_keys SET expires_at = now() - interval '1 hour' WHERE id = $1`, key.ID)
	require.NoError(t, err)
	put("bye", "2.0-1", "?distribution=testing").AssertProblemType(signingKeyExpired)
	assert.ElementsMatch(t, []string{hello1, bye1}, listed("testing"))
	client.Get("/repos/internal/" + bye1).AssertStatus(http.StatusOK)
	inAYear := time.Now().Add(365 * 24 * time.Hour).UTC()
	api.Patch(signingKeysPath+"/"+key.ID.String(), `{"expiresAt":"`+inAYear.Format(time.RFC3339)+`"}`).
		AssertStatus(http.StatusOK)

	// 3. Past the limit.
	hello2 := pool(put("hello", "2.0-1", "?distribution=testing"), "hello_2.0-1_amd64.deb")
	bye2 := pool(put("bye", "2.0-1", "?distribution=testing"), "bye_2.0-1_amd64.deb")
	assert.ElementsMatch(t, []string{hello2, bye2}, listed("testing"))
	assert.Equal(t, []string{hello1}, listed("stable"))
	client.Get("/repos/internal/" + hello1).AssertStatus(http.StatusOK)
	client.Get("/repos/internal/" + bye1).AssertProblem(notFound)
}
