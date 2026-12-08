// End-to-end tests of the signing key endpoints and tools: each test drives the whole app through /api/v1 and /mcp,
// as cmd/main.go serves it, on a fresh database. The doc comment of each test lists its steps in order, each with
// the result it expects; the numbered comments in the test mark where each step starts. Generating an RSA-4096 key
// takes seconds, so the tests generate as few as they can.
package signingkey_test

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/envelope"
	"pkgsilo/core/mcpserver"
	"pkgsilo/core/openpgp"
	signingkeyapi "pkgsilo/feature/signingkey/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
)

// The problem types of the signing key endpoints, written out independently of the code: clients tell problems
// apart by them, so a changed slug, title or status must fail these tests.
var (
	signingKeyNotFound = envelope.DefineProblemType(
		"signing-key-not-found", "Signing key not found", http.StatusNotFound)
	signingKeyNameTaken = envelope.DefineProblemType(
		"signing-key-name-taken", "Signing key name taken", http.StatusConflict)
	signingKeyExists = envelope.DefineProblemType(
		"signing-key-exists", "Signing key exists", http.StatusConflict)
	invalidSigningKey = envelope.DefineProblemType(
		"invalid-signing-key", "Invalid signing key", http.StatusUnprocessableEntity)
	expiryUnchangeable = envelope.DefineProblemType(
		"signing-key-expiry-unchangeable", "Signing key expiry unchangeable", http.StatusUnprocessableEntity)
	fieldsDenied = envelope.DefineProblemType("fields-denied", "Fields denied", http.StatusForbidden)
	invalidBody  = envelope.DefineProblemType("invalid-body", "Invalid request body", http.StatusUnprocessableEntity)
	forbidden    = envelope.ProblemType{Type: "about:blank", Title: "Forbidden", Status: http.StatusForbidden}
)

// The tool errors of the signing key tools, written out independently of the code, like the problem types.
var (
	errSigningKeyNotFound = mcpserver.DefineError("signing_key_not_found",
		"The signing key does not exist, or the policies do not allow you to read it.")
	errSigningKeyNameTaken = mcpserver.DefineError("signing_key_name_taken",
		"Another signing key already has this name. Nothing was changed. Choose another name, or find the "+
			"existing signing key with signingkey_list and its name.")
)

const signingKeysPath = "/api/v1/signing-keys"

type signingKey = signingkeyapi.SigningKeyResponse

// signingKeyPage is the output of signingkey_list.
type signingKeyPage struct {
	Items      []signingKey `json:"items"`
	NextOffset *int         `json:"nextOffset"`
}

// allActions are the actions that a signing key's allowedActions can hold, all of which the administrators group
// allows, written out independently of the code: clients rely on their names.
var allActions = []signingkeyapi.SigningKeyAction{
	"signingkey:delete", "signingkey:update:name", "signingkey:update:description",
	"signingkey:update:expiresAt", "signingkey:export", "signingkey:use",
}

// listSigningKeys returns the signing keys at target, the list with its query, that the client may read.
func listSigningKeys(api *apitest.Client, target string) []signingKey {
	return api.Get(target).DecodeCollection[signingKey](http.StatusOK).Data
}

