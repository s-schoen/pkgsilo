package service

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/feature/index/repository"
	"pkgsilo/feature/index/repository/mocks"
	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
	signingkeyservice "pkgsilo/feature/signingkey/service"
)

var (
	clientActor = uuid.MustParse("7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d")
	versionID   = uuid.MustParse("8b9c0d1e-2f3a-4b4c-9d5e-6f7a8b9c0d1e")
	builtAt     = now.Add(-time.Minute)
	// hash is a SHA-256 in hex, as clients name files by.
	hash = strings.Repeat("ab", 32)
)

// blob is the content of an index file, as the file repository opens it.
type blob struct {
	*bytes.Reader

	closed bool
}

func (b *blob) Close() error {
	b.closed = true
	return nil
}

func newBlob(content string) *blob {
	return &blob{Reader: bytes.NewReader([]byte(content))}
}

// testClientService is a client service under test with its mocks.
type testClientService struct {
	ClientService

	repo     *mocks.MockRepository
	files    *mocks.MockFileRepository
	pulls    *MockPulls
	packages *MockPackages
	keys     *MockPublicKeys
}

func newTestClientService(t *testing.T) *testClientService {
	t.Helper()
	s := &testClientService{
		repo: mocks.NewMockRepository(t), files: mocks.NewMockFileRepository(t), pulls: NewMockPulls(t),
		packages: NewMockPackages(t), keys: NewMockPublicKeys(t),
	}
	s.ClientService = NewClientService(s.repo, s.files,
		ClientDependencies{Pulls: s.pulls, Packages: s.packages, SigningKeys: s.keys})

	return s
}

// expectPullable makes the repository "releases" of the format pullable in the distributions by clientActor.
func (s *testClientService) expectPullable(format string, key *uuid.UUID, distributions ...string) {
	s.pulls.EXPECT().Pullable(mock.Anything, clientActor, "releases").Return(repositoryservice.Pullable{
		ID: repositoryID, Format: format, SigningKeyID: key, UpdatedAt: createdAt, Distributions: distributions,
	}, nil)
}

// expectAnonymousPullable makes the repository "releases" pullable in the distributions by the anonymous actor, or
// not at all without distributions, as the repository service reports it.
func (s *testClientService) expectAnonymousPullable(distributions ...string) {
	call := s.pulls.EXPECT().Pullable(mock.Anything, audit.AnonymousActor(), "releases")
	if len(distributions) == 0 {
		call.Return(repositoryservice.Pullable{}, repositoryservice.ErrRepositoryNotFound)
		return
	}
	call.Return(repositoryservice.Pullable{
		ID: repositoryID, Format: repositoryservice.FormatDeb, UpdatedAt: createdAt, Distributions: distributions,
	}, nil)
}

// storedFile returns a file of the version at the path.
func storedFile(path, contentType string) repository.StoredFile {
	return repository.StoredFile{
		Path: path, SHA256: hash, Size: 7, ContentType: contentType, VersionID: versionID, BuiltAt: builtAt,
	}
}

// readAll returns the content of the file and closes it.
func readAll(t *testing.T, f ClientFile) string {
	t.Helper()
	content, err := io.ReadAll(f.Content)
	require.NoError(t, err)
	require.NoError(t, f.Content.Close())

	return string(content)
}

