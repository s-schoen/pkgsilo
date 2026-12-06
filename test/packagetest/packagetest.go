// Package packagetest builds minimal valid package files, of any name, version and architecture, for the tests of the
// code that handles uploaded packages. The files are built in memory, without the formats' tools; the tests of the
// parsers in core/packagefile prove them against files that the real tools built.
package packagetest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// mtime is the modification time of the files in the built packages, so that building twice gives the same bytes.
var mtime = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// Deb describes a binary Debian package for Build.
type Deb struct {
	// Name, Version and Architecture are the control fields Package, Version and Architecture.
	Name, Version, Architecture string
	// Fields are further control fields, written after those three in their order, such as Maintainer or Description.
	// A value that spans lines must start each further line with a space.
	Fields []Field
}

// Field is a control field of a Deb.
type Field struct {
	Name, Value string
}

// NewDeb returns a Deb with the given name, version and architecture and no further fields.
func NewDeb(name, version, architecture string) Deb {
	return Deb{Name: name, Version: version, Architecture: architecture}
}

// Build returns the .deb: debian-binary, a control.tar.gz with the control file, and an empty data.tar.gz. The
// fields aren't validated, so that tests can build invalid packages too.
func (d Deb) Build(tb testing.TB) []byte {
	tb.Helper()

	var control bytes.Buffer
	fmt.Fprintf(&control, "Package: %s\nVersion: %s\nArchitecture: %s\n", d.Name, d.Version, d.Architecture)
	for _, f := range d.Fields {
		fmt.Fprintf(&control, "%s: %s\n", f.Name, f.Value)
	}

	var deb bytes.Buffer
	deb.WriteString("!<arch>\n")
	writeArMember(&deb, "debian-binary", []byte("2.0\n"))
	writeArMember(&deb, "control.tar.gz", tarGz(tb, control.Bytes()))
	writeArMember(&deb, "data.tar.gz", tarGz(tb, nil))

	return deb.Bytes()
}

// writeArMember appends a member of an ar archive to w, its data padded to an even length.
func writeArMember(w *bytes.Buffer, name string, data []byte) {
	fmt.Fprintf(w, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, mtime.Unix(), 0, 0, "100644", len(data))
	w.Write(data)
	if len(data)%2 == 1 {
		w.WriteByte('\n')
	}
}

// tarGz returns a gzip-compressed tar archive of the root directory "./" and, unless it's nil, the control file,
// owned by root.
func tarGz(tb testing.TB, control []byte) []byte {
	tb.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	require.NoError(tb, tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeDir, Name: "./", Mode: 0o755, ModTime: mtime, Format: tar.FormatGNU,
	}))
	if control != nil {
		require.NoError(tb, tw.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg, Name: "./control", Mode: 0o644, Size: int64(len(control)), ModTime: mtime,
			Format: tar.FormatGNU,
		}))
		_, err := tw.Write(control)
		require.NoError(tb, err)
	}
	require.NoError(tb, tw.Close())
	require.NoError(tb, gz.Close())

	return buf.Bytes()
}
