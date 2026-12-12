package rpm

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

	packagerpm "pkgsilo/core/packagefile/rpm"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

var now = time.Date(2026, time.December, 10, 12, 30, 45, 500000000, time.UTC)

// fileTime is the time that createrepo.sh gives the fixtures' files.
var fileTime = time.Unix(1767225600, 0).UTC()

// fixture parses the .rpm that rpmbuild built in core/packagefile/rpm/testdata, and returns it as a package of the
// distribution at location, with the file's size, hash and fileTime.
func fixture(t *testing.T, name, location string) Package {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "packagefile", "rpm", "testdata", name))
	require.NoError(t, err)
	m, err := packagerpm.Parse(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	sum := sha256.Sum256(data)

	return Package{
		Metadata: m, Location: location, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Time: fileTime,
	}
}

// pooled returns the fixture as a package in the pool under id, as the index service locates it.
func pooled(t *testing.T, name, id string) Package {
	t.Helper()
	p := fixture(t, name, "")
	p.Location = "../../pool/" + id + "/" + p.Metadata.Filename

	return p
}

// variant returns the package under another version and architecture, as if its header named them, located in the
// pool under id. The other tags, such as the provides, stay those of the package.
func variant(p Package, id, version, arch string) Package {
	p.Metadata.Version, p.Metadata.Architecture = version, arch
	evr, _ := packagerpm.ParseVersion(version)
	p.Metadata.Filename = p.Metadata.Name + "-" + evr.Version + "-" + evr.Release + "." + arch + ".rpm"
	p.Location = "../../pool/" + id + "/" + p.Metadata.Filename
	sum := sha256.Sum256([]byte(id))
	p.SHA256 = hex.EncodeToString(sum[:])

	return p
}

// metadataFiles returns the decompressed metadata files of the index, by name such as primary.xml.
func metadataFiles(t *testing.T, index Index) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, f := range index.Metadata {
		_, kind, ok := strings.Cut(f.Path, "-")
		require.True(t, ok, f.Path)
		files[strings.TrimSuffix(kind, ".gz")] = decompress(t, f)
	}

	return files
}

// TestRender_CreaterepoC renders the fixtures as createrepo.sh had createrepo_c index them, and compares the output
// with createrepo_c's byte for byte: the metadata decompressed, and repomd.xml but for the hashes and sizes of the
// compressed files, which depend on the compressor.
func TestRender_CreaterepoC(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		fixtures []string
	}{
		{name: "fixtures", fixtures: []string{"toolbox.rpm", "hello.rpm", "greeting.rpm"}},
		{name: "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var packages []Package
			for _, name := range tt.fixtures {
				packages = append(packages, fixture(t, name, name))
			}

			index, err := Render(Distribution{Revision: 7, Now: time.Unix(7, 0), Packages: packages})
			require.NoError(t, err)

			dir := filepath.Join("testdata", "createrepo_c", tt.name)
			got := metadataFiles(t, index)
			for _, name := range []string{"primary.xml", "filelists.xml", "other.xml"} {
				want, err := os.ReadFile(filepath.Join(dir, name))
				require.NoError(t, err)
				assert.Equal(t, string(want), string(got[name]), name)
			}
			want, err := os.ReadFile(filepath.Join(dir, "repomd.xml"))
			require.NoError(t, err)
			assert.Equal(t, withCompressedFiles(t, string(want), index), string(index.RepoMD.Content))
		})
	}
}

// withCompressedFiles returns createrepo_c's repomd.xml with the hashes and sizes of the index's compressed files in
// place of its own.
func withCompressedFiles(t *testing.T, repomd string, index Index) string {
	t.Helper()
	var b strings.Builder
	for data := range strings.SplitAfterSeq(repomd, "</data>\n") {
		for _, f := range index.Metadata {
			if !strings.Contains(data, `<data type="`+strings.TrimSuffix(f.Path[65:], ".xml.gz")+`">`) {
				continue
			}
			checksum := between(t, data, `<checksum type="sha256">`, "<")
			size := between(t, data, "<size>", "<")
			data = strings.ReplaceAll(data, checksum, f.SHA256)
			data = strings.Replace(data, "<size>"+size+"<", fmt.Sprintf("<size>%d<", f.Size), 1)
		}
		b.WriteString(data)
	}

	return b.String()
}

