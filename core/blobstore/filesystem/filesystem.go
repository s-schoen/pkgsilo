// Package filesystem is the blobstore backend on the local filesystem. A blob is a file under the store's
// directory, at the path of its key; the subdirectory tmp holds the writes in progress, so no key starts with it.
//
// Every operation runs in an os.Root of the directory, so that a symbolic link can't lead out of it either. More
// than one instance may share the directory.
package filesystem

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"pkgsilo/core/blobstore"
)

const (
	// tmpDir is the subdirectory of the writes in progress, renamed to their keys once complete.
	tmpDir = "tmp"
	// staleAge is the age past which New removes a file in tmpDir: a write that a crash interrupted. Not every
	// file, since another instance sharing the directory may be writing one.
	staleAge = 24 * time.Hour
	dirPerm  = 0o750
	filePerm = 0o640
)

// Store is a blobstore.Store on the local filesystem.
type Store struct {
	root     *os.Root
	tracer   trace.Tracer
	writable sharedCheck
}

var _ blobstore.Store = (*Store)(nil)

// New returns the Store in dir, which it creates if it's missing, and its subdirectory tmp. It fails unless it
// can write in dir. It removes the files in tmp older than a day, left by writes that a crash interrupted, in
// the span pkgsilo.blobstore.remove_stale. Every operation of the Store but Check runs in a span from
// tracerProvider. The caller closes the Store.
func New(ctx context.Context, dir string, tracerProvider trace.TracerProvider) (*Store, error) {
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open storage directory: %w", err)
	}
	s := &Store{root: root, tracer: tracerProvider.Tracer(tracerName)}
	s.writable.run = s.checkWritable

	if err := s.prepare(ctx); err != nil {
		return nil, errors.Join(err, root.Close())
	}

	return s, nil
}

// Close closes the store's directory.
func (s *Store) Close() error {
	if err := s.root.Close(); err != nil {
		return fmt.Errorf("close storage directory: %w", err)
	}

	return nil
}

// Put implements blobstore.Store. It writes r to a new file in tmp and renames it to key once it's complete
// and synced. Its span pkgsilo.blobstore.put holds the key and the size written.
func (s *Store) Put(ctx context.Context, key string, r io.Reader) (func(context.Context) error, error) {
	_, span := s.start(ctx, putSpanName, keyKey.String(key))
	defer span.End()

	size, err := s.put(key, r)
	if err != nil {
		fail(span, err)
		return nil, err
	}
	span.SetAttributes(sizeKey.Int64(size))

	return func(ctx context.Context) error { return s.Delete(ctx, key) }, nil
}

// Open implements blobstore.Store. Its span is pkgsilo.blobstore.open.
func (s *Store) Open(ctx context.Context, key string) (blobstore.Blob, error) {
	_, span := s.start(ctx, openSpanName, keyKey.String(key))
	defer span.End()

	b, err := s.open(key)
	if err != nil {
		fail(span, err)
		return nil, err
	}
	span.SetAttributes(sizeKey.Int64(b.size))

	return b, nil
}

// Delete implements blobstore.Store. Its span is pkgsilo.blobstore.delete.
func (s *Store) Delete(ctx context.Context, key string) error {
	_, span := s.start(ctx, deleteSpanName, keyKey.String(key))
	defer span.End()

	if err := s.delete(key); err != nil {
		fail(span, err)
		return err
	}

	return nil
}

// DeletePrefix implements blobstore.Store: it removes the subtree at prefix. Its span is
// pkgsilo.blobstore.delete_prefix.
func (s *Store) DeletePrefix(ctx context.Context, prefix string) error {
	_, span := s.start(ctx, deletePrefixSpanName, prefixKey.String(prefix))
	defer span.End()

	if err := checkKey(prefix); err != nil {
		fail(span, err)
		return err
	}
	if err := s.root.RemoveAll(prefix); err != nil {
		err = fmt.Errorf("delete blobs under %q: %w", prefix, err)
		fail(span, err)
		return err
	}

	return nil
}

// Check implements blobstore.Store: it creates an empty file in tmp and removes it. Concurrent calls share one
// such write, so that a hanging filesystem, such as an unreachable NFS server, blocks a single one.
func (s *Store) Check(ctx context.Context) error {
	return s.writable.do(ctx)
}

// prepare creates tmp, checks that the directory is writable, and removes the stale files in tmp.
func (s *Store) prepare(ctx context.Context) error {
	if err := s.root.MkdirAll(tmpDir, dirPerm); err != nil {
		return fmt.Errorf("create storage directory %s: %w", tmpDir, err)
	}
	if err := s.checkWritable(); err != nil {
		return err
	}

	return s.removeStale(ctx, time.Now().Add(-staleAge))
}

// checkWritable checks that the directory is writable by creating an empty file in tmp, which it removes.
func (s *Store) checkWritable() error {
	f, name, err := s.createTemp()
	if err != nil {
		return fmt.Errorf("storage directory isn't writable: %w", err)
	}
	if err := errors.Join(f.Close(), s.root.Remove(name)); err != nil {
		return fmt.Errorf("storage directory isn't writable: %w", err)
	}

	return nil
}

