package rpm

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// Version is an RPM version, [epoch:]version-release.
type Version struct {
	// Epoch is the EPOCH tag, 0 if there's none.
	Epoch uint32
	// Version is the VERSION tag, the upstream version.
	Version string
	// Release is the RELEASE tag.
	Release string
}

// ParseVersion parses a version in the form [epoch:]version-release, as Metadata.Version has it: a numeric epoch, and
// a version and a release without a slash, whitespace, control characters, hyphens or colons.
func ParseVersion(s string) (Version, error) {
	var v Version
	rest := s
	if before, after, ok := strings.Cut(s, ":"); ok {
		epoch, err := strconv.ParseUint(before, 10, 32)
		if err != nil {
			return Version{}, fmt.Errorf("%w: version %q has an epoch that isn't a number", ErrInvalid, s)
		}
		v.Epoch, rest = uint32(epoch), after
	}
	var ok bool
	v.Version, v.Release, ok = strings.Cut(rest, "-")
	if !ok {
		return Version{}, fmt.Errorf("%w: version %q has no release", ErrInvalid, s)
	}
	if err := v.validate(); err != nil {
		return Version{}, err
	}

	return v, nil
}

// String returns the version in its canonical form: [epoch:]version-release, the epoch left out if it's 0.
func (v Version) String() string {
	return formatEpoch(v.Epoch) + v.Version + "-" + v.Release
}

// Compare compares v with w as rpm compares packages' versions: by epoch, then by version, then by release, each
// with rpmvercmp. It returns -1 if v is older than w, 1 if it's newer, and 0 if they're equal.
func (v Version) Compare(w Version) int {
	return cmp.Or(
		cmp.Compare(v.Epoch, w.Epoch),
		vercmp(v.Version, w.Version),
		vercmp(v.Release, w.Release),
	)
}

// validate checks the version and the release.
func (v Version) validate() error {
	for _, part := range []struct{ name, value string }{{"VERSION", v.Version}, {"RELEASE", v.Release}} {
		if part.value == "" {
			return fmt.Errorf("%w: the %s is empty", ErrInvalid, part.name)
		}
		if strings.ContainsFunc(part.value, isForbiddenInIdentifier) {
			return fmt.Errorf("%w: %s %q may not hold a slash, whitespace or control characters", ErrInvalid,
				part.name, part.value)
		}
		// A colon would make the canonical form ambiguous; rpmbuild allows neither.
		if strings.ContainsAny(part.value, "-:") {
			return fmt.Errorf("%w: %s %q may not hold a hyphen or a colon", ErrInvalid, part.name, part.value)
		}
	}

	return nil
}

// vercmp compares two versions or releases by rpm's rpmvercmp: alternating segments of digits, compared as numbers,
// and of letters, compared as strings, with a number newer than letters. Other characters separate segments, except
// "~", which sorts before everything, even the end, and "^", which sorts after the end but before everything else.
func vercmp(a, b string) int {
	if a == b {
		return 0
	}
	for a != "" || b != "" {
		a = strings.TrimLeftFunc(a, isSeparator)
		b = strings.TrimLeftFunc(b, isSeparator)
		if c, ok := compareMarks(a, b); ok {
			if c != 0 {
				return c
			}
			a, b = a[1:], b[1:]
			continue
		}
		if a == "" || b == "" {
			break
		}
		var c int
		if a, b, c = compareSegments(a, b); c != 0 {
			return c
		}
	}

	// The segments compared are equal; the one with anything left is newer.
	return cmp.Compare(len(a), len(b))
}

// compareMarks compares a and b if either starts with "~" or "^", and reports whether one does. A "~" sorts before
// everything, even the end; a "^" before everything but the end.
func compareMarks(a, b string) (c int, ok bool) {
	tildeA, tildeB := strings.HasPrefix(a, "~"), strings.HasPrefix(b, "~")
	caretA, caretB := strings.HasPrefix(a, "^"), strings.HasPrefix(b, "^")
	switch {
	case tildeA || tildeB:
		return compareMark(tildeA, tildeB), true
	case !caretA && !caretB:
		return 0, false
	case a == "":
		return -1, true
	case b == "":
		return 1, true
	default:
		return compareMark(caretA, caretB), true
	}
}

// compareMark compares two strings of which at least one starts with a mark that sorts first: inA and inB say which.
func compareMark(inA, inB bool) int {
	switch {
	case inA && inB:
		return 0
	case inA:
		return -1
	default:
		return 1
	}
}

// compareSegments compares the segments that a and b start with, the type of a's deciding, and returns what follows
// them.
func compareSegments(a, b string) (restA, restB string, c int) {
	isSegment, isNumber := isLetter, isDigit(rune(a[0]))
	if isNumber {
		isSegment = isDigit
	}
	segmentA, segmentB := prefix(a, isSegment), prefix(b, isSegment)
	restA, restB = a[len(segmentA):], b[len(segmentB):]
	switch {
	// A number is newer than letters.
	case segmentB == "" && isNumber:
		return restA, restB, 1
	case segmentB == "":
		return restA, restB, -1
	case isNumber:
		segmentA, segmentB = strings.TrimLeft(segmentA, "0"), strings.TrimLeft(segmentB, "0")
		return restA, restB, cmp.Or(cmp.Compare(len(segmentA), len(segmentB)), strings.Compare(segmentA, segmentB))
	default:
		return restA, restB, strings.Compare(segmentA, segmentB)
	}
}

// prefix returns the longest prefix of s whose characters all satisfy f.
func prefix(s string, f func(rune) bool) string {
	end := strings.IndexFunc(s, func(r rune) bool { return !f(r) })
	if end < 0 {
		return s
	}

	return s[:end]
}

// isSeparator reports whether r separates segments.
func isSeparator(r rune) bool {
	return !isDigit(r) && !isLetter(r) && r != '~' && r != '^'
}

func isDigit(r rune) bool {
	return '0' <= r && r <= '9'
}

func isLetter(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}
