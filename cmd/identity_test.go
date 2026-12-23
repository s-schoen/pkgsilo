package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/app"
	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	apikeyrepo "pkgsilo/feature/apikey/repository"
	apikeyservice "pkgsilo/feature/apikey/service"
	identityservice "pkgsilo/feature/identity/service"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
)

// testPassword has spaces around it, which must be kept.
const testPassword = " correct horse "

// failingReader fails the test when it's read, for commands that must fail before they ask for the password.
type failingReader struct{ t *testing.T }

func (r failingReader) Read([]byte) (int, error) {
	r.t.Error("the password was read")

	return 0, io.EOF
}

// count returns the number that query selects from the database at dbURL.
func count(t *testing.T, dbURL, query string) int {
	t.Helper()

	var n int
	require.NoError(t, openDatabase(t, dbURL).GetContext(t.Context(), &n, query))

	return n
}

// runIdentity runs pkgsilo identity with args and stdin and returns its exit code and output, which must not hold
// testPassword.
func runIdentity(t *testing.T, stdin io.Reader, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	var out, errOut bytes.Buffer
	code = run(append([]string{"identity"}, args...), stdin, &out, &errOut)
	assert.NotContains(t, out.String()+errOut.String(), strings.TrimSpace(testPassword))

	return code, out.String(), errOut.String()
}

// cutLog cuts the log line that stderr begins with, and returns it without its time and the rest.
func cutLog(t *testing.T, stderr string) (line map[string]any, rest string) {
	t.Helper()

	first, rest, _ := strings.Cut(stderr, "\n")
	lines := loggertest.Untimed(t, bytes.NewBufferString(first))
	require.Len(t, lines, 1)

	return lines[0], rest
}

// assertLogged checks that stderr holds the log line with the message about a change to the identity with the username,
// or without a username if it's empty, made by pkgsilo itself, and returns the rest.
func assertLogged(t *testing.T, stderr, msg, username string) string {
	t.Helper()

	line, rest := cutLog(t, stderr)
	assert.Equal(t, msg, line["msg"])
	assert.Equal(t, "00000000-0000-0000-0000-000000000000", line["identity_id"])
	assert.NotEmpty(t, line["target_identity_id"])
	if username != "" {
		assert.Equal(t, username, line["username"])
	}

	return rest
}

// login logs in to the server at addr and returns the status of the response.
func login(t *testing.T, addr, body string) int {
	t.Helper()

	status, _ := loginSession(t, addr, body)

	return status
}

// loginSession is like login and also returns the cookies of the response, which hold the session.
func loginSession(t *testing.T, addr, body string) (status int, cookies []*http.Cookie) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+addr+"/api/v1/sessions",
		strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return res.StatusCode, res.Cookies()
}

// getMe requests the identity that the request is authenticated as from the server at addr, with the credentials that
// authenticate adds, and returns the status of the response.
func getMe(t *testing.T, addr string, authenticate func(req *http.Request)) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/v1/identities/me", nil)
	require.NoError(t, err)
	authenticate(req)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return res.StatusCode
}

// createAPIKey creates an API key of the identity with the username in the database at dbURL, for the server that
// setServerEnv configured, and returns the key.
func createAPIKey(t *testing.T, dbURL, username string) string {
	t.Helper()

	db := openDatabase(t, dbURL)
	identityID, err := app.FindIdentity(t.Context(), db, username)
	require.NoError(t, err)
	apiKeys := apikeyservice.NewAPIKeyService(apikeyrepo.NewPostgresAPIKeyRepository(db), authz.AllowAll(),
		authz.NewOwners(db, identityservice.Actions().Read()), []byte(os.Getenv("API_KEY_PEPPER")),
		loggertest.Discard())
	created, err := apiKeys.Create(t.Context(), audit.SystemActor(), identityID, apikeyservice.APIKeyInput{Name: "test"})
	require.NoError(t, err)

	return created.Key
}

