package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	dbmocks "pkgsilo/core/database/mocks"
	"pkgsilo/core/packagefile"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/index/repository"
	"pkgsilo/feature/index/repository/mocks"
	packageservice "pkgsilo/feature/package/service"
	repositoryservice "pkgsilo/feature/repository/service"
	signingkeyservice "pkgsilo/feature/signingkey/service"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/packagetest"
	"pkgsilo/test/servicetest"
	"pkgsilo/test/telemetrytest"
)

var (
	now          = time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)
	repositoryID = uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4")
	signingKeyID = uuid.MustParse("6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	packageID    = uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")
	createdAt    = now.Add(-time.Hour)
	signature    = signingkeyservice.Signature{
		Clearsigned: []byte("-----BEGIN PGP SIGNED MESSAGE-----\n"),
		Detached:    []byte("-----BEGIN PGP SIGNATURE-----\n"),
		Fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
		PublicKey:   []byte("-----BEGIN PGP PUBLIC KEY BLOCK-----\n"),
	}

	errDB = errors.New("connection refused")
)

// packageFile is the content of a package's file, as the package service opens it.
type packageFile struct {
	*bytes.Reader
}

func (packageFile) Close() error { return nil }

// decompress returns the gunzipped content.
func decompress(t *testing.T, content []byte) string {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(content))
	require.NoError(t, err)
	out, err := io.ReadAll(r)
	require.NoError(t, err)

	return string(out)
}

// testService is a service under test with its mocks.
type testService struct {
	*indexService

	repo         *mocks.MockRepository
	files        *mocks.MockFileRepository
	repositories *MockRepositories
	packages     *MockPackages
	signingKeys  *MockSigningKeys
	recorder     *telemetrytest.Recorder
	logs         *bytes.Buffer

	mu sync.Mutex
	// committed and rolledBack are the hooks that the service registered with the transactor.
	committed, rolledBack []func(context.Context)
	// stored are the blobs stored, by their hash, and discarded the hashes of those discarded.
	stored    map[string][]byte
	discarded []string
}

// newTestService returns a service on mocks, which fail a test that they aren't expected to be called in, but
// for a transactor that runs fn and keeps the hooks.
func newTestService(t *testing.T) *testService {
	t.Helper()

	recorder := telemetrytest.New(t)
	logger, logs := loggertest.NewJSON()
	tx := dbmocks.NewMockTransactor(t)
	s := &testService{
		repo: mocks.NewMockRepository(t), files: mocks.NewMockFileRepository(t),
		repositories: NewMockRepositories(t), packages: NewMockPackages(t), signingKeys: NewMockSigningKeys(t),
		recorder: recorder, logs: logs, stored: map[string][]byte{},
	}
	svc, ok := NewIndexService(s.repo, s.files, tx,
		Features{Repositories: s.repositories, Packages: s.packages, SigningKeys: s.signingKeys},
		packagefile.NewParser(tracenoop.NewTracerProvider()), logger, recorder.MeterProvider(),
		recorder.TracerProvider()).(*indexService)
	require.True(t, ok)
	svc.now = func() time.Time { return now }
	s.indexService = svc

	tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }).Maybe()
	tx.EXPECT().AfterCommit(mock.Anything, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		s.committed = append(s.committed, fn)
	}).Maybe()
	tx.EXPECT().AfterRollback(mock.Anything, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		s.rolledBack = append(s.rolledBack, fn)
	}).Maybe()

	return s
}

// expectRepository makes the repository service return the repository of the format, linked to the key.
func (s *testService) expectRepository(format string, key *uuid.UUID) {
	s.repositories.EXPECT().Get(mock.Anything, audit.SystemActor(), repositoryID).Return(repositoryservice.Repository{
		ID: repositoryID, Name: authz.Visible("internal"), Format: authz.Visible(format),
		SigningKeyID: authz.Visible(key),
	}, nil)
}

// expectLock makes the repository lock the distribution, with the current version.
func (s *testService) expectLock(distribution string, current *repository.CurrentRecord) {
	s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{distribution}).Return([]repository.IndexRecord{
		{RepositoryID: repositoryID, Distribution: distribution, Current: current},
	}, nil)
}

