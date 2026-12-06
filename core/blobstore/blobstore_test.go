package blobstore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"pkgsilo/core/blobstore"
)

func TestCheckKey_Valid(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"a", "repo/pkg", "0195f0e2-7c3a/0195f0e2-7c3b", "a.b/c_d-e", "..a/b..", "tmp"} {
		assert.NoError(t, blobstore.CheckKey(key), key)
	}
}

func TestCheckKey_Invalid(t *testing.T) {
	t.Parallel()
	keys := []string{
		"", "/", "/abs", "a/", "a//b", ".", "..", "../a", "a/..", "a/../b", "a/./b", `a\b`, "a\x00b", "a\nb", "a\x7fb",
	}
	for _, key := range keys {
		assert.ErrorIs(t, blobstore.CheckKey(key), blobstore.ErrInvalidKey, "%q", key)
	}
}
