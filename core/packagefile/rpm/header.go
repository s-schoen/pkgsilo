package rpm

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	leadSize = 96
	// headerIntroSize is the size of a header's magic, reserved bytes, entry count and data size.
	headerIntroSize = 16
	// entrySize is the size of an index entry: tag, type, offset and count.
	entrySize = 16
)

var (
	leadMagic   = []byte{0xed, 0xab, 0xee, 0xdb}
	headerMagic = []byte{0x8e, 0xad, 0xe8, 0x01}
)

// The lead's package types.
const (
	leadBinary = 0
	leadSource = 1
)

// leadSignatureType is the only signature type in the lead that rpm still reads: a signature header follows.
const leadSignatureType = 5

// Type is the type of a tag's value.
type Type uint32

// The types of tags' values.
const (
	TypeNull Type = iota
	TypeChar
	TypeInt8
	TypeInt16
	TypeInt32
	TypeInt64
	TypeString
	TypeBin
	TypeStringArray
	TypeI18NString
)

var typeNames = [...]string{
	"NULL", "CHAR", "INT8", "INT16", "INT32", "INT64", "STRING", "BIN", "STRING_ARRAY",
	"I18NSTRING",
}

// String returns the name that rpm gives the type, such as STRING_ARRAY.
func (t Type) String() string {
	if int(t) < len(typeNames) {
		return typeNames[t]
	}

	return fmt.Sprintf("Type(%d)", uint32(t))
}

// size returns the size of one value of a fixed-size type, and 0 for a string type and NULL.
func (t Type) size() int64 {
	switch t {
	case TypeChar, TypeInt8, TypeBin:
		return 1
	case TypeInt16:
		return 2
	case TypeInt32:
		return 4
	case TypeInt64:
		return 8
	default:
		return 0
	}
}

func (t Type) isString() bool {
	return t == TypeString || t == TypeStringArray || t == TypeI18NString
}

// TagID identifies a tag. The same number means different things in the signature header and the header.
type TagID int32

// The header's tags that Parse reads; rpm's rpmtag.h lists all of them.
const (
	TagName          TagID = 1000
	TagVersion       TagID = 1001
	TagRelease       TagID = 1002
	TagEpoch         TagID = 1003
	TagSummary       TagID = 1004
	TagDescription   TagID = 1005
	TagPackager      TagID = 1015
	TagURL           TagID = 1020
	TagArch          TagID = 1022
	TagSourceRPM     TagID = 1044
	TagSourcePackage TagID = 1106
)

// The signature header's tags that Parse reads.
const (
	// SigTagSize is the size of the header and the payload, as an INT32.
	SigTagSize TagID = 1000
	// SigTagLongSize is the size of the header and the payload, as an INT64, for packages past 4 GiB.
	SigTagLongSize TagID = 270
)

// Tag is a tag of a header: its number, type and value.
type Tag struct {
	// ID is the tag's number.
	ID TagID
	// Type is the type of its value.
	Type Type
	// Count is the number of values: of integers or strings, or of bytes for BIN.
	Count int
	// data holds the value's bytes; for a string type, each string with its terminating NUL.
	data []byte
}

// Strings returns the strings of a STRING, STRING_ARRAY or I18NSTRING tag, and nil for any other type. An I18NSTRING
// holds one string per locale of the header's I18NTABLE, the first for the C locale.
func (t Tag) Strings() []string {
	if !t.Type.isString() {
		return nil
	}

	return bytesToStrings(t.data)
}

// Integers returns the values of a CHAR, INT8, INT16, INT32 or INT64 tag, and nil for any other type. rpm stores
// them unsigned; a signed INT32 such as a file's mtime is int32(value).
func (t Tag) Integers() []uint64 {
	size := t.Type.size()
	if t.Type == TypeBin || size == 0 {
		return nil
	}
	values := make([]uint64, t.Count)
	for i := range values {
		value := t.data[int64(i)*size:]
		switch size {
		case 1:
			values[i] = uint64(value[0])
		case 2:
			values[i] = uint64(binary.BigEndian.Uint16(value))
		case 4:
			values[i] = uint64(binary.BigEndian.Uint32(value))
		default:
			values[i] = binary.BigEndian.Uint64(value)
		}
	}

	return values
}

// Bytes returns the value of a BIN tag, and nil for any other type.
func (t Tag) Bytes() []byte {
	if t.Type != TypeBin {
		return nil
	}

	return bytes.Clone(t.data)
}

// bytesToStrings splits NUL-terminated strings; none, of a tag with a count of 0, are nil.
func bytesToStrings(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	var values []string
	for value := range bytes.SplitSeq(data[:len(data)-1], []byte{0}) {
		values = append(values, string(value))
	}

	return values
}

// findTag returns the tag with the given number.
func findTag(tags []Tag, id TagID) (Tag, bool) {
	for _, t := range tags {
		if t.ID == id {
			return t, true
		}
	}

	return Tag{}, false
}

// readLead checks the lead of the file and returns whether it says the package is a source package.
func readLead(r io.ReaderAt, size int64) (source bool, err error) {
	lead := make([]byte, leadSize)
	err = readAt(r, size, lead, 0)
	if err != nil && !errors.Is(err, ErrInvalid) {
		return false, err
	}
	if err != nil || !bytes.Equal(lead[:4], leadMagic) {
		return false, fmt.Errorf("%w: not an rpm file", ErrInvalid)
	}
	if major := lead[4]; major != 3 && major != 4 {
		return false, fmt.Errorf("%w: unsupported format version %d", ErrInvalid, major)
	}
	packageType := binary.BigEndian.Uint16(lead[6:8])
	if packageType != leadBinary && packageType != leadSource {
		return false, fmt.Errorf("%w: unknown package type %d in the lead", ErrInvalid, packageType)
	}
	if signatureType := binary.BigEndian.Uint16(lead[78:80]); signatureType != leadSignatureType {
		return false, fmt.Errorf("%w: unsupported signature type %d in the lead", ErrInvalid, signatureType)
	}

	return packageType == leadSource, nil
}