// expectPackages makes the package service list the packages with the files, by ID, in the distribution, and
// open their files.
func (s *testService) expectPackages(distribution string, files map[uuid.UUID][]byte, filenames map[uuid.UUID]string) {
	var items []packageservice.Package
	for id, content := range files {
		items = append(items, packageservice.Package{ID: id, SHA256: authz.Visible(strings.Repeat("ab", 32))})
		s.packages.EXPECT().Download(mock.Anything, audit.SystemActor(), repositoryID, id).Return(
			packageservice.Download{
				Filename: filenames[id], Size: int64(len(content)), CreatedAt: createdAt,
				Content: packageFile{bytes.NewReader(content)},
			}, nil)
	}
	s.packages.EXPECT().List(mock.Anything, audit.SystemActor(), repositoryID,
		packageservice.ListFilter{Distribution: &distribution}, 0, pageSize).
		Return(pagination.Page[packageservice.Package]{Items: items}, nil)
}

// expectPut makes the file repository store the blobs of the version, and record those that it discards.
func (s *testService) expectPut(distribution string) {
	s.files.EXPECT().Put(mock.Anything, repositoryID, distribution, mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(
			_ context.Context, _ uuid.UUID, _ string, _ uuid.UUID, hash string, r io.Reader,
		) (func(context.Context) error, error) {
			content, err := io.ReadAll(r)
			if err != nil {
				return nil, err
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			s.stored[hash] = content
			return func(context.Context) error {
				s.discarded = append(s.discarded, hash)
				return nil
			}, nil
		})
}

// content returns the stored content of the version's file at the path.
func (s *testService) content(t *testing.T, version repository.VersionRecord, path string) []byte {
	t.Helper()
	i := slices.IndexFunc(version.Files, func(f repository.FileRecord) bool { return f.Path == path })
	require.GreaterOrEqual(t, i, 0, "no file %s", path)

	return s.stored[version.Files[i].SHA256]
}

// paths returns the paths of the version's files.
func paths(version repository.VersionRecord) []string {
	out := make([]string, len(version.Files))
	for i, f := range version.Files {
		out[i] = f.Path
	}
	return out
}

// assertBuilds asserts the build counter and the duration histogram hold one build of the format with the
// outcome.
func (s *testService) assertBuilds(t *testing.T, format string, o outcome) {
	t.Helper()
	attrs := attribute.NewSet(attribute.String("pkgsilo.index.format", format),
		attribute.String("pkgsilo.index.outcome", string(o)))
	builds := s.recorder.SumPoints[int64](t, "pkgsilo.index.builds")
	require.Len(t, builds, 1)
	assert.Equal(t, int64(1), builds[0].Value)
	assert.Equal(t, attrs, builds[0].Attributes)
	durations := s.recorder.HistogramPoints[float64](t, "pkgsilo.index.build.duration")
	require.Len(t, durations, 1)
	assert.Equal(t, uint64(1), durations[0].Count)
	assert.Equal(t, attrs, durations[0].Attributes)
}

func TestIndexService_Rebuild_DebUnsigned(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.expectLock("stable", nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	s.expectPackages("stable", map[uuid.UUID][]byte{
		packageID: packagetest.NewDeb("hello", "1.0-1", "amd64").Build(t),
	}, map[uuid.UUID]string{packageID: "hello_1.0-1_amd64.deb"})
	s.expectPut("stable")
	var version repository.VersionRecord
	s.repo.EXPECT().InsertVersion(mock.Anything, servicetest.Capture(&version), Kept).Return(nil, nil)

	err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

	require.NoError(t, err)
	assert.Equal(t, int64(1), version.Number)
	assert.Equal(t, 1, version.GeneratorVersion)
	assert.Equal(t, now, version.BuiltAt)
	assert.Equal(t, now, version.ReleaseDate)
	assert.Nil(t, version.SigningKeyID)
	assert.Nil(t, version.Fingerprint)
	assert.Equal(t, []uuid.UUID{packageID}, version.PackageIDs)
	assert.Equal(t, []string{
		"Release", "main/binary-all/Packages.gz", "main/binary-all/Packages.xz", "main/binary-amd64/Packages.gz",
		"main/binary-amd64/Packages.xz",
	}, paths(version))
	assert.Equal(t, []string{
		"text/plain; charset=utf-8", "application/gzip", "application/x-xz", "application/gzip", "application/x-xz",
	}, []string{
		version.Files[0].ContentType, version.Files[1].ContentType, version.Files[2].ContentType,
		version.Files[3].ContentType, version.Files[4].ContentType,
	})
	release := string(s.content(t, version, "Release"))
	assert.Contains(t, release, "Origin: internal\nLabel: internal\nSuite: stable\nCodename: stable\n")
	assert.Contains(t, release, "main/binary-amd64/Packages\n")
	assert.Equal(t, int64(len(release)), version.Files[0].Size)
	s.assertBuilds(t, repositoryservice.FormatDeb, outcomeBuilt)
	spans := s.recorder.Spans()
	require.Len(t, spans, 1)
	assert.Equal(t, "pkgsilo.index.build", spans[0].Name())
	assert.ElementsMatch(t, []attribute.KeyValue{
		attribute.String("pkgsilo.index.repository_id", repositoryID.String()),
		attribute.String("pkgsilo.index.distribution", "stable"),
		attribute.String("pkgsilo.index.format", "deb"),
		attribute.Int("pkgsilo.index.packages", 1),
	}, spans[0].Attributes())
	assert.Equal(t, codes.Unset, spans[0].Status().Code)
}

// TestIndexService_Rebuild_Packages checks that a deb's stanza points at its file in the pool, with the size and
// hash of the package.
func TestIndexService_Rebuild_Packages(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.expectLock("stable", nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	file := packagetest.NewDeb("hello", "1.0-1", "all").Build(t)
	s.expectPackages("stable", map[uuid.UUID][]byte{packageID: file},
		map[uuid.UUID]string{packageID: "hello_1.0-1_all.deb"})
	s.expectPut("stable")
	var version repository.VersionRecord
	s.repo.EXPECT().InsertVersion(mock.Anything, servicetest.Capture(&version), Kept).Return(nil, nil)

	require.NoError(t, s.Rebuild(t.Context(), repositoryID, []string{"stable"}))

	release := string(s.content(t, version, "Release"))
	require.Contains(t, release, "main/binary-all/Packages\n")
	packages := decompress(t, s.content(t, version, "main/binary-all/Packages.gz"))
	assert.Equal(t, "Package: hello\nVersion: 1.0-1\nArchitecture: all\n"+
		"Filename: pool/"+packageID.String()+"/hello_1.0-1_all.deb\n"+
		"Size: "+strconv.Itoa(len(file))+"\nSHA256: "+strings.Repeat("ab", 32)+"\n\n", packages)
}

func TestIndexService_Rebuild_DebSigned(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	previous := now.Add(time.Minute)
	s.expectLock("stable", &repository.CurrentRecord{
		ID: uuid.NewV4(), Number: 4, GeneratorVersion: 1,
		ReleaseDate: previous,
	})
	s.expectRepository(repositoryservice.FormatDeb, &signingKeyID)
	s.expectPackages("stable", nil, nil)
	var signed []byte
	s.signingKeys.EXPECT().Sign(mock.Anything, audit.SystemActor(), signingKeyID, servicetest.Capture(&signed)).
		Return(signature, nil)
	s.expectPut("stable")
	var version repository.VersionRecord
	s.repo.EXPECT().InsertVersion(mock.Anything, servicetest.Capture(&version), Kept).Return(nil, nil)

	err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

	require.NoError(t, err)
	assert.Equal(t, int64(5), version.Number)
	assert.Equal(t, previous, version.ReleaseDate, "never older than the previous Date")
	assert.Equal(t, &signingKeyID, version.SigningKeyID)
	assert.Equal(t, &signature.Fingerprint, version.Fingerprint)
	assert.Empty(t, version.PackageIDs)
	assert.Equal(t, []string{
		"Release", "main/binary-all/Packages.gz", "main/binary-all/Packages.xz", "InRelease", "Release.gpg",
	}, paths(version))
	assert.Equal(t, s.content(t, version, "Release"), signed)
	assert.Equal(t, signature.Clearsigned, s.content(t, version, "InRelease"))
	assert.Equal(t, signature.Detached, s.content(t, version, "Release.gpg"))
	assert.Equal(t, "application/pgp-signature", version.Files[4].ContentType)
}

func TestIndexService_Rebuild_RPMSigned(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.expectLock("el9", &repository.CurrentRecord{
		ID: uuid.NewV4(), Number: 1, GeneratorVersion: 1,
		ReleaseDate: now.Add(-time.Hour),
	})
	s.expectRepository(repositoryservice.FormatRPM, &signingKeyID)
	s.expectPackages("el9", map[uuid.UUID][]byte{
		packageID: packagetest.NewRpm("hello", "2.10", "3", "x86_64").Build(t),
	}, map[uuid.UUID]string{packageID: "hello-2.10-3.x86_64.rpm"})
	var signed []byte
	s.signingKeys.EXPECT().Sign(mock.Anything, audit.SystemActor(), signingKeyID, servicetest.Capture(&signed)).
		Return(signature, nil)
	s.expectPut("el9")
	var version repository.VersionRecord
	s.repo.EXPECT().InsertVersion(mock.Anything, servicetest.Capture(&version), Kept).Return(nil, nil)

	err := s.Rebuild(t.Context(), repositoryID, []string{"el9"})

	require.NoError(t, err)
	assert.Equal(t, int64(2), version.Number)
	require.Len(t, version.Files, 6)
	assert.Equal(t, "repodata/repomd.xml", version.Files[0].Path)
	assert.Equal(t, "application/xml", version.Files[0].ContentType)
	for _, f := range version.Files[1:4] {
		assert.True(t, strings.HasPrefix(f.Path, "repodata/"+f.SHA256+"-"), f.Path)
		assert.Equal(t, "application/gzip", f.ContentType)
	}
	assert.Equal(t, []string{"repodata/repomd.xml.asc", "repodata/repomd.xml.key"}, paths(version)[4:])
	repomd := s.content(t, version, "repodata/repomd.xml")
	assert.Equal(t, repomd, signed)
	assert.Contains(t, string(repomd), "<revision>2</revision>")
	assert.Equal(t, signature.Detached, s.content(t, version, "repodata/repomd.xml.asc"))
	assert.Equal(t, signature.PublicKey, s.content(t, version, "repodata/repomd.xml.key"))
	assert.Equal(t, "application/pgp-keys", version.Files[5].ContentType)
	primary := decompress(t, s.content(t, version, version.Files[1].Path))
	assert.Contains(t, primary, `<location href="../../pool/`+packageID.String()+`/hello-2.10-3.x86_64.rpm"/>`)
	s.assertBuilds(t, repositoryservice.FormatRPM, outcomeBuilt)
}

// TestIndexService_Rebuild_SeveralDistributions checks that the distributions that one lock returns are built in
// its order, in one transaction.
func TestIndexService_Rebuild_SeveralDistributions(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"testing", "stable"}).Return([]repository.IndexRecord{
		{RepositoryID: repositoryID, Distribution: "stable"}, {RepositoryID: repositoryID, Distribution: "testing"},
	}, nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	s.expectPackages("stable", nil, nil)
	s.expectPackages("testing", nil, nil)
	s.expectPut("stable")
	s.expectPut("testing")
	var built []string
	s.repo.EXPECT().InsertVersion(mock.Anything, mock.Anything, Kept).RunAndReturn(
		func(_ context.Context, rec repository.VersionRecord, _ int) ([]uuid.UUID, error) {
			built = append(built, rec.Distribution)
			return nil, nil
		})

	require.NoError(t, s.Rebuild(t.Context(), repositoryID, []string{"testing", "stable"}))

	assert.Equal(t, []string{"stable", "testing"}, built)
}

// TestIndexService_Rebuild_None checks that rebuilding no distribution does nothing.
func TestIndexService_Rebuild_None(t *testing.T) {
	t.Parallel()
	// The mocks fail the test on any call.
	s := newTestService(t)

	assert.NoError(t, s.Rebuild(t.Context(), repositoryID, nil))
}

// TestIndexService_Rebuild_SigningKeyExpired checks that an expired key fails the build with an error that names
// it, before any file is stored.
func TestIndexService_Rebuild_SigningKeyExpired(t *testing.T) {
	t.Parallel()
	// The mocks fail the test if anything is stored.
	s := newTestService(t)
	s.expectLock("stable", nil)
	s.expectRepository(repositoryservice.FormatDeb, &signingKeyID)
	s.expectPackages("stable", nil, nil)
	s.signingKeys.EXPECT().Sign(mock.Anything, audit.SystemActor(), signingKeyID, mock.Anything).
		Return(signingkeyservice.Signature{}, signingkeyservice.ErrSigningKeyExpired)

	err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

	servicetest.AssertTranslated(t, err, ErrSigningKeyExpired, signingkeyservice.ErrSigningKeyExpired)
	expired, ok := errors.AsType[*SigningKeyExpiredError](err)
	require.True(t, ok)
	assert.Equal(t, signingKeyID, expired.SigningKeyID)
	s.assertBuilds(t, repositoryservice.FormatDeb, outcomeFailed)
	spans := s.recorder.Spans()
	require.Len(t, spans, 1)
	assert.Equal(t, codes.Error, spans[0].Status().Code)
}

// TestIndexService_Rebuild_DiscardsOnFailure checks that the blobs stored for a version are discarded when storing
// a later blob or the version fails.
func TestIndexService_Rebuild_DiscardsOnFailure(t *testing.T) {
	t.Parallel()
	t.Run("version", func(t *testing.T) {
		t.Parallel()
		s := newTestService(t)
		s.expectLock("stable", nil)
		s.expectRepository(repositoryservice.FormatDeb, nil)
		s.expectPackages("stable", nil, nil)
		s.expectPut("stable")
		s.repo.EXPECT().InsertVersion(mock.Anything, mock.Anything, Kept).Return(nil, errDB)

		err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

		require.ErrorIs(t, err, errDB)
		require.Len(t, s.stored, 3)
		assert.ElementsMatch(t, slices.Collect(maps.Keys(s.stored)), s.discarded)
		assert.Empty(t, s.rolledBack, "discarded once")
		assert.Empty(t, s.committed)
	})
	t.Run("blob", func(t *testing.T) {
		t.Parallel()
		s := newTestService(t)
		s.expectLock("stable", nil)
		s.expectRepository(repositoryservice.FormatDeb, nil)
		s.expectPackages("stable", nil, nil)
		var discarded int
		s.files.EXPECT().Put(mock.Anything, repositoryID, "stable", mock.Anything, mock.Anything, mock.Anything).
			Return(func(context.Context) error { discarded++; return nil }, nil).Once()
		s.files.EXPECT().Put(mock.Anything, repositoryID, "stable", mock.Anything, mock.Anything, mock.Anything).
			Return(nil, errDB).Once()

		err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

		require.ErrorIs(t, err, errDB)
		assert.Equal(t, 1, discarded)
	})
}

// TestIndexService_Rebuild_Hooks checks that a built version's blobs are discarded if its transaction rolls back,
// and that the blobs of the versions that it dropped are deleted once it commits, a failure logged.
func TestIndexService_Rebuild_Hooks(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.expectLock("stable", nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	s.expectPackages("stable", nil, nil)
	s.expectPut("stable")
	dropped := []uuid.UUID{uuid.NewV4(), uuid.NewV4()}
	s.repo.EXPECT().InsertVersion(mock.Anything, mock.Anything, Kept).Return(dropped, nil)
	s.files.EXPECT().DeleteVersion(mock.Anything, repositoryID, "stable", dropped[0]).Return(errDB)
	s.files.EXPECT().DeleteVersion(mock.Anything, repositoryID, "stable", dropped[1]).Return(nil)

	require.NoError(t, s.Rebuild(t.Context(), repositoryID, []string{"stable"}))
	assert.Empty(t, s.discarded, "nothing discarded before the transaction ends")

	require.Len(t, s.committed, 1)
	s.committed[0](t.Context())
	entries := loggertest.Entries(t, s.logs)
	require.Len(t, entries, 1)
	assert.Equal(t, "ERROR", entries[0]["level"])
	assert.Equal(t, dropped[0].String(), entries[0]["version_id"])

	require.Len(t, s.rolledBack, 1)
	s.rolledBack[0](t.Context())
	assert.ElementsMatch(t, slices.Collect(maps.Keys(s.stored)), s.discarded)
}

func TestIndexService_Rebuild_TranslatesErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		expect func(s *testService, cause error)
		cause  error
		want   error
	}{
		"lock distribution not found": {
			expect: func(s *testService, cause error) {
				s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(nil, cause)
			},
			cause: repository.ErrDistributionNotFound, want: ErrDistributionNotFound,
		},
		"lock fails": {
			expect: func(s *testService, cause error) {
				s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(nil, cause)
			},
			cause: errDB, want: errDB,
		},
		"repository not found": {
			expect: func(s *testService, cause error) {
				s.expectLock("stable", nil)
				s.repositories.EXPECT().Get(mock.Anything, audit.SystemActor(), repositoryID).
					Return(repositoryservice.Repository{}, cause)
			},
			cause: repositoryservice.ErrRepositoryNotFound, want: ErrRepositoryNotFound,
		},
		"packages fail": {
			expect: func(s *testService, cause error) {
				s.expectLock("stable", nil)
				s.expectRepository(repositoryservice.FormatDeb, nil)
				s.packages.EXPECT().List(mock.Anything, audit.SystemActor(), repositoryID, mock.Anything, 0, pageSize).
					Return(pagination.Page[packageservice.Package]{}, cause)
			},
			cause: errDB, want: errDB,
		},
		"version distribution not found": {
			expect: func(s *testService, cause error) {
				s.expectLock("stable", nil)
				s.expectRepository(repositoryservice.FormatDeb, nil)
				s.expectPackages("stable", nil, nil)
				s.expectPut("stable")
				s.repo.EXPECT().InsertVersion(mock.Anything, mock.Anything, Kept).Return(nil, cause)
			},
			cause: repository.ErrDistributionNotFound, want: ErrDistributionNotFound,
		},
		"version package not found": {
			expect: func(s *testService, cause error) {
				s.expectLock("stable", nil)
				s.expectRepository(repositoryservice.FormatDeb, nil)
				s.expectPackages("stable", nil, nil)
				s.expectPut("stable")
				s.repo.EXPECT().InsertVersion(mock.Anything, mock.Anything, Kept).Return(nil, cause)
			},
			cause: repository.ErrPackageNotFound, want: repository.ErrPackageNotFound,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newTestService(t)
			tt.expect(s, tt.cause)

			err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

			servicetest.AssertTranslated(t, err, tt.want, tt.cause)
		})
	}
}