// between returns the text of s between the first start and the following end.
func between(t *testing.T, s, start, end string) string {
	t.Helper()
	_, after, ok := strings.Cut(s, start)
	require.True(t, ok, start)
	value, _, ok := strings.Cut(after, end)
	require.True(t, ok, end)

	return value
}

// TestRender_Golden renders distributions of the fixtures and compares repomd.xml and the decompressed metadata with
// the golden files in testdata/<case>/.
func TestRender_Golden(t *testing.T) {
	t.Parallel()
	hello := pooled(t, "hello.rpm", "p1")
	tests := []struct {
		name     string
		packages []Package
	}{
		{name: "empty"},
		{name: "one-package", packages: []Package{hello}},
		{name: "several-architectures", packages: []Package{
			variant(hello, "p2", "1:2.10-3", "aarch64"),
			pooled(t, "greeting.rpm", "p3"),
			hello,
			variant(hello, "p4", "1:2.10-3", "i686"),
		}},
		{name: "files-dependencies-changelogs", packages: []Package{pooled(t, "toolbox.rpm", "p1")}},
		{name: "versions", packages: []Package{
			hello,
			variant(hello, "p2", "2.11-1", "x86_64"),
			variant(hello, "p3", "1:2.10-10", "x86_64"),
			variant(hello, "p4", "1:2.10~rc1-1", "x86_64"),
			variant(hello, "p5", "2:1.0-1", "x86_64"),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			index, err := Render(Distribution{Revision: 3, Now: now, Packages: tt.packages})
			require.NoError(t, err)

			got := metadataFiles(t, index)
			got["repomd.xml"] = index.RepoMD.Content
			dir := filepath.Join("testdata", tt.name)
			if *update {
				writeGolden(t, dir, got)
			}
			want := readGolden(t, dir)
			for name := range want {
				assert.Equal(t, string(want[name]), string(got[name]), "%s: rewrite with -update", name)
			}
			assert.ElementsMatch(t, slices.Collect(maps.Keys(want)), slices.Collect(maps.Keys(got)))
		})
	}
}

// TestRender_Files checks that repomd.xml lists every metadata file under its hash-prefixed name, with the hash and
// size of the compressed and the uncompressed content.
func TestRender_Files(t *testing.T) {
	t.Parallel()
	index, err := Render(Distribution{Revision: 12, Now: now, Packages: []Package{pooled(t, "hello.rpm", "p1")}})
	require.NoError(t, err)

	repomd := string(index.RepoMD.Content)
	assert.Contains(t, repomd, "  <revision>12</revision>\n")
	require.Len(t, index.Metadata, 3)
	for i, kind := range []string{"primary", "filelists", "other"} {
		f := index.Metadata[i]
		sum := sha256.Sum256(f.Content)
		assert.Equal(t, hex.EncodeToString(sum[:]), f.SHA256, kind)
		assert.Equal(t, int64(len(f.Content)), f.Size, kind)
		assert.Equal(t, f.SHA256+"-"+kind+".xml.gz", f.Path)

		data := between(t, repomd, `<data type="`+kind+`">`, "</data>")
		plain := decompress(t, f)
		openSum := sha256.Sum256(plain)
		assert.Contains(t, data, "\n    <checksum type=\"sha256\">"+f.SHA256+"</checksum>\n")
		assert.Contains(t, data, "\n    <open-checksum type=\"sha256\">"+hex.EncodeToString(openSum[:])+"</open-checksum>\n")
		assert.Contains(t, data, "\n    <location href=\"repodata/"+f.Path+"\"/>\n")
		assert.Contains(t, data, fmt.Sprintf("\n    <timestamp>%d</timestamp>\n", now.Unix()))
		assert.Contains(t, data, fmt.Sprintf("\n    <size>%d</size>\n    <open-size>%d</open-size>\n", f.Size, len(plain)))
	}

	assert.Equal(t, "repomd.xml", index.RepoMD.Path)
	assert.Equal(t, append([]File{index.RepoMD}, index.Metadata...), index.Files())
}

