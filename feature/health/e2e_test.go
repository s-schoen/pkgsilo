// End-to-end tests of the health endpoint: each test drives the whole app through /api/v1, as
// cmd/main.go serves it, on a fresh database. The doc comment of each test says what it requests and
// the result it expects.
package health_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"pkgsilo/test/apptest"
)

// TestHealth_Healthy gets the health with the database and the storage up and without a credential, since
// monitoring has none: 200, healthy, with both components healthy.
func TestHealth_Healthy(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)

	api.Anonymous().Get("/api/v1/health").AssertJSON(http.StatusOK, `{
		"status": "healthy",
		"service": "pkgsilo",
		"components": [{"name":"database","status":"healthy"},{"name":"storage","status":"healthy"}]
	}`)
}

// TestHealth_StorageNotWritable gets the health after the storage directory lost the subdirectory of the writes in
// progress, so that no file can be written: 503, unhealthy, with only the storage component unhealthy and no
// detail about it.
func TestHealth_StorageNotWritable(t *testing.T) {
	t.Parallel()
	api, storageDir := apptest.NewWithStorage(t)
	require.NoError(t, os.RemoveAll(filepath.Join(storageDir, "tmp")))

	api.Anonymous().Get("/api/v1/health").AssertJSON(http.StatusServiceUnavailable, `{
		"status": "unhealthy",
		"service": "pkgsilo",
		"components": [{"name":"database","status":"healthy"},{"name":"storage","status":"unhealthy"}]
	}`)
}