// TestIndexService_Rebuild_InvalidPackage checks that a stored package that doesn't parse fails the build.
func TestIndexService_Rebuild_InvalidPackage(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.expectLock("stable", nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	s.expectPackages("stable", map[uuid.UUID][]byte{packageID: []byte("not a deb")}, nil)

	err := s.Rebuild(t.Context(), repositoryID, []string{"stable"})

	require.ErrorIs(t, err, packagefile.ErrInvalid)
	assert.Contains(t, err.Error(), packageID.String())
}

// expectRepositories makes the repository service list the repositories, of the formats, by ID.
func (s *testService) expectRepositories(formats map[uuid.UUID]string, names map[uuid.UUID][]string) {
	var items []repositoryservice.Repository
	for id, format := range formats {
		items = append(items, repositoryservice.Repository{ID: id, Format: authz.Visible(format)})
		s.repositories.EXPECT().DistributionNames(mock.Anything, audit.SystemActor(), id).Return(names[id], nil)
	}
	s.repositories.EXPECT().List(mock.Anything, audit.SystemActor(), repositoryservice.ListFilter{}, 0, pageSize).
		Return(pagination.Page[repositoryservice.Repository]{Items: items}, nil)
}

// TestIndexService_BuildOutdated checks that the startup builds the distributions without an index version and
// those built by an older generator version, and that a failed build is logged and the next one built.
func TestIndexService_BuildOutdated(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	other := uuid.NewV4()
	s.repo.EXPECT().ListGeneratorVersions(mock.Anything).Return([]repository.GeneratorRecord{
		{RepositoryID: repositoryID, Distribution: "current", GeneratorVersion: GeneratorVersion("deb")},
		{RepositoryID: repositoryID, Distribution: "outdated", GeneratorVersion: GeneratorVersion("deb") - 1},
		{RepositoryID: other, Distribution: "current", GeneratorVersion: GeneratorVersion("rpm")},
	}, nil)
	s.expectRepositories(map[uuid.UUID]string{repositoryID: "deb", other: "rpm"}, map[uuid.UUID][]string{
		repositoryID: {"current", "missing", "outdated"},
		other:        {"current"},
	})
	s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"missing"}).Return(nil, errDB)
	s.expectLock("outdated", nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	s.expectPackages("outdated", nil, nil)
	s.expectPut("outdated")
	var version repository.VersionRecord
	s.repo.EXPECT().InsertVersion(mock.Anything, servicetest.Capture(&version), Kept).Return(nil, nil)

	err := s.BuildOutdated(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "outdated", version.Distribution)
	entries := loggertest.Entries(t, s.logs)
	require.Len(t, entries, 1)
	assert.Equal(t, "ERROR", entries[0]["level"])
	assert.Equal(t, "missing", entries[0]["distribution"])
	assert.Contains(t, entries[0]["error"], errDB.Error())
}

