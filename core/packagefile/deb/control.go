package deb

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// maxWindowSize caps the dictionary that an xz block, and the window that a zstd frame, may declare. It allows xz's
// and zstd's highest common presets; the decoders allocate only as much as they decompress, which MaxControlSize caps.
const maxWindowSize = 64 << 20

// errControlTooLarge is the error for a control archive past MaxControlSize.
var errControlTooLarge = fmt.Errorf(
	"%w: %w: the control archive decompresses to more than %d bytes", ErrInvalid, ErrLimitExceeded, MaxControlSize,
)

// decompressors open the control archive by the name of its ar member.
var decompressors = map[string]func(io.Reader) (io.ReadCloser, error){
	"control.tar": func(r io.Reader) (io.ReadCloser, error) {
		return io.NopCloser(r), nil
	},
	"control.tar.gz": func(r io.Reader) (io.ReadCloser, error) {
		decompressed, err := gzip.NewReader(r)
		if err != nil {
			return nil, fmt.Errorf("reading the gzip header: %w", err)
		}

		return decompressed, nil
	},
	"control.tar.xz": func(r io.Reader) (io.ReadCloser, error) {
		decompressed, err := xz.ReaderConfig{DictCap: maxWindowSize}.NewReader(r)
		if err != nil {
			return nil, fmt.Errorf("reading the xz header: %w", err)
		}

		return io.NopCloser(decompressed), nil
	},
	"control.tar.zst": func(r io.Reader) (io.ReadCloser, error) {
		decompressed, err := zstd.NewReader(
			r,
			zstd.WithDecoderConcurrency(1),
			zstd.WithDecoderLowmem(true),
			zstd.WithDecoderMaxWindow(maxWindowSize),
		)
		if err != nil {
			return nil, fmt.Errorf("reading the zstd header: %w", err)
		}

		return decompressed.IOReadCloser(), nil
	},
}

// readControlFile returns the content of the control file in the control archive of the .deb, after checking that the
// data archive follows it.
func readControlFile(r io.ReaderAt, size int64) ([]byte, error) {
	archive, err := newArReader(r, size)
	if err != nil {
		return nil, err
	}
	first, err := archive.Next()
	if errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: the ar archive is empty", ErrInvalid)
	}
	if err != nil {
		return nil, err
	}
	if err := archive.readDebianBinary(first); err != nil {
		return nil, err
	}

	member, err := archive.nextArchive("control")
	if err != nil {
		return nil, err
	}
	decompress, ok := decompressors[member.name]
	if !ok {
		return nil, fmt.Errorf("%w: found %q where the control archive should be", ErrInvalid, member.name)
	}
	control, err := readControlArchive(member.name, decompress, archive.section(member))
	if err != nil {
		return nil, err
	}

	// The data archive isn't read, but a file that doesn't hold all of it, like a truncated upload, fails.
	member, err = archive.nextArchive("data")
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(member.name, "data.tar") {
		return nil, fmt.Errorf("%w: found %q where the data archive should be", ErrInvalid, member.name)
	}

	return control, nil
}

// readControlArchive reads the control archive named name through the caps and returns its control file.
func readControlArchive(
	name string, decompress func(io.Reader) (io.ReadCloser, error), compressed io.Reader,
) ([]byte, error) {
	decompressed, err := decompress(compressed)
	if err != nil {
		return nil, archiveError(name, err)
	}
	defer decompressed.Close() //nolint:errcheck // Closing a decompressor that's only read from can't lose data.

	entries := tar.NewReader(&cappedReader{r: decompressed, remaining: MaxControlSize})
	var control []byte
	for count := 1; ; count++ {
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, archiveError(name, err)
		}
		if count > MaxControlEntries {
			return nil, fmt.Errorf(
				"%w: %w: the control archive has more than %d entries", ErrInvalid, ErrLimitExceeded, MaxControlEntries,
			)
		}
		if path.Clean(header.Name) != "control" {
			continue
		}
		if control, err = readControlEntry(header, entries, control != nil); err != nil {
			return nil, archiveError(name, err)
		}
	}
	if control == nil {
		return nil, fmt.Errorf("%w: the control archive has no control file", ErrInvalid)
	}

	return control, nil
}

