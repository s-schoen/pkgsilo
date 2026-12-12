package tools

import (
	"time"
	"uuid"

	"pkgsilo/core/envelope"
	"pkgsilo/feature/index/service"
)

// GetInput is the input of index_get: a repository and the name of one of its distributions.
type GetInput struct {
	RepositoryID uuid.UUID `json:"repositoryId" jsonschema:"The ID of the repository."`
	Distribution string    `json:"distribution" jsonschema:"The name of the distribution, such as stable."`
}

// Validate reports no error: a name that no distribution can have is answered like an unknown one.
func (GetInput) Validate() error {
	return nil
}

// IndexOutput is the output of index_get: the current version of a distribution's index. Reading the
// distributions of a repository covers their indexes, so no member of it is hidden; they are envelope.Fields only
// because every member of an output is.
type IndexOutput struct {
	Version      envelope.Field[int64]             `json:"version,omitzero"      jsonschema:"The number of the version, which counts up from 1 with every build of the distribution's index: every change to what the distribution holds or to the repository's signing key builds one."`
	BuiltAt      envelope.Field[time.Time]         `json:"builtAt,omitzero"      jsonschema:"When the version was built."`
	SigningKeyID envelope.Field[*uuid.UUID]        `json:"signingKeyId,omitzero" jsonschema:"The ID of the signing key that signed the version, null for an unsigned one."`
	Fingerprint  envelope.Field[*string]           `json:"fingerprint,omitzero"  jsonschema:"The fingerprint of the signing key that signed the version, 40 uppercase hex digits, null for an unsigned one."`
	Files        envelope.Field[[]IndexFileOutput] `json:"files,omitzero"        jsonschema:"The files of the version that clients read, ordered by path."`
}

// IndexFileOutput is a file of an index version in IndexOutput.
type IndexFileOutput struct {
	Path   string `json:"path"   jsonschema:"The path of the file relative to the distribution's directory, such as InRelease or repodata/repomd.xml."`
	Size   int64  `json:"size"   jsonschema:"The size of the file in bytes."`
	SHA256 string `json:"sha256" jsonschema:"The SHA-256 of the file's content, in lowercase hex."`
}

func toIndexOutput(index service.Index) IndexOutput {
	files := make([]IndexFileOutput, len(index.Files))
	for i, f := range index.Files {
		files[i] = IndexFileOutput{Path: f.Path, Size: f.Size, SHA256: f.SHA256}
	}

	return IndexOutput{
		Version:      envelope.Visible(index.Version),
		BuiltAt:      envelope.Visible(index.BuiltAt),
		SigningKeyID: envelope.Visible(index.SigningKeyID),
		Fingerprint:  envelope.Visible(index.Fingerprint),
		Files:        envelope.Visible(files),
	}
}
