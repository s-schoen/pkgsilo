package rpm

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The header's tags that the accessors read, beyond those that Parse reads.
const (
	TagBuildTime          TagID = 1006
	TagBuildHost          TagID = 1007
	TagSize               TagID = 1009
	TagVendor             TagID = 1011
	TagLicense            TagID = 1014
	TagGroup              TagID = 1016
	TagFileModes          TagID = 1030
	TagFileFlags          TagID = 1037
	TagArchiveSize        TagID = 1046
	TagProvideName        TagID = 1047
	TagRequireFlags       TagID = 1048
	TagRequireName        TagID = 1049
	TagRequireVersion     TagID = 1050
	TagConflictFlags      TagID = 1053
	TagConflictName       TagID = 1054
	TagConflictVersion    TagID = 1055
	TagChangelogTime      TagID = 1080
	TagChangelogName      TagID = 1081
	TagChangelogText      TagID = 1082
	TagObsoleteName       TagID = 1090
	TagProvideFlags       TagID = 1112
	TagProvideVersion     TagID = 1113
	TagObsoleteFlags      TagID = 1114
	TagObsoleteVersion    TagID = 1115
	TagDirIndexes         TagID = 1116
	TagBaseNames          TagID = 1117
	TagDirNames           TagID = 1118
	TagLongArchiveSize    TagID = 271
	TagLongSize           TagID = 5009
	TagRecommendName      TagID = 5046
	TagRecommendVersion   TagID = 5047
	TagRecommendFlags     TagID = 5048
	TagSuggestName        TagID = 5049
	TagSuggestVersion     TagID = 5050
	TagSuggestFlags       TagID = 5051
	TagSupplementName     TagID = 5052
	TagSupplementVersion  TagID = 5053
	TagSupplementFlags    TagID = 5054
	TagEnhanceName        TagID = 5055
	TagEnhanceVersion     TagID = 5056
	TagEnhanceFlags       TagID = 5057
	TagPayloadSizeAlt     TagID = 5113
	SigTagPayloadSize     TagID = 1007
	SigTagLongArchiveSize TagID = 271
)

// validateTags checks every tag that the accessors read, so that the accessors of a package that Parse accepted
// never fail.
func (m Metadata) validateTags() error {
	errs := []error{
		errorOf(m.Files()), errorOf(m.Changelogs()), errorOf(m.BuildTime()), errorOf(m.InstalledSize()),
		errorOf(m.ArchiveSize()), errorOf(m.License()), errorOf(m.Vendor()), errorOf(m.Group()),
		errorOf(m.BuildHost()), errorOf(m.SourceRPM()),
	}
	for _, kind := range DependencyKinds {
		errs = append(errs, errorOf(m.Dependencies(kind)))
	}

	return errors.Join(errs...)
}

// errorOf returns the error of a call that also returns a value.
func errorOf[T any](_ T, err error) error {
	return err
}

// EVR returns the package's epoch, version and release.
func (m Metadata) EVR() (Version, error) {
	return ParseVersion(m.Version)
}

// License returns the LICENSE tag, empty if the header has none. Like the other text accessors, it returns the text
// as the header holds it, which may be invalid UTF-8.
func (m Metadata) License() (string, error) {
	return m.raw(field{TagLicense, "LICENSE"})
}

// Vendor returns the VENDOR tag, empty if the header has none.
func (m Metadata) Vendor() (string, error) {
	return m.raw(field{TagVendor, "VENDOR"})
}

// Group returns the GROUP tag in the C locale, empty if the header has none.
func (m Metadata) Group() (string, error) {
	return m.raw(field{TagGroup, "GROUP"})
}

// BuildHost returns the BUILDHOST tag, empty if the header has none.
func (m Metadata) BuildHost() (string, error) {
	return m.raw(field{TagBuildHost, "BUILDHOST"})
}

// SourceRPM returns the SOURCERPM tag, the file name of the source package that the package was built from.
func (m Metadata) SourceRPM() (string, error) {
	return m.raw(field{TagSourceRPM, "SOURCERPM"})
}

// raw returns the value of an optional STRING or I18NSTRING tag, unchecked.
func (m Metadata) raw(f field) (string, error) {
	value, _, err := m.firstString(f)

	return value, err
}

// BuildTime returns the BUILDTIME tag, the zero time if the header has none.
func (m Metadata) BuildTime() (time.Time, error) {
	values, ok, err := integers(m.Tags, field{TagBuildTime, "BUILDTIME"}, TypeInt32)
	if err != nil || !ok {
		return time.Time{}, err
	}
	if len(values) != 1 {
		return time.Time{}, fmt.Errorf("%w: BUILDTIME has %d values", ErrInvalid, len(values))
	}

	return time.Unix(int64(values[0]), 0).UTC(), nil //nolint:gosec // An INT32 fits.
}

