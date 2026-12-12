// Package deb renders the apt index of a distribution from its parsed packages: the Packages files per architecture,
// compressed, and the Release file that lists them. It signs nothing, stores nothing and depends on nothing else in
// pkgsilo but the parsers in core/packagefile. The caller signs Release (InRelease and Release.gpg) and serves the
// files.
//
// The layout, under dists/{distribution}/ of a repository:
//
//	Release
//	main/binary-{arch}/Packages.xz
//	main/binary-{arch}/Packages.gz
//
// The facts about apt that shaped it are in the repository serving PRD (.scratch/repo-serve/PRD.md, "Clients"):
//
//   - The component is always main.
//   - Release lists the uncompressed name of every index with its hash, or apt silently skips the index, although the
//     uncompressed file is never served. Only SHA256 is listed: apt counts neither MD5Sum nor SHA1 as usable.
//   - Architectures lists a fixed set of the official Debian and Ubuntu architectures, those of the packages, and all,
//     which makes apt ≥ 1.1 fetch binary-all/Packages. Only all and the architectures with packages get an index; apt
//     skips a listed one without an index silently, and a client architecture that isn't listed gets a notice on
//     every update. Arch-all packages go only into binary-all, whose index exists even without packages, since apt
//     fails on a Release that lists no file ("No Hash entry in Release file").
//   - Date never goes back from the previous one, since apt counts a Release with an older Date as unchanged, but
//     never goes ahead of now either: a Date more than 10 s ahead of the client's clock is an error, which builds
//     in quick succession would reach if each Date were a second after the last. An equal Date is no older.
//   - Acquire-By-Hash: yes makes apt fetch main/binary-{arch}/by-hash/SHA256/<hex> first, which the caller serves
//     from the files' hashes.
//   - Origin, Label and Codename never change, since apt refuses a change without --allow-releaseinfo-change: they
//     come from the repository's and the distribution's names, which are fixed at creation.
//   - No Valid-Until, Signed-By, NotAutomatic or MD5Sum.
package deb

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ulikunitz/xz"

	packagedeb "pkgsilo/core/packagefile/deb"
)

// GeneratorVersion is the version of the output that Render produces. Raise it whenever the output changes, so that
// indexes built by an older version are built again.
const GeneratorVersion = 1

// Component is the only component of a distribution.
const Component = "main"

// archAll is the architecture of packages that run on every architecture.
const archAll = "all"

// DefaultArchitectures are the official Debian and Ubuntu architectures, which Release lists even without packages,
// so that apt on them doesn't print a notice on every update.
var DefaultArchitectures = []string{"amd64", "arm64", "armel", "armhf", "i386", "ppc64el", "riscv64", "s390x"}

// replacedFields are the control file's fields that a Packages stanza leaves out: the location and hashes of the
// file, which come from the package instead, and the weak hashes, which apt doesn't use.
var replacedFields = []string{"Filename", "Size", "MD5sum", "SHA1", "SHA256", "SHA512"}

// Package is a published package of the distribution.
type Package struct {
	// Metadata is what the parser read from the .deb.
	Metadata packagedeb.Metadata
	// Filename is the file's path relative to the repository's root, such as pool/{packageId}/{filename}, without
	// "." or ".." segments.
	Filename string
	// Size is the file's size in bytes.
	Size int64
	// SHA256 is the file's SHA-256, in lowercase hex.
	SHA256 string
}

// Distribution is what Render renders the index of.
type Distribution struct {
	// Repository is the repository's name, Release's Origin and Label.
	Repository string
	// Name is the distribution's name, Release's Suite and Codename.
	Name string
	// PreviousDate is the Date of the distribution's previous Release, or the zero time if there's none.
	PreviousDate time.Time
	// Now is the current time.
	Now time.Time
	// Packages are the distribution's packages, in any order.
	Packages []Package
}

// File is a file of the index.
type File struct {
	// Path is the file's path relative to dists/{distribution}/, such as main/binary-amd64/Packages.xz.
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
	// Date is Release's Date, which the next Render takes as Distribution.PreviousDate.
	Date time.Time
	// Release is the Release file, which the caller signs.
	Release File
	// Packages are the compressed Packages files, ordered by path.
	Packages []File
}

// Files returns every file to serve: Release and the Packages files.
func (i Index) Files() []File {
	return append([]File{i.Release}, i.Packages...)
}

// Render renders the index of the distribution. It fails only for a package whose version doesn't parse.
func Render(d Distribution) (Index, error) {
	packages, err := sortPackages(d.Packages)
	if err != nil {
		return Index{}, err
	}

	// binary-all always has an index, even an empty one: apt fails on a Release that lists no file.
	byArch := map[string][]Package{archAll: nil}
	for _, p := range packages {
		byArch[p.Metadata.Architecture] = append(byArch[p.Metadata.Architecture], p)
	}

	// Release lists every index file, the uncompressed Packages included; only the compressed ones are served.
	var listed, served []File
	for _, arch := range slices.Sorted(maps.Keys(byArch)) {
		files, err := renderPackages(arch, byArch[arch])
		if err != nil {
			return Index{}, err
		}
		listed = append(listed, files...)
		served = append(served, files[1:]...)
	}

	date := releaseDate(d.PreviousDate, d.Now)
	release := newFile("Release", renderRelease(d, date, architectures(byArch), listed))

	return Index{Date: date, Release: release, Packages: served}, nil
}

