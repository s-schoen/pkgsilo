package deb

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/test/packagetest"
)

// parseFile parses the fixture testdata/name.
func parseFile(t *testing.T, name string) (Metadata, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return Parse(bytes.NewReader(data), int64(len(data)))
}

// TestParse_Fixtures parses the packages that dpkg-deb built with each control archive compression, and compares the
// fields with what dpkg-deb --field printed.
func TestParse_Fixtures(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile(filepath.Join("testdata", "hello.control"))
	require.NoError(t, err)

	for _, compression := range []string{"none", "gzip", "xz", "zstd"} {
		t.Run(compression, func(t *testing.T) {
			t.Parallel()
			got, err := parseFile(t, "hello_"+compression+".deb")
			require.NoError(t, err)

			assert.Equal(t, "hello", got.Name)
			assert.Equal(t, "1:2.10-3", got.Version)
			assert.Equal(t, "amd64", got.Architecture)
			assert.Equal(t, "greets the world", got.Summary)
			assert.Equal(t, "The hello program prints a friendly greeting.\n\nIt is a test fixture.", got.Description)
			assert.Equal(t, "Jane Doe <jane@example.org>", got.Maintainer)
			assert.Equal(t, "https://example.org/hello", got.Homepage)
			assert.Equal(t, "hello_2.10-3_amd64.deb", got.Filename)

			var fields strings.Builder
			for _, f := range got.Fields {
				fmt.Fprintf(&fields, "%s: %s\n", f.Name, f.Value)
			}
			assert.Equal(t, string(golden), fields.String())
		})
	}
}

func TestParse_BrokenFixtures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		file    string
		message string
		limit   bool
	}{
		{file: "not-ar.deb", message: "not an ar archive"},
		{file: "no-control.deb", message: `found "data.tar.xz" where the control archive should be`},
		{file: "bad-name.deb", message: `Package "Hello_World" must match`},
		{file: "path-name.deb", message: `Package "../../etc/passwd" must match`},
		{file: "oversized-control.deb", message: "decompresses to more than 4194304 bytes", limit: true},
		{file: "too-many-entries.deb", message: "more than 1024 entries", limit: true},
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
	tests := []struct {
		name    string
		deb     packagetest.Deb
		want    func(t *testing.T, m Metadata)
		message string
	}{
		{
			name: "epoch 0 left out",
			deb:  packagetest.NewDeb("foo", "0:1.0-1", "all"),
			want: func(t *testing.T, m Metadata) {
				t.Helper()
				assert.Equal(t, "1.0-1", m.Version)
				assert.Equal(t, "foo_1.0-1_all.deb", m.Filename)
				v, _ := m.Field("Version")
				assert.Equal(t, "0:1.0-1", v, "the fields keep what the control file says")
			},
		},
		{
			name: "fields looked up case-insensitively",
			deb: packagetest.Deb{
				Name: "foo", Version: "1.0", Architecture: "amd64",
				Fields: []packagetest.Field{
					{Name: "maintainer", Value: "Jane Doe <jane@example.org>"},
					{Name: "HOMEPAGE", Value: "https://example.org"},
				},
			},
			want: func(t *testing.T, m Metadata) {
				t.Helper()
				assert.Equal(t, "Jane Doe <jane@example.org>", m.Maintainer)
				assert.Equal(t, "https://example.org", m.Homepage)
			},
		},
		{
			name: "description of one line",
			deb: packagetest.Deb{
				Name: "foo", Version: "1.0", Architecture: "amd64",
				Fields: []packagetest.Field{{Name: "Description", Value: "a foo"}},
			},
			want: func(t *testing.T, m Metadata) {
				t.Helper()
				assert.Equal(t, "a foo", m.Summary)
				assert.Empty(t, m.Description)
			},
		},
		{
			name: "no description, maintainer or homepage",
			deb:  packagetest.NewDeb("foo", "1.0", "amd64"),
			want: func(t *testing.T, m Metadata) {
				t.Helper()
				assert.Empty(t, m.Summary)
				assert.Empty(t, m.Maintainer)
				assert.Empty(t, m.Homepage)
				assert.Len(t, m.Fields, 3)
			},
		},
		{name: "name of one character", deb: packagetest.NewDeb("a", "1.0", "amd64"), message: `Package "a" must match`},
		{name: "uppercase name", deb: packagetest.NewDeb("Foo", "1.0", "amd64"), message: "Package"},
		{name: "name with a slash", deb: packagetest.NewDeb("foo/bar", "1.0", "amd64"), message: "Package"},
		{name: "empty name", deb: packagetest.NewDeb("", "1.0", "amd64"), message: "no Package field"},
		{name: "bad version", deb: packagetest.NewDeb("foo", "1.0_1", "amd64"), message: "Version"},
		{name: "path-like version", deb: packagetest.NewDeb("foo", "1/../../x", "amd64"), message: "Version"},
		{name: "bad architecture", deb: packagetest.NewDeb("foo", "1.0", "x86_64"), message: "Architecture"},
		{name: "path-like architecture", deb: packagetest.NewDeb("foo", "1.0", "../amd64"), message: "Architecture"},
		{
			name:    "version spanning lines",
			deb:     packagetest.NewDeb("foo", "1.0\n 2", "amd64"),
			message: "the Version field spans lines",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := tt.deb.Build(t)
			got, err := Parse(bytes.NewReader(data), int64(len(data)))

			if tt.message != "" {
				require.ErrorIs(t, err, ErrInvalid)
				require.ErrorContains(t, err, tt.message)
				return
			}
			require.NoError(t, err)
			tt.want(t, got)
		})
	}
}

