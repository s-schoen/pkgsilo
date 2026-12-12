// Package rpm renders the rpm-md index of a distribution from its parsed packages: primary, filelists and other, and
// repomd.xml, which lists them. It signs nothing, stores nothing and depends on nothing else in pkgsilo but the parsers
// in core/packagefile. The caller signs repomd.xml (repomd.xml.asc) and serves the files.
//
// The layout, under repodata/ of a distribution, whose directory is the clients' baseurl:
//
//	repomd.xml
//	<sha256>-primary.xml.gz
//	<sha256>-filelists.xml.gz
//	<sha256>-other.xml.gz
//
// The metadata is what createrepo_c writes, byte for byte for the same packages: the same elements in the same order,
// the same selection of dependencies, files and changelogs, and the same escaping. The rules follow createrepo_c 1.2.6;
// the tests compare the output with what it wrote for the fixture packages. It differs where createrepo_c is a
// heuristic or a legacy: it lists every libc.so.6 requirement where createrepo_c lists only the highest, and it ignores
// the pre-2014 OLDSUGGESTS and OLDENHANCES tags.
//
// The facts about the clients that shaped it are in the repository serving PRD (.scratch/repo-serve/PRD.md,
// "Clients"):
//
//   - The metadata is gzipped, never zstd, which EL7 yum and RHEL < 8.4 can't read, and there are no sqlite databases,
//     which no client needs.
//   - The names start with the SHA-256 of the gzipped file, so that a client that read an older repomd.xml still finds
//     the files it lists, as long as the caller keeps them.
//   - A package's location is relative to the baseurl, such as ../../pool/{packageId}/{filename}: dnf, dnf5 and zypper
//     resolve the dot segments, and the server normalises them for EL7 yum, which sends them as they are.
//   - rpm:header-range is always there: libzypp's schema requires it, and yum uses it.
//   - The timestamps in repomd.xml never go back, like apt's Date, and never go ahead of now.
package rpm

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	packagerpm "pkgsilo/core/packagefile/rpm"
)

// GeneratorVersion is the version of the output that Render produces. Raise it whenever the output changes, so that
// indexes built by an older version are built again.
const GeneratorVersion = 1

// ChangelogLimit is the number of a package's newest changelog entries that other.xml lists, as createrepo_c's
// default.
const ChangelogLimit = 10

// The XML namespaces of rpm-md, which are names to match, not URLs to fetch.
//
//nolint:revive // The names are http URLs.
const (
	namespaceCommon    = "http://linux.duke.edu/metadata/common"
	namespaceRPM       = "http://linux.duke.edu/metadata/rpm"
	namespaceFilelists = "http://linux.duke.edu/metadata/filelists"
	namespaceOther     = "http://linux.duke.edu/metadata/other"
	namespaceRepo      = "http://linux.duke.edu/metadata/repo"
)

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// Package is a published package of the distribution.
type Package struct {
	// Metadata is what the parser read from the .rpm.
	Metadata packagerpm.Metadata
	// Location is the file's path relative to the distribution's directory, such as
	// ../../pool/{packageId}/{filename}.
	Location string
	// Size is the file's size in bytes.
	Size int64
	// SHA256 is the file's SHA-256, in lowercase hex.
	SHA256 string
	// Time is the file's time, when the package was created.
	Time time.Time
}

// Distribution is what Render renders the index of.
type Distribution struct {
	// Revision is repomd.xml's revision, the number of the index's version.
	Revision int64
	// PreviousTimestamp is the Timestamp of the distribution's previous index, or the zero time if there's none.
	PreviousTimestamp time.Time
	// Now is the current time.
	Now time.Time
	// Packages are the distribution's packages, in any order.
	Packages []Package
}

// File is a file of the index.
type File struct {
	// Path is the file's path relative to repodata/, such as repomd.xml.
	Path string
	// Content is the file's content.
	Content []byte
	// SHA256 is the content's SHA-256, in lowercase hex.
	SHA256 string
	// Size is the content's size in bytes.
	Size int64
}

// Index is the rendered index of a distribution.
type Index struct {
	// Timestamp is repomd.xml's timestamp of each file, which the next Render takes as
	// Distribution.PreviousTimestamp.
	Timestamp time.Time
	// RepoMD is repomd.xml, which the caller signs.
	RepoMD File
	// Metadata are the gzipped primary, filelists and other, in that order.
	Metadata []File
}

// Files returns every file to serve: repomd.xml and the metadata.
func (i Index) Files() []File {
	return append([]File{i.RepoMD}, i.Metadata...)
}

