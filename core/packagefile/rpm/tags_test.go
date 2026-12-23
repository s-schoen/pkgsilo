package rpm

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMetadata_Accessors reads the toolbox fixture with the accessors, prints them as build.sh's rpm --query does,
// and compares that with toolbox.query.
func TestMetadata_Accessors(t *testing.T) {
	t.Parallel()
	m, err := parseFile(t, "toolbox.rpm")
	require.NoError(t, err)

	var b strings.Builder
	evr, err := m.EVR()
	require.NoError(t, err)
	buildTime, err := m.BuildTime()
	require.NoError(t, err)
	installed, err := m.InstalledSize()
	require.NoError(t, err)
	archive, err := m.ArchiveSize()
	require.NoError(t, err)
	fmt.Fprintf(&b, "EPOCH=%d\nVERSION=%s\nRELEASE=%s\nBUILDTIME=%d\n", evr.Epoch, evr.Version, evr.Release,
		buildTime.Unix())
	for _, text := range []struct {
		name string
		read func() (string, error)
	}{
		{"LICENSE", m.License},
		{"VENDOR", m.Vendor},
		{"GROUP", m.Group},
		{"BUILDHOST", m.BuildHost},
		{"SOURCERPM", m.SourceRPM},
	} {
		value, err := text.read()
		require.NoError(t, err)
		fmt.Fprintf(&b, "%s=%s\n", text.name, value)
	}
	fmt.Fprintf(&b, "SIZE=%d\nARCHIVESIZE=%d\n", installed, archive)
	for i, name := range []string{
		"PROVIDE", "REQUIRE", "CONFLICT", "OBSOLETE", "RECOMMEND", "SUGGEST", "SUPPLEMENT", "ENHANCE",
	} {
		dependencies, err := m.Dependencies(DependencyKinds[i])
		require.NoError(t, err)
		for _, d := range dependencies {
			fmt.Fprintf(&b, "%s=%s|%d|%s\n", name, d.Name, d.Flags, d.Version)
		}
	}
	files, err := m.Files()
	require.NoError(t, err)
	for _, f := range files {
		fmt.Fprintf(&b, "FILE=%s|%d|%d\n", f.Path, f.Mode, f.Flags)
	}
	changelogs, err := m.Changelogs()
	require.NoError(t, err)
	for _, c := range changelogs {
		fmt.Fprintf(&b, "CHANGELOG=%d|%s|%s\n", c.Time.Unix(), c.Author, c.Text)
	}

	assert.Equal(t, string(readFixture(t, "toolbox.query")), b.String())
}

// TestMetadata_Accessors_Kinds checks what the accessors tell from the toolbox fixture's flags and modes.
func TestMetadata_Accessors_Kinds(t *testing.T) {
	t.Parallel()
	m, err := parseFile(t, "toolbox.rpm")
	require.NoError(t, err)

	files, err := m.Files()
	require.NoError(t, err)
	var dirs, ghosts []string
	for _, f := range files {
		if f.IsDir() {
			dirs = append(dirs, f.Path)
		}
		if f.IsGhost() {
			ghosts = append(ghosts, f.Path)
		}
	}
	assert.Equal(t, []string{
		"/etc/toolbox", "/opt/toolbox", "/opt/toolbox/sbin", "/usr/lib/toolbox", "/usr/share/toolbox",
	}, dirs)
	assert.Equal(t, []string{"/var/log/toolbox.log"}, ghosts)

	requires, err := m.Dependencies(Requires)
	require.NoError(t, err)
	pre := map[string]bool{}
	for _, d := range requires {
		pre[d.Name] = pre[d.Name] || d.Flags.Pre()
	}
	assert.True(t, pre["shadow-utils"], "Requires(pre)")
	assert.True(t, pre["coreutils"], "Requires(post)")
	assert.True(t, pre["/bin/sh"], "the scriptlets' interpreter")
	assert.False(t, pre["grep"], "Requires(preun)")
	assert.False(t, pre["hello"])
	i := slices.IndexFunc(requires, func(d Dependency) bool { return d.Name == "hello" })
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, SenseGreater|SenseEqual, requires[i].Flags.Comparison())
	assert.Equal(t, "1:2.10", requires[i].Version)

	changelogs, err := m.Changelogs()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, time.December, 10, 12, 0, 0, 0, time.UTC), changelogs[0].Time)
}

