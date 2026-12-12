package repository

import (
	"io"
	"strings"
	"testing"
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

// putFile stores content as the file with the hash of the version of the distribution.
func putFile(
	t *testing.T, files *BlobFileRepository, repositoryID uuid.UUID, distribution string, versionID uuid.UUID,
	hash, content string,
) func() error {
	t.Helper()
	discard, err := files.Put(t.Context(), repositoryID, distribution, versionID, hash, strings.NewReader(content))
	require.NoError(t, err)

	return func() error { return discard(t.Context()) }
}

// readFile returns the content of the file with the hash of the version of the distribution, or the error of
// opening it.
func readFile(
	t *testing.T, files *BlobFileRepository, repositoryID uuid.UUID, distribution string, versionID uuid.UUID,
	hash string,
) (string, error) {
	t.Helper()
	blob, err := files.Open(t.Context(), repositoryID, distribution, versionID, hash)
	if err != nil {
		return "", err
	}
	t.Cleanup(func() { assert.NoError(t, blob.Close()) })
	content, err := io.ReadAll(blob)
	require.NoError(t, err)
	assert.Equal(t, int64(len(content)), blob.Size())

	return string(content), nil
}

func TestBlobFileRepository_PutAndOpen(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, versionID := uuid.NewV4(), uuid.NewV4()
	putFile(t, files, repositoryID, "stable", versionID, "aa", "Release")

	content, err := readFile(t, files, repositoryID, "stable", versionID, "aa")

	require.NoError(t, err)
	assert.Equal(t, "Release", content)
	_, err = readFile(t, files, repositoryID, "stable", uuid.NewV4(), "aa")
	assert.ErrorIs(t, err, ErrFileNotFound, "another version's")
}

func TestBlobFileRepository_Put_Discard(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, versionID := uuid.NewV4(), uuid.NewV4()
	discard := putFile(t, files, repositoryID, "stable", versionID, "aa", "Release")

	require.NoError(t, discard())

	_, err := readFile(t, files, repositoryID, "stable", versionID, "aa")
	require.ErrorIs(t, err, ErrFileNotFound)
	assert.ErrorIs(t, discard(), ErrFileNotFound, "a second discard")
}

// TestBlobFileRepository_DeleteVersion checks that deleting a version deletes its files alone.
func TestBlobFileRepository_DeleteVersion(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, old, current := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	putFile(t, files, repositoryID, "stable", old, "aa", "old")
	putFile(t, files, repositoryID, "stable", old, "bb", "old")
	putFile(t, files, repositoryID, "stable", current, "aa", "current")

	require.NoError(t, files.DeleteVersion(t.Context(), repositoryID, "stable", old))

	_, err := readFile(t, files, repositoryID, "stable", old, "aa")
	require.ErrorIs(t, err, ErrFileNotFound)
	_, err = readFile(t, files, repositoryID, "stable", old, "bb")
	require.ErrorIs(t, err, ErrFileNotFound)
	content, err := readFile(t, files, repositoryID, "stable", current, "aa")
	require.NoError(t, err)
	assert.Equal(t, "current", content)
	assert.NoError(t, files.DeleteVersion(t.Context(), repositoryID, "stable", old), "a version without files")
}

// TestBlobFileRepository_DeleteDistribution checks that deleting a distribution deletes the files of its versions
// alone.
func TestBlobFileRepository_DeleteDistribution(t *testing.T) {
	t.Parallel()
	files := newTestFiles(t)
	repositoryID, versionID := uuid.NewV4(), uuid.NewV4()
	putFile(t, files, repositoryID, "stable", versionID, "aa", "stable")
	putFile(t, files, repositoryID, "testing", versionID, "aa", "testing")

	require.NoError(t, files.DeleteDistribution(t.Context(), repositoryID, "stable"))

	_, err := readFile(t, files, repositoryID, "stable", versionID, "aa")
	require.ErrorIs(t, err, ErrFileNotFound)
	content, err := readFile(t, files, repositoryID, "testing", versionID, "aa")
	require.NoError(t, err)
	assert.Equal(t, "testing", content)
	assert.NoError(t, files.DeleteDistribution(t.Context(), repositoryID, "stable"), "a distribution without files")
}
