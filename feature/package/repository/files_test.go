package repository

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/blobstore/filesystem"
)

// newTestFiles returns a file repository on a new store in a temporary directory.
func newTestFiles(t *testing.T) *BlobFileRepository {
	t.Helper()
	store, err := filesystem.New(t.Context(), t.TempDir(), tracenoop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return NewBlobFileRepository(store)
}

func TestBlobFileRepository_PutAndOpen(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, packageID := uuid.NewV4(), uuid.NewV4()

	_, err := files.Put(t.Context(), repositoryID, packageID, strings.NewReader("package"))
	require.NoError(t, err)

	file, err := files.Open(t.Context(), repositoryID, packageID)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, file.Close()) })
	assert.Equal(t, int64(len("package")), file.Size())
	content, err := io.ReadAll(file)
	require.NoError(t, err)
	assert.Equal(t, "package", string(content))
}

func TestBlobFileRepository_Put_Discard(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, packageID := uuid.NewV4(), uuid.NewV4()
	discard, err := files.Put(t.Context(), repositoryID, packageID, strings.NewReader("package"))
	require.NoError(t, err)

	require.NoError(t, discard(t.Context()))

	_, err = files.Open(t.Context(), repositoryID, packageID)
	require.ErrorIs(t, err, ErrFileNotFound)
	assert.ErrorIs(t, discard(t.Context()), ErrFileNotFound, "a second discard")
}

// TestBlobFileRepository_Put_ReaderError checks that an error of the reader is returned and stores nothing.
func TestBlobFileRepository_Put_ReaderError(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, packageID := uuid.NewV4(), uuid.NewV4()
	errRead := errors.New("too large")

	_, err := files.Put(t.Context(), repositoryID, packageID, iotest.ErrReader(errRead))

	require.ErrorIs(t, err, errRead)
	_, err = files.Open(t.Context(), repositoryID, packageID)
	assert.ErrorIs(t, err, ErrFileNotFound)
}

func TestBlobFileRepository_Open_NotFound(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)

	_, err := files.Open(t.Context(), uuid.NewV4(), uuid.NewV4())

	assert.ErrorIs(t, err, ErrFileNotFound)
}

func TestBlobFileRepository_Delete(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, packageID := uuid.NewV4(), uuid.NewV4()
	_, err := files.Put(t.Context(), repositoryID, packageID, strings.NewReader("package"))
	require.NoError(t, err)

	require.NoError(t, files.Delete(t.Context(), repositoryID, packageID))

	_, err = files.Open(t.Context(), repositoryID, packageID)
	require.ErrorIs(t, err, ErrFileNotFound)
	assert.ErrorIs(t, files.Delete(t.Context(), repositoryID, packageID), ErrFileNotFound, "a second delete")
}

// TestBlobFileRepository_DeleteRepository checks that the files of every package of the repository go, and
// those of other repositories stay.
func TestBlobFileRepository_DeleteRepository(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, otherRepositoryID := uuid.NewV4(), uuid.NewV4()
	packageIDs := []uuid.UUID{uuid.NewV4(), uuid.NewV4()}
	for _, packageID := range packageIDs {
		_, err := files.Put(t.Context(), repositoryID, packageID, strings.NewReader("package"))
		require.NoError(t, err)
	}
	otherPackageID := uuid.NewV4()
	_, err := files.Put(t.Context(), otherRepositoryID, otherPackageID, strings.NewReader("package"))
	require.NoError(t, err)

	require.NoError(t, files.DeleteRepository(t.Context(), repositoryID))

	for _, packageID := range packageIDs {
		_, err := files.Open(t.Context(), repositoryID, packageID)
		require.ErrorIs(t, err, ErrFileNotFound)
	}
	file, err := files.Open(t.Context(), otherRepositoryID, otherPackageID)
	require.NoError(t, err)
	assert.NoError(t, file.Close())
	assert.NoError(t, files.DeleteRepository(t.Context(), repositoryID), "a repository without files")
}
