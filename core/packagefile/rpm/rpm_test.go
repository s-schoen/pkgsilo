package rpm

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/packagetest"
)

// The tags that the tests look at beyond those that Parse reads.
const (
	tagBasenames    TagID = 1117
	sigTagSHA256    TagID = 273
	sigTagRSAHeader TagID = 268
)

// readFixture reads the fixture testdata/name.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return data
}

// parseFile parses the fixture testdata/name.
func parseFile(t *testing.T, name string) (Metadata, error) {
	t.Helper()
	data := readFixture(t, name)

	return Parse(bytes.NewReader(data), int64(len(data)))
}

// readQuery reads what build.sh's rpm --query printed: NAME=value lines, DESCRIPTION last and spanning lines.
func readQuery(t *testing.T, name string) map[string]string {
	t.Helper()
	data := readFixture(t, name)
	before, description, ok := strings.Cut(string(data), "DESCRIPTION=")
	require.True(t, ok)
	fields := map[string]string{"DESCRIPTION": strings.TrimSuffix(description, "\n")}
	scanner := bufio.NewScanner(strings.NewReader(before))
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		require.True(t, ok)
		fields[key] = value
	}

	return fields
}

// TestParse_Fixtures parses the packages that rpmbuild built, and compares them with what rpm --query printed.
func TestParse_Fixtures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		file, query string
		version     string
		filename    string
	}{
		{file: "hello.rpm", query: "hello.query", version: "1:2.10-3", filename: "hello-2.10-3.x86_64.rpm"},
		{file: "hello-signed.rpm", query: "hello.query", version: "1:2.10-3", filename: "hello-2.10-3.x86_64.rpm"},
		{file: "greeting.rpm", query: "greeting.query", version: "2.10-3", filename: "greeting-2.10-3.noarch.rpm"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			query := readQuery(t, tt.query)
			got, err := parseFile(t, tt.file)
			require.NoError(t, err)

			assert.Equal(t, query["NAME"], got.Name)
			assert.Equal(t, tt.version, got.Version)
			assert.Equal(t, query["ARCH"], got.Architecture)
			assert.Equal(t, query["SUMMARY"], got.Summary)
			assert.Equal(t, query["DESCRIPTION"], got.Description)
			assert.Equal(t, query["PACKAGER"], got.Maintainer)
			assert.Equal(t, query["URL"], got.Homepage)
			assert.Equal(t, tt.filename, got.Filename)

			for _, f := range []field{fieldVersion, fieldRelease, {TagSourceRPM, "SOURCERPM"}} {
				id, key := f.id, f.name
				tag, ok := got.Tag(id)
				require.True(t, ok, key)
				assert.Equal(t, []string{query[key]}, tag.Strings(), key)
			}
			epoch, ok := got.Tag(TagEpoch)
			assert.Equal(t, query["EPOCH"] != "(none)", ok)
			if ok {
				assert.Equal(t, "1", query["EPOCH"])
				assert.Equal(t, []uint64{1}, epoch.Integers())
			}
			basenames, ok := got.Tag(tagBasenames)
			require.True(t, ok)
			assert.Equal(t, TypeStringArray, basenames.Type)
			assert.Equal(t, []string{"README"}, basenames.Strings())
		})
	}
}

// TestParse_HeaderRange checks the header's range against the digest of the header in the signature header.
func TestParse_HeaderRange(t *testing.T) {
	t.Parallel()
	data := readFixture(t, "hello.rpm")
	got, err := Parse(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	digest, ok := findTag(got.SignatureTags, sigTagSHA256)
	require.True(t, ok)
	sum := sha256.Sum256(data[got.HeaderStart:got.HeaderEnd])
	assert.Equal(t, []string{hex.EncodeToString(sum[:])}, digest.Strings())
}

func TestParse_Signed(t *testing.T) {
	t.Parallel()
	unsigned, err := parseFile(t, "hello.rpm")
	require.NoError(t, err)
	signed, err := parseFile(t, "hello-signed.rpm")
	require.NoError(t, err)

	assert.Equal(t, unsigned.Tags, signed.Tags)
	_, ok := findTag(unsigned.SignatureTags, sigTagRSAHeader)
	assert.False(t, ok)
	signature, ok := findTag(signed.SignatureTags, sigTagRSAHeader)
	require.True(t, ok)
	assert.Equal(t, TypeBin, signature.Type)
	assert.Len(t, signature.Bytes(), signature.Count)
}

func TestParse_BrokenFixtures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		file    string
		message string
		limit   bool
	}{
		{file: "not-rpm.rpm", message: "not an rpm file"},
		{file: "source.rpm", message: "it's a source package"},
		{file: "truncated-header.rpm", message: "the file ends early"},
		{file: "path-name.rpm", message: `NAME "../hi" may not hold a slash`},
		{file: "oversized-header.rpm", message: "the header holds more than 16777216 bytes", limit: true},
		{file: "too-many-entries.rpm", message: "the header has more than 4096 entries", limit: true},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			_, err := parseFile(t, tt.file)

			require.ErrorIs(t, err, ErrInvalid)
			require.ErrorContains(t, err, tt.message)
			assert.Equal(t, tt.limit, errors.Is(err, ErrLimitExceeded))
		})
	}
}

