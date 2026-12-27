package service

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cedar-policy/cedar-go/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/authz"
)

// TestExperimentalCedarOnlyInChecks checks that checks.go, the Engine's CanSome and the test that pins the
// schema are the only users of cedar-go's x/exp packages, which may break at any time: no decision that
// enforces may depend on them. CanSome's decisions are hints only, and its engine tests pin the behavior that
// it relies on.
func TestExperimentalCedarOnlyInChecks(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../..")
	require.NoError(t, err)

	var importers []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && strings.HasPrefix(entry.Name(), ".") && path != root:
			return filepath.SkipDir
		case entry.IsDir() || !strings.HasSuffix(path, ".go"):
			return nil
		}

		imports, err := importsExperimentalCedar(path)
		if err != nil || !imports {
			return err
		}
		rel, err := filepath.Rel(root, path)
		importers = append(importers, rel)

		return err
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"app/schema_test.go", "core/authz/engine.go", "feature/policy/service/checks.go"}, importers)
}

// importsExperimentalCedar reports whether the Go file at path imports any of cedar-go's x/exp packages.
func importsExperimentalCedar(path string) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return false, err
	}

	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return false, err
		}
		if strings.HasPrefix(imported, "github.com/cedar-policy/cedar-go/x/exp") {
			return true, nil
		}
	}

	return false, nil
}

// TestAppendReferencesOfValue checks that the groups and identities inside sets and records count too, each
// once, and that other entities don't, should Cedar ever hand them over as one value instead of a node for
// each element.
func TestAppendReferencesOfValue(t *testing.T) {
	t.Parallel()
	group := func(id string) types.EntityUID { return types.NewEntityUID("Group", types.String(id)) }
	identity := func(id string) types.EntityUID { return types.NewEntityUID("Identity", types.String(id)) }

	got := appendReferencesOfValue([]types.EntityUID{group("a")}, types.NewSet(
		group("a"),
		group("b"),
		identity("a"),
		types.NewEntityUID("APIKey", "c"),
		types.NewRecord(types.RecordMap{"d": group("d"), "b": types.NewSet(group("b"), identity("e"))}),
		types.String("f"),
	))

	assert.ElementsMatch(t, []types.EntityUID{group("a"), group("b"), identity("a"), group("d"), identity("e")}, got)
}

// TestChecker_ParentAttributesContext checks that policies are validated against a type's parent and
// attributes and an action's context, so that saving one that reads an undeclared attribute or context
// member fails.
func TestChecker_ParentAttributesContext(t *testing.T) {
	t.Parallel()
	checker, err := newChecker(authz.Schema(
		authz.Declaration{Type: "Repository", Actions: []authz.Action{authz.NewAction("repository:read")}},
		authz.Declaration{
			Type:       "Package",
			Parent:     "Repository",
			Attributes: []string{"name", "version"},
			Actions: []authz.Action{
				authz.NewAction("package:read"),
				authz.NewAction("package:publish").WithContext("distribution"),
			},
		},
	))
	require.NoError(t, err)

	tests := []struct {
		name    string
		source  string
		wantErr bool
	}{
		{
			name:   "in a parent",
			source: `permit (principal, action, resource in Repository::"r");`,
		},
		{
			name:   "a declared attribute",
			source: `forbid (principal, action, resource is Package) when { resource.version like "*~rc*" };`,
		},
		{
			name: "a declared context member",
			source: `permit (principal, action == Action::"package:publish", resource)
				when { context.distribution == "testing" };`,
		},
		{
			name:    "an undeclared attribute",
			source:  `permit (principal, action, resource is Package) when { resource.release == "1" };`,
			wantErr: true,
		},
		{
			name: "an undeclared context member",
			source: `permit (principal, action == Action::"package:publish", resource)
				when { context.component == "main" };`,
			wantErr: true,
		},
		{
			name: "the context of an action without one",
			source: `permit (principal, action == Action::"package:read", resource)
				when { context.distribution == "testing" };`,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := checker.check(tt.source)
			if tt.wantErr {
				var invalid *InvalidPolicyError
				assert.ErrorAs(t, err, &invalid)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestChecker_Anonymous checks that policies can permit the anonymous principal the actions declared for it, and
// that those actions keep validating in the policies of identities.
func TestChecker_Anonymous(t *testing.T) {
	t.Parallel()
	checker, err := newChecker(authz.Schema(authz.Declaration{Type: "Repository", Actions: []authz.Action{
		authz.NewAction("repository:read"),
		authz.NewAction("repository:pull").WithContext("distribution").WithAnonymous(),
	}}))
	require.NoError(t, err)

	tests := []struct {
		name    string
		source  string
		wantErr bool
	}{
		{
			name: "a public distribution",
			source: `permit (principal == Anonymous::"anonymous", action == Action::"repository:pull",
				resource == Repository::"r") when { context.distribution == "stable" };`,
		},
		{
			name:   "is Anonymous",
			source: `permit (principal is Anonymous, action == Action::"repository:pull", resource);`,
		},
		{
			name:   "every action",
			source: `permit (principal is Anonymous, action, resource);`,
		},
		{
			name:   "an unconstrained principal",
			source: `permit (principal, action, resource) when { principal in Group::"5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b" };`,
		},
		{
			name:   "a forbid on identities",
			source: `forbid (principal is Identity, action == Action::"repository:pull", resource);`,
		},
		{
			name:    "an action not declared for it",
			source:  `permit (principal is Anonymous, action == Action::"repository:read", resource);`,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := checker.check(tt.source)
			if tt.wantErr {
				var invalid *InvalidPolicyError
				assert.ErrorAs(t, err, &invalid)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestChecker_EditorFiles checks the sources that keep the web UI's editor in step with the checker: the UI's
// test (ui/src/features/policies/utils/cedar-checks.test.ts) runs the editor's own check on the same files, so
// that whatever the editor calls an error is one here.
func TestChecker_EditorFiles(t *testing.T) {
	t.Parallel()
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "app", "testdata", "schema.cedarschema"))
	require.NoError(t, err)
	checker, err := newChecker(string(schema))
	require.NoError(t, err)

	for directory, wantErr := range map[string]bool{"rejected": true, "saved": false} {
		files, err := filepath.Glob(filepath.Join("..", "testdata", "editor", directory, "*.cedar"))
		require.NoError(t, err)
		require.NotEmpty(t, files)

		for _, file := range files {
			t.Run(directory+"/"+filepath.Base(file), func(t *testing.T) {
				t.Parallel()
				source, err := os.ReadFile(file)
				require.NoError(t, err)

				_, err = checker.check(string(source))
				if wantErr {
					var invalid *InvalidPolicyError
					require.ErrorAs(t, err, &invalid)
				} else {
					require.NoError(t, err)
				}
			})
		}
	}
}