// TestSigningKeys takes one generated key, the only one the tests generate, through every endpoint and tool, as
// admin and as an identity outside the administrators group:
//
//  1. Generate releases, with a description, an email and an expiry: 201 with the new key, its Location under
//     /api/v1/signing-keys, a 40-digit fingerprint, rsa4096, the user ID 'Example Releases
//     <releases@example.org>', the expiry to the second, origin generated, an armored public key, its audit
//     fields set by the server, and every action allowed, through the administrators group.
//  2. In the database, the private key is sealed: no armor in the clear, and the ID of the test's secret. Export
//     it: 200, not to be cached, with an armored private key that parses, with the key's fingerprint.
//  3. Generate another key named releases, and keys with invalid members: 409 signing-key-name-taken and 422
//     invalid-body, before any key is generated.
//  4. List the keys, and find releases by its name with ?name=: releases. Find a name that no key has: none.
//  5. Rename releases to nightly with a patch: 200 with the new name, the rest kept, and the update time
//     advanced. Replace it without a description and with its current expiry: 200 with an empty description, and
//     the same expiry and public key. Patch a member that comes from the key: 400.
//  6. As ada, outside the administrators group: list the keys, and get, replace, patch, delete and export nightly: an
//     empty list, and the same 404 signing-key-not-found, to the byte, as for a key that doesn't exist. Generate a
//     key: 403 fields-denied pointing to name and userName.
//  7. Let ada read keys, their fingerprints and public keys, and use them: as ada, get nightly: only its ID,
//     fingerprint and public key, and signingkey:use alone allowed. Delete and export it: 403 Forbidden.
//  8. Through MCP as admin: find nightly with signingkey_list and its name, get it with signingkey_get, as the
//     API returns it. Rename it to releases with signingkey_update; rename it to a name that another key has:
//     signing_key_name_taken.
//  9. Delete releases with signingkey_delete: an empty output, and the API answers 404. Delete it again with
//     signingkey_delete and the API: signing_key_not_found and 404 signing-key-not-found.
func TestSigningKeys(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)
	expiresAt := time.Now().Add(365 * 24 * time.Hour).UTC().Truncate(time.Second)

	// 1. Generate.
	created := api.Post(signingKeysPath, `{"name":"releases","description":"Signs\nreleases",`+
		`"userName":"Example Releases","userEmail":"releases@example.org",`+
		`"expiresAt":"`+expiresAt.Format(time.RFC3339)+`"}`)
	releases := created.DecodeResource[signingKey](http.StatusCreated)
	releasesPath := signingKeysPath + "/" + releases.ID.String()
	assert.Equal(t, releasesPath, created.Header().Get("Location"))
	assert.Equal(t, envelope.Visible("releases"), releases.Name)
	assert.Equal(t, envelope.Visible("Signs\nreleases"), releases.Description)
	assert.Regexp(t, `^[0-9A-F]{40}$`, releases.Fingerprint.Value)
	assert.Equal(t, envelope.Visible("rsa4096"), releases.Algorithm)
	assert.Equal(t, envelope.Visible([]string{"Example Releases <releases@example.org>"}), releases.UserIDs)
	if assert.NotNil(t, releases.ExpiresAt.Value) {
		assert.True(t, expiresAt.Equal(*releases.ExpiresAt.Value), "the expiry must be kept to the second")
	}
	assert.Equal(t, envelope.Visible[signingkeyapi.Origin]("generated"), releases.Origin)
	assert.True(t, strings.HasPrefix(releases.PublicKey.Value, "-----BEGIN PGP PUBLIC KEY BLOCK-----\n"))
	assert.NotContains(t, created.Body.String(), "PRIVATE KEY")
	assert.Equal(t, releases.CreatedBy, releases.UpdatedBy)
	assert.WithinDuration(t, time.Now(), releases.CreatedAt.Value, time.Minute)
	assert.Equal(t, envelope.Visible(allActions), releases.AllowedActions)

	// 2. Sealed at rest.
	var stored struct {
		SealedPrivateKey []byte `db:"sealed_private_key"`
		SecretID         string `db:"secret_id"`
	}
	require.NoError(t, db.GetContext(t.Context(), &stored,
		`SELECT sealed_private_key, secret_id FROM signing_keys WHERE id = $1`, releases.ID))
	assert.NotContains(t, string(stored.SealedPrivateKey), "BEGIN PGP")
	assert.Regexp(t, `^[0-9a-f]{16}$`, stored.SecretID)
	exported := api.Post(releasesPath+"/export", "")
	privateKey := exported.DecodeResource[signingkeyapi.ExportedSigningKeyResponse](http.StatusOK).PrivateKey.Value
	assert.Equal(t, "no-store", exported.Header().Get("Cache-Control"))
	assert.True(t, strings.HasPrefix(privateKey, "-----BEGIN PGP PRIVATE KEY BLOCK-----\n"))
	key, err := openpgp.NewKeys(tracenoop.NewTracerProvider()).Parse(t.Context(), []byte(privateKey), nil)
	require.NoError(t, err)
	assert.Equal(t, releases.Fingerprint.Value, key.Fingerprint())

	// 3. Taken name and invalid members.
	api.Post(signingKeysPath, `{"name":"releases","userName":"Other"}`).AssertProblemType(signingKeyNameTaken)
	for _, body := range []string{
		`{"name":"Releases","userName":"Releases"}`,
		`{"name":"other","userName":"Releases <releases@example.org>"}`,
		`{"name":"other","userName":"Releases","userEmail":"releases"}`,
		`{"name":"other","userName":"Releases","expiresAt":"2020-01-01T00:00:00Z"}`,
	} {
		api.Post(signingKeysPath, body).AssertProblemType(invalidBody)
	}

	// 4. List and find by name.
	assert.Equal(t, []signingKey{releases}, listSigningKeys(api, signingKeysPath))
	assert.Equal(t, []signingKey{releases}, listSigningKeys(api, signingKeysPath+"?name=releases"))
	assert.Empty(t, listSigningKeys(api, signingKeysPath+"?name=missing"))

	// 5. Rename and replace.
	renamed := api.Patch(releasesPath, `{"name":"nightly"}`).DecodeResource[signingKey](http.StatusOK)
	assert.Equal(t, envelope.Visible("nightly"), renamed.Name)
	assert.Equal(t, releases.Description, renamed.Description)
	assert.Equal(t, releases.Fingerprint, renamed.Fingerprint)
	assert.Equal(t, releases.PublicKey, renamed.PublicKey)
	assert.True(t, renamed.UpdatedAt.Value.After(releases.UpdatedAt.Value), "the update time must advance")
	nightly := api.Put(releasesPath, `{"name":"nightly","expiresAt":"`+expiresAt.Format(time.RFC3339)+`"}`).
		DecodeResource[signingKey](http.StatusOK)
	assert.Equal(t, envelope.Visible(""), nightly.Description)
	assert.Equal(t, releases.ExpiresAt, nightly.ExpiresAt)
	assert.Equal(t, releases.PublicKey, nightly.PublicKey, "the current expiry must re-issue nothing")
	api.Patch(releasesPath, `{"fingerprint":"`+releases.Fingerprint.Value+`"}`).AssertStatus(http.StatusBadRequest)
	assert.Equal(t, nightly, api.Get(releasesPath).DecodeResource[signingKey](http.StatusOK))

	// 6. Hidden from ada.
	ada, asAda := apptest.NewIdentity(api, "ada")
	missingPath := signingKeysPath + "/" + uuid.NewV4().String()
	assert.Empty(t, listSigningKeys(asAda, signingKeysPath))
	for name, send := range map[string]func(api *apitest.Client, path string) *apitest.Response{
		"get":     (*apitest.Client).Get,
		"replace": func(api *apitest.Client, path string) *apitest.Response { return api.Put(path, `{"name":"mine"}`) },
		"patch":   func(api *apitest.Client, path string) *apitest.Response { return api.Patch(path, `{"name":"mine"}`) },
		"delete":  (*apitest.Client).Delete,
		"export":  func(api *apitest.Client, path string) *apitest.Response { return api.Post(path+"/export", "") },
	} {
		hidden := send(asAda, releasesPath)
		hidden.AssertProblemType(signingKeyNotFound)
		assert.Equal(t, send(asAda, missingPath).Body.String(), hidden.Body.String(), name)
	}
	assertFieldsDenied(t, asAda.Post(signingKeysPath, `{"name":"mine","userName":"Mine"}`), "#/name", "#/userName")

	// 7. Some fields and use.
	adaPrincipal := `Identity::"` + ada.ID.String() + `"`
	addPolicy(t, api, `permit (principal == `+adaPrincipal+`, action in [Action::"signingkey:read", `+
		`Action::"signingkey:read:fingerprint", Action::"signingkey:read:publicKey", Action::"signingkey:use"], `+
		`resource);`)
	assert.Equal(t, signingKey{
		ID:             nightly.ID,
		Fingerprint:    nightly.Fingerprint,
		PublicKey:      nightly.PublicKey,
		AllowedActions: envelope.Visible([]signingkeyapi.SigningKeyAction{"signingkey:use"}),
	}, asAda.Get(releasesPath).DecodeResource[signingKey](http.StatusOK))
	asAda.Delete(releasesPath).AssertProblemType(forbidden)
	asAda.Post(releasesPath+"/export", "").AssertProblemType(forbidden)

	// 8. MCP.
	mcp := apptest.MCP(t, api)
	found := mcp.Call("signingkey_list", `{"name":"nightly"}`).Decode[signingKeyPage]()
	assert.Equal(t, []signingKey{nightly}, found.Items)
	assert.Nil(t, found.NextOffset)
	idArgs := `{"id":"` + nightly.ID.String() + `"}`
	assert.Equal(t, nightly, mcp.Call("signingkey_get", idArgs).Decode[signingKey]())
	updated := mcp.Call("signingkey_update", `{"id":"`+nightly.ID.String()+`","name":"releases"}`).
		Decode[signingKey]()
	assert.Equal(t, envelope.Visible("releases"), updated.Name)
	assert.Equal(t, updated, api.Get(releasesPath).DecodeResource[signingKey](http.StatusOK))
	insertOtherKey(t, api, db)
	mcp.Call("signingkey_update", `{"id":"`+nightly.ID.String()+`","name":"other"}`).
		AssertToolError(errSigningKeyNameTaken)

	// 9. Delete.
	mcp.Call("signingkey_delete", idArgs).AssertOutput(`{}`)
	api.Get(releasesPath).AssertProblemType(signingKeyNotFound)
	mcp.Call("signingkey_delete", idArgs).AssertToolError(errSigningKeyNotFound)
	api.Delete(releasesPath).AssertProblemType(signingKeyNotFound)
}