func TestRender_Timestamp(t *testing.T) {
	t.Parallel()
	second := now.Truncate(time.Second)
	tests := []struct {
		name     string
		previous time.Time
		want     time.Time
	}{
		{name: "first", want: second},
		{name: "previous long ago", previous: now.Add(-time.Hour), want: second},
		// Not a second later: builds in quick succession would push the timestamp ahead of now.
		{name: "previous this second", previous: second, want: second},
		{name: "previous ahead", previous: now.Add(time.Minute), want: second.Add(time.Minute)},
		{
			name:     "other zone",
			previous: now.In(time.FixedZone("CET", 3600)).Add(time.Minute),
			want:     second.Add(time.Minute),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			index, err := Render(Distribution{PreviousTimestamp: tt.previous, Now: now})
			require.NoError(t, err)

			assert.Equal(t, tt.want, index.Timestamp)
			assert.Equal(t, time.UTC, index.Timestamp.Location())
			assert.Equal(t, 3, strings.Count(string(index.RepoMD.Content),
				fmt.Sprintf("<timestamp>%d</timestamp>", tt.want.Unix())))
		})
	}
}

func TestRender_Location(t *testing.T) {
	t.Parallel()
	p := pooled(t, "hello.rpm", "p1")
	p.Location = `../../pool/p1/a&b"<c>.rpm`

	index, err := Render(Distribution{Now: now, Packages: []Package{p}})
	require.NoError(t, err)

	assert.Contains(t, string(metadataFiles(t, index)["primary.xml"]),
		"\n  <location href=\"../../pool/p1/a&amp;b&quot;&lt;c&gt;.rpm\"/>\n")
}

func TestRender_InvalidVersion(t *testing.T) {
	t.Parallel()
	p := pooled(t, "hello.rpm", "p1")
	p.Metadata.Version = "not a version"

	_, err := Render(Distribution{Now: now, Packages: []Package{p}})

	require.ErrorIs(t, err, packagerpm.ErrInvalid)
	require.ErrorContains(t, err, p.Location)
}

func TestEscape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		in              string
		text, attribute string
	}{
		{name: "plain", in: "Exämple Corp", text: "Exämple Corp", attribute: "Exämple Corp"},
		{
			name: "markup", in: `a & <b> "c" 'd'`,
			text: `a &amp; &lt;b&gt; "c" 'd'`, attribute: `a &amp; &lt;b&gt; &quot;c&quot; 'd'`,
		},
		{name: "whitespace", in: "a\tb\nc\rd", text: "a\tb\nc&#13;d", attribute: "a&#9;b&#10;c&#13;d"},
		{name: "control characters", in: "a\x00b\x1bc\x7f", text: "a�b�c\x7f", attribute: "a�b�c\x7f"},
		{name: "non-characters", in: "a￾b￿", text: "a�b�", attribute: "a�b�"},
		{name: "latin-1", in: "Ex\xe4mple\x01", text: "Exämple�", attribute: "Exämple�"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.text, escapeText(tt.in))
			assert.Equal(t, tt.attribute, escapeAttribute(tt.in))
		})
	}
}