// TestClientService_IndexFile checks that each kind of path finds its file, with its hash, and with its build time
// only if it's immutable.
func TestClientService_IndexFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, format, path string
		// byHash is the hash that the path names, and empty for a canonical path.
		byHash        string
		stored        repository.StoredFile
		wantImmutable bool
	}{
		{
			name: "apt canonical", format: repositoryservice.FormatDeb, path: "InRelease",
			stored: storedFile("InRelease", contentTypeText),
		},
		{
			name: "apt by hash", format: repositoryservice.FormatDeb, path: "main/binary-amd64/by-hash/SHA256/" + hash,
			byHash: hash, stored: storedFile("main/binary-amd64/Packages.xz", contentTypeXZ), wantImmutable: true,
		},
		{
			name: "rpm canonical", format: repositoryservice.FormatRPM, path: "repodata/repomd.xml",
			stored: storedFile("repodata/repomd.xml", contentTypeXML),
		},
		{
			name: "rpm hash-named", format: repositoryservice.FormatRPM, path: "repodata/" + hash + "-primary.xml.gz",
			byHash: hash, stored: storedFile("repodata/"+hash+"-primary.xml.gz", contentTypeGzip), wantImmutable: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newTestClientService(t)
			s.expectPullable(tt.format, nil, "stable", "testing")
			if tt.byHash != "" {
				s.repo.EXPECT().GetFileByHash(mock.Anything, repositoryID, "testing", tt.byHash).Return(tt.stored, nil)
				s.expectAnonymousPullable()
			} else {
				s.repo.EXPECT().GetCurrentFile(mock.Anything, repositoryID, "testing", tt.path).Return(tt.stored, nil)
			}
			s.files.EXPECT().Open(mock.Anything, repositoryID, "testing", versionID, hash).Return(newBlob("content"), nil)

			got, err := s.IndexFile(t.Context(), clientActor, "releases", "testing", tt.path)
			require.NoError(t, err)

			assert.Equal(t, tt.stored.ContentType, got.ContentType)
			assert.Equal(t, hash, got.SHA256)
			if tt.wantImmutable {
				assert.Equal(t, builtAt, got.ModifiedAt)
			} else {
				assert.True(t, got.ModifiedAt.IsZero(), "a file that changes at its path has no time to the second")
			}
			assert.Equal(t, tt.wantImmutable, got.Immutable)
			assert.False(t, got.Public)
			assert.Equal(t, "content", readAll(t, got))
		})
	}
}

// TestClientService_IndexFile_Public checks that a file by its hash is public if the anonymous actor may pull its
// distribution, whoever asks for it.
func TestClientService_IndexFile_Public(t *testing.T) {
	t.Parallel()
	byHash := "main/binary-amd64/by-hash/SHA256/" + hash
	tests := []struct {
		name string
		// anonymous are the distributions that the anonymous actor may pull.
		anonymous  []string
		wantPublic bool
	}{
		{name: "its distribution", anonymous: []string{"stable", "testing"}, wantPublic: true},
		{name: "another distribution", anonymous: []string{"stable"}},
		{name: "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newTestClientService(t)
			s.expectPullable(repositoryservice.FormatDeb, nil, "stable", "testing")
			s.repo.EXPECT().GetFileByHash(mock.Anything, repositoryID, "testing", hash).
				Return(storedFile("main/binary-amd64/Packages.xz", contentTypeXZ), nil)
			s.files.EXPECT().Open(mock.Anything, repositoryID, "testing", versionID, hash).Return(newBlob("content"), nil)
			s.expectAnonymousPullable(tt.anonymous...)

			got, err := s.IndexFile(t.Context(), clientActor, "releases", "testing", byHash)
			require.NoError(t, err)

			assert.Equal(t, tt.wantPublic, got.Public)
			readAll(t, got)
		})
	}
}

// TestClientService_IndexFile_PublicForAnonymous checks that a file by its hash that the anonymous actor gets is
// public without asking again, and a file by its path isn't public.
func TestClientService_IndexFile_PublicForAnonymous(t *testing.T) {
	t.Parallel()
	s := newTestClientService(t)
	s.expectAnonymousPullable("stable")
	s.repo.EXPECT().GetFileByHash(mock.Anything, repositoryID, "stable", hash).
		Return(storedFile("main/binary-amd64/Packages.xz", contentTypeXZ), nil)
	s.repo.EXPECT().GetCurrentFile(mock.Anything, repositoryID, "stable", "InRelease").
		Return(storedFile("InRelease", contentTypeText), nil)
	s.files.EXPECT().Open(mock.Anything, repositoryID, "stable", versionID, hash).
		RunAndReturn(func(context.Context, uuid.UUID, string, uuid.UUID, string) (repository.Blob, error) {
			return newBlob("content"), nil
		})

	got, err := s.IndexFile(t.Context(), audit.AnonymousActor(), "releases", "stable",
		"main/binary-amd64/by-hash/SHA256/"+hash)
	require.NoError(t, err)
	assert.True(t, got.Public)
	readAll(t, got)

	got, err = s.IndexFile(t.Context(), audit.AnonymousActor(), "releases", "stable", "InRelease")
	require.NoError(t, err)
	assert.False(t, got.Public)
	readAll(t, got)
}

