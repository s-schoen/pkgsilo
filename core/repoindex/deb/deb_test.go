package deb

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ulikunitz/xz"

	packagedeb "pkgsilo/core/packagefile/deb"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

var now = time.Date(2026, time.December, 10, 12, 30, 45, 500000000, time.UTC)

// fixture parses the .deb that dpkg-deb built in core/packagefile/deb/testdata: hello 1:2.10-3 for amd64.
func fixture(t *testing.T) packagedeb.Metadata {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "packagefile", "deb", "testdata", "hello_xz.deb"))
	require.NoError(t, err)
	m, err := packagedeb.Parse(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	return m
}

// variant returns the fixture's package under another name, version and architecture, as if the control file named
// them, located in the pool under id.
func variant(base packagedeb.Metadata, id, name, version, arch string) Package {
	m := base
	m.Name, m.Version, m.Architecture = name, version, arch
	_, withoutEpoch, ok := strings.Cut(version, ":")
	if !ok {
		withoutEpoch = version
	}
	m.Filename = name + "_" + withoutEpoch + "_" + arch + ".deb"
	m.Fields = slices.Clone(base.Fields)
	for i, f := range m.Fields {
		switch f.Name {
		case "Package":
			m.Fields[i].Value = name
		case "Version":
			m.Fields[i].Value = version
		case "Architecture":
			m.Fields[i].Value = arch
		}
	}
	sum := sha256.Sum256([]byte(id))

	return Package{
		Metadata: m,
		Filename: "pool/" + id + "/" + m.Filename,
		Size:     int64(len(id)) * 1000,
		SHA256:   hex.EncodeToString(sum[:]),
	}
}

// TestRender_Golden renders distributions of the fixture and compares Release and every Packages file, decompressed
// from the .xz, with the golden files in testdata/<case>/.
func TestRender_Golden(t *testing.T) {
	t.Parallel()
	hello := fixture(t)
	tests := []struct {
		name     string
		packages []Package
	}{
		{name: "empty"},
		{name: "one-architecture", packages: []Package{
			variant(hello, "p1", "hello", "1:2.10-3", "amd64"),
		}},
		{name: "several-architectures", packages: []Package{
			variant(hello, "p3", "hello", "1:2.10-3", "arm64"),
			variant(hello, "p4", "hello-doc", "1:2.10-3", "all"),
			variant(hello, "p1", "hello", "1:2.10-3", "amd64"),
			variant(hello, "p2", "hello", "1:2.10-3", "loong64"),
		}},
		{name: "all-only", packages: []Package{
			variant(hello, "p1", "hello-doc", "1:2.10-3", "all"),
		}},
		{name: "two-versions", packages: []Package{
			variant(hello, "p1", "hello", "1:2.10-3", "amd64"),
			variant(hello, "p3", "hello", "2.11-1", "amd64"),
			variant(hello, "p2", "hello", "1:2.10-10", "amd64"),
			variant(hello, "p4", "aardvark", "1.0~rc1", "amd64"),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			index, err := Render(Distribution{Repository: "acme", Name: "stable", Now: now, Packages: tt.packages})
			require.NoError(t, err)

			got := map[string][]byte{"Release": index.Release.Content}
			for _, f := range index.Packages {
				if dir, ok := strings.CutSuffix(f.Path, "Packages.xz"); ok {
					got[dir+"Packages"] = decompress(t, f)
				}
			}
			dir := filepath.Join("testdata", tt.name)
			if *update {
				writeGolden(t, dir, got)
			}
			want := readGolden(t, dir)
			for path := range want {
				assert.Equal(t, string(want[path]), string(got[path]), "%s: rewrite with -update", path)
			}
			assert.ElementsMatch(t, slices.Collect(maps.Keys(want)), slices.Collect(maps.Keys(got)))
		})
	}
}

// TestRender_Files checks that Release lists every index file, the uncompressed ones included, with the hash and size
// of its content, that the compressed files decompress to the listed Packages, and that only the compressed ones are
// served.
func TestRender_Files(t *testing.T) {
	t.Parallel()
	hello := fixture(t)
	index, err := Render(Distribution{Repository: "acme", Name: "stable", Now: now, Packages: []Package{
		variant(hello, "p1", "hello", "1:2.10-3", "amd64"),
		variant(hello, "p2", "hello-doc", "1:2.10-3", "all"),
	}})
	require.NoError(t, err)

	listed := releaseHashes(t, index.Release.Content)
	var paths []string
	for _, f := range index.Packages {
		paths = append(paths, f.Path)
		assert.Equal(t, fmt.Sprintf("%s %d", f.SHA256, f.Size), listed[f.Path], f.Path)
		sum := sha256.Sum256(f.Content)
		assert.Equal(t, hex.EncodeToString(sum[:]), f.SHA256, f.Path)
		assert.Equal(t, int64(len(f.Content)), f.Size, f.Path)

		plain := decompress(t, f)
		uncompressed := strings.TrimSuffix(strings.TrimSuffix(f.Path, ".gz"), ".xz")
		sum = sha256.Sum256(plain)
		assert.Equal(t, fmt.Sprintf("%x %d", sum, len(plain)), listed[uncompressed], f.Path)
	}
	assert.Equal(t, []string{
		"main/binary-all/Packages.gz", "main/binary-all/Packages.xz",
		"main/binary-amd64/Packages.gz", "main/binary-amd64/Packages.xz",
	}, paths)
	assert.Len(t, listed, 6)

	assert.Equal(t, "Release", index.Release.Path)
	assert.Equal(t, append([]File{index.Release}, index.Packages...), index.Files())
}