func TestRun_Identity_Usage(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runIdentity(t, failingReader{t})

	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, "pkgsilo identity [command]")
	assert.Contains(t, stdout, "Create an identity with a password")
	assert.Contains(t, stdout, "Set the password of an identity")
	assert.Contains(t, stdout, "Disable an identity")
	assert.Contains(t, stdout, "Enable a disabled identity")
	assert.Empty(t, stderr)
}

// TestRun_IdentityCreate checks that the command needs DATABASE_URL alone, and that the password logs in.
func TestRun_IdentityCreate(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")
	for _, key := range []string{"STORAGE_DIR", "API_KEY_PEPPER", "SIGNING_KEY_SECRET", "ENV", "LOG_LEVEL"} {
		// Registers the restore, which os.Unsetenv alone wouldn't.
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}

	code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword+"\nsecond line\n"),
		"create", "ada", "--password-stdin")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Created the identity ada.\n", stdout)
	assert.Empty(t, assertLogged(t, stderr, "created identity", "ada"))
	assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM identities WHERE username = 'ada' AND display_name = 'ada'
		AND created_by = '00000000-0000-0000-0000-000000000000'`))

	addr := setServerEnv(t, dbURL)
	whileServing(t, http.DefaultClient, "http://"+addr, func() {
		assert.Equal(t, http.StatusCreated, login(t, addr, `{"username":"ada","password":"`+testPassword+`"}`))
		assert.Equal(t, http.StatusUnauthorized, login(t, addr, `{"username":"ada","password":"correct horse"}`))
	})
}

func TestRun_IdentityCreate_DisplayName(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	code, _, stderr := runIdentity(t, strings.NewReader(testPassword),
		"create", "ada", "--display-name", "Ada Lovelace", "--password-stdin")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM identities WHERE display_name = 'Ada Lovelace'`))
}

// TestRun_IdentityCreate_Refusals checks what fails before the password is read, and that it writes nothing.
func TestRun_IdentityCreate_Refusals(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader(testPassword), "create", "taken", "--password-stdin")
	require.Equal(t, 0, code, stderr)

	tests := map[string]struct {
		args []string
		want string
	}{
		"invalid username": {args: []string{"Ada", "--password-stdin"}, want: "invalid username: must consist of"},
		"empty username":   {args: []string{"", "--password-stdin"}, want: "invalid username: cannot be blank"},
		"empty display name": {
			args: []string{"ada", "--display-name", "", "--password-stdin"}, want: "invalid display name: cannot be blank",
		},
		"taken username": {
			args: []string{"taken", "--password-stdin"}, want: "create identity taken: username already taken",
		},
		"no terminal": {args: []string{"ada"}, want: "--password-stdin"},
		"replace policy without admin": {
			args: []string{"ada", "--replace-policy", "--password-stdin"}, want: "--replace-policy needs --admin",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", dbURL)
			code, stdout, stderr := runIdentity(t, failingReader{t}, append([]string{"create"}, tt.args...)...)

			assert.Equal(t, 1, code)
			assert.Contains(t, stderr, tt.want)
			assert.Empty(t, stdout)
			assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM identities`))
		})
	}
}

func TestRun_IdentityCreate_InvalidPassword(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	tests := map[string]struct {
		stdin string
		want  string
	}{
		"no input":      {stdin: "", want: "invalid password: cannot be blank\n"},
		"empty line":    {stdin: "\r\nsecond line\n", want: "invalid password: cannot be blank\n"},
		"invalid UTF-8": {stdin: "caf\xe9\n", want: "invalid password: must be valid UTF-8\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", dbURL)
			code, stdout, stderr := runIdentity(t, strings.NewReader(tt.stdin), "create", "ada", "--password-stdin")

			assert.Equal(t, 1, code)
			assert.Equal(t, tt.want, stderr)
			assert.Empty(t, stdout)
			assert.Zero(t, count(t, dbURL, `SELECT count(*) FROM identities`))
		})
	}
}

// administratorsSource returns the source of the policy administrators in the database at dbURL.
func administratorsSource(t *testing.T, dbURL string) string {
	t.Helper()

	var source string
	require.NoError(t, openDatabase(t, dbURL).GetContext(t.Context(), &source,
		`SELECT source FROM policies WHERE name = 'administrators'`))

	return source
}

// getIdentities requests the identities from the server at addr with the API key, and returns the body of the response.
func getIdentities(t *testing.T, addr, apiKey string) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/v1/identities", nil)
	require.NoError(t, err)
	req.Header.Set("X-Api-Key", apiKey)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, http.StatusOK, res.StatusCode)

	return string(body)
}

// TestRun_IdentityCreate_Admin checks the output in a group of any name, and that a taken username isn't promoted.
func TestRun_IdentityCreate_Admin(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword), "create", "ada", "--admin", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Created the identity ada in the group \"administrators\".\n", stdout)
	assert.Empty(t, assertLogged(t, stderr, "created administrator", "ada"))

	_, err := openDatabase(t, dbURL).ExecContext(t.Context(), `UPDATE groups SET name = $1`, "Site \u202eadmins")
	require.NoError(t, err)
	code, stdout, stderr = runIdentity(t, strings.NewReader(testPassword),
		"create", "grace", "--admin", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Created the identity grace in the group \"Site \\u202eadmins\".\n", stdout)
	assert.Empty(t, assertLogged(t, stderr, "created administrator", "grace"))
	assert.NotContains(t, stderr, "\u202e", "the log must not garble the terminal")

	code, _, stderr = runIdentity(t, strings.NewReader(testPassword), "create", "bot", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	code, stdout, stderr = runIdentity(t, failingReader{t}, "create", "bot", "--admin", "--password-stdin")
	assert.Equal(t, 1, code)
	assert.Equal(t, "create identity bot: username already taken\n", stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM groups`))
	assert.Equal(t, 2, count(t, dbURL, `SELECT count(*) FROM group_members`))
}