// TestMetadata_Accessors_Minimal checks the accessors of a package without the tags they read.
func TestMetadata_Accessors_Minimal(t *testing.T) {
	t.Parallel()
	var m Metadata

	for _, kind := range DependencyKinds {
		dependencies, err := m.Dependencies(kind)
		require.NoError(t, err)
		assert.Empty(t, dependencies)
	}
	files, err := m.Files()
	require.NoError(t, err)
	assert.Empty(t, files)
	changelogs, err := m.Changelogs()
	require.NoError(t, err)
	assert.Empty(t, changelogs)
	buildTime, err := m.BuildTime()
	require.NoError(t, err)
	assert.True(t, buildTime.IsZero())
	size, err := m.ArchiveSize()
	require.NoError(t, err)
	assert.Zero(t, size)
	vendor, err := m.Vendor()
	require.NoError(t, err)
	assert.Empty(t, vendor)
	_, err = m.Dependencies(DependencyKind(len(DependencyKinds)))
	require.Error(t, err)
}

// TestMetadata_ArchiveSize checks where the archive size comes from: hello has it only in its signature header.
func TestMetadata_ArchiveSize(t *testing.T) {
	t.Parallel()
	m, err := parseFile(t, "hello.rpm")
	require.NoError(t, err)
	size, err := m.ArchiveSize()
	require.NoError(t, err)
	assert.Equal(t, uint64(280), size)

	long := entry{tag: TagLongArchiveSize, typ: TypeInt64, count: 1}
	tags, err := readTestHeader([]entry{long}, binary.BigEndian.AppendUint64(nil, 5<<32))
	require.NoError(t, err)
	m.Tags = append(m.Tags, tags...)
	size, err = m.ArchiveSize()
	require.NoError(t, err)
	assert.Equal(t, uint64(5<<32), size, "the header's LONGARCHIVESIZE comes first")
}

// TestMetadata_Accessors_Invalid checks that the accessors reject tags that don't fit together, and that
// validateTags, which Parse runs, finds them.
func TestMetadata_Accessors_Invalid(t *testing.T) {
	t.Parallel()
	names := []byte("a\x00b\x00")
	twoInt32 := []byte{0, 0, 0, 0, 0, 0, 0, 1}
	tests := []struct {
		name    string
		entries []entry
		store   []byte
		read    func(Metadata) error
		message string
	}{
		{
			name: "flags of another count",
			entries: []entry{
				{tag: TagRequireName, typ: TypeStringArray, count: 2},
				{tag: TagRequireFlags, typ: TypeInt32, offset: 4, count: 1},
			},
			store:   append(bytes.Clone(names), 0, 0, 0, 0),
			read:    func(m Metadata) error { return errorOf(m.Dependencies(Requires)) },
			message: "REQUIREFLAGS has 1 values, not 2",
		},
		{
			name: "versions of another count",
			entries: []entry{
				{tag: TagProvideName, typ: TypeStringArray, count: 2},
				{tag: TagProvideVersion, typ: TypeStringArray, offset: 4, count: 1},
			},
			store:   append(bytes.Clone(names), '1', 0),
			read:    func(m Metadata) error { return errorOf(m.Dependencies(Provides)) },
			message: "PROVIDEVERSION has 1 values, not 2",
		},
		{
			name:    "names of the wrong type",
			entries: []entry{{tag: TagConflictName, typ: TypeString, count: 1}},
			store:   []byte("a\x00"),
			read:    func(m Metadata) error { return errorOf(m.Dependencies(Conflicts)) },
			message: "CONFLICTNAME is a STRING, not a STRING_ARRAY",
		},
		{
			name: "directory index out of range",
			entries: []entry{
				{tag: TagDirIndexes, typ: TypeInt32, count: 2},
				{tag: TagBaseNames, typ: TypeStringArray, offset: 8, count: 2},
				{tag: TagDirNames, typ: TypeStringArray, offset: 12, count: 1},
			},
			store:   append(append(bytes.Clone(twoInt32), names...), "/\x00"...),
			read:    func(m Metadata) error { return errorOf(m.Files()) },
			message: `file "b" has the directory index 1, of 1 directories`,
		},
		{
			name: "file modes of the wrong type",
			entries: []entry{
				{tag: TagFileModes, typ: TypeInt32, count: 2},
				{tag: TagBaseNames, typ: TypeStringArray, offset: 8, count: 2},
			},
			store:   append(bytes.Clone(twoInt32), names...),
			read:    func(m Metadata) error { return errorOf(m.Files()) },
			message: "FILEMODES is a INT32, not a INT16",
		},
		{
			name: "changelog texts of another count",
			entries: []entry{
				{tag: TagChangelogTime, typ: TypeInt32, count: 2},
				{tag: TagChangelogText, typ: TypeStringArray, offset: 8, count: 1},
			},
			store:   append(bytes.Clone(twoInt32), "a\x00"...),
			read:    func(m Metadata) error { return errorOf(m.Changelogs()) },
			message: "CHANGELOGTEXT has 1 values, not 2",
		},
		{
			name:    "two build times",
			entries: []entry{{tag: TagBuildTime, typ: TypeInt32, count: 2}},
			store:   twoInt32,
			read:    func(m Metadata) error { return errorOf(m.BuildTime()) },
			message: "BUILDTIME has 2 values",
		},
		{
			name:    "installed size as a string",
			entries: []entry{{tag: TagSize, typ: TypeString, count: 1}},
			store:   []byte("1\x00"),
			read:    func(m Metadata) error { return errorOf(m.InstalledSize()) },
			message: "SIZE is a STRING, not a INT32",
		},
		{
			name:    "license as an integer",
			entries: []entry{{tag: TagLicense, typ: TypeInt32, count: 1}},
			store:   []byte{0, 0, 0, 1},
			read:    func(m Metadata) error { return errorOf(m.License()) },
			message: "LICENSE is a INT32, not a STRING",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tags, err := readTestHeader(tt.entries, tt.store)
			require.NoError(t, err)
			m := Metadata{Tags: tags}

			err = tt.read(m)
			require.ErrorIs(t, err, ErrInvalid)
			require.ErrorContains(t, err, tt.message)

			err = m.validateTags()
			require.ErrorIs(t, err, ErrInvalid)
			require.ErrorContains(t, err, tt.message)
		})
	}
}

