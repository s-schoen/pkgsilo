package filesystem_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/blobstore"
	"pkgsilo/core/blobstore/filesystem"
	"pkgsilo/test/telemetrytest"
)

// newStore returns a Store in a new temporary directory, which it returns too, closed at the end of the test.
func newStore(t *testing.T) (store *filesystem.Store, dir string) {
	t.Helper()

	dir = t.TempDir()
	store, err := filesystem.New(t.Context(), dir, noop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return store, dir
}

func put(t *testing.T, s blobstore.Store, key, content string) {
	t.Helper()

	_, err := s.Put(t.Context(), key, strings.NewReader(content))
	require.NoError(t, err)
}

func read(t *testing.T, s blobstore.Store, key string) string {
	t.Helper()

	b, err := s.Open(t.Context(), key)
	require.NoError(t, err)
	defer func() { assert.NoError(t, b.Close()) }()
	content, err := io.ReadAll(b)
	require.NoError(t, err)

	return string(content)
}

// tmpEntries returns the names in the directory of the writes in progress.
func tmpEntries(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(dir, "tmp"))
	require.NoError(t, err)
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}

	return names
}

func TestNew_CreatesDirectory(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "storage", "nested")

	s, err := filesystem.New(t.Context(), dir, noop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Close()) })

	assert.DirExists(t, filepath.Join(dir, "tmp"))
	assert.Empty(t, tmpEntries(t, dir), "the writability check leaves nothing behind")
}

func TestNew_NotWritable(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes despite the permissions")
	}
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "tmp"), 0o500))

	_, err := filesystem.New(t.Context(), dir, noop.NewTracerProvider())

	assert.ErrorContains(t, err, "storage directory isn't writable")
}

func TestPutOpen(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)

	put(t, s, "repo/pkg", "hello blob")

	b, err := s.Open(t.Context(), "repo/pkg")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, b.Close()) })
	assert.Equal(t, int64(len("hello blob")), b.Size())
	buf := make([]byte, 4)
	_, err = b.ReadAt(buf, 6)
	require.NoError(t, err)
	assert.Equal(t, "blob", string(buf))
	_, err = b.Seek(6, io.SeekStart)
	require.NoError(t, err)
	rest, err := io.ReadAll(b)
	require.NoError(t, err)
	assert.Equal(t, "blob", string(rest))

	assert.FileExists(t, filepath.Join(dir, "repo", "pkg"))
	assert.Empty(t, tmpEntries(t, dir))
}

func TestPut_Replaces(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)

	put(t, s, "repo/pkg", "first")
	put(t, s, "repo/pkg", "second")

	assert.Equal(t, "second", read(t, s, "repo/pkg"))
}

func TestPut_Discard(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)

	discard, err := s.Put(t.Context(), "repo/pkg", strings.NewReader("content"))
	require.NoError(t, err)
	require.NoError(t, discard(t.Context()))

	_, err = s.Open(t.Context(), "repo/pkg")
	assert.ErrorIs(t, err, blobstore.ErrNotFound)
}

// failingReader returns some bytes, then an error.
type failingReader struct {
	done bool
}

var errRead = errors.New("connection reset")

func (r *failingReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, errRead
	}
	r.done = true

	return copy(p, "partial"), nil
}

func TestPut_FailedWriteLeavesNothing(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)

	_, err := s.Put(t.Context(), "repo/pkg", &failingReader{})

	require.ErrorIs(t, err, errRead)
	_, err = s.Open(t.Context(), "repo/pkg")
	require.ErrorIs(t, err, blobstore.ErrNotFound)
	assert.Empty(t, tmpEntries(t, dir))
}

func TestPut_FailedWriteKeepsOldBlob(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	put(t, s, "repo/pkg", "old")

	_, err := s.Put(t.Context(), "repo/pkg", &failingReader{})

	require.ErrorIs(t, err, errRead)
	assert.Equal(t, "old", read(t, s, "repo/pkg"))
}

func TestOpen_NotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	put(t, s, "repo/pkg", "content")

	for _, key := range []string{"repo/other", "missing/pkg", "repo"} {
		_, err := s.Open(t.Context(), key)
		assert.ErrorIs(t, err, blobstore.ErrNotFound, key)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	put(t, s, "repo/pkg", "content")
	put(t, s, "repo/other", "kept")

	require.NoError(t, s.Delete(t.Context(), "repo/pkg"))

	_, err := s.Open(t.Context(), "repo/pkg")
	require.ErrorIs(t, err, blobstore.ErrNotFound)
	assert.Equal(t, "kept", read(t, s, "repo/other"))
}

func TestDelete_NotFound(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)
	put(t, s, "repo/pkg", "content")

	for _, key := range []string{"repo/other", "missing", "repo"} {
		require.ErrorIs(t, s.Delete(t.Context(), key), blobstore.ErrNotFound, key)
	}
	assert.DirExists(t, filepath.Join(dir, "repo"), "a prefix isn't a key")
}

func TestDeletePrefix(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)
	put(t, s, "repo/a", "a")
	put(t, s, "repo/sub/b", "b")
	put(t, s, "repo2/c", "kept")
	put(t, s, "rep/d", "kept")

	require.NoError(t, s.DeletePrefix(t.Context(), "repo"))

	assert.NoDirExists(t, filepath.Join(dir, "repo"))
	assert.Equal(t, "kept", read(t, s, "repo2/c"), "a prefix matches whole segments")
	assert.Equal(t, "kept", read(t, s, "rep/d"))
}

func TestDeletePrefix_Missing(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)

	assert.NoError(t, s.DeletePrefix(t.Context(), "missing"))
}