// TestRun_IdentityCreate_Admin_EditedPolicy checks that the command refuses to take the rights of a renamed group whose
// policy was edited, before it reads the password, and that --replace-policy names the group too.
func TestRun_IdentityCreate_Admin_EditedPolicy(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader(testPassword), "create", "ada", "--admin", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	db := openDatabase(t, dbURL)
	_, err := db.ExecContext(t.Context(), `UPDATE policies SET source = E'// Full access.\n' || source
		WHERE name = 'administrators'`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE groups SET name = 'ops'`)
	require.NoError(t, err)
	edited := administratorsSource(t, dbURL)

	code, stdout, stderr := runIdentity(t, failingReader{t}, "create", "grace", "--admin", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Equal(t, "create administrator grace: the policy administrators was edited, and replacing it may take rights "+
		"from the members of \"ops\": add --replace-policy to replace it, or create the identity without --admin and "+
		"add it to a group that has the rights\n", stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, edited, administratorsSource(t, dbURL))
	assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM identities`))
	assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM groups`))

	code, stdout, stderr = runIdentity(t, strings.NewReader(testPassword),
		"create", "grace", "--admin", "--replace-policy", "--password-stdin")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Created the identity grace in the group \"administrators\".\n", stdout)
	assert.Equal(t, "Replaced the policy administrators, which was edited or whose group is gone. This may have taken "+
		"rights from the members of \"ops\". Its old source was:\n\n"+edited+"\n",
		assertLogged(t, stderr, "created administrator", "grace"))
}

// TestRun_IdentityCreate_Admin_ReplacesPolicy checks that the old source goes to stderr, escaped, and that a running
// server applies the new one at the next request, also to a member that the group already had.
func TestRun_IdentityCreate_Admin_ReplacesPolicy(t *testing.T) {
	const (
		edited  = "// Nobody.\x1b[2K\nforbid (principal, action, resource) when { false };"
		escaped = "// Nobody.\\u{1b}[2K\nforbid (principal, action, resource) when { false };"
	)
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	addr := setServerEnv(t, dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader(testPassword), "create", "ada", "--admin", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	original := administratorsSource(t, dbURL)
	_, err := openDatabase(t, dbURL).ExecContext(t.Context(),
		`UPDATE policies SET source = $1 WHERE name = 'administrators'`, edited)
	require.NoError(t, err)
	adaKey := createAPIKey(t, dbURL, "ada")

	whileServing(t, http.DefaultClient, "http://"+addr, func() {
		// The other policies let ada read only itself. The request also makes the server load the edited policy.
		require.NotContains(t, getIdentities(t, addr, adaKey), `"read-by-admins-only"`)

		code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword),
			"create", "grace", "--display-name", "read-by-admins-only", "--admin", "--replace-policy",
			"--password-stdin")

		require.Equal(t, 0, code, stderr)
		assert.Equal(t, "Created the identity grace in the group \"administrators\".\n", stdout)
		assert.Equal(t, "Replaced the policy administrators, which was edited or whose group is gone. "+
			"Its old source was:\n\n"+escaped+"\n", assertLogged(t, stderr, "created administrator", "grace"))
		assert.Equal(t, original, administratorsSource(t, dbURL))
		assert.Contains(t, getIdentities(t, addr, adaKey), `"read-by-admins-only"`)
		assert.Contains(t, getIdentities(t, addr, createAPIKey(t, dbURL, "grace")), `"ada"`)
	})
}

// TestRun_IdentityCreate_Admin_FailurePrintsNoNote checks that the note is only printed once the policy is replaced.
func TestRun_IdentityCreate_Admin_FailurePrintsNoNote(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")
	db := openDatabase(t, dbURL)
	// Adding the member, which comes after the policy, fails.
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
		VALUES ($1, 'administrators', 'permit (principal, action, resource);', $1, $1, now(), now())`, uuid.New())
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `ALTER TABLE group_members ADD CHECK (false)`)
	require.NoError(t, err)

	code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword),
		"create", "ada", "--admin", "--replace-policy", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "create administrator ada: add group member")
	assert.NotContains(t, stderr, "Replaced")
	assert.Empty(t, stdout)
	assert.Equal(t, "permit (principal, action, resource);", administratorsSource(t, dbURL))
	assert.Zero(t, count(t, dbURL, `SELECT count(*) FROM identities`))
}

