package packagefile_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/packagefile"
	"pkgsilo/core/packagefile/rpm"
	"pkgsilo/test/packagetest"
)

// parse parses the file as the format.
func parse(t *testing.T, format string, file []byte) packagefile.Metadata {
	t.Helper()
	m, err := packagefile.NewParser(tracenoop.NewTracerProvider()).
		Parse(t.Context(), format, bytes.NewReader(file), int64(len(file)))
	require.NoError(t, err)

	return m
}

// TestMetadata_Dependencies_Deb checks every kind, in the order of the groups rather than that of the fields.
func TestMetadata_Dependencies_Deb(t *testing.T) {
	t.Parallel()
	pkg := packagetest.NewDeb("hello", "1.0", "amd64")
	pkg.Fields = append(pkg.Fields,
		packagetest.Field{Name: "Provides", Value: "greeter (= 1.0)"},
		packagetest.Field{Name: "Replaces", Value: "hello-old"},
		packagetest.Field{Name: "Conflicts", Value: "goodbye"},
		packagetest.Field{Name: "Breaks", Value: "hello-old (<< 1.0)"},
		packagetest.Field{Name: "Enhances", Value: "shell"},
		packagetest.Field{Name: "Suggests", Value: "hello-doc"},
		packagetest.Field{Name: "Recommends", Value: ""},
		packagetest.Field{Name: "Depends", Value: "libc6 (>= 2.34), default-mta | mail-transport-agent, libc6 (>= 2.34)"},
		packagetest.Field{Name: "Pre-Depends", Value: "dpkg (>= 1.19)"},
	)

	got, err := parse(t, packagefile.FormatDeb, pkg.Build(t)).Dependencies()

	require.NoError(t, err)
	assert.Equal(t, []packagefile.DependencyGroup{
		{Kind: "preDepends", Items: []string{"dpkg (>= 1.19)"}},
		{Kind: "depends", Items: []string{"libc6 (>= 2.34)", "default-mta | mail-transport-agent"}},
		{Kind: "suggests", Items: []string{"hello-doc"}},
		{Kind: "enhances", Items: []string{"shell"}},
		{Kind: "breaks", Items: []string{"hello-old (<< 1.0)"}},
		{Kind: "conflicts", Items: []string{"goodbye"}},
		{Kind: "replaces", Items: []string{"hello-old"}},
		{Kind: "provides", Items: []string{"greeter (= 1.0)"}},
	}, got)
}

// TestMetadata_Dependencies_RPM checks every kind of the package that rpmbuild built, which toolbox.query lists
// as rpm does: /bin/sh, required by two scriptlets, comes once, and those on rpmlib are left out.
func TestMetadata_Dependencies_RPM(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile(filepath.Join("rpm", "testdata", "toolbox.rpm"))
	require.NoError(t, err)

	got, err := parse(t, packagefile.FormatRPM, file).Dependencies()

	require.NoError(t, err)
	assert.Equal(t, []packagefile.DependencyGroup{
		{Kind: "requires", Items: []string{
			"/bin/sh", "/usr/bin/toolbox", "/usr/share/toolbox/data", "config(toolbox) = 2:3.1-2", "coreutils",
			"greeting < 3", "grep", "hello >= 1:2.10", "shadow-utils",
		}},
		{Kind: "recommends", Items: []string{"hello-doc"}},
		{Kind: "suggests", Items: []string{"fancy-themes >= 2"}},
		{Kind: "supplements", Items: []string{"(hello and greeting)"}},
		{Kind: "enhances", Items: []string{"greeting"}},
		{Kind: "conflicts", Items: []string{"oldtools <= 1.0-5"}},
		{Kind: "obsoletes", Items: []string{"toolkit < 3"}},
		{Kind: "provides", Items: []string{
			"config(toolbox) = 2:3.1-2", "toolbox = 2:3.1-2", "toolbox(x86-64) = 2:3.1-2", "toolbox-cli",
			"toolkit = 3.1-2",
		}},
	}, got)
}

// TestMetadata_Dependencies_RPMMissingOK checks that a requirement that may be missing is a recommendation, listed once
// with those that the package states as such, and that a package whose requirements may all be missing has none.
func TestMetadata_Dependencies_RPMMissingOK(t *testing.T) {
	t.Parallel()
	const atLeast = uint32(rpm.SenseGreater | rpm.SenseEqual)
	missingOK := packagetest.RpmDependency{
		Name: "legacy-tool", Version: "2", Flags: atLeast | uint32(rpm.SenseMissingOK),
	}
	tests := map[string]struct {
		requires, recommends []packagetest.RpmDependency
		want                 []packagefile.DependencyGroup
	}{
		"with others": {
			requires: []packagetest.RpmDependency{{Name: "bash"}, missingOK, {Name: "zlib", Version: "1", Flags: atLeast}},
			recommends: []packagetest.RpmDependency{
				{Name: "hello-doc"}, {Name: "legacy-tool", Version: "2", Flags: atLeast},
			},
			want: []packagefile.DependencyGroup{
				{Kind: "requires", Items: []string{"bash", "zlib >= 1"}},
				{Kind: "recommends", Items: []string{"legacy-tool >= 2", "hello-doc"}},
			},
		},
		"alone": {
			requires: []packagetest.RpmDependency{missingOK},
			want:     []packagefile.DependencyGroup{{Kind: "recommends", Items: []string{"legacy-tool >= 2"}}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pkg := packagetest.NewRpm("hello", "1.0", "1", "x86_64")
			pkg.Requires, pkg.Recommends = tt.requires, tt.recommends

			got, err := parse(t, packagefile.FormatRPM, pkg.Build(t)).Dependencies()

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMetadata_Dependencies_None(t *testing.T) {
	t.Parallel()

	got, err := parse(t, packagefile.FormatDeb, packagetest.NewDeb("hello", "1.0", "all").Build(t)).Dependencies()

	require.NoError(t, err)
	assert.Empty(t, got)
}
