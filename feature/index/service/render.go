package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"uuid"

	"pkgsilo/core/packagefile"
	"pkgsilo/core/repoindex/deb"
	"pkgsilo/core/repoindex/rpm"
	repositoryservice "pkgsilo/feature/repository/service"
)

// The content types of the index files, as clients get them.
const (
	contentTypeText      = "text/plain; charset=utf-8"
	contentTypeGzip      = "application/gzip"
	contentTypeXZ        = "application/x-xz"
	contentTypeXML       = "application/xml"
	contentTypeSignature = "application/pgp-signature"
	contentTypeKeys      = "application/pgp-keys"
)

// The paths of the files that the signatures add, relative to the distribution's directory.
const (
	pathInRelease  = "InRelease"
	pathReleaseGPG = "Release.gpg"
	// rpmDir is the directory of the rpm-md files, under which the renderer's paths lie.
	rpmDir           = "repodata/"
	pathRepoMDSig    = rpmDir + "repomd.xml.asc"
	pathRepoMDPubKey = rpmDir + "repomd.xml.key"
)

// GeneratorVersion returns the version of the renderer of the format, which a distribution's index is built again
// with when its current version was built by an older one, and 0 for an unknown format.
func GeneratorVersion(format string) int {
	switch format {
	case repositoryservice.FormatDeb:
		return deb.GeneratorVersion
	case repositoryservice.FormatRPM:
		return rpm.GeneratorVersion
	default:
		return 0
	}
}

// parsedPackage is a published package of a distribution with its file's metadata.
type parsedPackage struct {
	ID        uuid.UUID
	Filename  string
	Size      int64
	SHA256    string
	CreatedAt time.Time
	Metadata  packagefile.Metadata
}

// poolPath returns the path of the package's file relative to the repository's root.
func (p parsedPackage) poolPath() string {
	return "pool/" + p.ID.String() + "/" + p.Filename
}

// indexFile is a file of a version, with its path relative to the distribution's directory.
type indexFile struct {
	Path        string
	Content     []byte
	SHA256      string
	ContentType string
}

// rendered is what a build renders: the files to sign and serve, and the Date or timestamp that the next build
// mustn't go back from.
type rendered struct {
	files       []indexFile
	releaseDate time.Time
	// signed is the content that the signature covers: Release or repomd.xml.
	signed []byte
}

// renderInput is what a build renders from.
type renderInput struct {
	repository   string
	format       string
	distribution string
	number       int64
	previousDate time.Time
	now          time.Time
	packages     []parsedPackage
}

// render renders the index of the format.
func render(in renderInput) (rendered, error) {
	switch in.format {
	case repositoryservice.FormatDeb:
		return renderDeb(in)
	case repositoryservice.FormatRPM:
		return renderRPM(in)
	default:
		return rendered{}, fmt.Errorf("render index: unknown format %q", in.format)
	}
}

func renderDeb(in renderInput) (rendered, error) {
	packages := make([]deb.Package, len(in.packages))
	for i, p := range in.packages {
		if p.Metadata.Deb == nil {
			return rendered{}, fmt.Errorf("render index: package %s isn't a deb", p.ID)
		}
		packages[i] = deb.Package{Metadata: *p.Metadata.Deb, Filename: p.poolPath(), Size: p.Size, SHA256: p.SHA256}
	}

	index, err := deb.Render(deb.Distribution{
		Repository: in.repository, Name: in.distribution, PreviousDate: in.previousDate, Now: in.now,
		Packages: packages,
	})
	if err != nil {
		return rendered{}, fmt.Errorf("render apt index: %w", err)
	}

	files := []indexFile{{
		Path: index.Release.Path, Content: index.Release.Content, SHA256: index.Release.SHA256,
		ContentType: contentTypeText,
	}}
	for _, f := range index.Packages {
		contentType := contentTypeXZ
		if strings.HasSuffix(f.Path, ".gz") {
			contentType = contentTypeGzip
		}
		files = append(files, indexFile{Path: f.Path, Content: f.Content, SHA256: f.SHA256, ContentType: contentType})
	}

	return rendered{files: files, releaseDate: index.Date, signed: index.Release.Content}, nil
}

func renderRPM(in renderInput) (rendered, error) {
	packages := make([]rpm.Package, len(in.packages))
	for i, p := range in.packages {
		if p.Metadata.RPM == nil {
			return rendered{}, fmt.Errorf("render index: package %s isn't an rpm", p.ID)
		}
		packages[i] = rpm.Package{
			Metadata: *p.Metadata.RPM, Location: "../../" + p.poolPath(), Size: p.Size, SHA256: p.SHA256,
			Time: p.CreatedAt,
		}
	}

	index, err := rpm.Render(rpm.Distribution{
		Revision: in.number, PreviousTimestamp: in.previousDate, Now: in.now, Packages: packages,
	})
	if err != nil {
		return rendered{}, fmt.Errorf("render rpm-md index: %w", err)
	}

	files := []indexFile{{
		Path: rpmDir + index.RepoMD.Path, Content: index.RepoMD.Content, SHA256: index.RepoMD.SHA256,
		ContentType: contentTypeXML,
	}}
	for _, f := range index.Metadata {
		files = append(files, indexFile{
			Path: rpmDir + f.Path, Content: f.Content, SHA256: f.SHA256, ContentType: contentTypeGzip,
		})
	}

	return rendered{files: files, releaseDate: index.Timestamp, signed: index.RepoMD.Content}, nil
}

// signatureFiles returns the files that sign an index of the format: InRelease and Release.gpg for apt, and
// repomd.xml.asc with the public key in repomd.xml.key for rpm-md.
func signatureFiles(format string, clearsigned, detached, publicKey []byte) []indexFile {
	if format == repositoryservice.FormatDeb {
		return []indexFile{
			newIndexFile(pathInRelease, clearsigned, contentTypeText),
			newIndexFile(pathReleaseGPG, detached, contentTypeSignature),
		}
	}

	return []indexFile{
		newIndexFile(pathRepoMDSig, detached, contentTypeSignature),
		newIndexFile(pathRepoMDPubKey, publicKey, contentTypeKeys),
	}
}

// newIndexFile returns the file at path with the content and its SHA-256.
func newIndexFile(path string, content []byte, contentType string) indexFile {
	sum := sha256.Sum256(content)

	return indexFile{Path: path, Content: content, SHA256: hex.EncodeToString(sum[:]), ContentType: contentType}
}
