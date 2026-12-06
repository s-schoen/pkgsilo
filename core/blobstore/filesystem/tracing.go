package filesystem

import "go.opentelemetry.io/otel/attribute"

const (
	// tracerName is the instrumentation scope of the store's spans. semconv has no spans of a blob store, so
	// they're pkgsilo's own, named after the operations of blobstore.Store, so that every backend can share them.
	tracerName           = "pkgsilo/core/blobstore"
	putSpanName          = "pkgsilo.blobstore.put"
	openSpanName         = "pkgsilo.blobstore.open"
	deleteSpanName       = "pkgsilo.blobstore.delete"
	deletePrefixSpanName = "pkgsilo.blobstore.delete_prefix"
	// removeStaleSpanName is the span of New's removal of the stale files in tmp.
	removeStaleSpanName = "pkgsilo.blobstore.remove_stale"
	// keyKey is the key of a blob, an ID and never a secret.
	keyKey = attribute.Key("pkgsilo.blobstore.key")
	// prefixKey is the prefix of DeletePrefix.
	prefixKey = attribute.Key("pkgsilo.blobstore.prefix")
	// sizeKey is the size of the blob written or opened, in bytes.
	sizeKey = attribute.Key("pkgsilo.blobstore.size")
	// removedKey is the number of stale files removed.
	removedKey = attribute.Key("pkgsilo.blobstore.removed")
)