func TestParse_Truncated(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "hello_xz.deb"))
	require.NoError(t, err)

	// The last byte may be the padding of the data archive, which isn't part of it.
	for _, size := range []int{0, 7, 8, 30, 80, 200, len(data) - 2} {
		_, err := Parse(bytes.NewReader(data[:size]), int64(size))
		require.ErrorIs(t, err, ErrInvalid, "size %d", size)
	}

	end := bytes.Index(data, []byte("data.tar"))
	require.Positive(t, end)
	withoutData := data[:end]
	_, err = Parse(bytes.NewReader(withoutData), int64(len(withoutData)))
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorContains(t, err, "no data archive")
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
	data := packagetest.NewDeb("foo", "1.0", "amd64").Build(t)
	_, err := Parse(bytes.NewReader(data[:20]), int64(len(data)))

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalid)
}

func TestParseControl(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		control string
		want    []Field
		message string
	}{
		{
			name:    "multiline value and trailing blank lines",
			control: "\nPackage:  foo \nDescription: short\n long\n .\n\tmore\n\n\n",
			want: []Field{
				{Name: "Package", Value: "foo"},
				{Name: "Description", Value: "short\n long\n .\n\tmore"},
			},
		},
		{name: "empty", control: "\n\n", message: "the control file is empty"},
		{name: "two paragraphs", control: "Package: foo\n\nPackage: bar\n", message: "more than one paragraph"},
		{name: "continuation first", control: " foo\nPackage: foo\n", message: "starts with a continuation line"},
		{name: "no colon", control: "Package foo\n", message: "isn't a field"},
		{name: "empty field name", control: ": foo\n", message: "bad field name"},
		{name: "comment", control: "# foo: bar\n", message: "bad field name"},
		{name: "duplicate field", control: "Package: foo\npackage: bar\n", message: "the field package twice"},
		{name: "invalid UTF-8", control: "Package: foo\xff\n", message: "isn't valid UTF-8"},
		{name: "NUL", control: "Package: foo\x00\n", message: "control characters"},
		{name: "carriage return", control: "Package: foo\r\n", message: "control characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseControl([]byte(tt.control))

			if tt.message != "" {
				require.ErrorIs(t, err, ErrInvalid)
				require.ErrorContains(t, err, tt.message)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// FuzzParse checks that no input makes Parse panic, that every error is about the file, and that what it accepts holds
// to the validation and the caps.
func FuzzParse(f *testing.F) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.deb"))
	require.NoError(f, err)
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(f, err)
		f.Add(data)
	}
	f.Add(packagetest.NewDeb("foo", "1:1.0-1", "amd64").Build(f))

	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := Parse(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			require.ErrorIs(t, err, ErrInvalid)
			return
		}
		assert.Regexp(t, nameRegexp, got.Name)
		assert.Regexp(t, architectureRegexp, got.Architecture)
		_, err = ParseVersion(got.Version)
		require.NoError(t, err)
		assert.NotContains(t, got.Filename, "/")

		var size int
		for _, field := range got.Fields {
			size += len(field.Name) + len(field.Value)
		}
		assert.LessOrEqual(t, size, MaxControlSize)
	})
}
