// Package deb parses binary Debian packages (.deb), as the packagefile package describes.
//
// A .deb is an ar archive of debian-binary, the control archive control.tar (uncompressed or as .gz, .xz or .zst) and
// the data archive. Parse reads debian-binary and the control archive's control file, and never the data archive.
package deb

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// The caps on the control archive, against decompression bombs. Real control archives hold a handful of small files.
const (
	// MaxControlSize is the most bytes that the control archive may decompress to.
	MaxControlSize = 4 << 20
	// MaxControlEntries is the most entries that the control archive may hold.
	MaxControlEntries = 1024
)

var (
	// ErrInvalid is wrapped by every error about the content of the file, as opposed to an error of the reader.
	ErrInvalid = errors.New("invalid deb package")
	// ErrLimitExceeded is wrapped, together with ErrInvalid, by the errors for a file past one of the caps.
	ErrLimitExceeded = errors.New("limit exceeded")
)

var (
	nameRegexp         = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)
	architectureRegexp = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// Metadata is what Parse reads from a .deb.
type Metadata struct {
	// Name is the Package field.
	Name string
	// Version is the Version field in its canonical form (see Version.String): the epoch without leading zeros, and
	// left out if it's 0, unless the upstream version holds a colon.
	Version string
	// Architecture is the Architecture field, such as amd64 or all.
	Architecture string
	// Summary is the first line of the Description field.
	Summary string
	// Description is the rest of the Description field: its continuation lines without their leading space, and a
	// line of only "." as an empty line.
	Description string
	// Maintainer is the Maintainer field.
	Maintainer string
	// Homepage is the Homepage field.
	Homepage string
	// Filename is the name that Debian gives the file: name_version_architecture.deb, with the version without its
	// epoch.
	Filename string
	// Fields are all fields of the control file, in their order.
	Fields []Field
}

// Field is a field of the control file.
type Field struct {
	// Name is the field's name as the control file spells it.
	Name string
	// Value is the field's value without the whitespace around it. A value that spans lines holds them separated by
	// "\n", each continuation line with its leading whitespace, as the control file has them.
	Value string
}

// Field returns the value of the field with the given name, compared case-insensitively as Debian does, and whether
// the control file has it.
func (m Metadata) Field(name string) (string, bool) {
	for _, f := range m.Fields {
		if strings.EqualFold(f.Name, name) {
			return f.Value, true
		}
	}

	return "", false
}

// Parse reads the metadata of the .deb of the given size that r holds. An error about the file's content wraps
// ErrInvalid; any other error is one of r.
func Parse(r io.ReaderAt, size int64) (Metadata, error) {
	control, err := readControlFile(r, size)
	if err != nil {
		return Metadata{}, err
	}
	fields, err := parseControl(control)
	if err != nil {
		return Metadata{}, err
	}

	return newMetadata(fields)
}

// newMetadata validates the identifying fields and derives the common ones.
func newMetadata(fields []Field) (Metadata, error) {
	m := Metadata{Fields: fields}
	name, err := required(m, "Package")
	if err != nil {
		return Metadata{}, err
	}
	if !nameRegexp.MatchString(name) {
		return Metadata{}, fmt.Errorf("%w: Package %q must match %s", ErrInvalid, name, nameRegexp)
	}
	rawVersion, err := required(m, "Version")
	if err != nil {
		return Metadata{}, err
	}
	version, err := ParseVersion(rawVersion)
	if err != nil {
		return Metadata{}, err
	}
	architecture, err := required(m, "Architecture")
	if err != nil {
		return Metadata{}, err
	}
	if !architectureRegexp.MatchString(architecture) {
		return Metadata{}, fmt.Errorf("%w: Architecture %q must match %s", ErrInvalid, architecture, architectureRegexp)
	}

	m.Name = name
	m.Version = version.String()
	m.Architecture = architecture
	m.Maintainer, _ = m.Field("Maintainer")
	m.Homepage, _ = m.Field("Homepage")
	description, _ := m.Field("Description")
	m.Summary, m.Description = splitDescription(description)
	m.Filename = name + "_" + version.withoutEpoch() + "_" + architecture + ".deb"

	return m, nil
}

// required returns the value of a field that every package must have.
func required(m Metadata, name string) (string, error) {
	value, ok := m.Field(name)
	if !ok || value == "" {
		return "", fmt.Errorf("%w: the control file has no %s field", ErrInvalid, name)
	}
	if strings.Contains(value, "\n") {
		return "", fmt.Errorf("%w: the %s field spans lines", ErrInvalid, name)
	}

	return value, nil
}

// splitDescription splits the value of a Description field into its first line and the rest, the extended
// description in the form Debian's policy gives it meaning.
func splitDescription(value string) (summary, description string) {
	summary, rest, _ := strings.Cut(value, "\n")
	lines := strings.Split(rest, "\n")
	for i, line := range lines {
		line = line[min(len(line), 1):]
		if line == "." {
			line = ""
		}
		lines[i] = line
	}

	return summary, strings.Join(lines, "\n")
}