// InstalledSize returns the size of the installed files in bytes: the LONGSIZE tag, or SIZE for a package below
// 4 GiB, and 0 if the header has neither.
func (m Metadata) InstalledSize() (uint64, error) {
	return firstSize(
		sizeTag{tags: m.Tags, field: field{TagLongSize, "LONGSIZE"}},
		sizeTag{tags: m.Tags, field: field{TagSize, "SIZE"}},
	)
}

// ArchiveSize returns the size of the uncompressed payload in bytes, wherever the package states it: PAYLOADSIZEALT
// of the header for rpm v6, LONGARCHIVESIZE or ARCHIVESIZE of the header, or LONGARCHIVESIZE or PAYLOADSIZE of the
// signature header, where rpmbuild puts it; 0 if the package states it nowhere.
func (m Metadata) ArchiveSize() (uint64, error) {
	return firstSize(
		sizeTag{tags: m.Tags, field: field{TagPayloadSizeAlt, "PAYLOADSIZEALT"}},
		sizeTag{tags: m.Tags, field: field{TagLongArchiveSize, "LONGARCHIVESIZE"}},
		sizeTag{tags: m.SignatureTags, field: field{SigTagLongArchiveSize, "the signature's LONGARCHIVESIZE"}},
		sizeTag{tags: m.Tags, field: field{TagArchiveSize, "ARCHIVESIZE"}},
		sizeTag{tags: m.SignatureTags, field: field{SigTagPayloadSize, "the signature's PAYLOADSIZE"}},
	)
}

// sizeTag is a tag that states a size, in tags.
type sizeTag struct {
	field

	tags []Tag
}

// firstSize returns the value of the first of the tags that the header has, 0 if it has none.
func firstSize(tags ...sizeTag) (uint64, error) {
	for _, t := range tags {
		values, ok, err := integers(t.tags, t.field, TypeInt32, TypeInt64)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		}
		if len(values) != 1 {
			return 0, fmt.Errorf("%w: %s has %d values", ErrInvalid, t.name, len(values))
		}

		return values[0], nil
	}

	return 0, nil
}

// DependencyKind is a kind of dependency, each held by three tags: names, flags and versions.
type DependencyKind int

// The kinds of dependencies.
const (
	Provides DependencyKind = iota
	Requires
	Conflicts
	Obsoletes
	Recommends
	Suggests
	Supplements
	Enhances
)

// DependencyKinds are all kinds of dependencies, in the order of the constants.
var DependencyKinds = []DependencyKind{
	Provides, Requires, Conflicts, Obsoletes, Recommends, Suggests, Supplements, Enhances,
}

// dependencyTags are the name, flags and version tags of each kind.
var dependencyTags = [...]struct{ name, flags, version field }{
	Provides: {
		field{TagProvideName, "PROVIDENAME"},
		field{TagProvideFlags, "PROVIDEFLAGS"},
		field{TagProvideVersion, "PROVIDEVERSION"},
	},
	Requires: {
		field{TagRequireName, "REQUIRENAME"},
		field{TagRequireFlags, "REQUIREFLAGS"},
		field{TagRequireVersion, "REQUIREVERSION"},
	},
	Conflicts: {
		field{TagConflictName, "CONFLICTNAME"},
		field{TagConflictFlags, "CONFLICTFLAGS"},
		field{TagConflictVersion, "CONFLICTVERSION"},
	},
	Obsoletes: {
		field{TagObsoleteName, "OBSOLETENAME"},
		field{TagObsoleteFlags, "OBSOLETEFLAGS"},
		field{TagObsoleteVersion, "OBSOLETEVERSION"},
	},
	Recommends: {
		field{TagRecommendName, "RECOMMENDNAME"},
		field{TagRecommendFlags, "RECOMMENDFLAGS"},
		field{TagRecommendVersion, "RECOMMENDVERSION"},
	},
	Suggests: {
		field{TagSuggestName, "SUGGESTNAME"},
		field{TagSuggestFlags, "SUGGESTFLAGS"},
		field{TagSuggestVersion, "SUGGESTVERSION"},
	},
	Supplements: {
		field{TagSupplementName, "SUPPLEMENTNAME"},
		field{TagSupplementFlags, "SUPPLEMENTFLAGS"},
		field{TagSupplementVersion, "SUPPLEMENTVERSION"},
	},
	Enhances: {
		field{TagEnhanceName, "ENHANCENAME"},
		field{TagEnhanceFlags, "ENHANCEFLAGS"},
		field{TagEnhanceVersion, "ENHANCEVERSION"},
	},
}

// DependencyFlags are the flags of a dependency, rpm's RPMSENSE_* bits.
type DependencyFlags uint32

