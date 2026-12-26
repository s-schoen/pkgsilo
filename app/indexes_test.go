package app

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/blobstore/filesystem"
	"pkgsilo/core/database"
	"pkgsilo/core/openpgp"
	"pkgsilo/core/packagefile"
	"pkgsilo/core/secretbox"
	indexrepo "pkgsilo/feature/index/repository"
	indexservice "pkgsilo/feature/index/service"
	packagerepo "pkgsilo/feature/package/repository"
	packageservice "pkgsilo/feature/package/service"
	repositoryrepo "pkgsilo/feature/repository/repository"
	repositoryservice "pkgsilo/feature/repository/service"
	signingkeyrepo "pkgsilo/feature/signingkey/repository"
	signingkeyservice "pkgsilo/feature/signingkey/service"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/packagetest"
)

// TestBuildIndexes checks that the start builds the distributions without an index, those with one built by an
// older renderer, and none else.
func TestBuildIndexes(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)
	store, err := filesystem.New(t.Context(), t.TempDir(), tracenoop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	box, err := secretbox.New([]byte("0123456789abcdef0123456789abcdef"), tracenoop.NewTracerProvider())
	require.NoError(t, err)
	storage := Storage{Files: store, MaxPackageSize: 1 << 20}
	secrets := Secrets{SigningKeys: box}

	// A repository with a package published in stable, and an empty testing, as before the indexes existed.
	logger := loggertest.Discard()
	files := packagerepo.NewBlobFileRepository(store)
	tx := database.NewPostgresTransactor(db)
	indexService := newIndexService(db, storage, secrets, logger, noop.NewMeterProvider(),
		tracenoop.NewTracerProvider())
	signingKeys := signingkeyservice.NewSigningKeyService(signingkeyrepo.NewPostgresRepository(db),
		openpgp.NewKeys(tracenoop.NewTracerProvider()), box, authz.AllowAll(), logger)
	repositories := repositoryservice.NewRepositoryService(repositoryrepo.NewPostgresRepository(db),
		repositoryservice.Dependencies{
			Transactor: tx, Files: packageservice.NewRepositoryFiles(files),
			Indexer: indexservice.NewRepositoryIndexer(indexService), SigningKeys: signingKeys,
		}, authz.AllowAll(), logger)
	packages := packageservice.NewPackageService(packagerepo.NewPostgresPackageRepository(db), files,
		packageservice.Dependencies{
			Transactor: tx, Repositories: repositories, Indexer: indexservice.NewPackageIndexer(indexService),
		}, authz.AllowAll(), packagefile.NewParser(tracenoop.NewTracerProvider()), storage.MaxPackageSize, logger,
		noop.NewMeterProvider())
	repo, err := repositories.Create(t.Context(), audit.SystemActor(),
		repositoryservice.RepositoryInput{Name: "internal", Format: repositoryservice.FormatDeb})
	require.NoError(t, err)
	for _, name := range []string{"stable", "testing"} {
		_, err := repositories.CreateDistribution(t.Context(), audit.SystemActor(), repo.ID,
			repositoryservice.DistributionInput{Name: name})
		require.NoError(t, err)
	}
	upload, err := packages.Upload(t.Context(), audit.SystemActor(), repo.ID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t)), []string{"stable"})
	require.NoError(t, err)
	// The changes built the indexes: drop them, as if the migration that adds them had just run.
	_, err = db.ExecContext(t.Context(), `DELETE FROM indexes`)
	require.NoError(t, err)
	indexes := indexrepo.NewPostgresRepository(db)
	buildIndexes := func() {
		t.Helper()
		require.NoError(t, BuildIndexes(t.Context(), db, storage, secrets, logger, noop.NewMeterProvider(),
			tracenoop.NewTracerProvider()))
	}
	current := func(distribution string) indexrepo.VersionRecord {
		t.Helper()
		version, err := indexes.GetCurrent(t.Context(), repo.ID, distribution)
		require.NoError(t, err)
		return version
	}

	buildIndexes()

	stable := current("stable")
	assert.Equal(t, int64(1), stable.Number)
	assert.Equal(t, "Release", stable.Files[0].Path)
	listing, err := indexes.ListPackageDistributions(t.Context(), repo.ID, upload.Package.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"stable"}, listing)
	assert.Equal(t, int64(1), current("testing").Number)
	blob, err := indexrepo.NewBlobFileRepository(store).Open(t.Context(), repo.ID, "stable", stable.ID,
		stable.Files[0].SHA256)
	require.NoError(t, err)
	assert.Equal(t, stable.Files[0].Size, blob.Size())
	require.NoError(t, blob.Close())

	// Up to date: nothing is built again.
	buildIndexes()
	assert.Equal(t, int64(1), current("stable").Number)

	// Built by an older renderer: built again.
	_, err = db.ExecContext(t.Context(), `UPDATE index_versions SET generator_version = 0 WHERE id = $1`, stable.ID)
	require.NoError(t, err)
	buildIndexes()
	assert.Equal(t, int64(2), current("stable").Number)
	assert.Equal(t, int64(1), current("testing").Number)
}
