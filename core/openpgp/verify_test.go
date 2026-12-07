package openpgp_test

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"pkgsilo/core/openpgp"
)

// verifyChecks are the checks of testdata/verify/verify.sh: InRelease, the clearsigned message, and Release.gpg, the
// detached signature of Release, each with gpgv and with sqv, as apt runs them.
var verifyChecks = []string{"gpgv-clearsigned", "gpgv-detached", "sqv-clearsigned", "sqv-detached"}

// verifyResult is what testdata/verify/verify.sh prints for a directory.
type verifyResult struct {
	// exitCodes are the exit codes of each check, by check and trust: own or other.
	exitCodes map[string]int
	// logs is the output of the checks.
	logs strings.Builder
	// shown is gpg's colon listing of the key.
	shown []string
}

// TestVerify checks the signatures of keys with the real gpgv and sqv, as apt runs them, in a container built from
// testdata/verify: a clearsigned and a detached signature verify with each when it trusts the key, and fail when it
// trusts another key. The keys are a generated one, the accepted fixtures, and fixtures whose expiry passed and was
// extended, which verify after their old expiry; gpg shows their new expiry.
//
//  1. Sign Release with each key, and give the container the key and the signatures in a directory of their own.
//  2. Run the script, which verifies each against the key and against another key, and shows the keys.
//  3. Check that each verifies against its key only, and the expiry that gpg shows for the extended keys.
func TestVerify(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("starts a container with gpgv and sqv")
	}
	tests := []struct {
		name     string
		key      *openpgp.Key
		extended bool
	}{
		{name: "generated RSA-4096", key: generatedKey(t)},
		{name: "RSA-2048", key: parsed(t, "rsa2048.asc")},
		{name: "Ed25519", key: parsed(t, "ed25519.asc")},
		{name: "RSA-4096 with a signing subkey, extended", key: extended(t, "rsa4096-subkey.asc"), extended: true},
		{name: "expired, extended", key: extended(t, "expired.asc"), extended: true},
	}

	// 1. Sign, and give the container the keys and the signatures.
	// The other key is none of those that sign.
	other, err := newKeys().Parse(t.Context(), fixture(t, "passphrase.asc"), []byte("correct horse battery staple"))
	require.NoError(t, err)
	files := keyFiles(t, "/work/other", other)
	for i, tt := range tests {
		dir := "/work/keys/" + strconv.Itoa(i)
		inRelease, err := newKeys().Clearsign(t.Context(), tt.key, []byte(release))
		require.NoError(t, err)
		releaseGPG, err := newKeys().DetachSign(t.Context(), tt.key, []byte(release))
		require.NoError(t, err)
		files = append(files, keyFiles(t, dir, tt.key)...)
		files = append(files,
			containerFile(dir+"/Release", []byte(release)),
			containerFile(dir+"/InRelease", inRelease),
			containerFile(dir+"/Release.gpg", releaseGPG),
		)
	}

	// 2. Run the script.
	results := runVerifyScript(t, files)

	// 3. Check the results.
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := results[strconv.Itoa(i)]
			require.NotNil(t, result, "no result")
			for _, check := range verifyChecks {
				assert.Equal(t, 0, result.exitCodes[check+" own"], "%s trusting the key; the output:\n%s",
					check, result.logs.String())
				assert.NotEqual(t, 0, result.exitCodes[check+" other"], "%s trusting another key", check)
			}
			if tt.extended {
				assertShownExpiry(t, result.shown, tt.key.ExpiresAt().Unix())
			}
		})
	}
}

// keyFiles returns the files of key's public key in dir: key.asc, armored, as sqv reads it, and key.gpg, binary, as
// gpgv reads it.
func keyFiles(t *testing.T, dir string, key *openpgp.Key) []testcontainers.ContainerFile {
	t.Helper()
	public, err := key.PublicKey()
	require.NoError(t, err)
	block, err := armor.Decode(bytes.NewReader(public))
	require.NoError(t, err)
	binary, err := io.ReadAll(block.Body)
	require.NoError(t, err)

	return []testcontainers.ContainerFile{containerFile(dir+"/key.asc", public), containerFile(dir+"/key.gpg", binary)}
}

func containerFile(path string, content []byte) testcontainers.ContainerFile {
	return testcontainers.ContainerFile{Reader: bytes.NewReader(content), ContainerFilePath: path, FileMode: 0o644}
}

// runVerifyScript runs testdata/verify/verify.sh with files, and returns its results by directory.
func runVerifyScript(t *testing.T, files []testcontainers.ContainerFile) map[string]*verifyResult {
	t.Helper()
	ctx := t.Context()
	ctr, err := testcontainers.Run(ctx, "",
		testcontainers.WithDockerfile(testcontainers.FromDockerfile{Context: "testdata/verify", KeepImage: true}),
		testcontainers.WithFiles(files...),
		testcontainers.WithWaitStrategy(wait.ForExit()),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err, "run the verify script")

	logs, err := ctr.Logs(ctx)
	require.NoError(t, err)
	output, err := io.ReadAll(logs)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(strings.TrimSpace(string(output)), "done"), "output:\n%s", output)

	results := map[string]*verifyResult{}
	result := func(dir string) *verifyResult {
		if results[dir] == nil {
			results[dir] = &verifyResult{exitCodes: map[string]int{}}
		}

		return results[dir]
	}
	var last *verifyResult
	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		switch {
		case len(fields) == 5 && fields[0] == "result":
			code, err := strconv.Atoi(fields[4])
			require.NoError(t, err, line)
			last = result(fields[1])
			last.exitCodes[fields[2]+" "+fields[3]] = code
			last.logs.WriteString(line)
		case len(fields) >= 1 && fields[0] == "log" && last != nil:
			last.logs.WriteString(line)
		case len(fields) == 3 && fields[0] == "show":
			result(fields[1]).shown = append(result(fields[1]).shown, fields[2])
		}
	}

	return results
}

// assertShownExpiry checks that gpg's colon listing shown has expiresAt, in Unix seconds, as the expiry of the
// primary key and of every signing subkey, and none of them expired.
func assertShownExpiry(t *testing.T, shown []string, expiresAt int64) {
	t.Helper()
	keys := 0
	for _, line := range shown {
		// The fields of --with-colons: 1 the record type, 2 the validity, 7 the expiry, 12 the capabilities.
		fields := strings.Split(line, ":")
		if len(fields) < 12 || (fields[0] != "pub" && (fields[0] != "sub" || !strings.Contains(fields[11], "s"))) {
			continue
		}
		keys++
		assert.Equal(t, strconv.FormatInt(expiresAt, 10), fields[6], "the expiry of %s", line)
		assert.NotEqual(t, "e", fields[1], "expired: %s", line)
	}
	assert.Positive(t, keys, "gpg shows no key: %v", shown)
}