// removeStale removes the entries of tmp last modified before cutoff, in the span pkgsilo.blobstore.remove_stale,
// which holds their number.
func (s *Store) removeStale(ctx context.Context, cutoff time.Time) error {
	_, span := s.tracer.Start(ctx, removeStaleSpanName)
	defer span.End()

	removed, err := s.removeStaleEntries(cutoff)
	span.SetAttributes(removedKey.Int(removed))
	if err != nil {
		fail(span, err)
		return err
	}

	return nil
}

func (s *Store) removeStaleEntries(cutoff time.Time) (int, error) {
	dir, err := s.root.Open(tmpDir)
	if err != nil {
		return 0, fmt.Errorf("open storage directory %s: %w", tmpDir, err)
	}
	entries, err := dir.ReadDir(-1)
	if closeErr := dir.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("read storage directory %s: %w", tmpDir, err)
	}

	removed := 0
	var errs []error
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			// Renamed into place or removed by another instance since the listing.
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !info.ModTime().Before(cutoff) {
			continue
		}
		if err := s.root.RemoveAll(path.Join(tmpDir, entry.Name())); err != nil {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	if err := errors.Join(errs...); err != nil {
		return removed, fmt.Errorf("remove stale files in storage directory %s: %w", tmpDir, err)
	}

	return removed, nil
}

func (s *Store) put(key string, r io.Reader) (int64, error) {
	if err := checkKey(key); err != nil {
		return 0, err
	}

	f, tmp, err := s.createTemp()
	if err != nil {
		return 0, fmt.Errorf("write blob %q: %w", key, err)
	}
	size, err := s.write(f, tmp, key, r)
	if err != nil {
		// The temporary file is closed already, and gone if the rename succeeded.
		if removeErr := s.root.Remove(tmp); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
		return 0, fmt.Errorf("write blob %q: %w", key, err)
	}

	return size, nil
}

// write copies r to f, the temporary file tmp, syncs and closes it, and renames it to key. It closes f in any
// case.
func (s *Store) write(f *os.File, tmp, key string, r io.Reader) (int64, error) {
	size, err := io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, err
	}

	dir := path.Dir(key)
	if err := s.root.MkdirAll(dir, dirPerm); err != nil {
		return 0, fmt.Errorf("create directory: %w", err)
	}
	if err := s.root.Rename(tmp, key); err != nil {
		return 0, fmt.Errorf("rename into place: %w", err)
	}

	// Syncs the rename, so that a crash after Put returns doesn't lose the blob.
	return size, s.syncDir(dir)
}

func (s *Store) syncDir(name string) error {
	d, err := s.root.Open(name)
	if err != nil {
		return fmt.Errorf("sync directory: %w", err)
	}
	err = d.Sync()
	if closeErr := d.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("sync directory: %w", err)
	}

	return nil
}

// createTemp creates a new file in tmp under a random name, which it returns.
func (s *Store) createTemp() (*os.File, string, error) {
	name := path.Join(tmpDir, rand.Text())
	f, err := s.root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, filePerm)
	if err != nil {
		return nil, "", fmt.Errorf("create temporary file: %w", err)
	}

	return f, name, nil
}

func (s *Store) open(key string) (*blob, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}

	f, err := s.root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("open blob %q: %w", key, blobstore.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("open blob %q: %w", key, err)
	}
	info, err := f.Stat()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open blob %q: %w", key, err), f.Close())
	}
	if !info.Mode().IsRegular() {
		// A prefix, not a key.
		return nil, errors.Join(fmt.Errorf("open blob %q: %w", key, blobstore.ErrNotFound), f.Close())
	}

	return &blob{File: f, size: info.Size()}, nil
}

func (s *Store) delete(key string) error {
	if err := checkKey(key); err != nil {
		return err
	}

	info, err := s.root.Lstat(key)
	if err == nil && !info.Mode().IsRegular() {
		// A prefix, not a key.
		err = fs.ErrNotExist
	}
	if err == nil {
		err = s.root.Remove(key)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete blob %q: %w", key, blobstore.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("delete blob %q: %w", key, err)
	}

	return nil
}

// start starts the span name of an operation with attrs.
func (s *Store) start(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return s.tracer.Start(ctx, name, trace.WithAttributes(attrs...))
}

// blob is an open file of the Store.
type blob struct {
	*os.File

	size int64
}

// Size implements blobstore.Blob.
func (b *blob) Size() int64 {
	return b.size
}

// checkKey checks key with blobstore.CheckKey and rejects the keys under tmpDir, which are the Store's own.
func checkKey(key string) error {
	if err := blobstore.CheckKey(key); err != nil {
		return err
	}
	if first, _, _ := strings.Cut(key, "/"); first == tmpDir {
		return fmt.Errorf("%w: %q is under the reserved %s", blobstore.ErrInvalidKey, key, tmpDir)
	}

	return nil
}

// fail sets the status of span to Error for err, unless err is blobstore.ErrNotFound: a missing blob is an
// answer, not a failure of the store.
func fail(span trace.Span, err error) {
	if errors.Is(err, blobstore.ErrNotFound) {
		return
	}
	span.SetStatus(codes.Error, err.Error())
}
