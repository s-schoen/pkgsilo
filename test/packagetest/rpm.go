package packagetest

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// Rpm describes a binary RPM package for Build.
type Rpm struct {
	// Name, Version, Release and Architecture are the tags NAME, VERSION, RELEASE and ARCH.
	Name, Version, Release, Architecture string
	// Epoch is the EPOCH tag; nil leaves it out.
	Epoch *uint32
	// Summary, Description, Packager and URL are the tags of the same names, left out if empty.
	Summary, Description, Packager, URL string
	// Requires and Recommends are the dependencies of these kinds, left out if empty.
	Requires, Recommends []RpmDependency
	// Source builds a source package: the lead says so, and the header has no SOURCERPM.
	Source bool
}

// RpmDependency is a dependency of an Rpm.
type RpmDependency struct {
	// Name is what the package depends on, and Version the version compared with, if any.
	Name, Version string
	// Flags are rpm's RPMSENSE_* bits, such as the comparison of the version.
	Flags uint32
}

// NewRpm returns an Rpm with the given name, version, release and architecture, without an epoch and further tags.
func NewRpm(name, version, release, architecture string) Rpm {
	return Rpm{Name: name, Version: version, Release: release, Architecture: architecture}
}

// The tags that Build writes, from rpm's rpmtag.h.
const (
	rpmTagHeaderSignatures  = 62
	rpmTagHeaderImmutable   = 63
	rpmTagI18NTable         = 100
	rpmTagName              = 1000
	rpmTagVersion           = 1001
	rpmTagRelease           = 1002
	rpmTagEpoch             = 1003
	rpmTagSummary           = 1004
	rpmTagDescription       = 1005
	rpmTagBuildTime         = 1006
	rpmTagPackager          = 1015
	rpmTagURL               = 1020
	rpmTagOS                = 1021
	rpmTagArch              = 1022
	rpmTagSourceRPM         = 1044
	rpmTagRequireFlags      = 1048
	rpmTagRequireName       = 1049
	rpmTagRequireVersion    = 1050
	rpmTagSourcePackage     = 1106
	rpmTagPayloadFormat     = 1124
	rpmTagPayloadCompressor = 1125
	rpmTagPayloadFlags      = 1126
	rpmTagRecommendName     = 5046
	rpmTagRecommendVersion  = 5047
	rpmTagRecommendFlags    = 5048
	rpmSigTagSize           = 1000
	rpmSigTagSHA256         = 273
)

// The types of tags' values that Build writes.
const (
	rpmTypeInt32       = 4
	rpmTypeString      = 6
	rpmTypeBin         = 7
	rpmTypeStringArray = 8
	rpmTypeI18NString  = 9
)

// rpmEntry is a tag with its value, as Build writes it into a header.
type rpmEntry struct {
	tag, typ uint32
	count    uint32
	data     []byte
}

func rpmString(tag, typ uint32, value string) rpmEntry {
	return rpmEntry{tag: tag, typ: typ, count: 1, data: append([]byte(value), 0)}
}

func rpmInt32(tag, value uint32) rpmEntry {
	return rpmEntry{tag: tag, typ: rpmTypeInt32, count: 1, data: binary.BigEndian.AppendUint32(nil, value)}
}

// rpmDependencies returns the three tags that hold the dependencies of a kind, none if there are none.
func rpmDependencies(nameTag, flagsTag, versionTag uint32, dependencies []RpmDependency) []rpmEntry {
	if len(dependencies) == 0 {
		return nil
	}
	count := uint32(len(dependencies)) //nolint:gosec // Small.
	names := rpmEntry{tag: nameTag, typ: rpmTypeStringArray, count: count}
	flags := rpmEntry{tag: flagsTag, typ: rpmTypeInt32, count: count}
	versions := rpmEntry{tag: versionTag, typ: rpmTypeStringArray, count: count}
	for _, d := range dependencies {
		names.data = append(append(names.data, d.Name...), 0)
		flags.data = binary.BigEndian.AppendUint32(flags.data, d.Flags)
		versions.data = append(append(versions.data, d.Version...), 0)
	}

	return []rpmEntry{names, flags, versions}
}