func TestParse_Built(t *testing.T) {
	t.Parallel()
	valid := packagetest.NewRpm("foo", "1.0", "1", "x86_64")
	with := func(change func(r *packagetest.Rpm)) packagetest.Rpm {
		r := valid
		change(&r)
		return r
	}
	tests := []struct {
		name    string
		rpm     packagetest.Rpm
		message string
	}{
		{name: "valid", rpm: valid},
		{name: "unusual characters", rpm: packagetest.NewRpm("Foo_Bar+1.x", "1.0~rc1^git2", "1.fc43_x", "i686")},
		{name: "empty name", rpm: packagetest.NewRpm("", "1.0", "1", "x86_64"), message: "the header has no NAME"},
		{name: "slash in name", rpm: packagetest.NewRpm("foo/bar", "1.0", "1", "x86_64"), message: `NAME "foo/bar"`},
		{name: "space in name", rpm: packagetest.NewRpm("foo bar", "1.0", "1", "x86_64"), message: "NAME"},
		{name: "control character in name", rpm: packagetest.NewRpm("foo\x1b", "1.0", "1", "x86_64"), message: "NAME"},
		{name: "invalid UTF-8 in name", rpm: packagetest.NewRpm("foo\xff", "1.0", "1", "x86_64"), message: "NAME"},
		{name: "non-breaking space", rpm: packagetest.NewRpm("foo ", "1.0", "1", "x86_64"), message: "NAME"},
		{name: "empty version", rpm: packagetest.NewRpm("foo", "", "1", "x86_64"), message: "no VERSION"},
		{name: "hyphen in version", rpm: packagetest.NewRpm("foo", "1.0-2", "1", "x86_64"), message: `VERSION "1.0-2"`},
		{name: "colon in version", rpm: packagetest.NewRpm("foo", "1:0", "1", "x86_64"), message: `VERSION "1:0"`},
		{name: "path-like version", rpm: packagetest.NewRpm("foo", "../x", "1", "x86_64"), message: "VERSION"},
		{name: "hyphen in release", rpm: packagetest.NewRpm("foo", "1.0", "1-2", "x86_64"), message: `RELEASE "1-2"`},
		{name: "tab in release", rpm: packagetest.NewRpm("foo", "1.0", "1\t", "x86_64"), message: "RELEASE"},
		{name: "empty architecture", rpm: packagetest.NewRpm("foo", "1.0", "1", ""), message: "no ARCH"},
		{name: "path-like architecture", rpm: packagetest.NewRpm("foo", "1.0", "1", "../x"), message: "ARCH"},
		{
			name:    "control character in summary",
			rpm:     with(func(r *packagetest.Rpm) { r.Summary = "a\rfoo" }),
			message: "SUMMARY holds control characters",
		},
		{
			name:    "invalid UTF-8 in description",
			rpm:     with(func(r *packagetest.Rpm) { r.Description = "a \xff foo" }),
			message: "DESCRIPTION isn't valid UTF-8",
		},
		{
			name: "newlines and tabs in description",
			rpm:  with(func(r *packagetest.Rpm) { r.Description = "a\n\tfoo" }),
		},
		{
			name:    "source package",
			rpm:     with(func(r *packagetest.Rpm) { r.Source = true }),
			message: "it's a source package",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := tt.rpm.Build(t)
			_, err := Parse(bytes.NewReader(data), int64(len(data)))

			if tt.message != "" {
				require.ErrorIs(t, err, ErrInvalid)
				require.ErrorContains(t, err, tt.message)
				return
			}
			require.NoError(t, err)
		})
	}
}

// TestParse_SourceByTags checks that a package whose lead says binary is still a source package without SOURCERPM.
func TestParse_SourceByTags(t *testing.T) {
	t.Parallel()
	r := packagetest.NewRpm("foo", "1.0", "1", "noarch")
	r.Source = true
	data := r.Build(t)
	data[7] = leadBinary

	_, err := Parse(bytes.NewReader(data), int64(len(data)))
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorContains(t, err, "it's a source package")
}

