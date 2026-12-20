package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/databasetest"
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

// login logs in to the server at addr and returns the status of the response.
func login(t *testing.T, addr, body string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+addr+"/api/v1/sessions",
		strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return res.StatusCode
}

func TestRun_Identity_Usage(t *testing.T) {
	t.Parallel()

	code, stdout, stderr := runIdentity(t, failingReader{t})

	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, "pkgsilo identity [command]")
	assert.Contains(t, stdout, "Create an identity with a password")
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
	assert.Empty(t, stderr)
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
