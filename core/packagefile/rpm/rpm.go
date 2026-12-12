// Package rpm parses binary RPM packages (.rpm), as the packagefile package describes.
//
// An .rpm is a lead, a signature header padded to a multiple of 8 bytes, a header and the compressed payload. Both
// headers share one structure: an index of tags, each with a type, a count and an offset into a data store. The
// header holds all metadata, file lists included, so Parse reads the lead and the two headers and never the payload.
package rpm

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The caps on each of the two headers, against hostile files. rpm itself refuses a header past the same size, so
// every package that rpm can read stays below them; real headers hold one or two hundred tags.
const (
	// MaxHeaderSize is the most bytes that a header's data store may hold.
	MaxHeaderSize = 16 << 20
	// MaxHeaderEntries is the most tags that a header may hold.
	MaxHeaderEntries = 4096
)

var (
	// ErrInvalid is wrapped by every error about the content of the file, as opposed to an error of the reader.
	ErrInvalid = errors.New("invalid rpm package")
	// ErrLimitExceeded is wrapped, together with ErrInvalid, by the errors for a file past one of the caps.
	ErrLimitExceeded = errors.New("limit exceeded")
)

// Metadata is what Parse reads from an .rpm.
type Metadata struct {
	// Name is the NAME tag.
	Name string
	// Version is the version in its canonical form, [epoch:]version-release, with an epoch of 0 left out.
	Version string
	// Architecture is the ARCH tag, such as x86_64 or noarch.
	Architecture string
	// Summary is the SUMMARY tag, in the C locale.
	Summary string
	// Description is the DESCRIPTION tag, in the C locale.
	Description string
	// Maintainer is the PACKAGER tag.
	Maintainer string
	// Homepage is the URL tag.
	Homepage string
	// Filename is the name that rpmbuild gives the file: name-version-release.architecture.rpm, without the epoch.
	Filename string
	// Tags are all tags of the header, in the order of its index.
	Tags []Tag
	// SignatureTags are all tags of the signature header, in the order of its index.
	SignatureTags []Tag
	// HeaderStart and HeaderEnd are the offsets in the file where the header starts and ends, the range that a
	// repository's metadata gives for a client to read the header alone.
	HeaderStart, HeaderEnd int64
}

// Tag returns the header's tag with the given number, and whether the header has it.
func (m Metadata) Tag(id TagID) (Tag, bool) {
	return findTag(m.Tags, id)
}

// Parse reads the metadata of the .rpm of the given size that r holds. A source package is rejected, and so is one
// whose tags don't fit the accessors, such as Dependencies and Files, so that they never fail on what Parse returns. An
// error about the file's content wraps ErrInvalid; any other error is one of r.
func Parse(r io.ReaderAt, size int64) (Metadata, error) {
	source, err := readLead(r, size)
	if err != nil {
		return Metadata{}, err
	}
	if source {
		return Metadata{}, errSource
	}
	signature, signatureEnd, err := readHeader(r, size, leadSize, "signature header")
	if err != nil {
		return Metadata{}, err
	}
	// The signature header is padded to a multiple of 8 bytes.
	headerStart := signatureEnd + (8-signatureEnd%8)%8
	tags, headerEnd, err := readHeader(r, size, headerStart, "header")
	if err != nil {
		return Metadata{}, err
	}
	if err := checkSize(signature, headerStart, size); err != nil {
		return Metadata{}, err
	}

	m := Metadata{Tags: tags, SignatureTags: signature, HeaderStart: headerStart, HeaderEnd: headerEnd}
	m, err = m.withCommon()
	if err != nil {
		return Metadata{}, err
	}
	if err := m.validateTags(); err != nil {
		return Metadata{}, err
	}

	return m, nil
}

// errSource is the error for a source package.
var errSource = fmt.Errorf("%w: it's a source package", ErrInvalid)

// checkSize checks the size of the header and the payload that the signature header states, if it states one, against
// the size of the file, so that a truncated file fails without its payload being read.
func checkSize(signature []Tag, headerStart, size int64) error {
	sizeTag, ok := findTag(signature, SigTagLongSize)
	if !ok {
		sizeTag, ok = findTag(signature, SigTagSize)
	}
	if !ok {
		return nil
	}
	values := sizeTag.Integers()
	if len(values) != 1 {
		return fmt.Errorf("%w: the signature header states its size as a %s with %d values", ErrInvalid, sizeTag.Type,
			sizeTag.Count)
	}
	if values[0] > uint64(size-headerStart) { //nolint:gosec // headerStart is within the file.
		return fmt.Errorf("%w: the file ends before its payload does", ErrInvalid)
	}

	return nil
}

// field is a tag that Parse reads, with its name for errors as rpm --queryformat spells it.
type field struct {
	id   TagID
	name string
}

