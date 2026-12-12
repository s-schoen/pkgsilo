package api

import (
	"time"
	"uuid"

	"pkgsilo/core/envelope"
	"pkgsilo/feature/index/service"
)

// IndexResponse is the representation of the current version of a distribution's index in responses. Reading the
// distributions of a repository covers their indexes, so no member of it is hidden; they are envelope.Fields only
// because every member of a representation is.
type IndexResponse struct {
	Version      envelope.Field[int64]               `json:"version,omitzero"      jsonschema:"The number of the version, which counts up from 1 with every build of the distribution's index: every change to what the distribution holds or to the repository's signing key builds one."`
	BuiltAt      envelope.Field[time.Time]           `json:"builtAt,omitzero"      jsonschema:"When the version was built."`
	SigningKeyID envelope.Field[*uuid.UUID]          `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key that signed the version, null for an unsigned one."`
	Fingerprint  envelope.Field[*string]             `json:"fingerprint,omitzero"  jsonschema:"The fingerprint of the signing key that signed the version, 40 uppercase hex digits, null for an unsigned one."`
	Files        envelope.Field[[]IndexFileResponse] `json:"files,omitzero"        jsonschema:"The files of the version that clients read, ordered by path."`
}

// IndexFileResponse is the representation of a file of an index version in responses.
type IndexFileResponse struct {
	Path   string `json:"path"   jsonschema:"The path of the file relative to the distribution's directory, such as InRelease or repodata/repomd.xml."`
	Size   int64  `json:"size"   jsonschema:"The size of the file in bytes."`
	SHA256 string `json:"sha256" jsonschema:"The SHA-256 of the file's content, in lowercase hex."`
}

func toIndexResponse(index service.Index) IndexResponse {
	files := make([]IndexFileResponse, len(index.Files))
	for i, f := range index.Files {
		files[i] = IndexFileResponse{Path: f.Path, Size: f.Size, SHA256: f.SHA256}
	}

	return IndexResponse{
		Version:      envelope.Visible(index.Version),
		BuiltAt:      envelope.Visible(index.BuiltAt),
		SigningKeyID: envelope.Visible(index.SigningKeyID),
		Fingerprint:  envelope.Visible(index.Fingerprint),
		Files:        envelope.Visible(files),
	}
}