// Render renders the index of the distribution. It fails only for a package whose metadata the parser wouldn't have
// accepted, such as a version that doesn't parse.
func Render(d Distribution) (Index, error) {
	packages, err := sortPackages(d.Packages)
	if err != nil {
		return Index{}, err
	}

	count := strconv.Itoa(len(packages))
	primary := newDocument("primary",
		`<metadata xmlns="`+namespaceCommon+`" xmlns:rpm="`+namespaceRPM+`" packages="`+count+`">`, "</metadata>")
	filelists := newDocument("filelists",
		`<filelists xmlns="`+namespaceFilelists+`" packages="`+count+`">`, "</filelists>")
	other := newDocument("other", `<otherdata xmlns="`+namespaceOther+`" packages="`+count+`">`, "</otherdata>")
	for _, p := range packages {
		if err := p.writePrimary(&primary.content); err != nil {
			return Index{}, fmt.Errorf("package %s: %w", p.Location, err)
		}
		if err := p.writeFilelists(&filelists.content); err != nil {
			return Index{}, fmt.Errorf("package %s: %w", p.Location, err)
		}
		if err := p.writeOther(&other.content); err != nil {
			return Index{}, fmt.Errorf("package %s: %w", p.Location, err)
		}
	}

	timestamp := nextTimestamp(d.PreviousTimestamp, d.Now)
	var repomd bytes.Buffer
	repomd.WriteString(xmlDeclaration)
	repomd.WriteString(`<repomd xmlns="` + namespaceRepo + `" xmlns:rpm="` + namespaceRPM + `">` + "\n")
	fmt.Fprintf(&repomd, "  <revision>%d</revision>\n", d.Revision)
	metadata := make([]File, 0, 3)
	for _, doc := range []*document{primary, filelists, other} {
		file, err := doc.close(&repomd, timestamp)
		if err != nil {
			return Index{}, err
		}
		metadata = append(metadata, file)
	}
	repomd.WriteString("</repomd>\n")

	return Index{Timestamp: timestamp, RepoMD: newFile("repomd.xml", repomd.Bytes()), Metadata: metadata}, nil
}

// sortedPackage is a package with its parsed version.
type sortedPackage struct {
	Package

	evr packagerpm.Version
}

// sortPackages returns the packages ordered by name, then by version newest first, then by architecture.
func sortPackages(packages []Package) ([]sortedPackage, error) {
	sorted := make([]sortedPackage, len(packages))
	for i, p := range packages {
		evr, err := p.Metadata.EVR()
		if err != nil {
			return nil, fmt.Errorf("package %s: %w", p.Location, err)
		}
		sorted[i] = sortedPackage{Package: p, evr: evr}
	}
	slices.SortStableFunc(sorted, func(a, b sortedPackage) int {
		return cmp.Or(
			strings.Compare(a.Metadata.Name, b.Metadata.Name),
			b.evr.Compare(a.evr),
			strings.Compare(a.Metadata.Architecture, b.Metadata.Architecture),
		)
	})

	return sorted, nil
}

// document is one of the metadata files while it's written.
type document struct {
	kind    string
	content bytes.Buffer
	end     string
}

// newDocument starts the metadata file of the kind with its root element's start tag; end is its end tag.
func newDocument(kind, start, end string) *document {
	d := &document{kind: kind, end: end}
	d.content.WriteString(xmlDeclaration)
	d.content.WriteString(start)
	d.content.WriteByte('\n')

	return d
}

// close ends the document, gzips it, and writes its data element into repomd.
func (d *document) close(repomd *bytes.Buffer, timestamp time.Time) (File, error) {
	d.content.WriteString(d.end)
	open := newFile("", d.content.Bytes())

	var gz bytes.Buffer
	w, err := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	if err != nil {
		return File{}, fmt.Errorf("compressing %s: %w", d.kind, err)
	}
	if _, err := w.Write(open.Content); err != nil {
		return File{}, fmt.Errorf("compressing %s: %w", d.kind, err)
	}
	if err := w.Close(); err != nil {
		return File{}, fmt.Errorf("compressing %s: %w", d.kind, err)
	}
	file := newFile("", gz.Bytes())
	file.Path = file.SHA256 + "-" + d.kind + ".xml.gz"

	fmt.Fprintf(repomd, "  <data type=\"%s\">\n", d.kind)
	fmt.Fprintf(repomd, "    <checksum type=\"sha256\">%s</checksum>\n", file.SHA256)
	fmt.Fprintf(repomd, "    <open-checksum type=\"sha256\">%s</open-checksum>\n", open.SHA256)
	fmt.Fprintf(repomd, "    <location href=\"repodata/%s\"/>\n", file.Path)
	fmt.Fprintf(repomd, "    <timestamp>%d</timestamp>\n", timestamp.Unix())
	fmt.Fprintf(repomd, "    <size>%d</size>\n", file.Size)
	fmt.Fprintf(repomd, "    <open-size>%d</open-size>\n", open.Size)
	repomd.WriteString("  </data>\n")

	return file, nil
}