func TestIndexService_BuildOutdated_Fails(t *testing.T) {
	t.Parallel()
	t.Run("generator versions", func(t *testing.T) {
		t.Parallel()
		s := newTestService(t)
		s.repo.EXPECT().ListGeneratorVersions(mock.Anything).Return(nil, errDB)

		require.ErrorIs(t, s.BuildOutdated(t.Context()), errDB)
	})
	t.Run("repositories", func(t *testing.T) {
		t.Parallel()
		s := newTestService(t)
		s.repo.EXPECT().ListGeneratorVersions(mock.Anything).Return(nil, nil)
		s.repositories.EXPECT().List(mock.Anything, audit.SystemActor(), mock.Anything, 0, pageSize).
			Return(pagination.Page[repositoryservice.Repository]{}, errDB)

		require.ErrorIs(t, s.BuildOutdated(t.Context()), errDB)
	})
}

func TestIndexService_Lock(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable", "testing"}).Return(nil, nil).Once()

	require.NoError(t, s.Lock(t.Context(), repositoryID, []string{"stable", "testing"}))
	// None locks nothing: the mock fails the test on a lock.
	require.NoError(t, s.Lock(t.Context(), repositoryID, nil))
}

func TestIndexService_Lock_TranslatesErrors(t *testing.T) {
	t.Parallel()
	for cause, want := range map[error]error{repository.ErrDistributionNotFound: ErrDistributionNotFound, errDB: errDB} {
		t.Run(cause.Error(), func(t *testing.T) {
			t.Parallel()
			s := newTestService(t)
			s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(nil, cause)

			err := s.Lock(t.Context(), repositoryID, []string{"stable"})

			servicetest.AssertTranslated(t, err, want, cause)
		})
	}
}