// readHeader reads the header structure at offset off, as the signature header and the header have it, and returns
// its tags in the index's order and the offset where it ends. what names the header for errors.
func readHeader(r io.ReaderAt, size, off int64, what string) (tags []Tag, end int64, err error) {
	intro := make([]byte, headerIntroSize)
	if err := readAt(r, size, intro, off); err != nil {
		return nil, 0, fmt.Errorf("reading the %s: %w", what, err)
	}
	if !bytes.Equal(intro[:4], headerMagic) {
		return nil, 0, fmt.Errorf("%w: the %s has a bad magic", ErrInvalid, what)
	}
	count := int64(binary.BigEndian.Uint32(intro[8:12]))
	dataSize := int64(binary.BigEndian.Uint32(intro[12:16]))
	if count > MaxHeaderEntries {
		return nil, 0, fmt.Errorf("%w: %w: the %s has more than %d entries", ErrInvalid, ErrLimitExceeded, what,
			MaxHeaderEntries)
	}
	if dataSize > MaxHeaderSize {
		return nil, 0, fmt.Errorf("%w: %w: the %s holds more than %d bytes", ErrInvalid, ErrLimitExceeded, what,
			MaxHeaderSize)
	}

	start := off + headerIntroSize
	// Checked before allocating, so that a small file can't make it allocate what it only declares.
	if start+count*entrySize+dataSize > size {
		return nil, 0, fmt.Errorf("%w: the file ends early", ErrInvalid)
	}
	index := make([]byte, count*entrySize+dataSize)
	if err := readAt(r, size, index, start); err != nil {
		return nil, 0, fmt.Errorf("reading the %s: %w", what, err)
	}
	store := index[count*entrySize:]
	tags = make([]Tag, count)
	seen := make(map[TagID]bool, count)
	// rpm writes every value once, so together they fit the data. Overlapping values would let a small header cost
	// many scans of its data.
	budget := dataSize
	for i := range tags {
		tag, err := parseEntry(index[int64(i)*entrySize:], store, budget)
		if err != nil {
			return nil, 0, fmt.Errorf("%w in the %s", err, what)
		}
		budget -= int64(len(tag.data))
		if seen[tag.ID] {
			return nil, 0, fmt.Errorf("%w: the %s has the tag %d twice", ErrInvalid, what, tag.ID)
		}
		seen[tag.ID] = true
		tags[i] = tag
	}

	return tags, start + int64(len(index)), nil
}

// errOverlap is the error for values that together are larger than the data.
var errOverlap = fmt.Errorf("%w: the tags' values overlap", ErrInvalid)

// parseEntry parses the index entry at the start of entry and finds its value in store; the value may be at most
// budget bytes long.
func parseEntry(entry, store []byte, budget int64) (Tag, error) {
	id := TagID(int32(binary.BigEndian.Uint32(entry[0:4]))) //nolint:gosec // rpm's tags are signed.
	typ := Type(binary.BigEndian.Uint32(entry[4:8]))
	offset := int64(int32(binary.BigEndian.Uint32(entry[8:12]))) //nolint:gosec // rpm's offsets are signed.
	count := int64(binary.BigEndian.Uint32(entry[12:16]))
	if typ > TypeI18NString {
		return Tag{}, fmt.Errorf("%w: tag %d has the unknown type %d", ErrInvalid, id, typ)
	}
	if offset < 0 || offset > int64(len(store)) {
		return Tag{}, fmt.Errorf("%w: tag %d has its value outside the data", ErrInvalid, id)
	}

	tag := Tag{ID: id, Type: typ, Count: int(count)}
	var err error
	if typ.isString() {
		tag.data, err = stringsValue(tag, store[offset:min(int64(len(store)), offset+budget)])
	} else {
		tag.data, err = fixedSizeValue(tag, store, offset, budget)
	}
	if err != nil {
		return Tag{}, err
	}

	return tag, nil
}

// stringsValue returns the value of a tag of a string type: the tag's count of NUL-terminated strings at the start of
// data.
func stringsValue(tag Tag, data []byte) ([]byte, error) {
	if tag.Type == TypeString && tag.Count != 1 {
		return nil, fmt.Errorf("%w: STRING tag %d has %d values", ErrInvalid, tag.ID, tag.Count)
	}
	length := 0
	for range tag.Count {
		end := bytes.IndexByte(data[length:], 0)
		if end < 0 {
			return nil, fmt.Errorf("%w: tag %d has a string that runs past the data, or %w", ErrInvalid, tag.ID,
				errOverlap)
		}
		length += end + 1
	}

	return data[:length], nil
}

// fixedSizeValue returns the value of a tag of a fixed-size type at offset in store.
func fixedSizeValue(tag Tag, store []byte, offset, budget int64) ([]byte, error) {
	size := tag.Type.size()
	if size > 1 && offset%size != 0 {
		return nil, fmt.Errorf("%w: %s tag %d is misaligned", ErrInvalid, tag.Type, tag.ID)
	}
	length := int64(tag.Count) * size
	if length > int64(len(store))-offset {
		return nil, fmt.Errorf("%w: tag %d has its value outside the data", ErrInvalid, tag.ID)
	}
	if length > budget {
		return nil, errOverlap
	}

	return store[offset : offset+length], nil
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