// The fixtures of core/openpgp that the import imports, with what gpg tells of them.
const (
	passphraseFingerprint = "DC8C604E1571F22BA43118025DA040A3C929CA5A"
	expiredFingerprint    = "7F664B9E9AF47F9572370EBD284559C6DA1F2FEB"
	passphrase            = "correct horse battery staple"
)

// fixture returns the armored text of a fixture key of core/openpgp.
func fixture(t *testing.T, name string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "core", "openpgp", "testdata", name))
	require.NoError(t, err)

	return string(b)
}

// importBody returns the body of an import of the given fields.
func importBody(t *testing.T, fields map[string]string) string {
	t.Helper()

	body, err := json.Marshal(fields)
	require.NoError(t, err)

	return string(body)
}

// TestSigningKeys_Import imports fixture keys, as admin and as an identity outside the administrators group:
//
//  1. Import the passphrase-protected key as releases, with its passphrase and a description: 201 with the key,
//     its Location under /api/v1/signing-keys, the fingerprint and user ID that gpg tells, origin imported, an
//     armored public key, and every action allowed. Get it: the same key.
//  2. In the database, the private key is sealed: no armor and no passphrase in the clear.
//  3. Import it again under another name: 409 signing-key-exists. Import another key as releases: 409
//     signing-key-name-taken.
//  4. Import the key without its passphrase, with a wrong one, a public key and a revoked key: 422
//     invalid-signing-key, each with a detail that says why. Import without a private key: 422 invalid-body.
//  5. Import an expired key: 201, with its expiry in the past. Patch its current expiry: 200, with the same public
//     key. Patch another past expiry: 422 invalid-body. Extend it by a year with a patch: 200 with the new expiry,
//     the same fingerprint, a new public key, and the update time advanced; its export parses with the new
//     expiry. Extend it again with signingkey_update: the same as the API returns. Make it never expire with a
//     patch of null: 200 with a null expiry. Import a key whose primary key is a stub, and change its expiry: 422
//     signing-key-expiry-unchangeable.
//  6. As ada, outside the administrators group: import a key: 403 fields-denied pointing to name. Import the key
//     that releases holds, hidden from ada, after being allowed to create keys: 409 signing-key-exists.
func TestSigningKeys_Import(t *testing.T) {
	t.Parallel()
	api, db := apptest.NewWithDB(t)
	protected := fixture(t, "passphrase.asc")

	// 1. Import.
	created := api.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "releases", "description": "Signs\nreleases", "privateKey": protected, "passphrase": passphrase,
	}))
	releases := created.DecodeResource[signingKey](http.StatusCreated)
	releasesPath := signingKeysPath + "/" + releases.ID.String()
	assert.Equal(t, releasesPath, created.Header().Get("Location"))
	assert.Equal(t, envelope.Visible("releases"), releases.Name)
	assert.Equal(t, envelope.Visible("Signs\nreleases"), releases.Description)
	assert.Equal(t, envelope.Visible(passphraseFingerprint), releases.Fingerprint)
	assert.Equal(t, envelope.Visible("rsa2048"), releases.Algorithm)
	assert.Equal(t, envelope.Visible([]string{"Passphrase <passphrase@example.org>"}), releases.UserIDs)
	assert.Equal(t, envelope.Visible[*time.Time](nil), releases.ExpiresAt)
	assert.Equal(t, envelope.Visible[signingkeyapi.Origin]("imported"), releases.Origin)
	assert.True(t, strings.HasPrefix(releases.PublicKey.Value, "-----BEGIN PGP PUBLIC KEY BLOCK-----\n"))
	assert.NotContains(t, created.Body.String(), "PRIVATE KEY")
	assert.Equal(t, envelope.Visible(allActions), releases.AllowedActions)
	assert.Equal(t, releases, api.Get(releasesPath).DecodeResource[signingKey](http.StatusOK))

	// 2. Sealed at rest.
	var sealed []byte
	require.NoError(t, db.GetContext(t.Context(), &sealed,
		`SELECT sealed_private_key FROM signing_keys WHERE id = $1`, releases.ID))
	assert.NotContains(t, string(sealed), "BEGIN PGP")
	assert.NotContains(t, string(sealed), passphrase)

	// 3. Taken fingerprint and name.
	api.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "other", "privateKey": protected, "passphrase": passphrase,
	})).AssertProblemType(signingKeyExists)
	api.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "releases", "privateKey": fixture(t, "rsa2048.asc"),
	})).AssertProblemType(signingKeyNameTaken)

	// 4. Invalid keys.
	for name, tt := range map[string]struct{ file, passphrase, detail string }{
		"no passphrase":    {file: "passphrase.asc", detail: "none was given"},
		"wrong passphrase": {file: "passphrase.asc", passphrase: "wrong", detail: "doesn't decrypt"},
		"public key":       {file: "public-only.asc", detail: "a private key is needed"},
		"revoked":          {file: "revoked.asc", detail: "revoked"},
	} {
		fields := map[string]string{"name": "other", "privateKey": fixture(t, tt.file)}
		if tt.passphrase != "" {
			fields["passphrase"] = tt.passphrase
		}
		res := api.Post(signingKeysPath+"/import", importBody(t, fields))
		res.AssertProblemType(invalidSigningKey)
		var problem struct {
			Detail string `json:"detail"`
		}
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &problem))
		assert.Contains(t, problem.Detail, tt.detail, name)
	}
	api.Post(signingKeysPath+"/import", `{"name":"other"}`).AssertProblemType(invalidBody)

	// 5. Expired.
	expired := api.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "expired", "privateKey": fixture(t, "expired.asc"),
	})).DecodeResource[signingKey](http.StatusCreated)
	assert.Equal(t, envelope.Visible(expiredFingerprint), expired.Fingerprint)
	if assert.NotNil(t, expired.ExpiresAt.Value) {
		assert.True(t, expired.ExpiresAt.Value.Before(time.Now()), "the key must have expired")
	}
	expiredPath := signingKeysPath + "/" + expired.ID.String()
	kept := api.Patch(expiredPath, `{"expiresAt":"`+expired.ExpiresAt.Value.Format(time.RFC3339)+`"}`).
		DecodeResource[signingKey](http.StatusOK)
	assert.Equal(t, expired.PublicKey, kept.PublicKey, "the current expiry must re-issue nothing")
	api.Patch(expiredPath, `{"expiresAt":"2020-01-01T00:00:00Z"}`).AssertProblemType(invalidBody)
	inAYear := time.Now().Add(365 * 24 * time.Hour).UTC().Truncate(time.Second)
	extended := api.Patch(expiredPath, `{"expiresAt":"`+inAYear.Format(time.RFC3339)+`"}`).
		DecodeResource[signingKey](http.StatusOK)
	assert.Equal(t, envelope.Visible(&inAYear), extended.ExpiresAt)
	assert.Equal(t, expired.Fingerprint, extended.Fingerprint)
	assert.NotEqual(t, expired.PublicKey, extended.PublicKey, "the self-signatures must be re-issued")
	assert.True(t, extended.UpdatedAt.Value.After(expired.UpdatedAt.Value), "the update time must advance")
	assert.Equal(t, extended, api.Get(expiredPath).DecodeResource[signingKey](http.StatusOK))
	exported := api.Post(expiredPath+"/export", "").
		DecodeResource[signingkeyapi.ExportedSigningKeyResponse](http.StatusOK).PrivateKey.Value
	key, err := openpgp.NewKeys(tracenoop.NewTracerProvider()).Parse(t.Context(), []byte(exported), nil)
	require.NoError(t, err)
	assert.Equal(t, expiredFingerprint, key.Fingerprint())
	assert.Equal(t, &inAYear, key.ExpiresAt())
	inTwoYears := inAYear.Add(365 * 24 * time.Hour)
	updated := apptest.MCP(t, api).Call("signingkey_update",
		`{"id":"`+expired.ID.String()+`","expiresAt":"`+inTwoYears.Format(time.RFC3339)+`"}`).Decode[signingKey]()
	assert.Equal(t, envelope.Visible(&inTwoYears), updated.ExpiresAt)
	assert.Equal(t, updated, api.Get(expiredPath).DecodeResource[signingKey](http.StatusOK))
	never := api.Patch(expiredPath, `{"expiresAt":null}`).DecodeResource[signingKey](http.StatusOK)
	assert.Equal(t, envelope.Visible[*time.Time](nil), never.ExpiresAt)
	assert.Equal(t, expired.Fingerprint, never.Fingerprint)
	stub := api.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "stub", "privateKey": fixture(t, "subkeys-only.asc"),
	})).DecodeResource[signingKey](http.StatusCreated)
	api.Patch(signingKeysPath+"/"+stub.ID.String(), `{"expiresAt":"`+inAYear.Format(time.RFC3339)+`"}`).
		AssertProblemType(expiryUnchangeable)

	// 6. As ada.
	ada, asAda := apptest.NewIdentity(api, "ada")
	assertFieldsDenied(t, asAda.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "mine", "privateKey": protected, "passphrase": passphrase,
	})), "#/name")
	addPolicy(t, api, `permit (principal == Identity::"`+ada.ID.String()+`", `+
		`action in [Action::"signingkey:create"], resource);`)
	asAda.Post(signingKeysPath+"/import", importBody(t, map[string]string{
		"name": "mine", "privateKey": protected, "passphrase": passphrase,
	})).AssertProblemType(signingKeyExists)
}

// insertOtherKey stores a key named other straight in the database, so that a test can take its name without
// generating a second key, and checks that the API lists it.
func insertOtherKey(t *testing.T, api *apitest.Client, db interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
},
) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), `
		INSERT INTO signing_keys (id, name, description, fingerprint, algorithm, user_ids, origin, public_key,
			sealed_private_key, secret_id, created_by, updated_by, created_at, updated_at)
		VALUES ($1, 'other', '', '0000000000000000000000000000000000000000', 'rsa4096', '{Other}', 'imported', '',
			'\x00', '0000000000000000', $1, $1, now(), now())`, uuid.NewV4())
	require.NoError(t, err)
	require.Len(t, listSigningKeys(api, signingKeysPath+"?name=other"), 1)
}

// addPolicy creates a policy with the given source, under a name of its own, through the client.
func addPolicy(t *testing.T, api *apitest.Client, source string) {
	t.Helper()

	body, err := json.Marshal(map[string]string{"name": uuid.NewV4().String(), "source": source})
	require.NoError(t, err)
	api.Post("/api/v1/policies", string(body)).AssertStatus(http.StatusCreated)
}

// assertFieldsDenied asserts a fields-denied problem that points to the given fields, in that order.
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