func TestRun_IdentityCreate_WithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	code, stdout, stderr := runIdentity(t, failingReader{t}, "create", "ada", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "DATABASE_URL")
	assert.Empty(t, stdout)
}

func TestRun_IdentityCreate_PendingMigrations(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)

	code, stdout, stderr := runIdentity(t, failingReader{t}, "create", "ada", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "`pkgsilo migrate up`")
	assert.Empty(t, stdout)
	assert.Zero(t, countTables(t, dbURL), "the check writes nothing")
}

func TestRun_IdentityCreate_NewerDatabase(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")
	_, err := openDatabase(t, dbURL).ExecContext(t.Context(),
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (99990101000000, true)`)
	require.NoError(t, err)

	code, stdout, stderr := runIdentity(t, failingReader{t}, "create", "ada", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "the database is newer than this version of pkgsilo")
	assert.Empty(t, stdout)
	assert.Zero(t, count(t, dbURL, `SELECT count(*) FROM identities`))
}

// TestRun_IdentitySetPassword_Replace checks that the command, run next to the server, replaces the password and ends
// the sessions, but leaves the API keys valid.
func TestRun_IdentitySetPassword_Replace(t *testing.T) {
	const oldLogin = `{"username":"ada","password":"old"}`
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	addr := setServerEnv(t, dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader("old"), "create", "ada", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	apiKey := createAPIKey(t, dbURL, "ada")

	whileServing(t, http.DefaultClient, "http://"+addr, func() {
		status, cookies := loginSession(t, addr, oldLogin)
		require.Equal(t, http.StatusCreated, status)
		withSession := func(req *http.Request) {
			for _, cookie := range cookies {
				req.AddCookie(cookie)
			}
		}
		withAPIKey := func(req *http.Request) { req.Header.Set("X-Api-Key", apiKey) }
		require.Equal(t, http.StatusOK, getMe(t, addr, withSession))
		require.Equal(t, http.StatusOK, getMe(t, addr, withAPIKey))

		code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword+"\n"),
			"set-password", "ada", "--password-stdin")

		require.Equal(t, 0, code, stderr)
		assert.Equal(t, "Set the password of the identity ada.\n", stdout)
		assert.Empty(t, assertLogged(t, stderr, "set password", ""))
		assert.Equal(t, http.StatusUnauthorized, getMe(t, addr, withSession), "the session must end")
		assert.Equal(t, http.StatusOK, getMe(t, addr, withAPIKey), "the API key must stay valid")
		assert.Equal(t, http.StatusUnauthorized, login(t, addr, oldLogin))
		assert.Equal(t, http.StatusCreated, login(t, addr, `{"username":"ada","password":"`+testPassword+`"}`))
	})
}

func TestRun_IdentitySetPassword_First(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	addr := setServerEnv(t, dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader("old"), "create", "ada", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	_, err := openDatabase(t, dbURL).ExecContext(t.Context(), `DELETE FROM passwords`)
	require.NoError(t, err)

	code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword), "set-password", "ada", "--password-stdin")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Set the password of the identity ada.\n", stdout)
	whileServing(t, http.DefaultClient, "http://"+addr, func() {
		assert.Equal(t, http.StatusCreated, login(t, addr, `{"username":"ada","password":"`+testPassword+`"}`))
	})
}

func TestRun_IdentitySetPassword_UnknownUsername(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	code, stdout, stderr := runIdentity(t, failingReader{t}, "set-password", "ada", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Equal(t, "set password of identity ada: get identity by username: identity not found\n", stderr)
	assert.Empty(t, stdout)
	assert.Zero(t, count(t, dbURL, `SELECT count(*) FROM identities`))
}

func TestRun_IdentitySetPassword_PendingMigrations(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)

	code, stdout, stderr := runIdentity(t, failingReader{t}, "set-password", "ada", "--password-stdin")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "`pkgsilo migrate up`")
	assert.Empty(t, stdout)
	assert.Zero(t, countTables(t, dbURL), "the check writes nothing")
}

// TestRun_IdentitySetPassword_Disabled checks that the command warns that the identity stays disabled, and that the new
// password logs in once it's enabled.
func TestRun_IdentitySetPassword_Disabled(t *testing.T) {
	const newLogin = `{"username":"ada","password":"` + testPassword + `"}`
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	addr := setServerEnv(t, dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader("old"), "create", "ada", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	code, _, stderr = runIdentity(t, failingReader{t}, "disable", "ada")
	require.Equal(t, 0, code, stderr)

	code, stdout, stderr := runIdentity(t, strings.NewReader(testPassword), "set-password", "ada", "--password-stdin")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Set the password of the identity ada.\n", stdout)
	assert.Equal(t, "Warning: the identity ada is disabled, so it can't log in until you enable it with "+
		"`pkgsilo identity enable ada`.\n", assertLogged(t, stderr, "set password", ""))
	whileServing(t, http.DefaultClient, "http://"+addr, func() {
		assert.Equal(t, http.StatusUnauthorized, login(t, addr, newLogin), "the identity must stay disabled")

		code, _, stderr := runIdentity(t, failingReader{t}, "enable", "ada")
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, http.StatusCreated, login(t, addr, newLogin))
	})
}

// TestRun_IdentityDisableEnable checks that the commands, run next to the server, lock the identity out and let it in
// again, without its old session, and that repeating one changes nothing.
func TestRun_IdentityDisableEnable(t *testing.T) {
	const adaLogin = `{"username":"ada","password":"old"}`
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	addr := setServerEnv(t, dbURL)
	migrate(t, "up")
	code, _, stderr := runIdentity(t, strings.NewReader("old"), "create", "ada", "--password-stdin")
	require.Equal(t, 0, code, stderr)
	apiKey := createAPIKey(t, dbURL, "ada")
	db := openDatabase(t, dbURL)
	updatedAt := func() (at time.Time) {
		require.NoError(t, db.GetContext(t.Context(), &at, `SELECT updated_at FROM identities WHERE username = 'ada'`))
		return at
	}
	// runTwice runs the command on ada twice: the first run prints changed and logs the message logged, the second
	// prints unchanged, and writes and logs nothing.
	runTwice := func(command, changed, logged, unchanged string) {
		code, stdout, stderr := runIdentity(t, failingReader{t}, command, "ada")
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, changed, stdout)
		assert.Empty(t, assertLogged(t, assertLogged(t, stderr, "changed identity", "ada"), logged, "ada"))

		before := updatedAt()
		code, stdout, stderr = runIdentity(t, failingReader{t}, command, "ada")
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, unchanged, stdout)
		assert.Empty(t, stderr)
		assert.Equal(t, before, updatedAt())
	}

	whileServing(t, http.DefaultClient, "http://"+addr, func() {
		status, cookies := loginSession(t, addr, adaLogin)
		require.Equal(t, http.StatusCreated, status)
		withSession := func(req *http.Request) {
			for _, cookie := range cookies {
				req.AddCookie(cookie)
			}
		}
		withAPIKey := func(req *http.Request) { req.Header.Set("X-Api-Key", apiKey) }
		require.Equal(t, http.StatusOK, getMe(t, addr, withSession))

		runTwice("disable", "Disabled the identity ada and ended its sessions.\n", "disabled identity",
			"The identity ada is already disabled.\n")
		assert.Equal(t, http.StatusUnauthorized, getMe(t, addr, withSession))
		assert.Equal(t, http.StatusUnauthorized, getMe(t, addr, withAPIKey))
		assert.Equal(t, http.StatusUnauthorized, login(t, addr, adaLogin))

		runTwice("enable", "Enabled the identity ada.\n", "enabled identity",
			"The identity ada is already enabled.\n")
		assert.Equal(t, http.StatusUnauthorized, getMe(t, addr, withSession), "the session must have ended for good")
		assert.Equal(t, http.StatusOK, getMe(t, addr, withAPIKey))
		assert.Equal(t, http.StatusCreated, login(t, addr, adaLogin))
	})
}

func TestRun_IdentityDisableEnable_UnknownUsername(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	for _, command := range []string{"disable", "enable"} {
		code, stdout, stderr := runIdentity(t, failingReader{t}, command, "ada")

		assert.Equal(t, 1, code)
		assert.Equal(t, command+" identity ada: get identity by username: identity not found\n", stderr)
		assert.Empty(t, stdout)
	}
}

func TestEscapeSource(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ in, want string }{
		"plain":             {in: "permit (principal, action, resource);", want: "permit (principal, action, resource);"},
		"line breaks, tabs": {in: "// a\n\tb\r\n", want: "// a\n\tb\r\n"},
		"other scripts":     {in: "// Schön, 日本, 🎉", want: "// Schön, 日本, 🎉"},
		"escape sequence":   {in: "// \x1b]0;title\x07", want: `// \u{1b}]0;title\u{7}`},
		"lone CR":           {in: "// permit\rforbid\r", want: `// permit\u{d}forbid\u{d}`},
		"C1 control":        {in: "// \u009b2K", want: `// \u{9b}2K`},
		"bidi override":     {in: "// \u202egnp", want: `// \u{202e}gnp`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, escapeSource(tt.in))
		})
	}
}

func TestReadFirstLine(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ in, want string }{
		"empty":                     {in: "", want: ""},
		"no line ending":            {in: "secret", want: "secret"},
		"LF":                        {in: "secret\n", want: "secret"},
		"CRLF":                      {in: "secret\r\n", want: "secret"},
		"only one CR of the ending": {in: "secret\r\r\n", want: "secret\r"},
		"CR without LF":             {in: "secret\r", want: "secret\r"},
		"spaces":                    {in: " \tsecret \n", want: " \tsecret "},
		"more lines":                {in: "secret\nmore\n", want: "secret"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := readFirstLine(strings.NewReader(tt.in))
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}