// Build returns the .rpm: the lead, a signature header with the size and the SHA-256 of the header, the header, and a
// gzip-compressed cpio payload without files. Both headers have an immutable region, as rpmbuild writes them. The tags
// aren't validated, so that tests can build invalid packages too.
func (r Rpm) Build(tb testing.TB) []byte {
	tb.Helper()

	epoch := ""
	entries := []rpmEntry{
		rpmString(rpmTagName, rpmTypeString, r.Name),
		rpmString(rpmTagVersion, rpmTypeString, r.Version),
		rpmString(rpmTagRelease, rpmTypeString, r.Release),
		rpmInt32(rpmTagBuildTime, uint32(mtime.Unix())), //nolint:gosec // A fixed time in 2026.
		rpmString(rpmTagOS, rpmTypeString, "linux"),
		rpmString(rpmTagArch, rpmTypeString, r.Architecture),
		rpmString(rpmTagPayloadFormat, rpmTypeString, "cpio"),
		rpmString(rpmTagPayloadCompressor, rpmTypeString, "gzip"),
		rpmString(rpmTagPayloadFlags, rpmTypeString, "9"),
	}
	if r.Epoch != nil {
		entries = append(entries, rpmInt32(rpmTagEpoch, *r.Epoch))
		epoch = fmt.Sprintf("%d:", *r.Epoch)
	}
	if r.Summary != "" || r.Description != "" {
		entries = append(entries, rpmEntry{tag: rpmTagI18NTable, typ: rpmTypeStringArray, count: 1, data: []byte("C\x00")})
	}
	for _, text := range []struct {
		tag   uint32
		typ   uint32
		value string
	}{
		{rpmTagSummary, rpmTypeI18NString, r.Summary},
		{rpmTagDescription, rpmTypeI18NString, r.Description},
		{rpmTagPackager, rpmTypeString, r.Packager},
		{rpmTagURL, rpmTypeString, r.URL},
	} {
		if text.value != "" {
			entries = append(entries, rpmString(text.tag, text.typ, text.value))
		}
	}
	entries = append(entries,
		rpmDependencies(rpmTagRequireName, rpmTagRequireFlags, rpmTagRequireVersion, r.Requires)...)
	entries = append(entries,
		rpmDependencies(rpmTagRecommendName, rpmTagRecommendFlags, rpmTagRecommendVersion, r.Recommends)...)
	if r.Source {
		entries = append(entries, rpmInt32(rpmTagSourcePackage, 1))
	} else {
		sourceRPM := fmt.Sprintf("%s-%s-%s.src.rpm", r.Name, r.Version, r.Release)
		entries = append(entries, rpmString(rpmTagSourceRPM, rpmTypeString, sourceRPM))
	}
	header := rpmHeader(rpmTagHeaderImmutable, entries)
	payload := rpmPayload(tb)

	digest := sha256.Sum256(header)
	signature := rpmHeader(rpmTagHeaderSignatures, []rpmEntry{
		rpmString(rpmSigTagSHA256, rpmTypeString, hex.EncodeToString(digest[:])),
		rpmInt32(rpmSigTagSize, uint32(len(header)+len(payload))), //nolint:gosec // Small.
	})

	var rpm bytes.Buffer
	rpm.Write(rpmLead(r.Name+"-"+epoch+r.Version+"-"+r.Release, r.Source))
	rpm.Write(signature)
	rpm.Write(make([]byte, (8-len(signature)%8)%8))
	rpm.Write(header)
	rpm.Write(payload)

	return rpm.Bytes()
}

// rpmLead returns the lead, which rpm only checks: its magic, format 3.0, the package type and name, and the signature
// type 5.
func rpmLead(name string, source bool) []byte {
	lead := make([]byte, 96)
	copy(lead, []byte{0xed, 0xab, 0xee, 0xdb, 3, 0})
	if source {
		lead[7] = 1
	}
	binary.BigEndian.PutUint16(lead[8:10], 1)
	copy(lead[10:75], name)
	binary.BigEndian.PutUint16(lead[76:78], 1)
	binary.BigEndian.PutUint16(lead[78:80], 5)

	return lead
}

// rpmHeader returns a header of the entries, sorted by tag, behind an immutable region with the given tag: an entry
// first whose value, at the end of the data, is a copy of its own entry with the negative size of the index as its
// offset.
func rpmHeader(region uint32, entries []rpmEntry) []byte {
	entries = slices.SortedFunc(slices.Values(entries), func(a, b rpmEntry) int { return cmp.Compare(a.tag, b.tag) })

	var data []byte
	offsets := make([]uint32, len(entries))
	for i, e := range entries {
		if e.typ == rpmTypeInt32 {
			data = append(data, make([]byte, (4-len(data)%4)%4)...)
		}
		offsets[i] = uint32(len(data)) //nolint:gosec // Small.
		data = append(data, e.data...)
	}
	count := uint32(len(entries) + 1) //nolint:gosec // Small.
	trailer := rpmIndexEntry(rpmEntry{tag: region, typ: rpmTypeBin, count: 16}, -(16 * count))
	regionOffset := uint32(len(data)) //nolint:gosec // Small.
	data = append(data, trailer...)

	header := []byte{0x8e, 0xad, 0xe8, 0x01, 0, 0, 0, 0}
	header = binary.BigEndian.AppendUint32(header, count)
	header = binary.BigEndian.AppendUint32(header, uint32(len(data))) //nolint:gosec // Small.
	header = append(header, rpmIndexEntry(rpmEntry{tag: region, typ: rpmTypeBin, count: 16}, regionOffset)...)
	for i, e := range entries {
		header = append(header, rpmIndexEntry(e, offsets[i])...)
	}

	return append(header, data...)
}

// rpmIndexEntry returns the index entry of e with its value at offset.
func rpmIndexEntry(e rpmEntry, offset uint32) []byte {
	entry := binary.BigEndian.AppendUint32(nil, e.tag)
	entry = binary.BigEndian.AppendUint32(entry, e.typ)
	entry = binary.BigEndian.AppendUint32(entry, offset)

	return binary.BigEndian.AppendUint32(entry, e.count)
}

// rpmPayload returns a gzip-compressed cpio archive in the newc format that holds only its trailer.
func rpmPayload(tb testing.TB) []byte {
	tb.Helper()

	const name = "TRAILER!!!\x00"
	var cpio bytes.Buffer
	cpio.WriteString("070701")
	for _, field := range []int{0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, len(name), 0} {
		fmt.Fprintf(&cpio, "%08x", field)
	}
	cpio.WriteString(name)
	cpio.Write(make([]byte, (4-cpio.Len()%4)%4))

	var payload bytes.Buffer
	gz := gzip.NewWriter(&payload)
	_, err := gz.Write(cpio.Bytes())
	require.NoError(tb, err)
	require.NoError(tb, gz.Close())

	return payload.Bytes()
}