func TestParse_Lead(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		change  func(lead []byte)
		message string
	}{
		{name: "format version 4", change: func(lead []byte) { lead[4] = 4 }},
		{name: "format version 2", change: func(lead []byte) { lead[4] = 2 }, message: "unsupported format version 2"},
		{name: "package type 2", change: func(lead []byte) { lead[7] = 2 }, message: "unknown package type 2"},
		{name: "signature type 0", change: func(lead []byte) { lead[79] = 0 }, message: "unsupported signature type 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := packagetest.NewRpm("foo", "1.0", "1", "noarch").Build(t)
			tt.change(data)
			_, err := Parse(bytes.NewReader(data), int64(len(data)))

			if tt.message != "" {
				require.ErrorIs(t, err, ErrInvalid)
				require.ErrorContains(t, err, tt.message)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestParse_Truncated(t *testing.T) {
	t.Parallel()
	data := readFixture(t, "hello.rpm")

	for _, size := range []int{0, 3, 95, 96, 100, 112, 200, 1000, 5000, len(data) - 1} {
		_, err := Parse(bytes.NewReader(data[:size]), int64(size))
		require.ErrorIs(t, err, ErrInvalid, "size %d", size)
	}

	got, err := Parse(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	withoutPayload := data[:got.HeaderEnd]
	_, err = Parse(bytes.NewReader(withoutPayload), int64(len(withoutPayload)))
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorContains(t, err, "the file ends before its payload does")
}

// failingReaderAt fails every read.
type failingReaderAt struct{}

var errDisk = errors.New("disk failure")

func (failingReaderAt) ReadAt([]byte, int64) (int, error) {
	return 0, errDisk
}

func TestParse_ReaderError(t *testing.T) {
	t.Parallel()
	_, err := Parse(failingReaderAt{}, 1000)

	require.ErrorIs(t, err, errDisk)
	assert.NotErrorIs(t, err, ErrInvalid)
}

// TestParse_SizeLargerThanReader passes a size beyond what the reader holds: the reader's EOF isn't the file's fault.
func TestParse_SizeLargerThanReader(t *testing.T) {
	t.Parallel()
	data := packagetest.NewRpm("foo", "1.0", "1", "noarch").Build(t)
	_, err := Parse(bytes.NewReader(data[:200]), int64(len(data)))

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalid)
}

// entry is an index entry for header.
type entry struct {
	tag           TagID
	typ           Type
	offset, count uint32
}

// header returns a header structure of the entries and the data store.
func header(entries []entry, store []byte) []byte {
	h := append([]byte{}, headerMagic...)
	h = append(h, 0, 0, 0, 0)
	h = binary.BigEndian.AppendUint32(h, uint32(len(entries)))
	h = binary.BigEndian.AppendUint32(h, uint32(len(store)))
	for _, e := range entries {
		h = binary.BigEndian.AppendUint32(h, uint32(e.tag))
		h = binary.BigEndian.AppendUint32(h, uint32(e.typ))
		h = binary.BigEndian.AppendUint32(h, e.offset)
		h = binary.BigEndian.AppendUint32(h, e.count)
	}

	return append(h, store...)
}

// readTestHeader reads the header of the entries and the store.
func readTestHeader(entries []entry, store []byte) ([]Tag, error) {
	h := header(entries, store)
	tags, end, err := readHeader(bytes.NewReader(h), int64(len(h)), 0, "header")
	if err == nil && end != int64(len(h)) {
		return nil, errors.New("wrong end")
	}

	return tags, err
}

func TestReadHeader_Types(t *testing.T) {
	t.Parallel()
	store := []byte{
		0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, // INT64 at 0, INT32s at 0 and 4, INT16 at 0.
		0xff, 0xfe, // INT8 or CHAR at 8.
		'a', 0, 'b', 'c', 0, // strings at 10.
		0xde, 0xad, // BIN at 15.
	}
	tests := []struct {
		entry    entry
		integers []uint64
		strings  []string
		bytes    []byte
	}{
		{entry: entry{typ: TypeNull, count: 0}},
		{entry: entry{typ: TypeChar, offset: 8, count: 2}, integers: []uint64{0xff, 0xfe}},
		{entry: entry{typ: TypeInt8, offset: 8, count: 1}, integers: []uint64{0xff}},
		{entry: entry{typ: TypeInt16, offset: 2, count: 2}, integers: []uint64{0x0304, 0x0506}},
		{entry: entry{typ: TypeInt32, offset: 4, count: 1}, integers: []uint64{0x05060708}},
		{entry: entry{typ: TypeInt64, offset: 0, count: 1}, integers: []uint64{0x0102030405060708}},
		{entry: entry{typ: TypeString, offset: 10, count: 1}, strings: []string{"a"}},
		{entry: entry{typ: TypeStringArray, offset: 10, count: 2}, strings: []string{"a", "bc"}},
		{entry: entry{typ: TypeI18NString, offset: 12, count: 1}, strings: []string{"bc"}},
		{entry: entry{typ: TypeStringArray, offset: 10, count: 0}},
		{entry: entry{typ: TypeBin, offset: 15, count: 2}, bytes: []byte{0xde, 0xad}},
	}
	for _, tt := range tests {
		t.Run(tt.entry.typ.String(), func(t *testing.T) {
			t.Parallel()
			tt.entry.tag = 1000
			tags, err := readTestHeader([]entry{tt.entry}, store)
			require.NoError(t, err)
			require.Len(t, tags, 1)

			tag := tags[0]
			assert.Equal(t, TagID(1000), tag.ID)
			assert.Equal(t, tt.entry.typ, tag.Type)
			assert.Equal(t, int(tt.entry.count), tag.Count)
			assert.Equal(t, tt.integers, tag.Integers())
			assert.Equal(t, tt.strings, tag.Strings())
			assert.Equal(t, tt.bytes, tag.Bytes())
		})
	}
}

func TestReadHeader_Invalid(t *testing.T) {
	t.Parallel()
	store := []byte{'a', 0, 'b', 0, 0, 0, 0, 0}
	tests := []struct {
		name    string
		entries []entry
		message string
	}{
		{name: "unknown type", entries: []entry{{tag: 1000, typ: 10, count: 1}}, message: "unknown type 10"},
		{
			name: "offset past the data", entries: []entry{{tag: 1000, typ: TypeInt8, offset: 9, count: 1}},
			message: "outside the data",
		},
		{
			name: "negative offset", entries: []entry{{tag: 1000, typ: TypeInt8, offset: 0xfffffff0, count: 1}},
			message: "outside the data",
		},
		{
			name: "value past the data", entries: []entry{{tag: 1000, typ: TypeInt32, offset: 4, count: 2}},
			message: "outside the data",
		},
		{
			name: "huge count", entries: []entry{{tag: 1000, typ: TypeInt64, count: 0xffffffff}},
			message: "outside the data",
		},
		{
			name: "misaligned", entries: []entry{{tag: 1000, typ: TypeInt32, offset: 2, count: 1}},
			message: "INT32 tag 1000 is misaligned",
		},
		{
			name: "STRING of two", entries: []entry{{tag: 1000, typ: TypeString, count: 2}},
			message: "STRING tag 1000 has 2 values",
		},
		{
			name: "unterminated string", entries: []entry{{tag: 1000, typ: TypeStringArray, count: 9}},
			message: "runs past the data",
		},
		{name: "duplicate tag", entries: []entry{
			{tag: 1000, typ: TypeString, count: 1}, {tag: 1000, typ: TypeString, offset: 2, count: 1},
		}, message: "the tag 1000 twice"},
		{name: "overlapping strings", entries: []entry{
			{tag: 1000, typ: TypeStringArray, count: 6}, {tag: 1001, typ: TypeString, count: 1},
		}, message: "overlap"},
		{name: "overlapping integers", entries: []entry{
			{tag: 1000, typ: TypeInt32, offset: 0, count: 2}, {tag: 1001, typ: TypeInt8, count: 1},
		}, message: "overlap"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := readTestHeader(tt.entries, store)

			require.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.message)
		})
	}
}

func TestReadHeader_BadMagic(t *testing.T) {
	t.Parallel()
	h := header(nil, nil)
	h[0] = 0
	_, _, err := readHeader(bytes.NewReader(h), int64(len(h)), 0, "header")

	require.ErrorIs(t, err, ErrInvalid)
	assert.ErrorContains(t, err, "the header has a bad magic")
}

func TestType_String(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "STRING_ARRAY", TypeStringArray.String())
	assert.Equal(t, "Type(10)", Type(10).String())
}

// FuzzParse checks that no input makes Parse panic, that every error is about the file, and that what it accepts holds
// to the validation and the caps.
func FuzzParse(f *testing.F) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.rpm"))
	require.NoError(f, err)
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(f, err)
		f.Add(data)
	}
	epoch := packagetest.NewRpm("foo", "1.0", "1", "x86_64")
	epoch.Epoch = new(uint32(3))
	f.Add(epoch.Build(f))

	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := Parse(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			require.ErrorIs(t, err, ErrInvalid)
			return
		}
		for _, value := range []string{got.Name, got.Architecture} {
			assert.NotEmpty(t, value)
			assert.False(t, strings.ContainsFunc(value, isForbiddenInIdentifier), value)
		}
		_, err = ParseVersion(got.Version)
		require.NoError(t, err)
		assert.NotContains(t, got.Filename, "/")

		for _, tags := range [][]Tag{got.Tags, got.SignatureTags} {
			assert.LessOrEqual(t, len(tags), MaxHeaderEntries)
			var size int
			for _, tag := range tags {
				size += len(tag.data)
				tag.Strings()
				tag.Bytes()
			}
			assert.LessOrEqual(t, size, MaxHeaderSize)
		}
	})
}