func TestInvalidKeys(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)

	for _, key := range []string{"", "/etc/passwd", "../outside", "repo/../../outside", "repo//pkg", "tmp", "tmp/x"} {
		_, err := s.Put(t.Context(), key, strings.NewReader("content"))
		require.ErrorIs(t, err, blobstore.ErrInvalidKey, "Put %q", key)
		_, err = s.Open(t.Context(), key)
		require.ErrorIs(t, err, blobstore.ErrInvalidKey, "Open %q", key)
		require.ErrorIs(t, s.Delete(t.Context(), key), blobstore.ErrInvalidKey, "Delete %q", key)
		require.ErrorIs(t, s.DeletePrefix(t.Context(), key), blobstore.ErrInvalidKey, "DeletePrefix %q", key)
	}
}

func TestSymlinkCantEscape(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))

	_, err := s.Open(t.Context(), "link/secret")
	require.Error(t, err)
	_, err = s.Put(t.Context(), "link/new", strings.NewReader("content"))
	require.Error(t, err)
	assert.NoFileExists(t, filepath.Join(outside, "new"))
}

func TestNew_RemovesStaleFiles(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)
	require.NoError(t, s.Close())
	tmp := filepath.Join(dir, "tmp")
	old := time.Now().Add(-25 * time.Hour)
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "stale"), []byte("x"), 0o600))
	require.NoError(t, os.Chtimes(filepath.Join(tmp, "stale"), old, old))
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "staledir", "sub"), 0o750))
	require.NoError(t, os.Chtimes(filepath.Join(tmp, "staledir"), old, old))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "recent"), []byte("x"), 0o600))
	recent := time.Now().Add(-23 * time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(tmp, "recent"), recent, recent))
	rec := telemetrytest.New(t)

	s, err := filesystem.New(t.Context(), dir, rec.TracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Close()) })

	assert.Equal(t, []string{"recent"}, tmpEntries(t, dir), "another instance may still be writing a recent one")
	span := onlySpan(t, rec, "pkgsilo.blobstore.remove_stale")
	assert.Contains(t, span.Attributes(), attribute.Int("pkgsilo.blobstore.removed", 2))
}

func TestCheck(t *testing.T) {
	t.Parallel()
	rec := telemetrytest.New(t)
	dir := t.TempDir()
	s, err := filesystem.New(t.Context(), dir, rec.TracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Close()) })
	spans := len(rec.Spans())

	require.NoError(t, s.Check(t.Context()))

	assert.Empty(t, tmpEntries(t, dir), "the check leaves nothing behind")
	assert.Len(t, rec.Spans(), spans, "health checks are untraced")
}

func TestCheck_NotWritable(t *testing.T) {
	t.Parallel()
	s, dir := newStore(t)
	require.NoError(t, os.Remove(filepath.Join(dir, "tmp")))

	err := s.Check(t.Context())

	require.ErrorIs(t, err, os.ErrNotExist)
	assert.ErrorContains(t, err, "storage directory isn't writable")
}

func TestSpans(t *testing.T) {
	t.Parallel()
	rec := telemetrytest.New(t)
	s, err := filesystem.New(t.Context(), t.TempDir(), rec.TracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Close()) })

	ctx, parent := rec.TracerProvider().Tracer("test").Start(t.Context(), "parent")
	_, err = s.Put(ctx, "repo/pkg", bytes.NewReader([]byte("content")))
	require.NoError(t, err)
	b, err := s.Open(ctx, "repo/pkg")
	require.NoError(t, err)
	require.NoError(t, b.Close())
	_, err = s.Open(ctx, "repo/missing")
	require.ErrorIs(t, err, blobstore.ErrNotFound)
	require.NoError(t, s.Delete(ctx, "repo/pkg"))
	require.NoError(t, s.DeletePrefix(ctx, "repo"))
	_, err = s.Put(ctx, "../outside", strings.NewReader("content"))
	require.ErrorIs(t, err, blobstore.ErrInvalidKey)
	parent.End()

	var got []string
	for _, span := range rec.Spans() {
		if span.Name() == "parent" || span.Name() == "pkgsilo.blobstore.remove_stale" {
			continue
		}
		assert.Equal(t, parent.SpanContext().SpanID(), span.Parent().SpanID(), span.Name())
		got = append(got, span.Name())
	}
	assert.Equal(t, []string{
		"pkgsilo.blobstore.put", "pkgsilo.blobstore.open", "pkgsilo.blobstore.open", "pkgsilo.blobstore.delete",
		"pkgsilo.blobstore.delete_prefix", "pkgsilo.blobstore.put",
	}, got)

	spans := rec.Spans()
	putSpan, missing, invalid := spans[1], spans[3], spans[6]
	assert.Equal(t, []attribute.KeyValue{
		attribute.String("pkgsilo.blobstore.key", "repo/pkg"), attribute.Int64("pkgsilo.blobstore.size", 7),
	}, putSpan.Attributes())
	assert.Equal(t, codes.Unset, putSpan.Status().Code)
	assert.Equal(t, codes.Unset, missing.Status().Code, "a missing blob is no failure")
	assert.Equal(t, codes.Error, invalid.Status().Code)
}

// onlySpan returns the one span named name that rec holds.
func onlySpan(t *testing.T, rec *telemetrytest.Recorder, name string) sdktrace.ReadOnlySpan {
	t.Helper()

	var found []sdktrace.ReadOnlySpan
	for _, span := range rec.Spans() {
		if span.Name() == name {
			found = append(found, span)
		}
	}
	require.Len(t, found, 1)

	return found[0]
}