// The flags of a dependency, of rpm's rpmds.h.
const (
	SenseLess         DependencyFlags = 1 << 1
	SenseGreater      DependencyFlags = 1 << 2
	SenseEqual        DependencyFlags = 1 << 3
	SensePostTrans    DependencyFlags = 1 << 5
	SensePreReq       DependencyFlags = 1 << 6
	SensePreTrans     DependencyFlags = 1 << 7
	SenseInterp       DependencyFlags = 1 << 8
	SenseScriptPre    DependencyFlags = 1 << 9
	SenseScriptPost   DependencyFlags = 1 << 10
	SenseScriptPreun  DependencyFlags = 1 << 11
	SenseScriptPostun DependencyFlags = 1 << 12
	SenseMissingOK    DependencyFlags = 1 << 19
	SenseRPMLib       DependencyFlags = 1 << 24
)

// Comparison returns the flags' comparison of the version: a combination of SenseLess, SenseGreater and SenseEqual,
// or 0 for a dependency on any version.
func (f DependencyFlags) Comparison() DependencyFlags {
	return f & (SenseLess | SenseGreater | SenseEqual)
}

// Pre reports whether a requirement is needed before the package is installed: by a %pre or %post scriptlet, in the
// transaction's %pretrans or %posttrans, or as a legacy PreReq. Repository metadata marks it, so that installers
// order it first.
func (f DependencyFlags) Pre() bool {
	return f&(SensePreReq|SenseScriptPre|SenseScriptPost|SensePreTrans|SensePostTrans) != 0
}

// sign returns the flags' comparison as rpm prints it, empty for a dependency on any version.
func (f DependencyFlags) sign() string {
	switch f.Comparison() {
	case SenseLess:
		return "<"
	case SenseGreater:
		return ">"
	case SenseEqual:
		return "="
	case SenseLess | SenseEqual:
		return "<="
	case SenseGreater | SenseEqual:
		return ">="
	default:
		return ""
	}
}

// Dependency is a dependency of a package, such as a requirement.
type Dependency struct {
	// Name is what the package depends on: a capability, a file path, or a rich dependency in parentheses.
	Name string
	// Flags are its flags: the comparison of the version, and what needs it.
	Flags DependencyFlags
	// Version is the version compared with, [epoch:]version[-release], or empty for any version.
	Version string
}

// String returns the dependency as rpm prints it, such as `hello >= 1:2.10`: its name, with the version compared with
// if it has one. A header's strings may hold any bytes: those that aren't UTF-8 are replaced, so that it's always text.
func (d Dependency) String() string {
	text := d.Name
	if sign := d.Flags.sign(); sign != "" && d.Version != "" {
		text += " " + sign + " " + d.Version
	}

	return strings.ToValidUTF8(text, "\uFFFD")
}

// Dependencies returns the package's dependencies of the kind, in the header's order, which rpmbuild sorts by name.
func (m Metadata) Dependencies(kind DependencyKind) ([]Dependency, error) {
	if kind < 0 || int(kind) >= len(dependencyTags) {
		return nil, fmt.Errorf("unknown dependency kind %d", kind)
	}
	tags := dependencyTags[kind]
	names, err := stringArray(m.Tags, tags.name)
	if err != nil || names == nil {
		return nil, err
	}
	flags, err := parallelIntegers(m.Tags, tags.flags, len(names), TypeInt32)
	if err != nil {
		return nil, err
	}
	versions, err := parallelStrings(m.Tags, tags.version, len(names))
	if err != nil {
		return nil, err
	}

	dependencies := make([]Dependency, len(names))
	for i, name := range names {
		flags := DependencyFlags(flags[i]) //nolint:gosec // An INT32 fits.
		dependencies[i] = Dependency{Name: name, Flags: flags, Version: versions[i]}
	}

	return dependencies, nil
}

// FileFlags are the flags of a file, rpm's RPMFILE_* bits.
type FileFlags uint32

// The flags of a file, of rpm's rpmfiles.h.
const (
	FileConfig FileFlags = 1 << 0
	FileDoc    FileFlags = 1 << 1
	FileGhost  FileFlags = 1 << 6
)

// File is a file of a package.
type File struct {
	// Path is the file's absolute path.
	Path string
	// Mode is the file's type and permissions, as st_mode holds them.
	Mode uint16
	// Flags are the file's flags, such as FileGhost.
	Flags FileFlags
}

// The file types of a mode.
const (
	modeTypeMask = 0o170000
	modeDir      = 0o040000
)

// IsDir reports whether the file is a directory.
func (f File) IsDir() bool {
	return f.Mode&modeTypeMask == modeDir
}

// IsGhost reports whether the file is a ghost: the package owns it, but doesn't hold it.
func (f File) IsGhost() bool {
	return f.Flags&FileGhost != 0
}