// TestClientService_IndexFile_NotFound checks that a path that no file of the distribution has, by its name or its
// hash, is reported as a missing file, and that a hash-named path finds only the file whose name fits it.
func TestClientService_IndexFile_NotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, format, path string
		byHash             bool
		stored             repository.StoredFile
		err                error
	}{
		{name: "no such path", format: repositoryservice.FormatDeb, path: "Release", err: repository.ErrNotFound},
		{
			name: "no such hash", format: repositoryservice.FormatDeb, path: "main/binary-amd64/by-hash/SHA256/" + hash,
			byHash: true, err: repository.ErrNotFound,
		},
		{
			name: "apt hash in another directory", format: repositoryservice.FormatDeb,
			path: "main/binary-arm64/by-hash/SHA256/" + hash, byHash: true,
			stored: storedFile("main/binary-amd64/Packages.xz", contentTypeXZ),
		},
		{
			name: "rpm hash of another file", format: repositoryservice.FormatRPM,
			path: "repodata/" + hash + "-other.xml.gz", byHash: true,
			stored: storedFile("repodata/"+hash+"-primary.xml.gz", contentTypeGzip),
		},
		{
			// rpm-md has no by-hash directories, so the path is looked up as it is.
			name: "by hash in rpm", format: repositoryservice.FormatRPM, path: "repodata/by-hash/SHA256/" + hash,
			err: repository.ErrNotFound,
		},
		{
			// The hash must be 64 lowercase hex digits, or the path is looked up as it is.
			name: "short hash", format: repositoryservice.FormatDeb, path: "main/binary-amd64/by-hash/SHA256/abc",
			err: repository.ErrNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newTestClientService(t)
			s.expectPullable(tt.format, nil, "stable")
			if tt.byHash {
				s.repo.EXPECT().GetFileByHash(mock.Anything, repositoryID, "stable", hash).Return(tt.stored, tt.err)
			} else {
				s.repo.EXPECT().GetCurrentFile(mock.Anything, repositoryID, "stable", tt.path).
					Return(repository.StoredFile{}, tt.err)
			}

			_, err := s.IndexFile(t.Context(), clientActor, "releases", "stable", tt.path)

			assert.ErrorIs(t, err, ErrFileNotFound)
		})
	}
}

// TestClientService_IndexFile_NotPullable checks that a distribution that the actor may not pull, among others that
// it may, is reported like a missing distribution, without reading its index, and a repository that it may pull
// nothing of like a missing repository.
func TestClientService_IndexFile_NotPullable(t *testing.T) {
	t.Parallel()

	s := newTestClientService(t)
	s.expectPullable(repositoryservice.FormatDeb, nil, "stable")
	_, err := s.IndexFile(t.Context(), clientActor, "releases", "testing", "InRelease")
	require.ErrorIs(t, err, ErrDistributionNotFound)

	s = newTestClientService(t)
	s.pulls.EXPECT().Pullable(mock.Anything, clientActor, "releases").
		Return(repositoryservice.Pullable{}, repositoryservice.ErrRepositoryNotFound)
	_, err = s.IndexFile(t.Context(), clientActor, "releases", "stable", "InRelease")
	assert.ErrorIs(t, err, ErrRepositoryNotFound)
}

// TestClientService_IndexFile_BlobGone checks that a file whose version was dropped after its record was read is
// reported as missing.
func TestClientService_IndexFile_BlobGone(t *testing.T) {
	t.Parallel()
	s := newTestClientService(t)
	s.expectPullable(repositoryservice.FormatDeb, nil, "stable")
	s.repo.EXPECT().GetFileByHash(mock.Anything, repositoryID, "stable", hash).
		Return(storedFile("main/binary-amd64/Packages.gz", contentTypeGzip), nil)
	s.files.EXPECT().Open(mock.Anything, repositoryID, "stable", versionID, hash).
		Return(nil, repository.ErrFileNotFound)

	_, err := s.IndexFile(t.Context(), clientActor, "releases", "stable", "main/binary-amd64/by-hash/SHA256/"+hash)

	assert.ErrorIs(t, err, ErrFileNotFound)
}