func TestIndexService_LockAll(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.repo.EXPECT().LockAll(mock.Anything, repositoryID).Return(nil, nil).Once()

	require.NoError(t, s.LockAll(t.Context(), repositoryID))

	s.repo.EXPECT().LockAll(mock.Anything, repositoryID).Return(nil, errDB).Once()
	servicetest.AssertTranslated(t, s.LockAll(t.Context(), repositoryID), errDB, errDB)
}

// TestIndexService_RebuildAll checks that every index that the repository locks is built, in the lock's order, in
// one transaction, each from its current version.
func TestIndexService_RebuildAll(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	s.repo.EXPECT().LockAll(mock.Anything, repositoryID).Return([]repository.IndexRecord{
		{RepositoryID: repositoryID, Distribution: "stable", Current: &repository.CurrentRecord{Number: 4}},
		{RepositoryID: repositoryID, Distribution: "testing"},
	}, nil)
	s.expectRepository(repositoryservice.FormatDeb, nil)
	s.expectPackages("stable", nil, nil)
	s.expectPackages("testing", nil, nil)
	s.expectPut("stable")
	s.expectPut("testing")
	var built []string
	var numbers []int64
	s.repo.EXPECT().InsertVersion(mock.Anything, mock.Anything, Kept).RunAndReturn(
		func(_ context.Context, rec repository.VersionRecord, _ int) ([]uuid.UUID, error) {
			built = append(built, rec.Distribution)
			numbers = append(numbers, rec.Number)
			return nil, nil
		})

	require.NoError(t, s.RebuildAll(t.Context(), repositoryID))

	assert.Equal(t, []string{"stable", "testing"}, built)
	assert.Equal(t, []int64{5, 1}, numbers)
}

