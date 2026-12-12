// End-to-end tests of the indexes: each test drives the whole app through /api/v1 and /mcp, as cmd/main.go serves
// it, on a fresh database, and reads the indexes that the changes built from the database and the storage. The doc
// comment of each test lists its steps in order, each with the result it expects; the numbered comments in the
// test mark where each step starts.
package index_test

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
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

const (
	repositoriesPath = "/api/v1/repositories"
	signingKeysPath  = "/api/v1/signing-keys"
)

// testRepository is a repository that a test created, with the paths of its distributions and packages.
type testRepository struct {
	id                  uuid.UUID
	distributions, pkgs string
}

// createRepository creates a deb repository with the given name, linked to the signing key if it's not nil.
func createRepository(api *apitest.Client, name string, signingKeyID *uuid.UUID) testRepository {
	body := `{"name":"` + name + `","format":"deb"}`
	if signingKeyID != nil {
		body = `{"name":"` + name + `","format":"deb","signingKeyId":"` + signingKeyID.String() + `"}`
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
	internal := createRepository(api, "internal", nil)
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
	internal := createRepository(api, "internal", &key.ID)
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
	internal := createRepository(api, "internal", nil)
	api.Post(internal.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
	hello := upload(t, api, internal, "hello").DecodeResource[packageapi.PackageResponse](http.StatusCreated)
	indexDir := filepath.Join(storageDir, internal.id.String(), "index", "stable")
	assert.DirExists(t, indexDir)

	// 2. Delete.
	api.Delete(internal.distributions + "/stable").AssertNoContent()
	assert.NoDirExists(t, indexDir)
	assert.FileExists(t, filepath.Join(storageDir, internal.id.String(), hello.ID.String()))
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
