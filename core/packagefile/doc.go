// Package packagefile is the root of the parsers for the binary package files that pkgsilo stores, one subpackage per
// format: deb for Debian's .deb and rpm for RPM's .rpm. They're a library of their own, used by the package feature to
// identify an upload and later to generate the repository indexes, and depend on nothing else in pkgsilo. Parser, in
// this package, parses either format by its name, in a span, and returns the fields that both have in common, with
// the format's own metadata; ParseVersion parses a version of either format by its name, for comparing it with
// versions of the same format.
//
// Every format's package offers the same shape:
//
//   - Parse(io.ReaderAt, size) (Metadata, error) reads only the metadata, never the payload, and validates the fields
//     that identify a package (name, version, architecture), so that they can't escape a path or a header.
//   - Metadata exposes every field read, in order, and the common fields: name, canonical version, architecture,
//     summary, description, maintainer, homepage and the derived filename.
//   - ErrInvalid is wrapped by every error about the file's content, so that a caller can tell a bad file from a
//     failing reader. The error's text says what's wrong, for a client to read.
//   - Exported constants cap what parsing decompresses or allocates, against decompression bombs; past them, parsing
//     fails with an error that wraps ErrInvalid and ErrLimitExceeded.
//   - Version comparison follows the format's own tool, for ordering versions.
package packagefile