// TestIndexService_RebuildAll_None checks that a repository without indexes to lock isn't read.
func TestIndexService_RebuildAll_None(t *testing.T) {
	t.Parallel()
	// The mocks fail the test on any other call.
	s := newTestService(t)
	s.repo.EXPECT().LockAll(mock.Anything, repositoryID).Return([]repository.IndexRecord{}, nil)

	assert.NoError(t, s.RebuildAll(t.Context(), repositoryID))
}

func TestIndexService_RebuildAll_TranslatesErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		expect func(s *testService, cause error)
		cause  error
		want   error
	}{
		"lock fails": {
			expect: func(s *testService, cause error) {
				s.repo.EXPECT().LockAll(mock.Anything, repositoryID).Return(nil, cause)
			},
			cause: errDB, want: errDB,
		},
		"repository not found": {
			expect: func(s *testService, cause error) {
				s.repo.EXPECT().LockAll(mock.Anything, repositoryID).Return([]repository.IndexRecord{
					{RepositoryID: repositoryID, Distribution: "stable"},
				}, nil)
				s.repositories.EXPECT().Get(mock.Anything, audit.SystemActor(), repositoryID).
					Return(repositoryservice.Repository{}, cause)
			},
			cause: repositoryservice.ErrRepositoryNotFound, want: ErrRepositoryNotFound,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newTestService(t)
			tt.expect(s, tt.cause)

			err := s.RebuildAll(t.Context(), repositoryID)

			servicetest.AssertTranslated(t, err, tt.want, tt.cause)
		})
	}
}