// sortPackages returns the packages ordered by name, then by version newest first, then by architecture.
func sortPackages(packages []Package) ([]Package, error) {
	versions := make(map[string]packagedeb.Version, len(packages))
	for _, p := range packages {
		v, err := packagedeb.ParseVersion(p.Metadata.Version)
		if err != nil {
			return nil, fmt.Errorf("package %s: %w", p.Filename, err)
		}
		versions[p.Metadata.Version] = v
	}

	sorted := slices.Clone(packages)
	slices.SortStableFunc(sorted, func(a, b Package) int {
		return cmp.Or(
			strings.Compare(a.Metadata.Name, b.Metadata.Name),
			versions[b.Metadata.Version].Compare(versions[a.Metadata.Version]),
			strings.Compare(a.Metadata.Architecture, b.Metadata.Architecture),
		)
	})

	return sorted, nil
}

// architectures returns what Release's Architectures lists: the default ones and those of the indexes, all among them,
// sorted.
func architectures(byArch map[string][]Package) []string {
	archs := slices.AppendSeq(slices.Clone(DefaultArchitectures), maps.Keys(byArch))
	slices.Sort(archs)

	return slices.Compact(archs)
}

// renderPackages renders the Packages index of an architecture: uncompressed first, then as .gz and .xz.
func renderPackages(arch string, packages []Package) ([]File, error) {
	var content bytes.Buffer
	for _, p := range packages {
		writeStanza(&content, p)
	}

	dir := Component + "/binary-" + arch + "/"
	gz, err := compress(content.Bytes(), func(w io.Writer) (io.WriteCloser, error) {
		return gzip.NewWriterLevel(w, gzip.BestCompression)
	})
	if err != nil {
		return nil, fmt.Errorf("compressing %sPackages with gzip: %w", dir, err)
	}
	xzContent, err := compress(content.Bytes(), func(w io.Writer) (io.WriteCloser, error) {
		return xz.NewWriter(w)
	})
	if err != nil {
		return nil, fmt.Errorf("compressing %sPackages with xz: %w", dir, err)
	}

	return []File{
		newFile(dir+"Packages", content.Bytes()),
		newFile(dir+"Packages.gz", gz),
		newFile(dir+"Packages.xz", xzContent),
	}, nil
}

// writeStanza writes the package's stanza: the control file's fields in their order, without replacedFields, then
// Filename, Size and SHA256 of the package, and an empty line.
func writeStanza(w *bytes.Buffer, p Package) {
	for _, f := range p.Metadata.Fields {
		if slices.ContainsFunc(replacedFields, func(name string) bool { return strings.EqualFold(name, f.Name) }) {
			continue
		}
		writeField(w, f.Name, f.Value)
	}
	writeField(w, "Filename", p.Filename)
	writeField(w, "Size", strconv.FormatInt(p.Size, 10))
	writeField(w, "SHA256", p.SHA256)
	w.WriteByte('\n')
}

// writeField writes a field, whose value holds its continuation lines with their leading whitespace.
func writeField(w *bytes.Buffer, name, value string) {
	w.WriteString(name)
	w.WriteByte(':')
	if value != "" && !strings.HasPrefix(value, "\n") {
		w.WriteByte(' ')
	}
	w.WriteString(value)
	w.WriteByte('\n')
}

// compress compresses content with the writer that newWriter returns.
func compress(content []byte, newWriter func(io.Writer) (io.WriteCloser, error)) ([]byte, error) {
	var buf bytes.Buffer
	w, err := newWriter(&buf)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(content); err != nil {
		return nil, err //nolint:wrapcheck // The caller says what was compressed.
	}
	if err := w.Close(); err != nil {
		return nil, err //nolint:wrapcheck // The caller says what was compressed.
	}

	return buf.Bytes(), nil
}

// releaseDate returns now, or the previous Date if that's later, to the second in UTC.
func releaseDate(previous, now time.Time) time.Time {
	date := now.UTC().Truncate(time.Second)
	if previous = previous.UTC().Truncate(time.Second); previous.After(date) {
		return previous
	}

	return date
}

// renderRelease renders the Release file, listing the index files with their SHA-256 and size.
func renderRelease(d Distribution, date time.Time, archs []string, files []File) []byte {
	var w bytes.Buffer
	writeField(&w, "Origin", d.Repository)
	writeField(&w, "Label", d.Repository)
	writeField(&w, "Suite", d.Name)
	writeField(&w, "Codename", d.Name)
	writeField(&w, "Date", date.Format(time.RFC1123))
	writeField(&w, "Acquire-By-Hash", "yes")
	writeField(&w, "Architectures", strings.Join(archs, " "))
	writeField(&w, "Components", Component)
	w.WriteString("SHA256:\n")
	for _, f := range files {
		fmt.Fprintf(&w, " %s %d %s\n", f.SHA256, f.Size, f.Path)
	}

	return w.Bytes()
}

// newFile returns the file at path with its content's hash and size.
func newFile(path string, content []byte) File {
	sum := sha256.Sum256(content)

	return File{Path: path, Content: content, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(content))}
}
