package packagefile

import (
	"fmt"

	"pkgsilo/core/packagefile/deb"
	"pkgsilo/core/packagefile/rpm"
)

// Version is a version of a package of either format, parsed for comparing it with versions of the same format.
type Version struct {
	format string
	deb    deb.Version
	rpm    rpm.Version
}

// ParseVersion parses the version s of a package of the format, in the form that Metadata.Version holds it. An error
// about s wraps ErrInvalid and the format's ErrInvalid; ErrUnknownFormat is returned for a format that Parser
// doesn't parse.
func ParseVersion(format, s string) (Version, error) {
	switch format {
	case FormatDeb:
		v, err := deb.ParseVersion(s)
		if err != nil {
			return Version{}, wrapInvalid(err, deb.ErrInvalid)
		}
		return Version{format: format, deb: v}, nil
	case FormatRPM:
		v, err := rpm.ParseVersion(s)
		if err != nil {
			return Version{}, wrapInvalid(err, rpm.ErrInvalid)
		}
		return Version{format: format, rpm: v}, nil
	default:
		return Version{}, fmt.Errorf("%w: %q", ErrUnknownFormat, format)
	}
}

// Compare compares v with w as their format's own tool does: dpkg's algorithm for deb and rpmvercmp with epoch and
// release for rpm. It returns -1 if v is older than w, 1 if it's newer, and 0 if they're equal. Versions of
// different formats can't be compared and panic.
func (v Version) Compare(w Version) int {
	if v.format != w.format {
		panic(fmt.Sprintf("packagefile: compare a %s version with a %s version", v.format, w.format))
	}
	if v.format == FormatDeb {
		return v.deb.Compare(w.deb)
	}

	return v.rpm.Compare(w.rpm)
}