// TestIndexService_RemoveDistribution checks that the index is locked, and that the files of the versions that it
// holds then are deleted only once the transaction committed, each version's alone, logging those that can't be.
func TestIndexService_RemoveDistribution(t *testing.T) {
	t.Parallel()
	s := newTestService(t)
	versions := []uuid.UUID{uuid.NewV4(), uuid.NewV4()}
	locked := s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(nil, nil).Call
	s.repo.EXPECT().ListVersionIDs(mock.Anything, repositoryID, "stable").Return(versions, nil).NotBefore(locked)

	require.NoError(t, s.RemoveDistribution(t.Context(), repositoryID, "stable"))

	// The mock fails the test on files deleted before.
	s.files.EXPECT().DeleteVersion(mock.Anything, repositoryID, "stable", versions[0]).Return(errDB).Once()
	s.files.EXPECT().DeleteVersion(mock.Anything, repositoryID, "stable", versions[1]).Return(nil).Once()
	require.Len(t, s.committed, 1)
	s.committed[0](t.Context())
	entries := loggertest.Entries(t, s.logs)
	require.Len(t, entries, 1)
	assert.Equal(t, "ERROR", entries[0]["level"])
	assert.Equal(t, versions[0].String(), entries[0]["version_id"])
	assert.Equal(t, errDB.Error(), entries[0]["error"])
}

func TestIndexService_RemoveDistribution_TranslatesErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		expect func(s *testService, cause error)
		cause  error
		want   error
	}{
		"distribution not found": {
			expect: func(s *testService, cause error) {
				s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(nil, cause)
			},
			cause: repository.ErrDistributionNotFound, want: ErrDistributionNotFound,
		},
		"versions fail": {
			expect: func(s *testService, cause error) {
				s.repo.EXPECT().Lock(mock.Anything, repositoryID, []string{"stable"}).Return(nil, nil)
				s.repo.EXPECT().ListVersionIDs(mock.Anything, repositoryID, "stable").Return(nil, cause)
			},
			cause: errDB, want: errDB,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newTestService(t)
			tt.expect(s, tt.cause)

			err := s.RemoveDistribution(t.Context(), repositoryID, "stable")

			servicetest.AssertTranslated(t, err, tt.want, tt.cause)
			assert.Empty(t, s.committed)
		})
	}
}