// primaryFormat is what primary.xml lists of a package beyond its common fields.
type primaryFormat struct {
	files              []packagerpm.File
	dependencies       []dependencyList
	buildTime          time.Time
	installed, archive uint64
	// text are the license, vendor, group, build host and source package, as textElements names them.
	text []string
}

// textElements are the elements of primaryFormat.text.
var textElements = []string{"rpm:license", "rpm:vendor", "rpm:group", "rpm:buildhost", "rpm:sourcerpm"}

// readPrimaryFormat reads what primary.xml lists of the package beyond its common fields.
func readPrimaryFormat(m packagerpm.Metadata) (primaryFormat, error) {
	var (
		f   primaryFormat
		err error
	)
	if f.files, err = m.Files(); err != nil {
		return primaryFormat{}, err //nolint:wrapcheck // Render says which package.
	}
	if f.dependencies, err = primaryDependencies(m.Dependencies, f.files); err != nil {
		return primaryFormat{}, err
	}
	if f.buildTime, err = m.BuildTime(); err != nil {
		return primaryFormat{}, err //nolint:wrapcheck // Render says which package.
	}
	if f.installed, err = m.InstalledSize(); err != nil {
		return primaryFormat{}, err //nolint:wrapcheck // Render says which package.
	}
	if f.archive, err = m.ArchiveSize(); err != nil {
		return primaryFormat{}, err //nolint:wrapcheck // Render says which package.
	}
	for _, read := range []func() (string, error){m.License, m.Vendor, m.Group, m.BuildHost, m.SourceRPM} {
		value, err := read()
		if err != nil {
			return primaryFormat{}, err
		}
		f.text = append(f.text, value)
	}

	return f, nil
}

// writePrimary writes the package's element of primary.xml.
func (p sortedPackage) writePrimary(w *bytes.Buffer) error {
	m := p.Metadata
	f, err := readPrimaryFormat(m)
	if err != nil {
		return err
	}

	w.WriteString(`<package type="rpm">` + "\n")
	writeText(w, 1, "name", m.Name)
	writeText(w, 1, "arch", m.Architecture)
	p.writeVersion(w)
	fmt.Fprintf(w, "  <checksum type=\"sha256\" pkgid=\"YES\">%s</checksum>\n", escapeText(p.SHA256))
	writeText(w, 1, "summary", m.Summary)
	writeText(w, 1, "description", m.Description)
	writeText(w, 1, "packager", m.Maintainer)
	writeText(w, 1, "url", m.Homepage)
	fmt.Fprintf(w, "  <time file=\"%d\" build=\"%d\"/>\n", unix(p.Time), unix(f.buildTime))
	fmt.Fprintf(w, "  <size package=\"%d\" installed=\"%d\" archive=\"%d\"/>\n", p.Size, f.installed, f.archive)
	fmt.Fprintf(w, "  <location href=\"%s\"/>\n", escapeAttribute(p.Location))
	w.WriteString("  <format>\n")
	for i, name := range textElements {
		writeText(w, 2, name, f.text[i])
	}
	fmt.Fprintf(w, "    <rpm:header-range start=\"%d\" end=\"%d\"/>\n", m.HeaderStart, m.HeaderEnd)
	for _, list := range f.dependencies {
		list.write(w)
	}
	for _, file := range f.files {
		if isPrimaryFile(file.Path) {
			writeFile(w, 2, file)
		}
	}
	w.WriteString("  </format>\n</package>\n")

	return nil
}

// writeFilelists writes the package's element of filelists.xml.
func (p sortedPackage) writeFilelists(w *bytes.Buffer) error {
	files, err := p.Metadata.Files()
	if err != nil {
		return err //nolint:wrapcheck // Render says which package.
	}

	p.writeStart(w)
	for _, f := range files {
		writeFile(w, 1, f)
	}
	w.WriteString("</package>\n")

	return nil
}