func TestClientService_IndexFile_Fails(t *testing.T) {
	t.Parallel()
	s := newTestClientService(t)
	s.expectPullable(repositoryservice.FormatDeb, nil, "stable")
	s.repo.EXPECT().GetCurrentFile(mock.Anything, repositoryID, "stable", "Release").
		Return(repository.StoredFile{}, errDB)

	_, err := s.IndexFile(t.Context(), clientActor, "releases", "stable", "Release")

	require.ErrorIs(t, err, errDB)
	assert.NotErrorIs(t, err, ErrFileNotFound)
}

// expectDownload makes the package service open the package's file as the system, with the filename.
func (s *testClientService) expectDownload(filename string, content *blob) {
	s.packages.EXPECT().Download(mock.Anything, audit.SystemActor(), repositoryID, packageID).
		Return(packageservice.Download{
			Filename: filename, Format: repositoryservice.FormatRPM, Size: content.Size(), CreatedAt: createdAt,
			Content: packageFile{Reader: content.Reader},
		}, nil)
}

// TestClientService_PoolFile checks that a package is served if a kept version of a distribution that the actor
// may pull lists it, whether or not that's the current one.
func TestClientService_PoolFile(t *testing.T) {
	t.Parallel()
	s := newTestClientService(t)
	s.expectPullable(repositoryservice.FormatRPM, nil, "el9", "el10")
	s.repo.EXPECT().ListPackageDistributions(mock.Anything, repositoryID, packageID).
		Return([]string{"el10", "fedora"}, nil)
	s.expectDownload("hello-1.0-1.x86_64.rpm", newBlob("rpm"))
	s.expectAnonymousPullable()

	got, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-1.0-1.x86_64.rpm")
	require.NoError(t, err)

	assert.Equal(t, contentTypeRPM, got.ContentType)
	assert.Equal(t, createdAt, got.ModifiedAt)
	assert.True(t, got.Immutable)
	assert.False(t, got.Public)
	assert.Equal(t, "rpm", readAll(t, got))
}

// TestClientService_PoolFile_Public checks that a package is public if a kept version of a distribution that the
// anonymous actor may pull lists it.
func TestClientService_PoolFile_Public(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// anonymous are the distributions that the anonymous actor may pull.
		anonymous  []string
		wantPublic bool
	}{
		{name: "a distribution that lists it", anonymous: []string{"el9", "fedora"}, wantPublic: true},
		{name: "another distribution", anonymous: []string{"el9"}},
		{name: "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newTestClientService(t)
			s.expectPullable(repositoryservice.FormatRPM, nil, "el9", "el10")
			s.repo.EXPECT().ListPackageDistributions(mock.Anything, repositoryID, packageID).
				Return([]string{"el10", "fedora"}, nil)
			s.expectDownload("hello-1.0-1.x86_64.rpm", newBlob("rpm"))
			s.expectAnonymousPullable(tt.anonymous...)

			got, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-1.0-1.x86_64.rpm")
			require.NoError(t, err)

			assert.Equal(t, tt.wantPublic, got.Public)
			readAll(t, got)
		})
	}
}

// TestClientService_PoolFile_AnonymousCheckFails checks that the package's file is closed when the anonymous
// actor's pull can't be decided.
func TestClientService_PoolFile_AnonymousCheckFails(t *testing.T) {
	t.Parallel()
	s := newTestClientService(t)
	s.expectPullable(repositoryservice.FormatRPM, nil, "el9")
	s.repo.EXPECT().ListPackageDistributions(mock.Anything, repositoryID, packageID).Return([]string{"el9"}, nil)
	content := newBlob("rpm")
	closed := false
	s.packages.EXPECT().Download(mock.Anything, audit.SystemActor(), repositoryID, packageID).
		Return(packageservice.Download{
			Filename: "hello-1.0-1.x86_64.rpm", Format: repositoryservice.FormatRPM, CreatedAt: createdAt,
			Content: closeRecorder{Reader: content.Reader, closed: &closed},
		}, nil)
	s.pulls.EXPECT().Pullable(mock.Anything, audit.AnonymousActor(), "releases").
		Return(repositoryservice.Pullable{}, errDB)

	_, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-1.0-1.x86_64.rpm")

	require.ErrorIs(t, err, errDB)
	assert.True(t, closed)
}

