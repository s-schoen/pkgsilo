package deb

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	arMagic      = "!<arch>\n"
	arHeaderSize = 60
	// maxDebianBinarySize caps the debian-binary member, which holds only a version like "2.0\n".
	maxDebianBinarySize = 64
)

// arMember is a member of an ar archive: its name and where its data lies in the archive.
type arMember struct {
	name   string
	offset int64
	size   int64
}

// arReader walks the members of an ar archive without reading their data.
type arReader struct {
	r    io.ReaderAt
	size int64
	// next is the offset of the next member's header.
	next int64
}

// newArReader checks the magic of the ar archive of the given size that r holds.
func newArReader(r io.ReaderAt, size int64) (*arReader, error) {
	magic := make([]byte, len(arMagic))
	err := readAt(r, size, magic, 0)
	if err != nil && !errors.Is(err, ErrInvalid) {
		return nil, err
	}
	if err != nil || string(magic) != arMagic {
		return nil, fmt.Errorf("%w: not an ar archive", ErrInvalid)
	}

	return &arReader{r: r, size: size, next: int64(len(arMagic))}, nil
}

// Next returns the next member, or io.EOF after the last one.
func (a *arReader) Next() (arMember, error) {
	if a.next >= a.size {
		return arMember{}, io.EOF
	}
	header := make([]byte, arHeaderSize)
	if err := readAt(a.r, a.size, header, a.next); err != nil {
		return arMember{}, err
	}
	if string(header[58:60]) != "`\n" {
		return arMember{}, fmt.Errorf("%w: broken ar member header at offset %d", ErrInvalid, a.next)
	}
	// GNU ar ends names with a slash.
	name := strings.TrimRight(string(header[0:16]), " ")
	name = strings.TrimSuffix(name, "/")
	size, err := strconv.ParseInt(strings.TrimRight(string(header[48:58]), " "), 10, 64)
	offset := a.next + arHeaderSize
	if err != nil || size < 0 || size > a.size-offset {
		return arMember{}, fmt.Errorf("%w: ar member %q has a bad size", ErrInvalid, name)
	}
	// Members' data is padded to an even length.
	a.next = offset + size + size%2

	return arMember{name: name, offset: offset, size: size}, nil
}

// nextArchive returns the next member, skipping those whose name starts with an underscore, as dpkg does for members
// that later formats may add. what names the archive expected, for the error if there's none.
func (a *arReader) nextArchive(what string) (arMember, error) {
	for {
		member, err := a.Next()
		if errors.Is(err, io.EOF) {
			return arMember{}, fmt.Errorf("%w: no %s archive", ErrInvalid, what)
		}
		if err != nil || !strings.HasPrefix(member.name, "_") {
			return member, err
		}
	}
}

// section returns a reader of the member's data. Errors of the underlying reader come as readError.
func (a *arReader) section(m arMember) io.Reader {
	return errorMarkingReader{r: io.NewSectionReader(a.r, m.offset, m.size)}
}

// readDebianBinary reads the format version from the debian-binary member and checks that it's 2.x.
func (a *arReader) readDebianBinary(m arMember) error {
	if m.name != "debian-binary" {
		return fmt.Errorf("%w: the first ar member is %q, not debian-binary", ErrInvalid, m.name)
	}
	if m.size > maxDebianBinarySize {
		return fmt.Errorf("%w: debian-binary is larger than %d bytes", ErrInvalid, maxDebianBinarySize)
	}
	content := make([]byte, m.size)
	if err := readAt(a.r, a.size, content, m.offset); err != nil {
		return err
	}
	version, _, _ := bytes.Cut(content, []byte("\n"))
	if !bytes.HasPrefix(version, []byte("2.")) {
		return fmt.Errorf("%w: unsupported format version %q in debian-binary", ErrInvalid, version)
	}

	return nil
}

// readError marks an error of the io.ReaderAt, which isn't one of the file's content.
type readError struct {
	err error
}

func (e readError) Error() string {
	return "reading the file: " + e.err.Error()
}

func (e readError) Unwrap() error {
	return e.err
}

// errorMarkingReader marks the errors of r, other than io.EOF, as readError.
type errorMarkingReader struct {
	r io.Reader
}

func (e errorMarkingReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = readError{err: err}
	}

	return n, err
}

// readAt fills p from r at off. Bytes past size are a broken file; an error of r is a readError.
func readAt(r io.ReaderAt, size int64, p []byte, off int64) error {
	if off+int64(len(p)) > size {
		return fmt.Errorf("%w: the file ends early", ErrInvalid)
	}
	// A ReaderAt may answer a read up to its end with io.EOF, and one that ends before size with io.EOF is short.
	if n, err := r.ReadAt(p, off); n < len(p) {
		if err == nil || errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}

		return readError{err: err}
	}

	return nil
}