// writeOther writes the package's element of other.xml.
func (p sortedPackage) writeOther(w *bytes.Buffer) error {
	changelogs, err := p.Metadata.Changelogs()
	if err != nil {
		return err //nolint:wrapcheck // Render says which package.
	}

	p.writeStart(w)
	for _, c := range otherChangelogs(changelogs) {
		fmt.Fprintf(w, "  <changelog author=\"%s\" date=\"%d\">%s</changelog>\n", escapeAttribute(c.author), c.date,
			escapeText(c.text))
	}
	w.WriteString("</package>\n")

	return nil
}

// writeStart writes the start tag of the package's element in filelists.xml and other.xml, and its version.
func (p sortedPackage) writeStart(w *bytes.Buffer) {
	fmt.Fprintf(w, "<package pkgid=\"%s\" name=\"%s\" arch=\"%s\">\n", escapeAttribute(p.SHA256),
		escapeAttribute(p.Metadata.Name), escapeAttribute(p.Metadata.Architecture))
	p.writeVersion(w)
}

// writeVersion writes the package's version element, with an epoch of 0 rather than none.
func (p sortedPackage) writeVersion(w *bytes.Buffer) {
	fmt.Fprintf(w, "  <version epoch=\"%d\" ver=\"%s\" rel=\"%s\"/>\n", p.evr.Epoch, escapeAttribute(p.evr.Version),
		escapeAttribute(p.evr.Release))
}

// writeText writes an element that holds text, at the indentation level.
func writeText(w *bytes.Buffer, level int, name, value string) {
	fmt.Fprintf(w, "%s<%s>%s</%s>\n", strings.Repeat("  ", level), name, escapeText(value), name)
}

// writeFile writes a file element, with the type of a directory or a ghost, at the indentation level.
func writeFile(w *bytes.Buffer, level int, f packagerpm.File) {
	typ := ""
	switch {
	case f.IsDir():
		typ = ` type="dir"`
	case f.IsGhost():
		typ = ` type="ghost"`
	}
	fmt.Fprintf(w, "%s<file%s>%s</file>\n", strings.Repeat("  ", level), typ, escapeText(f.Path))
}

// isPrimaryFile reports whether primary.xml lists the file, besides filelists.xml: configuration and executables,
// which installers resolve file dependencies against without fetching filelists. Any path containing "bin/" counts,
// as every createrepo has it and yum expects it.
func isPrimaryFile(path string) bool {
	return strings.HasPrefix(path, "/etc/") || path == "/usr/lib/sendmail" || strings.Contains(path, "bin/")
}

// dependencyList is a list of dependencies of primary.xml, such as rpm:requires.
type dependencyList struct {
	element      string
	dependencies []dependency
}

// dependency is an entry of a dependencyList, its version split as rpm-md has it.
type dependency struct {
	name, flags, epoch, version, release string
	pre                                  bool
}

// primaryOrder is the order of the lists in primary.xml, with the kind each comes from.
var primaryOrder = []struct {
	kind    packagerpm.DependencyKind
	element string
}{
	{packagerpm.Provides, "rpm:provides"},
	{packagerpm.Requires, "rpm:requires"},
	{packagerpm.Conflicts, "rpm:conflicts"},
	{packagerpm.Obsoletes, "rpm:obsoletes"},
	{packagerpm.Suggests, "rpm:suggests"},
	{packagerpm.Enhances, "rpm:enhances"},
	{packagerpm.Recommends, "rpm:recommends"},
	{packagerpm.Supplements, "rpm:supplements"},
}

// readOrder is the order in which primaryDependencies reads the kinds: requirements after provides, which they're
// checked against, and before recommendations, which legacy requirements join.
var readOrder = []packagerpm.DependencyKind{
	packagerpm.Provides, packagerpm.Conflicts, packagerpm.Obsoletes, packagerpm.Requires, packagerpm.Suggests,
	packagerpm.Enhances, packagerpm.Recommends, packagerpm.Supplements,
}