var (
	fieldName        = field{TagName, "NAME"}
	fieldVersion     = field{TagVersion, "VERSION"}
	fieldRelease     = field{TagRelease, "RELEASE"}
	fieldArch        = field{TagArch, "ARCH"}
	fieldSummary     = field{TagSummary, "SUMMARY"}
	fieldDescription = field{TagDescription, "DESCRIPTION"}
	fieldPackager    = field{TagPackager, "PACKAGER"}
	fieldURL         = field{TagURL, "URL"}
)

// withCommon validates the identifying tags and returns m with the common fields read.
func (m Metadata) withCommon() (Metadata, error) {
	if _, ok := m.Tag(TagSourcePackage); ok {
		return Metadata{}, errSource
	}
	if _, ok := m.Tag(TagSourceRPM); !ok {
		return Metadata{}, fmt.Errorf("%w: it has no SOURCERPM tag, so it's a source package", ErrInvalid)
	}

	var (
		version, release string
		err              error
	)
	for _, f := range []struct {
		field

		target *string
	}{
		{fieldName, &m.Name}, {fieldVersion, &version}, {fieldRelease, &release}, {fieldArch, &m.Architecture},
	} {
		if *f.target, err = m.identifying(f.field); err != nil {
			return Metadata{}, err
		}
	}
	epoch, err := m.epoch()
	if err != nil {
		return Metadata{}, err
	}
	v := Version{Epoch: epoch, Version: version, Release: release}
	if err := v.validate(); err != nil {
		return Metadata{}, err
	}

	for _, f := range []struct {
		field

		target *string
	}{
		{fieldSummary, &m.Summary},
		{fieldDescription, &m.Description},
		{fieldPackager, &m.Maintainer},
		{fieldURL, &m.Homepage},
	} {
		if *f.target, err = m.text(f.field); err != nil {
			return Metadata{}, err
		}
	}

	m.Version = v.String()
	m.Filename = m.Name + "-" + version + "-" + release + "." + m.Architecture + ".rpm"

	return m, nil
}

// identifying returns the value of a required STRING tag that identifies the package, which may not hold a slash,
// whitespace or control characters, so that it can't escape a path or a header.
func (m Metadata) identifying(f field) (string, error) {
	value, ok, err := m.firstString(f)
	if err != nil {
		return "", err
	}
	if !ok || value == "" {
		return "", fmt.Errorf("%w: the header has no %s", ErrInvalid, f.name)
	}
	if !utf8.ValidString(value) || strings.ContainsFunc(value, isForbiddenInIdentifier) {
		return "", fmt.Errorf("%w: %s %q may not hold a slash, whitespace or control characters", ErrInvalid,
			f.name, value)
	}

	return value, nil
}

// text returns the value of an optional text tag, which must be valid UTF-8 without control characters other than
// newlines and tabs.
func (m Metadata) text(f field) (string, error) {
	value, _, err := m.firstString(f)
	if err != nil {
		return "", err
	}
	if !utf8.ValidString(value) {
		return "", fmt.Errorf("%w: %s isn't valid UTF-8", ErrInvalid, f.name)
	}
	if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return "", fmt.Errorf("%w: %s holds control characters", ErrInvalid, f.name)
	}

	return value, nil
}

// firstString returns the value of a STRING tag, or the first, the C locale's, of an I18NSTRING tag, and whether the
// header has the tag.
func (m Metadata) firstString(f field) (value string, ok bool, err error) {
	tag, ok := m.Tag(f.id)
	if !ok {
		return "", false, nil
	}
	if tag.Type != TypeString && tag.Type != TypeI18NString {
		return "", false, fmt.Errorf("%w: %s is a %s, not a STRING", ErrInvalid, f.name, tag.Type)
	}
	value, _, _ = strings.Cut(string(tag.data), "\x00")

	return value, true, nil
}

// epoch returns the EPOCH tag, 0 if the header has none.
func (m Metadata) epoch() (uint32, error) {
	tag, ok := m.Tag(TagEpoch)
	if !ok {
		return 0, nil
	}
	if tag.Type != TypeInt32 || tag.Count != 1 {
		return 0, fmt.Errorf("%w: EPOCH is a %s with %d values, not one INT32", ErrInvalid, tag.Type, tag.Count)
	}

	return uint32(tag.Integers()[0]), nil //nolint:gosec // An INT32 fits.
}

// isForbiddenInIdentifier reports whether r can't be part of a name, version, release or architecture.
func isForbiddenInIdentifier(r rune) bool {
	return r == '/' || unicode.IsSpace(r) || unicode.IsControl(r)
}

// formatEpoch returns the epoch as the canonical version starts with it, empty if it's 0.
func formatEpoch(epoch uint32) string {
	if epoch == 0 {
		return ""
	}

	return strconv.FormatUint(uint64(epoch), 10) + ":"
}
