package repository

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/blobstore/filesystem"
)

// newStorage returns a BlobStorageRepository on a new directory, which it returns too.
func newStorage(t *testing.T) (repo *BlobStorageRepository, dir string) {
	t.Helper()

	dir = t.TempDir()
	store, err := filesystem.New(t.Context(), dir, tracenoop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return NewBlobStorageRepository(store), dir
}

func TestBlobStorageRepository_Check(t *testing.T) {
	t.Parallel()
	repo, _ := newStorage(t)

	assert.NoError(t, repo.Check(t.Context()))
}

func TestBlobStorageRepository_CheckNotWritable(t *testing.T) {
	t.Parallel()
	repo, dir := newStorage(t)
	require.NoError(t, os.Remove(filepath.Join(dir, "tmp")))

	err := repo.Check(t.Context())

	require.ErrorIs(t, err, os.ErrNotExist)
	assert.ErrorContains(t, err, "check blob store")
}