// readControlEntry reads the entry of the control file, whose header entries just returned. seen tells whether the
// archive had a control file before.
func readControlEntry(header *tar.Header, entries *tar.Reader, seen bool) ([]byte, error) {
	if seen {
		return nil, fmt.Errorf("%w: the control archive has more than one control file", ErrInvalid)
	}
	if header.Typeflag != tar.TypeReg {
		return nil, fmt.Errorf("%w: the control file isn't a regular file", ErrInvalid)
	}
	control, err := io.ReadAll(entries)
	if err != nil {
		return nil, fmt.Errorf("reading the control file: %w", err)
	}

	return control, nil
}

// archiveError translates an error of reading the control archive named name: the errors of the reader and of the
// caps and checks stay as they are, and any other is the archive's.
func archiveError(name string, err error) error {
	if _, ok := errors.AsType[readError](err); ok {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	if errors.Is(err, ErrInvalid) {
		return err
	}

	return fmt.Errorf("%w: %s: %v", ErrInvalid, name, err) //nolint:errorlint // The library's errors stay inside.
}

// cappedReader reads from r and fails once more than remaining bytes come.
type cappedReader struct {
	r         io.Reader
	remaining int64
}

func (c *cappedReader) Read(p []byte) (int, error) {
	// One byte more than remains shows whether the stream goes on.
	p = p[:min(int64(len(p)), c.remaining+1)]
	n, err := c.r.Read(p)
	c.remaining -= int64(n)
	if c.remaining < 0 {
		return n, errControlTooLarge
	}

	return n, err //nolint:wrapcheck // A reader passes on the errors of the one it wraps, io.EOF among them.
}

// parseControl parses the control file, a single paragraph of fields.
func parseControl(data []byte) ([]Field, error) {
	text := string(data)
	if err := checkText(text); err != nil {
		return nil, err
	}

	var fields []Field
	ended := false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \t")
		switch {
		case line == "":
			ended = len(fields) > 0
		case ended:
			return nil, fmt.Errorf("%w: the control file has more than one paragraph", ErrInvalid)
		default:
			var err error
			if fields, err = appendLine(fields, line); err != nil {
				return nil, err
			}
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("%w: the control file is empty", ErrInvalid)
	}

	return fields, checkDuplicates(fields)
}

// appendLine adds a non-empty line to the fields: a field's first line as a new field, a continuation line, which
// starts with whitespace, to the field before.
func appendLine(fields []Field, line string) ([]Field, error) {
	if line[0] != ' ' && line[0] != '\t' {
		field, err := parseFieldLine(line)
		if err != nil {
			return nil, err
		}

		return append(fields, field), nil
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("%w: the control file starts with a continuation line", ErrInvalid)
	}
	fields[len(fields)-1].Value += "\n" + line

	return fields, nil
}

// checkText fails for text that isn't valid UTF-8, as Debian's policy demands, or that holds control characters other
// than line breaks and tabs, which no field may hold and PostgreSQL's text can't store.
func checkText(text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("%w: the control file isn't valid UTF-8", ErrInvalid)
	}
	if strings.ContainsFunc(text, isControlExceptLineBreakAndTab) {
		return fmt.Errorf("%w: the control file holds control characters", ErrInvalid)
	}

	return nil
}

// parseFieldLine parses the first line of a field, "Name: value".
func parseFieldLine(line string) (Field, error) {
	name, value, ok := strings.Cut(line, ":")
	if !ok {
		return Field{}, fmt.Errorf("%w: the control file line %q isn't a field", ErrInvalid, line)
	}
	if name == "" || name[0] == '-' || name[0] == '#' || strings.ContainsFunc(name, isNotFieldNameChar) {
		return Field{}, fmt.Errorf("%w: the control file has a bad field name %q", ErrInvalid, name)
	}

	return Field{Name: name, Value: strings.TrimSpace(value)}, nil
}

// checkDuplicates fails if a field name, compared case-insensitively, comes twice.
func checkDuplicates(fields []Field) error {
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		key := strings.ToLower(f.Name)
		if seen[key] {
			return fmt.Errorf("%w: the control file has the field %s twice", ErrInvalid, f.Name)
		}
		seen[key] = true
	}

	return nil
}

// isNotFieldNameChar reports whether r can't be part of a field name, which consists of visible ASCII characters.
func isNotFieldNameChar(r rune) bool {
	return r <= ' ' || r > '~'
}

// isControlExceptLineBreakAndTab reports whether r is a control character other than '\n' and '\t'.
func isControlExceptLineBreakAndTab(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t'
}