// primaryDependencies returns, in primary.xml's order, the dependency lists of a package with the files, whose
// dependencies of each kind read returns, selected as dependencySelector.add does.
func primaryDependencies(
	read func(packagerpm.DependencyKind) ([]packagerpm.Dependency, error), files []packagerpm.File,
) ([]dependencyList, error) {
	s := dependencySelector{
		own:      make(map[string]bool, len(files)),
		provided: make(map[string]bool),
		required: make(map[string]lastRequire),
		byKind:   make(map[packagerpm.DependencyKind][]dependency),
	}
	for _, f := range files {
		s.own[f.Path] = true
	}
	for _, kind := range readOrder {
		dependencies, err := read(kind)
		if err != nil {
			return nil, err
		}
		for _, d := range dependencies {
			s.add(kind, d)
		}
	}

	lists := make([]dependencyList, 0, len(primaryOrder))
	for _, o := range primaryOrder {
		if len(s.byKind[o.kind]) > 0 {
			lists = append(lists, dependencyList{element: o.element, dependencies: s.byKind[o.kind]})
		}
	}

	return lists, nil
}

// dependencySelector selects the dependencies of a package that primary.xml lists, as createrepo_c does.
type dependencySelector struct {
	// own are the paths of the package's files.
	own map[string]bool
	// provided are the provides so far, by name, comparison and version.
	provided map[string]bool
	// required is the last requirement so far of each name.
	required map[string]lastRequire
	// byKind are the selected dependencies of each kind.
	byKind map[packagerpm.DependencyKind][]dependency
}

// lastRequire is what a requirement had, for skipping a repetition.
type lastRequire struct {
	flags, version string
	pre            bool
}

// add adds the dependency of the kind, unless it's left out: a dependency without a name or whose version has an
// epoch that isn't a number, and a requirement that skipRequirement skips. A requirement that's missing-ok is a
// legacy recommendation. The provides have to be added before the requirements, and the requirements before the
// recommendations.
func (s *dependencySelector) add(kind packagerpm.DependencyKind, d packagerpm.Dependency) {
	if d.Name == "" {
		return
	}
	flags := comparison(d.Flags)
	key := d.Name + flags + d.Version
	if kind == packagerpm.Requires && s.skipRequirement(d, flags, key) {
		return
	}
	entry, ok := newDependency(d.Name, flags, d.Version)
	if !ok {
		return
	}

	switch {
	case kind == packagerpm.Provides:
		s.provided[key] = true
	case kind == packagerpm.Requires && d.Flags&packagerpm.SenseMissingOK != 0:
		kind = packagerpm.Recommends
	case kind == packagerpm.Requires:
		entry.pre = d.Flags.Pre()
		s.required[d.Name] = lastRequire{flags, d.Version, entry.pre}
	}
	s.byKind[kind] = append(s.byKind[kind], entry)
}

// skipRequirement reports whether primary.xml leaves the requirement out: one on rpmlib, on a primary file of the
// package itself, the same as a provide, whose key is the name, comparison and version, or the same as the previous
// requirement of its name.
func (s *dependencySelector) skipRequirement(d packagerpm.Dependency, flags, key string) bool {
	if strings.HasPrefix(d.Name, "rpmlib(") || s.own[d.Name] && isPrimaryFile(d.Name) || s.provided[key] {
		return true
	}
	last, ok := s.required[d.Name]

	return ok && last == lastRequire{flags, d.Version, d.Flags.Pre()}
}

// comparison returns the flags' comparison as rpm-md spells it, empty for none or one that rpm-md has no name for.
func comparison(flags packagerpm.DependencyFlags) string {
	switch flags.Comparison() {
	case packagerpm.SenseLess:
		return "LT"
	case packagerpm.SenseGreater:
		return "GT"
	case packagerpm.SenseEqual:
		return "EQ"
	case packagerpm.SenseLess | packagerpm.SenseEqual:
		return "LE"
	case packagerpm.SenseGreater | packagerpm.SenseEqual:
		return "GE"
	default:
		return ""
	}
}

// newDependency returns the entry of a dependency, with its version, [epoch:]version[-release], split. The epoch is 0
// if the version has none. It reports false for a version whose epoch isn't a number.
func newDependency(name, flags, version string) (dependency, bool) {
	d := dependency{name: name, flags: flags}
	if version == "" {
		return d, true
	}
	d.epoch = "0"
	if epoch, rest, ok := strings.Cut(version, ":"); ok {
		if strings.ContainsFunc(epoch, func(r rune) bool { return r < '0' || r > '9' }) {
			return dependency{}, false
		}
		d.epoch, version = cmp.Or(epoch, "0"), rest
	}
	d.version, d.release, _ = strings.Cut(version, "-")

	return d, true
}

