// Package blobstore stores blobs, the files of pkgsilo such as uploaded packages, under keys. Store is the
// interface that callers use; its backends live in subpackages, the local filesystem first, and S3 may follow
// behind the same interface.
//
// Keys are chosen by callers, such as <repositoryID>/<packageID>: slash-separated segments, so that deleting a
// prefix deletes every key below it. A backend checks every key and prefix with CheckKey, so that a key never
// escapes the store.
package blobstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

var (
	// ErrNotFound is returned for a key that holds no blob.
	ErrNotFound = errors.New("blob not found")
	// ErrInvalidKey is returned for a key or prefix that CheckKey rejects.
	ErrInvalidKey = errors.New("invalid blob key")
)

// Store stores blobs under keys. Its methods are safe for concurrent use.
type Store interface {
	// Put writes the blob read from r under key, atomically: a reader sees either no blob or all of it, and a
	// failed write leaves nothing behind. A blob already under key is replaced. It returns discard, which deletes
	// the blob written, for a caller whose own later step fails, such as storing the row that refers to it.
	Put(ctx context.Context, key string, r io.Reader) (discard func(context.Context) error, err error)
	// Open opens the blob under key for reading, or returns ErrNotFound. The caller closes it.
	Open(ctx context.Context, key string) (Blob, error)
	// Delete deletes the blob under key, or returns ErrNotFound.
	Delete(ctx context.Context, key string) error
	// DeletePrefix deletes every blob whose key starts with the segments of prefix. A prefix without blobs is no
	// error.
	DeletePrefix(ctx context.Context, prefix string) error
	// Check reports whether the store accepts writes, without changing any blob. It returns an error once ctx
	// ends, even if the backend hangs. It creates no span, since health checks are untraced.
	Check(ctx context.Context) error
}

// Blob is a stored blob, open for reading.
type Blob interface {
	io.ReadSeekCloser
	io.ReaderAt
	// Size returns the size of the blob in bytes.
	Size() int64
}

// CheckKey returns an error that wraps ErrInvalidKey unless key is a valid key or prefix: slash-separated
// segments, none of them empty, "." or "..", and none holding a backslash or a control character. So a key is
// never absolute and never climbs out of the store.
func CheckKey(key string) error {
	if key == "" {
		return fmt.Errorf("%w: empty", ErrInvalidKey)
	}
	for segment := range strings.SplitSeq(key, "/") {
		switch segment {
		case "":
			return fmt.Errorf("%w: %q has an empty segment", ErrInvalidKey, key)
		case ".", "..":
			return fmt.Errorf("%w: %q has the segment %q", ErrInvalidKey, key, segment)
		}
		if strings.ContainsFunc(segment, func(r rune) bool { return r == '\\' || r < ' ' || r == 0x7f }) {
			return fmt.Errorf("%w: %q has a backslash or a control character", ErrInvalidKey, key)
		}
	}

	return nil
}