// TestRender_Stanza checks that a stanza takes Filename, Size and SHA256 from the package, in place of any such field
// of the control file, and leaves out the weak hashes.
func TestRender_Stanza(t *testing.T) {
	t.Parallel()
	p := variant(fixture(t), "p1", "hello", "1:2.10-3", "amd64")
	p.Metadata.Fields = append(p.Metadata.Fields,
		packagedeb.Field{Name: "filename", Value: "../../etc/passwd"},
		packagedeb.Field{Name: "Size", Value: "1"},
		packagedeb.Field{Name: "MD5sum", Value: "d41d8cd98f00b204e9800998ecf8427e"},
		packagedeb.Field{Name: "SHA1", Value: "da39a3ee5e6b4b0d3255bfef95601890afd80709"},
		packagedeb.Field{Name: "SHA256", Value: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	)

	index, err := Render(Distribution{Repository: "acme", Name: "stable", Now: now, Packages: []Package{p}})
	require.NoError(t, err)

	i := slices.IndexFunc(index.Packages, func(f File) bool { return f.Path == "main/binary-amd64/Packages.xz" })
	require.GreaterOrEqual(t, i, 0)
	stanza := string(decompress(t, index.Packages[i]))
	assert.Equal(t, 1, strings.Count(strings.ToLower(stanza), "\nfilename:"))
	assert.Contains(t, stanza, "\nFilename: "+p.Filename+"\nSize: 2000\nSHA256: "+p.SHA256+"\n\n")
	assert.NotContains(t, stanza, "MD5sum")
	assert.NotContains(t, stanza, "SHA1")
}

func TestRender_Date(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		previous time.Time
		want     time.Time
	}{
		{name: "first", want: now.Truncate(time.Second)},
		{name: "previous long ago", previous: now.Add(-time.Hour), want: now.Truncate(time.Second)},
		// Not a second later: builds in quick succession would push the Date ahead of now.
		{name: "previous this second", previous: now.Truncate(time.Second), want: now.Truncate(time.Second)},
		{name: "previous ahead", previous: now.Add(time.Minute), want: now.Add(time.Minute).Truncate(time.Second)},
		{
			name:     "other zone",
			previous: now.In(time.FixedZone("CET", 3600)).Add(time.Minute),
			want:     now.Add(time.Minute).Truncate(time.Second),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			index, err := Render(Distribution{Repository: "acme", Name: "stable", PreviousDate: tt.previous, Now: now})
			require.NoError(t, err)

			assert.Equal(t, tt.want, index.Date)
			assert.Equal(t, time.UTC, index.Date.Location())
			assert.Contains(t, string(index.Release.Content), "\nDate: "+tt.want.Format(time.RFC1123)+"\n")
		})
	}
}

func TestRender_InvalidVersion(t *testing.T) {
	t.Parallel()
	p := variant(fixture(t), "p1", "hello", "not a version", "amd64")

	_, err := Render(Distribution{Repository: "acme", Name: "stable", Now: now, Packages: []Package{p}})

	require.ErrorIs(t, err, packagedeb.ErrInvalid)
}

// writeGolden replaces the golden files in dir with files, by path relative to dir.
func writeGolden(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	require.NoError(t, os.RemoveAll(dir))
	for path, content := range files {
		path = filepath.Join(dir, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, content, 0o600))
	}
}

// readGolden returns the golden files in dir, by path relative to dir.
func readGolden(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)], err = os.ReadFile(path)

		return err
	}))

	return files
}

// decompress returns the content of a .gz or .xz file.
func decompress(t *testing.T, f File) []byte {
	t.Helper()
	var r io.Reader
	var err error
	switch filepath.Ext(f.Path) {
	case ".gz":
		r, err = gzip.NewReader(bytes.NewReader(f.Content))
	case ".xz":
		r, err = xz.NewReader(bytes.NewReader(f.Content))
	default:
		t.Fatalf("%s isn't compressed", f.Path)
	}
	require.NoError(t, err)
	content, err := io.ReadAll(r)
	require.NoError(t, err)

	return content
}

// releaseHashes returns the SHA256 entries of a Release file, as "hash size" by path.
func releaseHashes(t *testing.T, release []byte) map[string]string {
	t.Helper()
	_, list, ok := strings.Cut(string(release), "SHA256:\n")
	require.True(t, ok)
	entries := map[string]string{}
	for line := range strings.Lines(list) {
		fields := strings.Fields(line)
		require.Len(t, fields, 3, line)
		entries[fields[2]] = fields[0] + " " + fields[1]
	}

	return entries
}