// TestParse_InvalidTags checks that Parse rejects a package whose tags the accessors can't read: the toolbox fixture
// with one REQUIRENAME less than REQUIREFLAGS.
func TestParse_InvalidTags(t *testing.T) {
	t.Parallel()
	data := readFixture(t, "toolbox.rpm")
	m, err := Parse(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	count := int(binary.BigEndian.Uint32(data[m.HeaderStart+8:]))
	patched := false
	for i := range count {
		e := data[m.HeaderStart+headerIntroSize+int64(i)*entrySize:]
		if TagID(binary.BigEndian.Uint32(e)) == TagRequireName {
			binary.BigEndian.PutUint32(e[12:], binary.BigEndian.Uint32(e[12:])-1)
			patched = true
		}
	}
	require.True(t, patched)

	_, err = Parse(bytes.NewReader(data), int64(len(data)))
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorContains(t, err, "REQUIREFLAGS has 14 values, not 13")
}

func TestDependency_String(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		dependency Dependency
		want       string
	}{
		"any version": {dependency: Dependency{Name: "/bin/sh", Flags: SenseInterp}, want: "/bin/sh"},
		"less":        {dependency: Dependency{Name: "a", Flags: SenseLess, Version: "3"}, want: "a < 3"},
		"at most": {
			dependency: Dependency{Name: "a", Flags: SenseLess | SenseEqual, Version: "1.0-5"}, want: "a <= 1.0-5",
		},
		"equal": {dependency: Dependency{Name: "a", Flags: SenseEqual, Version: "2:3.1-2"}, want: "a = 2:3.1-2"},
		"at least of a scriptlet": {
			dependency: Dependency{Name: "a", Flags: SenseGreater | SenseEqual | SenseScriptPre, Version: "1:2.10"},
			want:       "a >= 1:2.10",
		},
		"greater":               {dependency: Dependency{Name: "a", Flags: SenseGreater, Version: "1"}, want: "a > 1"},
		"comparison of nothing": {dependency: Dependency{Name: "a", Flags: SenseEqual}, want: "a"},
		"not UTF-8":             {dependency: Dependency{Name: "caf\xe9"}, want: "caf\uFFFD"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.dependency.String())
		})
	}
}