// closeRecorder is a package's file that records that it was closed.
type closeRecorder struct {
	*bytes.Reader

	closed *bool
}

func (c closeRecorder) Close() error {
	*c.closed = true
	return nil
}

func TestClientService_PoolFile_NotFound(t *testing.T) {
	t.Parallel()

	t.Run("listed only where not pullable", func(t *testing.T) {
		t.Parallel()
		s := newTestClientService(t)
		s.expectPullable(repositoryservice.FormatRPM, nil, "el9")
		s.repo.EXPECT().ListPackageDistributions(mock.Anything, repositoryID, packageID).
			Return([]string{"el10"}, nil)

		_, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-1.0-1.x86_64.rpm")

		assert.ErrorIs(t, err, ErrPackageNotFound)
	})

	t.Run("other filename", func(t *testing.T) {
		t.Parallel()
		s := newTestClientService(t)
		s.expectPullable(repositoryservice.FormatRPM, nil, "el9")
		s.repo.EXPECT().ListPackageDistributions(mock.Anything, repositoryID, packageID).Return([]string{"el9"}, nil)
		s.expectDownload("hello-1.0-1.x86_64.rpm", newBlob("rpm"))

		_, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-2.0-1.x86_64.rpm")

		assert.ErrorIs(t, err, ErrPackageNotFound)
	})

	t.Run("deleted", func(t *testing.T) {
		t.Parallel()
		s := newTestClientService(t)
		s.expectPullable(repositoryservice.FormatRPM, nil, "el9")
		s.repo.EXPECT().ListPackageDistributions(mock.Anything, repositoryID, packageID).Return([]string{"el9"}, nil)
		s.packages.EXPECT().Download(mock.Anything, audit.SystemActor(), repositoryID, packageID).
			Return(packageservice.Download{}, packageservice.ErrPackageNotFound)

		_, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-1.0-1.x86_64.rpm")

		assert.ErrorIs(t, err, ErrPackageNotFound)
	})

	t.Run("repository not pullable", func(t *testing.T) {
		t.Parallel()
		s := newTestClientService(t)
		s.pulls.EXPECT().Pullable(mock.Anything, clientActor, "releases").
			Return(repositoryservice.Pullable{}, repositoryservice.ErrRepositoryNotFound)

		_, err := s.PoolFile(t.Context(), clientActor, "releases", packageID, "hello-1.0-1.x86_64.rpm")

		assert.ErrorIs(t, err, ErrRepositoryNotFound)
	})
}

// TestClientService_PublicKey checks that a signed repository's public key is served, last modified when the key
// or the repository last changed.
func TestClientService_PublicKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		keyUpdatedAt time.Time
		want         time.Time
	}{
		{name: "key changed last", keyUpdatedAt: now, want: now},
		// The repository's UpdatedAt is createdAt.
		{name: "repository changed last", keyUpdatedAt: createdAt.Add(-time.Hour), want: createdAt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newTestClientService(t)
			s.expectPullable(repositoryservice.FormatDeb, new(signingKeyID), "stable")
			s.keys.EXPECT().Get(mock.Anything, audit.SystemActor(), signingKeyID).Return(signingkeyservice.SigningKey{
				ID: signingKeyID, PublicKey: authz.Visible("-----BEGIN PGP PUBLIC KEY BLOCK-----\n"),
				UpdatedAt: authz.Visible(tt.keyUpdatedAt),
			}, nil)

			got, err := s.PublicKey(t.Context(), clientActor, "releases")
			require.NoError(t, err)

			assert.Equal(t, contentTypeKeys, got.ContentType)
			assert.Equal(t, tt.want, got.ModifiedAt)
			assert.False(t, got.Immutable)
			assert.Equal(t, "-----BEGIN PGP PUBLIC KEY BLOCK-----\n", readAll(t, got))
		})
	}
}

func TestClientService_PublicKey_Unsigned(t *testing.T) {
	t.Parallel()
	s := newTestClientService(t)
	s.expectPullable(repositoryservice.FormatDeb, nil, "stable")

	_, err := s.PublicKey(t.Context(), clientActor, "releases")

	assert.ErrorIs(t, err, ErrFileNotFound)
}
