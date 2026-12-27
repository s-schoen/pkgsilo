package app

import (
	"encoding/json/jsontext"
	"flag"
	"os"
	"path/filepath"
	"testing"

	cedarschema "github.com/cedar-policy/cedar-go/x/exp/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// update rewrites the golden files with what the tests get, for a deliberate change of what they pin.
var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// TestSchema pins the Cedar schema that saved policies are validated against, the public contract of
// authorization: the actions are named after the authz tags of the features' types, so renaming a field
// renames its actions, and a stored policy that names the old action no longer matches it. Such a change
// must be deliberate, by rewriting the golden files with -update, and shows up in their diff.
//
// It pins the schema in Cedar's JSON format too, which the web UI is built with, so that the UI needs no
// parser for the human-readable one.
func TestSchema(t *testing.T) {
	t.Parallel()
	got := schema()

	assertGolden(t, "schema.cedarschema", got)
	assertGolden(t, "schema.json", schemaJSON(t, got))
}

// assertGolden checks that the golden file in testdata holds got, after rewriting it with -update.
func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)

	if *update {
		require.NoError(t, os.WriteFile(golden, []byte(got), 0o600))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), got,
		"the schema changed, which can break stored policies; if that's intended, run go test ./app -run TestSchema -update")
}

// schemaJSON converts a Cedar schema from the human-readable format to an indented JSON document, whose
// diff shows each change on its own lines.
func schemaJSON(t *testing.T, source string) string {
	t.Helper()
	var parsed cedarschema.Schema
	require.NoError(t, parsed.UnmarshalCedar([]byte(source)))
	document, err := parsed.MarshalJSON()
	require.NoError(t, err)
	value := jsontext.Value(document)
	require.NoError(t, value.Indent(jsontext.WithIndent("  ")))

	return string(value) + "\n"
}
