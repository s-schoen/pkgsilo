package deb

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// Version is a Debian version, [epoch:]upstream[-revision].
type Version struct {
	// Epoch is the number before the first colon, 0 if there's none.
	Epoch int
	// Upstream is the part between the epoch and the last hyphen.
	Upstream string
	// Revision is the part after the last hyphen, empty if there's none.
	Revision string
}

// ParseVersion parses a version, which may hold only the characters A-Za-z0-9.+~:- and must be well-formed as dpkg
// demands: a numeric epoch, a non-empty upstream version, and a non-empty revision if there's a hyphen.
func ParseVersion(s string) (Version, error) {
	if s == "" {
		return Version{}, fmt.Errorf("%w: the version is empty", ErrInvalid)
	}
	if strings.ContainsFunc(s, isNotVersionChar) {
		return Version{}, fmt.Errorf("%w: Version %q may only hold the characters A-Za-z0-9.+~:-", ErrInvalid, s)
	}

	epoch, rest, err := parseEpoch(s)
	if err != nil {
		return Version{}, err
	}
	upstream, revision, ok := strings.CutLast(rest, "-")
	if !ok {
		upstream = rest
	}
	if upstream == "" {
		return Version{}, fmt.Errorf("%w: Version %q has an empty upstream version", ErrInvalid, s)
	}
	if ok && revision == "" {
		return Version{}, fmt.Errorf("%w: Version %q has an empty revision", ErrInvalid, s)
	}
	if strings.Contains(revision, ":") {
		return Version{}, fmt.Errorf("%w: Version %q has a colon in its revision", ErrInvalid, s)
	}

	return Version{Epoch: epoch, Upstream: upstream, Revision: revision}, nil
}

// parseEpoch splits the epoch off the version s, if it has one, and returns it with the rest.
func parseEpoch(s string) (epoch int, rest string, err error) {
	before, after, ok := strings.Cut(s, ":")
	if !ok {
		return 0, s, nil
	}
	// Like dpkg, which reads it with strtol, it accepts a sign.
	n, err := strconv.ParseInt(before, 10, 32)
	if err != nil || n < 0 {
		return 0, "", fmt.Errorf("%w: Version %q has an epoch that isn't a number", ErrInvalid, s)
	}

	return int(n), after, nil
}

// String returns the version in its canonical form: the epoch without leading zeros, and left out if it's 0, unless
// the upstream version holds a colon, whose first would then read as the epoch's end, as dpkg describes a version
// that must not be ambiguous.
func (v Version) String() string {
	if v.Epoch == 0 && !strings.Contains(v.Upstream, ":") {
		return v.withoutEpoch()
	}

	return strconv.Itoa(v.Epoch) + ":" + v.withoutEpoch()
}

// Compare compares v with w as dpkg does: by epoch, then by upstream version, then by revision. It returns -1 if v is
// older than w, 1 if it's newer, and 0 if they're equal, as for "1.0" and "0:1.0-0".
func (v Version) Compare(w Version) int {
	return cmp.Or(
		cmp.Compare(v.Epoch, w.Epoch),
		compareParts(v.Upstream, w.Upstream),
		compareParts(v.Revision, w.Revision),
	)
}

// withoutEpoch returns the version without its epoch, as the file name has it.
func (v Version) withoutEpoch() string {
	if v.Revision == "" {
		return v.Upstream
	}

	return v.Upstream + "-" + v.Revision
}

// compareParts compares two upstream versions or revisions by dpkg's verrevcmp: alternating runs of non-digits,
// compared character by character with "~" before everything, even the end, and letters before other characters,
// and runs of digits, compared as numbers.
func compareParts(a, b string) int {
	for a != "" || b != "" {
		for (a != "" && !isDigit(rune(a[0]))) || (b != "" && !isDigit(rune(b[0]))) {
			if c := cmp.Compare(order(a), order(b)); c != 0 {
				return c
			}
			a, b = a[1:], b[1:]
		}
		a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
		digitsA, digitsB := digitRun(a), digitRun(b)
		if c := cmp.Or(cmp.Compare(len(digitsA), len(digitsB)), strings.Compare(digitsA, digitsB)); c != 0 {
			return c
		}
		a, b = a[len(digitsA):], b[len(digitsB):]
	}

	return 0
}

// order returns the weight of the first character of s in compareParts, s's end weighing 0 like a digit.
func order(s string) int {
	switch {
	case s == "" || isDigit(rune(s[0])):
		return 0
	case isLetter(rune(s[0])):
		return int(s[0])
	case s[0] == '~':
		return -1
	default:
		return int(s[0]) + 256
	}
}

// digitRun returns the digits that s starts with.
func digitRun(s string) string {
	end := strings.IndexFunc(s, func(r rune) bool { return !isDigit(r) })
	if end < 0 {
		return s
	}

	return s[:end]
}

// isNotVersionChar reports whether r can't be part of a version.
func isNotVersionChar(r rune) bool {
	return !isLetter(r) && !isDigit(r) && !strings.ContainsRune(".+~:-", r)
}

func isDigit(r rune) bool {
	return '0' <= r && r <= '9'
}

func isLetter(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}
