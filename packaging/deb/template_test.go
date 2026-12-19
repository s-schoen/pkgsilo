// Package deb_test checks the files that the Debian package is built from.
package deb_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// template is the file that postinst.sh creates /etc/pkgsilo/pkgsilo.env from.
const template = "pkgsilo.env"

// assignment matches a variable's line, commented out or not. A sentence that mentions an assignment doesn't match,
// since it goes on after the value.
var assignment = regexp.MustCompile(`(?m)^(?:# )?([A-Z][A-Z0-9_]*)=\S*$`)

func TestTemplateNamesTheVariablesOfEnvExample(t *testing.T) {
	t.Parallel()

	want := variables(t, "../../.env.example")
	require.Contains(t, want, "DATABASE_URL")

	assert.ElementsMatch(t, want, variables(t, template))
}

// postinst.sh fills in exactly these lines.
func TestTemplateHasEmptySecrets(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile(template)
	require.NoError(t, err)

	assert.Regexp(t, `(?m)^API_KEY_PEPPER=$`, string(content))
	assert.Regexp(t, `(?m)^SIGNING_KEY_SECRET=$`, string(content))
}

// variables returns the names of the variables in the env file at path.
func variables(t *testing.T, path string) []string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	var names []string
	for _, match := range assignment.FindAllStringSubmatch(string(content), -1) {
		names = append(names, match[1])
	}

	return names
}