// Files returns the package's files, in the header's order, which rpmbuild sorts by path: directories, ghosts and
// symlinks included.
func (m Metadata) Files() ([]File, error) {
	baseNames, err := stringArray(m.Tags, field{TagBaseNames, "BASENAMES"})
	if err != nil || baseNames == nil {
		return nil, err
	}
	dirNames, err := stringArray(m.Tags, field{TagDirNames, "DIRNAMES"})
	if err != nil {
		return nil, err
	}
	dirIndexes, err := parallelIntegers(m.Tags, field{TagDirIndexes, "DIRINDEXES"}, len(baseNames), TypeInt32)
	if err != nil {
		return nil, err
	}
	modes, err := parallelIntegers(m.Tags, field{TagFileModes, "FILEMODES"}, len(baseNames), TypeInt16)
	if err != nil {
		return nil, err
	}
	flags, err := parallelIntegers(m.Tags, field{TagFileFlags, "FILEFLAGS"}, len(baseNames), TypeInt32)
	if err != nil {
		return nil, err
	}

	files := make([]File, len(baseNames))
	for i, name := range baseNames {
		if dirIndexes[i] >= uint64(len(dirNames)) {
			return nil, fmt.Errorf("%w: file %q has the directory index %d, of %d directories", ErrInvalid, name,
				dirIndexes[i], len(dirNames))
		}
		files[i] = File{
			Path:  dirNames[dirIndexes[i]] + name,
			Mode:  uint16(modes[i]),    //nolint:gosec // An INT16 fits.
			Flags: FileFlags(flags[i]), //nolint:gosec // An INT32 fits.
		}
	}

	return files, nil
}

// Changelog is an entry of the package's changelog.
type Changelog struct {
	// Time is the entry's date, at noon UTC as rpmbuild stores it.
	Time time.Time
	// Author is the entry's author line, usually the author, an email address and the version.
	Author string
	// Text is the entry's text, possibly spanning lines.
	Text string
}

// Changelogs returns the package's changelog entries, in the header's order, newest first.
func (m Metadata) Changelogs() ([]Changelog, error) {
	times, ok, err := integers(m.Tags, field{TagChangelogTime, "CHANGELOGTIME"}, TypeInt32)
	if err != nil || !ok {
		return nil, err
	}
	authors, err := parallelStrings(m.Tags, field{TagChangelogName, "CHANGELOGNAME"}, len(times))
	if err != nil {
		return nil, err
	}
	texts, err := parallelStrings(m.Tags, field{TagChangelogText, "CHANGELOGTEXT"}, len(times))
	if err != nil {
		return nil, err
	}

	changelogs := make([]Changelog, len(times))
	for i, t := range times {
		changelogs[i] = Changelog{
			Time:   time.Unix(int64(int32(t)), 0).UTC(), //nolint:gosec // rpm's times are signed INT32s.
			Author: authors[i],
			Text:   texts[i],
		}
	}

	return changelogs, nil
}

// stringArray returns the strings of a STRING_ARRAY tag, nil if the header doesn't have it.
func stringArray(tags []Tag, f field) ([]string, error) {
	tag, ok := findTag(tags, f.id)
	if !ok {
		return nil, nil
	}
	if tag.Type != TypeStringArray {
		return nil, fmt.Errorf("%w: %s is a %s, not a STRING_ARRAY", ErrInvalid, f.name, tag.Type)
	}

	return tag.Strings(), nil
}

// integers returns the values of an integer tag of one of the types, and whether the header has it.
func integers(tags []Tag, f field, types ...Type) (values []uint64, ok bool, err error) {
	tag, ok := findTag(tags, f.id)
	if !ok {
		return nil, false, nil
	}
	if slices.Contains(types, tag.Type) {
		return tag.Integers(), true, nil
	}

	return nil, false, fmt.Errorf("%w: %s is a %s, not a %s", ErrInvalid, f.name, tag.Type, types[0])
}

// parallelIntegers returns the values of an integer tag that holds one value for each of count entries of another
// tag; count zeros if the header doesn't have it.
func parallelIntegers(tags []Tag, f field, count int, typ Type) ([]uint64, error) {
	values, ok, err := integers(tags, f, typ)
	if err != nil {
		return nil, err
	}
	if !ok {
		return make([]uint64, count), nil
	}
	if len(values) != count {
		return nil, fmt.Errorf("%w: %s has %d values, not %d", ErrInvalid, f.name, len(values), count)
	}

	return values, nil
}

// parallelStrings returns the strings of a STRING_ARRAY tag that holds one string for each of count entries of
// another tag; count empty strings if the header doesn't have it.
func parallelStrings(tags []Tag, f field, count int) ([]string, error) {
	values, err := stringArray(tags, f)
	if err != nil {
		return nil, err
	}
	if values == nil {
		return make([]string, count), nil
	}
	if len(values) != count {
		return nil, fmt.Errorf("%w: %s has %d values, not %d", ErrInvalid, f.name, len(values), count)
	}

	return values, nil
}