// write writes the list. A version is only written with a comparison.
func (l dependencyList) write(w *bytes.Buffer) {
	fmt.Fprintf(w, "    <%s>\n", l.element)
	for _, d := range l.dependencies {
		fmt.Fprintf(w, "      <rpm:entry name=\"%s\"", escapeAttribute(d.name))
		if d.flags != "" {
			fmt.Fprintf(w, " flags=\"%s\"", d.flags)
			for _, attr := range []struct{ name, value string }{
				{"epoch", d.epoch}, {"ver", d.version}, {"rel", d.release},
			} {
				if attr.value != "" {
					fmt.Fprintf(w, " %s=\"%s\"", attr.name, escapeAttribute(attr.value))
				}
			}
		}
		if d.pre {
			w.WriteString(` pre="1"`)
		}
		w.WriteString("/>\n")
	}
	fmt.Fprintf(w, "    </%s>\n", l.element)
}

// changelog is an entry of other.xml.
type changelog struct {
	author, text string
	date         int64
}

// otherChangelogs returns the changelog entries that other.xml lists, as createrepo_c selects them: the
// ChangelogLimit newest, oldest first, with trailing spaces trimmed from the author. Of entries with the same date,
// the newer get a second more each, so that the dates are unique and increase.
func otherChangelogs(changelogs []packagerpm.Changelog) []changelog {
	kept := make([]changelog, min(len(changelogs), ChangelogLimit))
	var last int64
	for i := range kept {
		c := changelogs[i]
		author := c.Author
		if trimmed := strings.TrimRight(author, " "); trimmed != "" {
			author = trimmed
		} else if author != "" {
			author = author[:1]
		}
		date := c.Time.Unix()
		kept[i] = changelog{author: author, text: c.Text, date: date}

		if date != last {
			last = date
			continue
		}
		bumped := date
		for j := i - 1; j >= 0 && kept[j].date == bumped; j-- {
			kept[j].date++
			bumped++
		}
	}
	slices.Reverse(kept)

	return kept
}

// unix returns the time in seconds since the epoch, 0 for the zero time.
func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.Unix()
}

// nextTimestamp returns now, or the previous timestamp if that's later, to the second in UTC. It never adds to
// the previous one, so that builds in quick succession can't push it ahead of now.
func nextTimestamp(previous, now time.Time) time.Time {
	timestamp := now.UTC().Truncate(time.Second)
	if previous = previous.UTC().Truncate(time.Second); previous.After(timestamp) {
		return previous
	}

	return timestamp
}

// textEntities are the characters that libxml2 escapes in an element's content.
var textEntities = map[rune]string{'&': "&amp;", '<': "&lt;", '>': "&gt;", '\r': "&#13;"}

// attributeEntities are the characters that libxml2 escapes in an attribute's value.
var attributeEntities = map[rune]string{
	'&': "&amp;", '<': "&lt;", '>': "&gt;", '\r': "&#13;", '"': "&quot;", '\n': "&#10;", '\t': "&#9;",
}

// escapeText returns the text as libxml2 writes an element's content: valid XML characters, with &, <, > and CR
// escaped.
func escapeText(s string) string {
	return escape(s, textEntities)
}

// escapeAttribute returns the text as libxml2 writes an attribute's value: valid XML characters, with &, <, >, ",
// tabs and line breaks escaped.
func escapeAttribute(s string) string {
	return escape(s, attributeEntities)
}

// escape returns s made valid XML text, with the characters that entities has escaped. Text that isn't valid UTF-8 is
// taken as Latin-1, and characters that XML doesn't allow, such as most control characters, are replaced with
// U+FFFD, as createrepo_c does.
func escape(s string, entities map[rune]string) string {
	if !utf8.ValidString(s) {
		s = latin1(s)
	}

	var b strings.Builder
	for _, r := range s {
		if !isXMLChar(r) {
			r = utf8.RuneError
		}
		if entity, ok := entities[r]; ok {
			b.WriteString(entity)
		} else {
			b.WriteRune(r)
		}
	}

	return b.String()
}

// latin1 returns the Latin-1 text s in UTF-8.
func latin1(s string) string {
	runes := make([]rune, len(s))
	for i := range len(s) {
		runes[i] = rune(s[i])
	}

	return string(runes)
}

// isXMLChar reports whether XML 1.0 allows the character.
func isXMLChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		r >= 0x20 && r <= 0xD7FF ||
		r >= 0xE000 && r <= 0xFFFD ||
		r >= 0x10000 && r <= utf8.MaxRune
}

// newFile returns the file at path with its content's hash and size.
func newFile(path string, content []byte) File {
	sum := sha256.Sum256(content)

	return File{Path: path, Content: content, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(content))}
}