func TestPrimaryDependencies(t *testing.T) {
	t.Parallel()
	const (
		eq  = packagerpm.SenseEqual
		ge  = packagerpm.SenseGreater | packagerpm.SenseEqual
		pre = packagerpm.SenseScriptPre
	)
	dependencies := make(map[packagerpm.DependencyKind][]packagerpm.Dependency)
	dependencies[packagerpm.Provides] = []packagerpm.Dependency{
		{Name: "foo", Flags: eq, Version: "1:2.0-3"},
		{Name: "config(foo)", Flags: eq | 1<<28, Version: "1:2.0-3"},
		{Name: "bad", Flags: eq, Version: "x:1"},
	}
	dependencies[packagerpm.Requires] = []packagerpm.Dependency{
		{Name: "rpmlib(PayloadFilesHavePrefix)", Flags: eq | packagerpm.SenseRPMLib, Version: "4.0-1"},
		{Name: "config(foo)", Flags: eq | 1<<28, Version: "1:2.0-3"},
		{Name: "/usr/bin/foo"},
		{Name: "/usr/share/foo/data"},
		{Name: "/bin/sh"},
		{Name: "/bin/sh", Flags: pre | packagerpm.SenseInterp},
		{Name: "/bin/sh", Flags: packagerpm.SenseScriptPost | packagerpm.SenseInterp},
		{Name: "/bin/sh"},
		{Name: "bar", Flags: ge, Version: "2"},
		{Name: "legacy-recommendation", Flags: packagerpm.SenseMissingOK},
		{Name: "baz", Flags: packagerpm.SenseLess | packagerpm.SenseGreater, Version: "1"},
		{Name: "qux", Flags: ge, Version: ":1-"},
		{Name: ""},
	}
	dependencies[packagerpm.Recommends] = []packagerpm.Dependency{{Name: "recommendation"}}
	files := []packagerpm.File{{Path: "/usr/bin/foo"}, {Path: "/usr/share/foo/data"}}
	read := func(kind packagerpm.DependencyKind) ([]packagerpm.Dependency, error) {
		return dependencies[kind], nil
	}

	lists, err := primaryDependencies(read, files)
	require.NoError(t, err)

	assert.Equal(t, []dependencyList{
		{element: "rpm:provides", dependencies: []dependency{
			{name: "foo", flags: "EQ", epoch: "1", version: "2.0", release: "3"},
			{name: "config(foo)", flags: "EQ", epoch: "1", version: "2.0", release: "3"},
		}},
		{element: "rpm:requires", dependencies: []dependency{
			{name: "/usr/share/foo/data"},
			{name: "/bin/sh"},
			{name: "/bin/sh", pre: true},
			{name: "/bin/sh"},
			{name: "bar", flags: "GE", epoch: "0", version: "2"},
			{name: "baz", epoch: "0", version: "1"},
			{name: "qux", flags: "GE", epoch: "0", version: "1"},
		}},
		{element: "rpm:recommends", dependencies: []dependency{
			{name: "legacy-recommendation"},
			{name: "recommendation"},
		}},
	}, lists)

	var b bytes.Buffer
	lists[1].write(&b)
	assert.Contains(t, b.String(), "\n      <rpm:entry name=\"baz\"/>\n", "a version only with a comparison")
	assert.Contains(t, b.String(), "\n      <rpm:entry name=\"/bin/sh\" pre=\"1\"/>\n")
}

func TestOtherChangelogs(t *testing.T) {
	t.Parallel()
	day := func(d int) time.Time { return time.Date(2025, time.December, d, 12, 0, 0, 0, time.UTC) }
	var changelogs []packagerpm.Changelog
	for d := 12; d >= 1; d-- {
		changelogs = append(changelogs, packagerpm.Changelog{Time: day(d), Author: fmt.Sprintf("Jane %d  ", d), Text: "x"})
	}
	changelogs[1].Time = day(12)
	changelogs[2].Time = day(12)
	changelogs[3].Author = "   "

	got := otherChangelogs(changelogs)

	require.Len(t, got, ChangelogLimit)
	assert.Equal(t, changelog{author: "Jane 3", text: "x", date: day(3).Unix()}, got[0], "the oldest kept")
	assert.Equal(t, changelog{author: " ", text: "x", date: day(9).Unix()}, got[6])
	assert.Equal(t, []int64{day(12).Unix(), day(12).Unix() + 1, day(12).Unix() + 2},
		[]int64{got[7].date, got[8].date, got[9].date}, "the newer of the same date a second later each")
	assert.Equal(t, "Jane 12", got[9].author)
	assert.Empty(t, otherChangelogs(nil))
}

// writeGolden replaces the golden files in dir with files, by name.
func writeGolden(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.MkdirAll(dir, 0o750))
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o600))
	}
}

// readGolden returns the golden files in dir, by name.
func readGolden(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	files := map[string][]byte{}
	for _, e := range entries {
		files[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name()))
		require.NoError(t, err)
	}

	return files
}

// decompress returns the content of a .gz file.
func decompress(t *testing.T, f File) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(f.Content))
	require.NoError(t, err)
	content, err := io.ReadAll(r)
	require.NoError(t, err)

	return content
}
