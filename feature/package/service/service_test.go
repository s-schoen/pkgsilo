package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"pkgsilo/core/authz"
	authzmocks "pkgsilo/core/authz/mocks"
	dbmocks "pkgsilo/core/database/mocks"
	"pkgsilo/core/packagefile"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/package/repository"
	"pkgsilo/feature/package/repository/mocks"
	repositoryservice "pkgsilo/feature/repository/service"
	"pkgsilo/test/loggertest"
	"pkgsilo/test/packagetest"
	"pkgsilo/test/servicetest"
	"pkgsilo/test/telemetrytest"
)

const maxSize = 1 << 20

var (
	now          = time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)
	actor        = uuid.MustParse("6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	repositoryID = uuid.MustParse("0b6d7c1e-2f3a-4b5c-9d6e-7f8091a2b3c4")

	// publisher published stored into testing at publishedAt.
	publisher   = uuid.MustParse("7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d")
	publishedAt = now.Add(-time.Minute)
	// attribution is that of what actor publishes.
	attribution = repository.Attribution{CreatedBy: actor, CreatedAt: now}

	// stored is a record as the repository returns it, with a distinct value in every field.
	stored = repository.Record{
		ID:           uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"),
		RepositoryID: repositoryID,
		Name:         "hello",
		Version:      "1:2.10-3",
		Architecture: "amd64",
		Filename:     "hello_2.10-3_amd64.deb",
		Size:         1234,
		SHA256:       strings.Repeat("ab", 32),
		Summary:      "Says hello",
		Description:  "Says hello\nto the world.",
		Maintainer:   "Jane Doe <jane@example.com>",
		Homepage:     "https://example.com/hello",
		CreatedBy:    uuid.MustParse("2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"),
		CreatedAt:    now.Add(-time.Hour),
		// One of the distributions of the repository, which distributions names.
		Distributions: []string{"testing"},
		Publications: []repository.Publication{
			{Distribution: "testing", CreatedBy: &publisher, CreatedAt: &publishedAt},
		},
	}
	// distributions are the names of the distributions of the repository that the actor may read.
	distributions = []string{"stable", "testing"}
	// storedPackage is stored, translated to the domain model, with every field visible.
	storedPackage = Package{
		ID:            stored.ID,
		Name:          authz.Visible("hello"),
		Version:       authz.Visible("1:2.10-3"),
		Architecture:  authz.Visible("amd64"),
		Filename:      authz.Visible("hello_2.10-3_amd64.deb"),
		Size:          authz.Visible(int64(1234)),
		SHA256:        authz.Visible(stored.SHA256),
		Summary:       authz.Visible("Says hello"),
		Description:   authz.Visible("Says hello\nto the world."),
		Maintainer:    authz.Visible("Jane Doe <jane@example.com>"),
		Homepage:      authz.Visible("https://example.com/hello"),
		Distributions: authz.Visible([]string{"testing"}),
		Publications: authz.Visible([]Publication{
			{Distribution: "testing", CreatedBy: &publisher, CreatedAt: &publishedAt},
		}),
		CreatedBy:      authz.Visible(stored.CreatedBy),
		CreatedAt:      authz.Visible(stored.CreatedAt),
		AllowedActions: authz.AllowedActions(actions.Allowable()),
	}
	// storedResource is stored as a resource of decisions.
	storedResource = authz.Resource{
		Type: "Package", ID: stored.ID, Parent: &authz.Parent{Type: "Repository", ID: repositoryID},
		Attributes: map[string]string{"name": "hello", "version": "1:2.10-3", "architecture": "amd64"},
	}

	createAction           = authz.NewAction("package:create")
	readDependenciesAction = authz.NewAction("package:readDependencies", "read")
	downloadAction         = authz.NewAction("package:download", "read")
	publishAction          = authz.NewAction("package:publish").WithContext("distribution")
	unpublishAction        = authz.NewAction("package:unpublish").WithContext("distribution")

	errDB = errors.New("connection refused")
)

// testService is a service under test with its mocks.
type testService struct {
	*packageService

	t            *testing.T
	repo         *mocks.MockPackageRepository
	files        *mocks.MockFileRepository
	repositories *MockRepositories
	indexer      *MockIndexer
	recorder     *telemetrytest.Recorder
	logs         *bytes.Buffer
	// limits are the limits of versions of the repository's distributions, none by default.
	limits map[string]int

	// committed and rolledBack are the hooks that the service registered with the transactor.
	committed, rolledBack []func(context.Context)
}

// newTestServiceWith returns a service on mocks, which fail a test that they aren't expected to be called in, but
// for a transactor that runs fn with a context that inTx matches, and keeps the hooks.
func newTestServiceWith(t *testing.T, authorizer authz.Authorizer) *testService {
	t.Helper()

	s := &testService{
		t: t, repo: mocks.NewMockPackageRepository(t), files: mocks.NewMockFileRepository(t),
		repositories: NewMockRepositories(t), indexer: NewMockIndexer(t), recorder: telemetrytest.New(t),
	}
	logger, logs := loggertest.NewJSON()
	s.logs = logs
	tx := dbmocks.NewMockTransactor(t)
	svc, ok := NewPackageService(s.repo, s.files,
		Dependencies{Transactor: tx, Repositories: s.repositories, Indexer: s.indexer}, authorizer,
		packagefile.NewParser(tracenoop.NewTracerProvider()), maxSize, logger,
		s.recorder.MeterProvider()).(*packageService)
	require.True(t, ok)
	svc.now = func() time.Time { return now }
	s.packageService = svc
	s.repositories.EXPECT().VersionLimits(inTx, repositoryID, mock.Anything).RunAndReturn(
		func(context.Context, uuid.UUID, []string) (map[string]int, error) { return s.limits, nil }).Maybe()

	tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error {
			return fn(context.WithValue(ctx, txKey{}, true))
		}).Maybe()
	tx.EXPECT().AfterCommit(inTx, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		s.committed = append(s.committed, fn)
	}).Maybe()
	tx.EXPECT().AfterRollback(inTx, mock.Anything).Run(func(_ context.Context, fn func(context.Context)) {
		s.rolledBack = append(s.rolledBack, fn)
	}).Maybe()

	return s
}

// txKey is the key of the value that the test transactor puts into the context of fn.
type txKey struct{}

// inTx matches the context of a call in the test transactor's transaction.
var inTx = mock.MatchedBy(func(ctx context.Context) bool { return ctx.Value(txKey{}) != nil })

// commit runs the hooks that the service registered to run after a commit.
func (s *testService) commit() {
	for _, fn := range s.committed {
		fn(s.t.Context())
	}
}

// rollback runs the hooks that the service registered to run after a rollback.
func (s *testService) rollback() {
	for _, fn := range s.rolledBack {
		fn(s.t.Context())
	}
}

// logged returns the records that the service logged, without their times.
func (s *testService) logged() []map[string]any {
	s.t.Helper()

	return loggertest.Untimed(s.t, s.logs)
}

// logLine returns the record that the service logs for a change that actor made to the package of rec, with the
// further attribute.
func logLine(msg string, rec repository.Record, key string, value any) map[string]any {
	return map[string]any{
		"level": "INFO", "msg": msg, "identity_id": actor.String(),
		"repository_id": rec.RepositoryID.String(), "package_id": rec.ID.String(),
		"name": rec.Name, "version": rec.Version, "architecture": rec.Architecture, key: value,
	}
}

// newDeciding returns an authorizer that answers actor's requests with a mock decider.
func newDeciding(t *testing.T) (*authzmocks.MockAuthorizer, *authzmocks.MockDecider) {
	t.Helper()

	authorizer := authzmocks.NewMockAuthorizer(t)
	decider := authzmocks.NewMockDecider(t)
	authorizer.EXPECT().For(mock.Anything, actor).Return(decider, nil)

	return authorizer, decider
}

// expectFormat makes the repositories answer with the format of the repository.
func (s *testService) expectFormat(format string) {
	s.repositories.EXPECT().Format(mock.Anything, actor, repositoryID).Return(format, nil)
}

// expectDistributions makes the repositories answer that the actor may read the distributions with the names.
func (s *testService) expectDistributions(names ...string) {
	s.repositories.EXPECT().DistributionNames(mock.Anything, actor, repositoryID).Return(names, nil)
}

// in returns the action, package:publish or package:unpublish, with the distribution as its context.
func in(action authz.Action, distribution string) authz.Action {
	return action.With(authz.Context{"distribution": distribution})
}

// expectReadable makes the repository a readable deb repository that returns stored, and the decider allow
// reading stored.
func (s *testService) expectReadable(decider *authzmocks.MockDecider) {
	s.expectFormat(packagefile.FormatDeb)
	s.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
}

// receivedFile is the file that the mock file repository received in Put, and whether it was discarded.
type receivedFile struct {
	packageID uuid.UUID
	content   []byte
	discarded bool
}

// expectPut lets the file repository receive a file, which it returns from Open, and record it. Its discard
// fails with discardErr.
func (s *testService) expectPut(discardErr error) *receivedFile {
	received := &receivedFile{}
	s.files.EXPECT().Put(mock.Anything, repositoryID, mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, _, packageID uuid.UUID, r io.Reader) (func(context.Context) error, error) {
			content, err := io.ReadAll(r)
			if err != nil {
				return nil, err
			}
			received.packageID, received.content = packageID, content
			return func(context.Context) error {
				received.discarded = true
				return discardErr
			}, nil
		}).Maybe()
	s.files.EXPECT().Open(mock.Anything, repositoryID, mock.Anything).RunAndReturn(
		func(_ context.Context, _, packageID uuid.UUID) (repository.File, error) {
			assert.Equal(s.t, received.packageID, packageID, "the file opened is the one received")
			return newFile(received.content), nil
		}).Maybe()

	return received
}

// file is a repository.File in memory.
type file struct {
	*bytes.Reader

	closed bool
}

func newFile(content []byte) *file {
	return &file{Reader: bytes.NewReader(content)}
}

func (f *file) Close() error {
	f.closed = true
	return nil
}

// expectFullAccess makes the decider allow reading the resource, every field of it and every action on it, once
// each.
func expectFullAccess(decider *authzmocks.MockDecider, resource any) {
	decider.EXPECT().Can(actions.Read(), resource).Return(true, nil).Once()
	servicetest.ExpectAllowedActions(decider, actions, resource, actions.Allowable()...)
	for _, action := range actions.ReadFields().Actions() {
		decider.EXPECT().Can(action, resource).Return(true, nil).Once()
	}
}

// isHello matches a resource of a package named hello in the repository.
func isHello() any {
	return mock.MatchedBy(func(resource authz.Resource) bool {
		return resource.Type == "Package" && resource.Parent != nil && resource.Parent.ID == repositoryID &&
			resource.Attributes["name"] == "hello"
	})
}

func sha256Hex(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// assertUploads asserts the upload counts of the service's metrics, by format and outcome.
func assertUploads(t *testing.T, s *testService, format string, o outcome) {
	t.Helper()
	points := s.recorder.SumPoints[int64](t, "pkgsilo.package.uploads")
	require.Len(t, points, 1)
	assert.Equal(t, int64(1), points[0].Value)
	assert.Equal(t, attribute.NewSet(
		attribute.String("pkgsilo.package.format", format), attribute.String("pkgsilo.package.outcome", string(o)),
	), points[0].Attributes)
}

func TestPackageService_Upload(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		format string
		file   []byte
		want   repository.Record
	}{
		"deb": {
			format: packagefile.FormatDeb,
			file: packagetest.Deb{Name: "hello", Version: "0:2.10-3", Architecture: "amd64", Fields: []packagetest.Field{
				{Name: "Maintainer", Value: "Jane Doe <jane@example.com>"},
				{Name: "Homepage", Value: "https://example.com/hello"},
				{Name: "Description", Value: "Says hello\n to the world."},
			}}.Build(t),
			want: repository.Record{
				Name: "hello", Version: "2.10-3", Architecture: "amd64", Filename: "hello_2.10-3_amd64.deb",
				Summary: "Says hello", Description: "to the world.", Maintainer: "Jane Doe <jane@example.com>",
				Homepage: "https://example.com/hello",
			},
		},
		"rpm": {
			format: packagefile.FormatRPM,
			file: packagetest.Rpm{
				Name: "hello", Epoch: new(uint32(1)), Version: "2.10", Release: "3", Architecture: "x86_64",
				Summary: "Says hello", Description: "To the world.", Packager: "Jane Doe <jane@example.com>",
				URL: "https://example.com/hello",
			}.Build(t),
			want: repository.Record{
				Name: "hello", Version: "1:2.10-3", Architecture: "x86_64", Filename: "hello-2.10-3.x86_64.rpm",
				Summary: "Says hello", Description: "To the world.", Maintainer: "Jane Doe <jane@example.com>",
				Homepage: "https://example.com/hello",
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(tt.format)
			received := svc.expectPut(nil)
			decider.EXPECT().Can(createAction, isHello()).Return(true, nil).Once()
			svc.expectDistributions(distributions...)
			expectFullAccess(decider, isHello())
			var inserted repository.Record
			svc.repo.EXPECT().Insert(mock.Anything, servicetest.Capture(&inserted)).
				RunAndReturn(func(_ context.Context, rec repository.Record) (repository.Record, error) {
					return rec, nil
				})

			got, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(tt.file), nil)
			require.NoError(t, err)

			want := tt.want
			want.ID, want.RepositoryID = received.packageID, repositoryID
			want.Size, want.SHA256 = int64(len(tt.file)), sha256Hex(tt.file)
			want.CreatedBy, want.CreatedAt = actor, now
			assert.Equal(t, want, inserted)
			assert.Equal(t, tt.file, received.content)
			assert.False(t, received.discarded)
			assert.True(t, got.Created)
			assert.Equal(t, toPackage(want, authzAll(distributions, nil)), got.Package)
			assertUploads(t, svc, tt.format, outcomeCreated)
			logged := svc.logged()
			require.Len(t, logged, 1)
			assert.Equal(t, "uploaded package", logged[0]["msg"])
			assert.Equal(t, received.packageID.String(), logged[0]["package_id"])
			assert.Equal(t, want.Version, logged[0]["version"])
			sizes := svc.recorder.HistogramPoints[int64](t, "pkgsilo.package.upload.size")
			require.Len(t, sizes, 1)
			assert.Equal(t, int64(len(tt.file)), sizes[0].Sum)
		})
	}
}

// authzAll returns the access of an actor that may read every field and do every action, for a package
// published in the distributions of published, in a repository with those of names.
func authzAll(names, published []string) authz.Access {
	decider := authz.AllowAll()
	d, _ := decider.For(context.Background(), actor)
	access, _ := actions.AccessWith(d, storedResource, hintContexts(names, published))
	return access
}

// TestPackageService_Upload_Existing checks that an upload of the same bytes as a package that the repository
// has returns that package, not created, and discards the file received.
func TestPackageService_Upload_Existing(t *testing.T) {
	t.Parallel()
	content := packagetest.NewDeb("hello", "1:2.10-3", "amd64").Build(t)
	existing := stored
	existing.SHA256 = sha256Hex(content)
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	decider.EXPECT().Can(createAction, isHello()).Return(true, nil).Once()
	svc.expectDistributions(distributions...)
	newPackage := mock.MatchedBy(func(resource authz.Resource) bool { return resource.ID != stored.ID })
	expectFullAccess(decider, newPackage)
	svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repository.ErrDuplicate)
	svc.repo.EXPECT().GetByIdentity(mock.Anything, repositoryID, "hello", "1:2.10-3", "amd64").Return(existing, nil)
	existingResource := storedResource
	expectFullAccess(decider, existingResource)

	got, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(content), nil)
	require.NoError(t, err)

	assert.False(t, got.Created)
	want := storedPackage
	want.SHA256 = authz.Visible(existing.SHA256)
	assert.Equal(t, want, got.Package)
	assert.True(t, received.discarded)
	assertUploads(t, svc, packagefile.FormatDeb, outcomeExisting)
}

// TestPackageService_Upload_Conflict checks that an upload of other bytes than a package of the repository with
// the same name, version and architecture fails and discards the file received, also when the package was
// deleted in between.
func TestPackageService_Upload_Conflict(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		existing repository.Record
		err      error
	}{
		"other bytes":             {existing: stored},
		"deleted in the meantime": {err: repository.ErrNotFound},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			content := packagetest.NewDeb("hello", "1:2.10-3", "amd64").Build(t)
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			received := svc.expectPut(nil)
			decider.EXPECT().Can(createAction, isHello()).Return(true, nil).Once()
			svc.expectDistributions(distributions...)
			expectFullAccess(decider, isHello())
			svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repository.ErrDuplicate)
			svc.repo.EXPECT().GetByIdentity(mock.Anything, repositoryID, "hello", "1:2.10-3", "amd64").
				Return(tt.existing, tt.err)

			_, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(content), nil)

			require.ErrorIs(t, err, ErrPackageExists)
			assert.True(t, received.discarded)
			assertUploads(t, svc, packagefile.FormatDeb, outcomeConflict)
		})
	}
}

// TestPackageService_Upload_Invalid checks that a file that isn't a valid package of the repository's format
// fails with the reason, before any decision, and is discarded.
func TestPackageService_Upload_Invalid(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		format     string
		content    []byte
		wantReason string
	}{
		"rpm into deb": {
			format: packagefile.FormatDeb, content: packagetest.NewRpm("hello", "1.0", "1", "noarch").Build(t),
			wantReason: "invalid deb package",
		},
		"deb into rpm": {
			format: packagefile.FormatRPM, content: packagetest.NewDeb("hello", "1.0", "all").Build(t),
			wantReason: "invalid rpm package",
		},
		"bad name": {
			format: packagefile.FormatDeb, content: packagetest.NewDeb("Hello_World", "1.0", "all").Build(t),
			wantReason: "Hello_World",
		},
		"empty": {format: packagefile.FormatDeb, content: nil, wantReason: "invalid deb package"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, _ := newDeciding(t)
			// The mocks fail the test on a decision or a write.
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(tt.format)
			received := svc.expectPut(nil)

			_, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(tt.content), nil)

			require.ErrorIs(t, err, ErrInvalidPackage)
			invalid, ok := errors.AsType[*InvalidPackageError](err)
			require.True(t, ok)
			assert.Contains(t, invalid.Reason, tt.wantReason)
			assert.True(t, received.discarded)
			assertUploads(t, svc, tt.format, outcomeInvalid)
		})
	}
}

// TestPackageService_Upload_TooLarge checks that a body larger than the largest package fails before any
// decision, and that one of exactly that size is received.
func TestPackageService_Upload_TooLarge(t *testing.T) {
	t.Parallel()
	authorizer, _ := newDeciding(t)
	// The mocks fail the test on a decision or a write.
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	svc.files.EXPECT().Put(mock.Anything, repositoryID, mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, _, _ uuid.UUID, r io.Reader) (func(context.Context) error, error) {
			_, err := io.ReadAll(r)
			return nil, err
		})

	_, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(make([]byte, maxSize+1)), nil)

	require.ErrorIs(t, err, ErrPackageTooLarge)
	assertUploads(t, svc, packagefile.FormatDeb, outcomeInvalid)
}

func TestLimitedReader(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		size    int
		wantErr error
	}{
		"empty":           {size: 0},
		"below the limit": {size: 9},
		"at the limit":    {size: 10},
		"past the limit":  {size: 11, wantErr: errTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := io.ReadAll(&limitedReader{r: bytes.NewReader(make([]byte, tt.size)), n: 10})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Len(t, got, tt.size)
		})
	}
}

// TestPackageService_Upload_Denied checks that an upload that the actor may not create fails, without writing
// anything, and discards the file received.
func TestPackageService_Upload_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on another decision or a write.
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	decider.EXPECT().Can(createAction, isHello()).Return(false, nil)

	_, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), nil)

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.True(t, received.discarded)
	assertUploads(t, svc, packagefile.FormatDeb, outcomeDenied)
}

// TestPackageService_Upload_Unreadable checks that a new package that the actor may create but not read is
// returned with only its ID.
func TestPackageService_Upload_Unreadable(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	decider.EXPECT().Can(createAction, isHello()).Return(true, nil)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(actions.Read(), isHello()).Return(false, nil)
	svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, rec repository.Record) (repository.Record, error) { return rec, nil })

	got, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), nil)
	require.NoError(t, err)

	assert.Equal(t, Package{ID: received.packageID}, got.Package)
	assert.True(t, got.Created)
}

// TestPackageService_Upload_RepositoryHidden checks that an upload to a repository that the actor may not read
// fails like one to a missing repository, without reading the body.
func TestPackageService_Upload_RepositoryHidden(t *testing.T) {
	t.Parallel()
	authorizer, _ := newDeciding(t)
	// The mocks fail the test on a decision or on a received file.
	svc := newTestServiceWith(t, authorizer)
	svc.repositories.EXPECT().Format(mock.Anything, actor, repositoryID).
		Return("", repositoryservice.ErrRepositoryNotFound)
	body := &countingReader{}

	_, err := svc.Upload(t.Context(), actor, repositoryID, body, []string{"stable"})

	servicetest.AssertTranslated(t, err, ErrRepositoryNotFound, repositoryservice.ErrRepositoryNotFound)
	assert.Zero(t, body.reads)
}

// countingReader counts its reads, and holds nothing.
type countingReader struct {
	reads int
}

func (r *countingReader) Read([]byte) (int, error) {
	r.reads++
	return 0, io.EOF
}

// TestPackageService_Upload_DiscardFails checks that a file that can't be discarded is logged and doesn't
// change the answer.
func TestPackageService_Upload_DiscardFails(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	logger, logs := loggertest.NewJSON()
	svc.logger = logger
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(errDB)
	decider.EXPECT().Can(createAction, isHello()).Return(false, nil)

	_, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), nil)

	require.ErrorIs(t, err, authz.ErrDenied)
	require.NotErrorIs(t, err, errDB)
	entries := loggertest.Entries(t, logs)
	require.Len(t, entries, 1)
	assert.Equal(t, "ERROR", entries[0]["level"])
	assert.Equal(t, received.packageID.String(), entries[0]["package_id"])
	assert.Equal(t, errDB.Error(), entries[0]["error"])
}

func TestPackageService_Get(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	svc.expectDistributions(distributions...)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, actions.ReadFields().Fields()...)
	servicetest.ExpectAllowedActions(decider, actions, storedResource, actions.Allowable()...)

	got, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, storedPackage, got)
}

// TestPackageService_Get_HiddenFields checks that only the fields that the actor may read are visible, and the
// ID always, and that only the actions that it may do are allowed.
func TestPackageService_Get_HiddenFields(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	svc.expectDistributions(distributions...)
	servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, "name", "version")
	servicetest.ExpectAllowedActions(decider, actions, storedResource, "package:download")

	got, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, Package{
		ID:             stored.ID,
		Name:           authz.Visible("hello"),
		Version:        authz.Visible("1:2.10-3"),
		AllowedActions: authz.AllowedActions{"package:download"},
	}, got)
}

// TestPackageService_Get_HiddenPublications checks that the publications, which name the distributions, are visible
// only to an actor that may read both.
func TestPackageService_Get_HiddenPublications(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		readable []string
		want     Package
	}{
		"publications without distributions": {readable: []string{"publications"}},
		"distributions without publications": {
			readable: []string{"distributions"}, want: Package{Distributions: storedPackage.Distributions},
		},
		"both": {
			readable: []string{"distributions", "publications"},
			want:     Package{Distributions: storedPackage.Distributions, Publications: storedPackage.Publications},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			svc.expectDistributions(distributions...)
			servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource, tt.readable...)
			servicetest.ExpectAllowedActions(decider, actions, storedResource)

			got, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)
			require.NoError(t, err)

			tt.want.ID, tt.want.AllowedActions = stored.ID, authz.AllowedActions{}
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPackageService_Dependencies checks that the dependencies come from the package's file, with no decision but the
// package's read and package:readDependencies, and that reading them doesn't count as an upload.
func TestPackageService_Dependencies(t *testing.T) {
	t.Parallel()
	deb := packagetest.NewDeb("hello", "1.0", "amd64")
	deb.Fields = append(deb.Fields,
		packagetest.Field{Name: "Provides", Value: "greeter"},
		packagetest.Field{Name: "Depends", Value: "libc6 (>= 2.34), default-mta | mail-transport-agent"})
	tests := map[string]struct {
		deb  packagetest.Deb
		want []DependencyGroup
	}{
		"some": {deb: deb, want: []DependencyGroup{
			{Kind: "depends", Items: []string{"libc6 (>= 2.34)", "default-mta | mail-transport-agent"}},
			{Kind: "provides", Items: []string{"greeter"}},
		}},
		"none": {deb: packagetest.NewDeb("hello", "1.0", "amd64"), want: []DependencyGroup{}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision.
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			decider.EXPECT().Can(readDependenciesAction, storedResource).Return(true, nil)
			content := newFile(tt.deb.Build(t))
			svc.files.EXPECT().Open(mock.Anything, repositoryID, stored.ID).Return(content, nil)

			got, err := svc.Dependencies(t.Context(), actor, repositoryID, stored.ID)
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
			assert.True(t, content.closed)
			_, counted := svc.recorder.Metric(t, "pkgsilo.package.uploads")
			assert.False(t, counted)
			_, sized := svc.recorder.Metric(t, "pkgsilo.package.upload.size")
			assert.False(t, sized)
		})
	}
}

// TestPackageService_Dependencies_Broken checks that a stored file that can't be parsed is an unexpected error, not
// the *InvalidPackageError of an upload.
func TestPackageService_Dependencies_Broken(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	decider.EXPECT().Can(readDependenciesAction, storedResource).Return(true, nil)
	content := newFile([]byte("broken"))
	svc.files.EXPECT().Open(mock.Anything, repositoryID, stored.ID).Return(content, nil)

	_, err := svc.Dependencies(t.Context(), actor, repositoryID, stored.ID)

	require.ErrorIs(t, err, packagefile.ErrInvalid)
	_, invalid := errors.AsType[*InvalidPackageError](err)
	assert.False(t, invalid)
	assert.True(t, content.closed)
}

func TestPackageService_Dependencies_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test if the file is opened.
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	decider.EXPECT().Can(readDependenciesAction, storedResource).Return(false, nil)

	_, err := svc.Dependencies(t.Context(), actor, repositoryID, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.NotErrorIs(t, err, ErrPackageNotFound)
}

// TestDependencyKinds pins the names, which are part of the API.
func TestDependencyKinds(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{
		"preDepends", "depends", "requires", "recommends", "suggests", "supplements", "enhances", "breaks",
		"conflicts", "replaces", "obsoletes", "provides",
	}, DependencyKinds())
}

func TestPackageService_Download(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	decider.EXPECT().Can(downloadAction, storedResource).Return(true, nil)
	content := newFile([]byte("package"))
	svc.files.EXPECT().Open(mock.Anything, repositoryID, stored.ID).Return(content, nil)

	got, err := svc.Download(t.Context(), actor, repositoryID, stored.ID)
	require.NoError(t, err)

	assert.Equal(t, Download{
		Filename: "hello_2.10-3_amd64.deb", Format: packagefile.FormatDeb, Size: int64(len("package")),
		CreatedAt: stored.CreatedAt, Content: content,
	}, got)
}

func TestPackageService_Download_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test if the file is opened.
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	decider.EXPECT().Can(downloadAction, storedResource).Return(false, nil)

	_, err := svc.Download(t.Context(), actor, repositoryID, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.NotErrorIs(t, err, ErrPackageNotFound)
}

// newRecords returns stored records whose IDs end in 1, 2, …, in order, each with the name, version and
// architecture of its spec, written as "name version architecture".
func newRecords(specs ...string) []repository.Record {
	recs := make([]repository.Record, len(specs))
	for i, spec := range specs {
		fields := strings.Fields(spec)
		recs[i] = stored
		recs[i].ID = uuid.UUID{15: byte(i + 1)}
		recs[i].Name, recs[i].Version, recs[i].Architecture = fields[0], fields[1], fields[2]
	}

	return recs
}

// lastBytes returns the last bytes of the IDs of the packages, in order.
func lastBytes(packages []Package) []byte {
	last := make([]byte, len(packages))
	for i, p := range packages {
		last[i] = p.ID[15]
	}

	return last
}

// TestPackageService_List_Order checks that packages are ordered by name, then by version newest first, as
// their format compares versions, then by architecture.
func TestPackageService_List_Order(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, format string
		specs        []string
		wantIDs      []byte
	}{
		{
			name: "deb", format: packagefile.FormatDeb,
			specs: []string{
				"hello 1.9-1 amd64", "bye 1.0 all", "hello 1.10-1 arm64", "hello 1.10-1 amd64",
				"hello 1:0.1 amd64", "hello 1.10~rc1-1 amd64",
			},
			wantIDs: []byte{2, 5, 4, 3, 6, 1},
		},
		{
			name: "rpm", format: packagefile.FormatRPM,
			specs: []string{
				"hello 1.9-1 x86_64", "hello 1.10-1 x86_64", "hello 1.10-2 noarch", "bye 2.0-1 noarch",
				"hello 1:0.1-1 x86_64",
			},
			wantIDs: []byte{4, 5, 3, 2, 1},
		},
		// Versions that compare equal are ordered by their text, the same on every request.
		{
			name: "equal versions", format: packagefile.FormatDeb,
			specs:   []string{"hello 1.00 amd64", "hello 1.0 amd64"},
			wantIDs: []byte{2, 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := newTestServiceWith(t, authz.AllowAll())
			svc.expectFormat(tt.format)
			svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return(newRecords(tt.specs...), nil)
			svc.expectDistributions(distributions...)

			got, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, 0, 50)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, lastBytes(got.Items))
			assert.False(t, got.HasMore)
		})
	}
}

// TestPackageService_List_Pages checks that pages are cut from the readable packages, in order, so that hidden
// ones neither appear nor shorten a page but the last.
func TestPackageService_List_Pages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		offset, limit int
		wantIDs       []byte
		wantHasMore   bool
	}{
		{name: "first page", offset: 0, limit: 2, wantIDs: []byte{2, 4}, wantHasMore: true},
		{name: "full last page, with hidden rows after it", offset: 2, limit: 2, wantIDs: []byte{6, 8}},
		{name: "short last page", offset: 3, limit: 2, wantIDs: []byte{8}},
		{name: "past the end", offset: 4, limit: 2, wantIDs: []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			specs := make([]string, 9)
			for i := range specs {
				specs[i] = fmt.Sprintf("pkg-%d 1.0 amd64", i+1)
			}
			svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return(newRecords(specs...), nil)
			svc.expectDistributions(distributions...)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					assert.Equal(t, "Package", resource.Type)
					assert.Equal(t, &authz.Parent{Type: "Repository", ID: repositoryID}, resource.Parent)
					return resource.ID[15]%2 == 0, nil
				},
			).Times(9)
			fieldChecks := map[byte]int{}
			decider.EXPECT().Can(mock.Anything, mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					fieldChecks[resource.ID[15]]++
					return true, nil
				},
			).Maybe()
			decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			got, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, tt.offset, tt.limit)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, lastBytes(got.Items))
			assert.Equal(t, tt.wantHasMore, got.HasMore)
			for id := range fieldChecks {
				assert.Contains(t, tt.wantIDs, id, "only the fields of the page's packages are checked")
			}
		})
	}
}

func TestPackageService_List_TranslatesRecords(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return([]repository.Record{stored}, nil)
	svc.expectDistributions(distributions...)

	got, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, pagination.Page[Package]{Items: []Package{storedPackage}}, got)
}

func TestPackageService_List_Empty(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return([]repository.Record{}, nil)
	svc.expectDistributions(distributions...)

	got, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, 0, 10)
	require.NoError(t, err)

	assert.Empty(t, got.Items)
	assert.False(t, got.HasMore)
}

// TestPackageService_List_Filters checks that each filter keeps only the packages with its value, and only those
// whose package and filtered field the actor may read. It checks the field of every readable package, so that the
// time it takes doesn't reveal whether the value exists.
func TestPackageService_List_Filters(t *testing.T) {
	t.Parallel()
	readName := authz.NewAction("package:read:name", "read", "package:readFields")
	readArchitecture := authz.NewAction("package:read:architecture", "read", "package:readFields")
	specs := []string{"hello 1.0 amd64", "hello 1.0 arm64", "bye 1.0 amd64", "hello 2.0 amd64", "hello 3.0 amd64"}
	tests := []struct {
		name   string
		filter ListFilter
		// readable are the last bytes of the IDs of the packages that the actor may read, and fieldReadable
		// those whose filtered fields it may read.
		readable, fieldReadable []byte
		wantIDs                 []byte
	}{
		{
			name: "name", filter: ListFilter{Name: new("hello")},
			readable: []byte{1, 2, 3, 4}, fieldReadable: []byte{1, 2, 3, 4}, wantIDs: []byte{4, 1, 2},
		},
		{
			name: "architecture", filter: ListFilter{Architecture: new("amd64")},
			readable: []byte{1, 2, 3, 4}, fieldReadable: []byte{1, 2, 3, 4}, wantIDs: []byte{3, 4, 1},
		},
		{
			name: "both", filter: ListFilter{Name: new("hello"), Architecture: new("amd64")},
			readable: []byte{1, 2, 3, 4}, fieldReadable: []byte{1, 2, 3, 4}, wantIDs: []byte{4, 1},
		},
		{
			name: "no match", filter: ListFilter{Name: new("nope")},
			readable: []byte{1, 2, 3, 4}, fieldReadable: []byte{1, 2, 3, 4}, wantIDs: []byte{},
		},
		{
			name: "hidden field", filter: ListFilter{Name: new("hello")},
			readable: []byte{1, 2, 3, 4}, fieldReadable: []byte{2, 3}, wantIDs: []byte{2},
		},
		{
			name: "hidden package", filter: ListFilter{Architecture: new("amd64")},
			readable: []byte{1, 2, 3}, fieldReadable: []byte{1, 2, 3, 4, 5}, wantIDs: []byte{3, 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return(newRecords(specs...), nil)
			svc.expectDistributions(distributions...)
			decider.EXPECT().Can(actions.Read(), mock.Anything).RunAndReturn(
				func(_ authz.Action, resource authz.Resource) (bool, error) {
					return slices.Contains(tt.readable, resource.ID[15]), nil
				},
			)
			fieldChecks := map[string][]byte{}
			for _, action := range []authz.Action{readName, readArchitecture} {
				decider.EXPECT().Can(action, mock.Anything).RunAndReturn(
					func(action authz.Action, resource authz.Resource) (bool, error) {
						fieldChecks[action.Name()] = append(fieldChecks[action.Name()], resource.ID[15])
						return slices.Contains(tt.fieldReadable, resource.ID[15]), nil
					},
				).Maybe()
			}
			// The page's own field reads and hints.
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
			decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			got, err := svc.List(t.Context(), actor, repositoryID, tt.filter, 0, 50)
			require.NoError(t, err)

			assert.Equal(t, tt.wantIDs, lastBytes(got.Items))
			// Before the page, the first filter checks every readable package.
			first := readName
			if tt.filter.Name == nil {
				first = readArchitecture
			}
			assert.Subset(t, fieldChecks[first.Name()], tt.readable)
		})
	}
}

// TestPackageService_List_InvalidVersion checks that a stored version that doesn't parse fails the list, rather
// than ordering it anywhere.
func TestPackageService_List_InvalidVersion(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatRPM)
	svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return(newRecords("hello 1.0 x86_64"), nil)

	_, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, 0, 10)

	assert.ErrorIs(t, err, packagefile.ErrInvalid)
}

// TestPackageService_List_HiddenRepository checks that a repository that the actor may not read is reported like
// a missing one, before any package is read.
func TestPackageService_List_HiddenRepository(t *testing.T) {
	t.Parallel()
	authorizer, _ := newDeciding(t)
	// The mocks fail the test on any decision or read of a package.
	svc := newTestServiceWith(t, authorizer)
	svc.repositories.EXPECT().Format(mock.Anything, actor, repositoryID).
		Return("", fmt.Errorf("get repository format: %w", repositoryservice.ErrRepositoryNotFound))

	_, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, 0, 10)

	servicetest.AssertTranslated(t, err, ErrRepositoryNotFound, repositoryservice.ErrRepositoryNotFound)
}

func TestPackageService_List_Fails(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return(nil, errDB)

	_, err := svc.List(t.Context(), actor, repositoryID, ListFilter{}, 0, 10)

	assert.ErrorIs(t, err, errDB)
}

// TestPackageService_Delete checks that a delete locks every index of the repository, reads the package again
// under the locks, deletes its record and rebuilds the distributions that held it then, all in the transaction, and
// deletes its file only once the transaction committed.
func TestPackageService_Delete(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	decider.EXPECT().Can(actions.Read(), storedResource).Return(true, nil)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(true, nil)
	// Published into stable as well since it was read.
	current := stored
	current.Distributions = []string{"stable", "testing"}
	mock.InOrder(
		svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil).Once(),
		svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil).Once(),
		svc.repo.EXPECT().Get(inTx, repositoryID, stored.ID).Return(current, nil).Once(),
		svc.repo.EXPECT().Delete(inTx, repositoryID, stored.ID).Return(nil).Once(),
		svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable", "testing"}).Return(nil).Once(),
	)

	require.NoError(t, svc.Delete(t.Context(), actor, repositoryID, stored.ID))
	assert.Equal(t, []map[string]any{
		logLine("deleted package", stored, "distributions", []any{"stable", "testing"}),
	}, svc.logged())

	// The mock fails the test on a file deleted before.
	svc.files.EXPECT().Delete(mock.Anything, repositoryID, stored.ID).Return(nil).Once()
	svc.commit()
}

// TestPackageService_Delete_RebuildFails checks that a delete whose rebuild fails, such as for an expired key,
// fails and keeps the file.
func TestPackageService_Delete_RebuildFails(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
	svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil)
	svc.repo.EXPECT().Delete(inTx, repositoryID, stored.ID).Return(nil)
	svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"testing"}).Return(&SigningKeyExpiredError{})

	err := svc.Delete(t.Context(), actor, repositoryID, stored.ID)

	require.ErrorIs(t, err, ErrSigningKeyExpired)
	assert.Empty(t, svc.logged(), "the delete was rolled back")
	// The mock fails the test on a file deleted.
	svc.rollback()
}

func TestPackageService_Delete_Denied(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test if anything is deleted.
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	decider.EXPECT().Can(actions.Delete(), storedResource).Return(false, nil)

	err := svc.Delete(t.Context(), actor, repositoryID, stored.ID)

	require.ErrorIs(t, err, authz.ErrDenied)
	assert.NotErrorIs(t, err, ErrPackageNotFound)
}

// TestPackageService_Delete_FileFails checks that a file that can't be deleted is logged and doesn't fail the
// delete, since the package is gone.
func TestPackageService_Delete_FileFails(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
	svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil)
	svc.repo.EXPECT().Delete(inTx, repositoryID, stored.ID).Return(nil)
	svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"testing"}).Return(nil)
	svc.files.EXPECT().Delete(mock.Anything, repositoryID, stored.ID).Return(errDB)

	require.NoError(t, svc.Delete(t.Context(), actor, repositoryID, stored.ID))
	svc.commit()

	assert.Equal(t, []map[string]any{
		logLine("deleted package", stored, "distributions", []any{"testing"}),
		{
			"level": "ERROR", "msg": "the file of a deleted package is left behind", "error": errDB.Error(),
			"repository_id": repositoryID.String(), "package_id": stored.ID.String(),
		},
	}, svc.logged())
}

func TestRepositoryFiles_RemoveRepositoryFiles(t *testing.T) {
	t.Parallel()
	files := mocks.NewMockFileRepository(t)
	files.EXPECT().DeleteRepository(mock.Anything, repositoryID).Return(nil).Once()
	removed := NewRepositoryFiles(files)

	require.NoError(t, removed.RemoveRepositoryFiles(t.Context(), repositoryID))

	files.EXPECT().DeleteRepository(mock.Anything, repositoryID).Return(errDB).Once()
	assert.ErrorIs(t, removed.RemoveRepositoryFiles(t.Context(), repositoryID), errDB)
}

// calls returns a call of every method on stored.
func calls(t *testing.T) map[string]func(*packageService) error {
	t.Helper()

	return map[string]func(*packageService) error{
		"get": func(svc *packageService) error {
			_, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)
			return err
		},
		"dependencies": func(svc *packageService) error {
			_, err := svc.Dependencies(t.Context(), actor, repositoryID, stored.ID)
			return err
		},
		"download": func(svc *packageService) error {
			_, err := svc.Download(t.Context(), actor, repositoryID, stored.ID)
			return err
		},
		"delete": func(svc *packageService) error {
			return svc.Delete(t.Context(), actor, repositoryID, stored.ID)
		},
		"publish": func(svc *packageService) error {
			return svc.Publish(t.Context(), actor, repositoryID, stored.ID, "stable")
		},
		"unpublish": func(svc *packageService) error {
			return svc.Unpublish(t.Context(), actor, repositoryID, stored.ID, "testing")
		},
	}
}

// TestPackageService_Hidden checks that every method on a package that the actor may not read, or in a
// repository that it may not read, reports it like a missing one, before anything else is checked.
func TestPackageService_Hidden(t *testing.T) {
	t.Parallel()
	for name, call := range calls(t) {
		t.Run(name+" package", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on any other decision.
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
			decider.EXPECT().Can(actions.Read(), storedResource).Return(false, nil)

			err := call(svc.packageService)

			require.ErrorIs(t, err, ErrPackageNotFound)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
		t.Run(name+" repository", func(t *testing.T) {
			t.Parallel()
			authorizer, _ := newDeciding(t)
			// The mocks fail the test on any decision or read of a package.
			svc := newTestServiceWith(t, authorizer)
			svc.repositories.EXPECT().Format(mock.Anything, actor, repositoryID).
				Return("", fmt.Errorf("get repository format: %w", repositoryservice.ErrRepositoryNotFound))

			err := call(svc.packageService)

			servicetest.AssertTranslated(t, err, ErrRepositoryNotFound, repositoryservice.ErrRepositoryNotFound)
		})
	}
}

func TestPackageService_TranslatesRepositoryErrors(t *testing.T) {
	t.Parallel()
	type call func(t *testing.T, svc *testService, decider *authzmocks.MockDecider, repoErr error) error

	get := func(t *testing.T, svc *testService, _ *authzmocks.MockDecider, repoErr error) error {
		t.Helper()
		svc.expectFormat(packagefile.FormatDeb)
		svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(repository.Record{}, repoErr)
		_, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)
		return err
	}
	download := func(t *testing.T, svc *testService, decider *authzmocks.MockDecider, repoErr error) error {
		t.Helper()
		svc.expectReadable(decider)
		decider.EXPECT().Can(downloadAction, storedResource).Return(true, nil)
		svc.files.EXPECT().Open(mock.Anything, repositoryID, stored.ID).Return(nil, repoErr)
		_, err := svc.Download(t.Context(), actor, repositoryID, stored.ID)
		return err
	}
	dependencies := func(t *testing.T, svc *testService, decider *authzmocks.MockDecider, repoErr error) error {
		t.Helper()
		svc.expectReadable(decider)
		decider.EXPECT().Can(readDependenciesAction, storedResource).Return(true, nil)
		svc.files.EXPECT().Open(mock.Anything, repositoryID, stored.ID).Return(nil, repoErr)
		_, err := svc.Dependencies(t.Context(), actor, repositoryID, stored.ID)
		return err
	}
	deleteRecord := func(t *testing.T, svc *testService, decider *authzmocks.MockDecider, repoErr error) error {
		t.Helper()
		svc.expectReadable(decider)
		decider.EXPECT().Can(actions.Delete(), storedResource).Return(true, nil)
		svc.indexer.EXPECT().LockAll(inTx, repositoryID).Return(nil)
		svc.repo.EXPECT().Delete(inTx, repositoryID, stored.ID).Return(repoErr)
		return svc.Delete(t.Context(), actor, repositoryID, stored.ID)
	}
	// upload uploads a deb that the actor may create, and inserts it with insertErr, or puts it with repoErr
	// without one.
	upload := func(insertErr error) call {
		return func(t *testing.T, svc *testService, decider *authzmocks.MockDecider, repoErr error) error {
			t.Helper()
			svc.expectFormat(packagefile.FormatDeb)
			if insertErr == nil {
				svc.files.EXPECT().Put(mock.Anything, repositoryID, mock.Anything, mock.Anything).Return(nil, repoErr)
			} else {
				svc.expectPut(nil)
				svc.expectDistributions(distributions...)
				decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
				decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()
				svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, insertErr)
				if errors.Is(insertErr, repository.ErrDuplicate) {
					svc.repo.EXPECT().GetByIdentity(mock.Anything, repositoryID, mock.Anything, mock.Anything,
						mock.Anything).Return(repository.Record{}, repoErr)
				}
			}
			_, err := svc.Upload(t.Context(), actor, repositoryID,
				bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), nil)
			return err
		}
	}

	tests := []struct {
		name    string
		call    call
		repoErr error
		wantErr error
	}{
		{name: "get not found", call: get, repoErr: repository.ErrNotFound, wantErr: ErrPackageNotFound},
		{name: "get unexpected", call: get, repoErr: errDB, wantErr: errDB},
		// A record without its file is a lost file, answered like an unexpected error.
		{
			name: "download file not found", call: download, repoErr: repository.ErrFileNotFound,
			wantErr: repository.ErrFileNotFound,
		},
		{name: "download unexpected", call: download, repoErr: errDB, wantErr: errDB},
		{
			name: "dependencies file not found", call: dependencies, repoErr: repository.ErrFileNotFound,
			wantErr: repository.ErrFileNotFound,
		},
		{name: "dependencies unexpected", call: dependencies, repoErr: errDB, wantErr: errDB},
		// The package was deleted after it was read.
		{name: "delete not found", call: deleteRecord, repoErr: repository.ErrNotFound, wantErr: ErrPackageNotFound},
		{name: "delete unexpected", call: deleteRecord, repoErr: errDB, wantErr: errDB},
		{name: "upload put unexpected", call: upload(nil), repoErr: errDB, wantErr: errDB},
		// The repository was deleted after it was read.
		{
			name: "upload repository not found", call: upload(repository.ErrRepositoryNotFound),
			wantErr: ErrRepositoryNotFound,
		},
		{name: "upload insert unexpected", call: upload(errDB), wantErr: errDB},
		{name: "upload existing unexpected", call: upload(repository.ErrDuplicate), repoErr: errDB, wantErr: errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)

			err := tt.call(t, svc, decider, tt.repoErr)

			cause := tt.repoErr
			if cause == nil {
				cause = tt.wantErr
			}
			servicetest.AssertTranslated(t, err, tt.wantErr, cause)
		})
	}
}

// TestPackageService_AuthorizationFails checks that a failed decision fails the request, rather than being
// taken as a denial, and writes nothing.
func TestPackageService_AuthorizationFails(t *testing.T) {
	t.Parallel()
	errDecision := errors.New("policy failed")
	all := calls(t)
	all["upload"] = func(svc *packageService) error {
		_, err := svc.Upload(t.Context(), actor, repositoryID,
			bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), []string{"stable"})
		return err
	}

	for name, call := range all {
		t.Run(name+" no decider", func(t *testing.T) {
			t.Parallel()
			authorizer := authzmocks.NewMockAuthorizer(t)
			authorizer.EXPECT().For(mock.Anything, actor).Return(nil, errDecision)
			// The mocks fail the test if anything is read or written.
			svc := newTestServiceWith(t, authorizer)

			err := call(svc.packageService)

			require.ErrorIs(t, err, errDecision)
		})
		t.Run(name+" no decision", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			decider.EXPECT().Can(mock.Anything, mock.Anything).Return(false, errDecision)
			// The mocks fail the test if anything is written.
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil).Maybe()
			received := svc.expectPut(nil)

			err := call(svc.packageService)

			require.ErrorIs(t, err, errDecision)
			require.NotErrorIs(t, err, authz.ErrDenied)
			assert.Equal(t, received.content != nil, received.discarded, "a received file is discarded")
		})
	}

	// The decisions after the create was allowed, which come before the write.
	t.Run("upload no access decision", func(t *testing.T) {
		t.Parallel()
		authorizer, decider := newDeciding(t)
		decider.EXPECT().Can(createAction, mock.Anything).Return(true, nil)
		decider.EXPECT().Can(in(publishAction, "stable"), mock.Anything).Return(true, nil)
		decider.EXPECT().Can(mock.Anything, mock.Anything).Return(false, errDecision)
		// The mocks fail the test if anything is written.
		svc := newTestServiceWith(t, authorizer)
		svc.expectFormat(packagefile.FormatDeb)
		svc.expectDistributions(distributions...)
		received := svc.expectPut(nil)

		err := all["upload"](svc.packageService)

		require.ErrorIs(t, err, errDecision)
		assert.True(t, received.discarded)
	})
	// The method's own decision, after the read was allowed.
	for name, action := range map[string]authz.Action{
		"dependencies": readDependenciesAction, "download": downloadAction,
	} {
		t.Run(name+" no decision after the read", func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			decider.EXPECT().Can(action, storedResource).Return(false, errDecision)

			err := all[name](svc.packageService)

			require.ErrorIs(t, err, errDecision)
			assert.NotErrorIs(t, err, authz.ErrDenied)
		})
	}
}

// TestPackageService_Upload_Published checks that an upload into distributions decides package:publish on the new
// package for each one, once, and stores the package published into them, each once and in order.
func TestPackageService_Upload_Published(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	svc.expectDistributions("stable", "testing", "unstable")
	create := decider.EXPECT().Can(createAction, isHello()).Return(true, nil).Once()
	decider.EXPECT().Can(in(publishAction, "stable"), isHello()).Return(true, nil).Once().NotBefore(create)
	decider.EXPECT().Can(in(publishAction, "testing"), isHello()).Return(true, nil).Once().NotBefore(create)
	expectFullAccess(decider, isHello())
	var inserted repository.Record
	mock.InOrder(
		svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable", "testing"}).Return(nil).Once(),
		svc.repo.EXPECT().Insert(inTx, servicetest.Capture(&inserted)).
			RunAndReturn(func(_ context.Context, rec repository.Record) (repository.Record, error) { return rec, nil }).
			Call,
		svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable", "testing"}).Return(nil).Once(),
	)

	got, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), []string{"testing", "stable", "testing"})
	require.NoError(t, err)
	svc.commit()

	assert.Equal(t, []string{"stable", "testing"}, inserted.Distributions)
	assert.Equal(t, authz.Visible([]string{"stable", "testing"}), got.Package.Distributions)
	assert.False(t, received.discarded)
	assertUploads(t, svc, packagefile.FormatDeb, outcomeCreated)
}

// TestPackageService_Upload_RebuildFails checks that an upload whose rebuild fails, such as for an expired key,
// fails, counts no upload, and discards the file received once the transaction rolled back.
func TestPackageService_Upload_RebuildFails(t *testing.T) {
	t.Parallel()
	svc := newTestServiceWith(t, authz.AllowAll())
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	svc.expectDistributions(distributions...)
	svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil)
	svc.repo.EXPECT().Insert(inTx, mock.Anything).
		RunAndReturn(func(_ context.Context, rec repository.Record) (repository.Record, error) { return rec, nil })
	svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(&SigningKeyExpiredError{})

	_, err := svc.Upload(t.Context(), actor, repositoryID,
		bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), []string{"stable"})

	require.ErrorIs(t, err, ErrSigningKeyExpired)
	assert.False(t, received.discarded, "the file stays until the transaction rolled back")
	svc.rollback()
	assert.True(t, received.discarded)
	assert.Empty(t, svc.recorder.SumPoints[int64](t, "pkgsilo.package.uploads"))
}

// TestPackageService_Upload_NotPublishable checks that an upload into a distribution that the actor may not read
// or not publish into stores nothing, and discards the file received.
func TestPackageService_Upload_NotPublishable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// names are the distributions that the actor may read, and denied the one it may not publish into.
		names   []string
		denied  string
		wantErr error
	}{
		{name: "missing", names: []string{"stable"}, wantErr: ErrDistributionNotFound},
		{name: "hidden", names: []string{}, wantErr: ErrDistributionNotFound},
		{name: "denied", names: []string{"stable", "testing"}, denied: "testing", wantErr: authz.ErrDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on another decision or a write.
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			received := svc.expectPut(nil)
			svc.expectDistributions(tt.names...)
			decider.EXPECT().Can(createAction, isHello()).Return(true, nil)
			if tt.denied != "" {
				decider.EXPECT().Can(in(publishAction, "stable"), isHello()).Return(true, nil).Maybe()
				decider.EXPECT().Can(in(publishAction, tt.denied), isHello()).Return(false, nil)
			}

			_, err := svc.Upload(t.Context(), actor, repositoryID,
				bytes.NewReader(packagetest.NewDeb("hello", "1.0", "amd64").Build(t)), []string{"stable", "testing"})

			require.ErrorIs(t, err, tt.wantErr)
			assert.True(t, received.discarded)
		})
	}
}

// TestPackageService_Upload_ExistingPublished checks that an upload of the same bytes as a package of the
// repository publishes that package into the distributions, deciding on it rather than the new one.
func TestPackageService_Upload_ExistingPublished(t *testing.T) {
	t.Parallel()
	content := packagetest.NewDeb("hello", "1:2.10-3", "amd64").Build(t)
	existing := stored
	existing.SHA256 = sha256Hex(content)
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	received := svc.expectPut(nil)
	svc.expectDistributions("stable", "testing")
	newPackage := mock.MatchedBy(func(resource authz.Resource) bool { return resource.ID != stored.ID })
	decider.EXPECT().Can(createAction, newPackage).Return(true, nil).Once()
	decider.EXPECT().Can(in(publishAction, "stable"), newPackage).Return(true, nil).Once()
	expectFullAccess(decider, newPackage)
	svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repository.ErrDuplicate)
	svc.repo.EXPECT().GetByIdentity(mock.Anything, repositoryID, "hello", "1:2.10-3", "amd64").Return(existing, nil)
	decider.EXPECT().Can(in(publishAction, "stable"), storedResource).Return(true, nil).Once()
	expectFullAccess(decider, storedResource)
	svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil)
	svc.repo.EXPECT().Publish(inTx, repositoryID, stored.ID, []string{"stable"}, attribution).
		Return([]repository.Publication{{Distribution: "stable", CreatedBy: &actor, CreatedAt: &now}}, nil)
	svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(nil)

	got, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(content), []string{"stable"})
	require.NoError(t, err)

	assert.False(t, got.Created)
	assert.Equal(t, stored.ID, got.Package.ID)
	assert.Equal(t, authz.Visible([]string{"stable", "testing"}), got.Package.Distributions)
	assert.Equal(t, authz.Visible([]Publication{
		{Distribution: "stable", CreatedBy: &actor, CreatedAt: &now},
		{Distribution: "testing", CreatedBy: &publisher, CreatedAt: &publishedAt},
	}), got.Package.Publications)
	assert.True(t, received.discarded)
	assertUploads(t, svc, packagefile.FormatDeb, outcomeExisting)
	assert.Equal(t, []map[string]any{logLine("published package", stored, "distribution", "stable")}, svc.logged())
}

// TestPackageService_Upload_ExistingNotPublishable checks that an upload of the same bytes as a package that the
// actor may not publish fails without publishing it, and that one deleted before it's published is a conflict.
func TestPackageService_Upload_ExistingNotPublishable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		allowed     bool
		publishErr  error
		wantErr     error
		wantOutcome outcome
	}{
		{name: "denied", wantErr: authz.ErrDenied, wantOutcome: outcomeDenied},
		{
			name: "deleted in the meantime", allowed: true, publishErr: repository.ErrNotFound,
			wantErr: ErrPackageExists, wantOutcome: outcomeConflict,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			content := packagetest.NewDeb("hello", "1:2.10-3", "amd64").Build(t)
			existing := stored
			existing.SHA256 = sha256Hex(content)
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on a publish that isn't expected.
			svc := newTestServiceWith(t, authorizer)
			svc.expectFormat(packagefile.FormatDeb)
			received := svc.expectPut(nil)
			svc.expectDistributions("stable", "testing")
			decider.EXPECT().Can(in(publishAction, "stable"), storedResource).Return(tt.allowed, nil).Once()
			newPackage := mock.MatchedBy(func(resource authz.Resource) bool { return resource.ID != stored.ID })
			decider.EXPECT().Can(mock.Anything, newPackage).Return(true, nil)
			decider.EXPECT().Hint(mock.Anything, newPackage).Return(true, nil)
			svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil)
			svc.repo.EXPECT().Insert(mock.Anything, mock.Anything).Return(repository.Record{}, repository.ErrDuplicate)
			svc.repo.EXPECT().GetByIdentity(mock.Anything, repositoryID, "hello", "1:2.10-3", "amd64").
				Return(existing, nil)
			if tt.allowed {
				expectFullAccess(decider, storedResource)
				svc.repo.EXPECT().Publish(mock.Anything, repositoryID, stored.ID, []string{"stable"}, attribution).
					Return(nil, tt.publishErr)
			}

			_, err := svc.Upload(t.Context(), actor, repositoryID, bytes.NewReader(content), []string{"stable"})

			require.ErrorIs(t, err, tt.wantErr)
			assert.True(t, received.discarded)
			assertUploads(t, svc, packagefile.FormatDeb, tt.wantOutcome)
		})
	}
}

// TestPackageService_Get_PublishHints checks that package:publish is hinted with the distributions that the actor
// may read until one allows it, and package:unpublish only with those that hold the package.
func TestPackageService_Get_PublishHints(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// names are the distributions that the actor may read, and allowed the hints that allow.
		names       []string
		allowed     []authz.Action
		wantHinted  []authz.Action
		wantAllowed authz.AllowedActions
	}{
		{
			name:    "publish into one, unpublish from none",
			names:   []string{"stable", "testing", "unstable"},
			allowed: []authz.Action{in(publishAction, "testing")},
			wantHinted: []authz.Action{
				in(publishAction, "stable"), in(publishAction, "testing"), in(unpublishAction, "testing"),
			},
			wantAllowed: authz.AllowedActions{"package:publish"},
		},
		{
			name:    "unpublish from the package's",
			names:   []string{"stable", "testing"},
			allowed: []authz.Action{in(unpublishAction, "stable"), in(unpublishAction, "testing")},
			wantHinted: []authz.Action{
				in(publishAction, "stable"), in(publishAction, "testing"), in(unpublishAction, "testing"),
			},
			wantAllowed: authz.AllowedActions{"package:unpublish"},
		},
		{name: "no distributions readable", names: []string{}, wantAllowed: authz.AllowedActions{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			svc.expectDistributions(tt.names...)
			servicetest.ExpectReadableFields(decider, actions.ReadFields(), storedResource)
			var hinted []authz.Action
			decider.EXPECT().Hint(mock.Anything, storedResource).RunAndReturn(
				func(action authz.Action, _ authz.Resource) (bool, error) {
					if len(action.ContextMembers()) == 0 {
						return false, nil
					}
					hinted = append(hinted, action)
					return slices.ContainsFunc(tt.allowed, func(a authz.Action) bool {
						return assert.ObjectsAreEqual(a, action)
					}), nil
				})

			got, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)
			require.NoError(t, err)

			assert.Equal(t, tt.wantAllowed, got.AllowedActions)
			assert.Equal(t, tt.wantHinted, hinted)
		})
	}
}

// TestPackageService_List_DistributionFilter checks that the distribution filter keeps only the packages published
// in the distribution, among those whose distributions the actor may read.
func TestPackageService_List_DistributionFilter(t *testing.T) {
	t.Parallel()
	readDistributions := authz.NewAction("package:read:distributions", "read", "package:readFields")
	recs := newRecords("a 1.0 amd64", "b 1.0 amd64", "c 1.0 amd64", "d 1.0 amd64")
	recs[0].Distributions = []string{"stable"}
	recs[1].Distributions = []string{"testing"}
	recs[2].Distributions = []string{"stable", "testing"}
	recs[3].Distributions = []string{"stable"}
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	svc.repo.EXPECT().ListAll(mock.Anything, repositoryID).Return(recs, nil)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(actions.Read(), mock.Anything).Return(true, nil)
	var checked []byte
	decider.EXPECT().Can(readDistributions, mock.Anything).RunAndReturn(
		func(_ authz.Action, resource authz.Resource) (bool, error) {
			checked = append(checked, resource.ID[15])
			// The distributions of d are hidden.
			return resource.ID[15] != 4, nil
		})
	decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil).Maybe()
	decider.EXPECT().Hint(mock.Anything, mock.Anything).Return(true, nil).Maybe()

	got, err := svc.List(t.Context(), actor, repositoryID, ListFilter{Distribution: new("stable")}, 0, 50)
	require.NoError(t, err)

	assert.Equal(t, []byte{1, 3}, lastBytes(got.Items))
	assert.Subset(t, checked, []byte{1, 2, 3, 4}, "the field of every readable package is checked")
}

func TestPackageService_Publish(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(in(publishAction, "stable"), storedResource).Return(true, nil)
	mock.InOrder(
		svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil).Once(),
		svc.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
			RepositoryID: repositoryID, Distribution: "stable", Publish: []uuid.UUID{stored.ID}, Unpublish: []uuid.UUID{},
			Attribution: attribution,
		}).Return(repository.ChangedPublications{Published: []uuid.UUID{stored.ID}}, nil).Once(),
		svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(nil).Once(),
	)

	require.NoError(t, svc.Publish(t.Context(), actor, repositoryID, stored.ID, "stable"))
	assert.Equal(t, []map[string]any{logLine("published package", stored, "distribution", "stable")}, svc.logged())
}

// TestPackageService_Publish_Already checks that publishing a package into a distribution that holds it already
// changes nothing, so that the index isn't rebuilt.
func TestPackageService_Publish_Already(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mock fails the test on a rebuild.
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(in(publishAction, "testing"), storedResource).Return(true, nil)
	svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"testing"}).Return(nil)
	svc.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
		RepositoryID: repositoryID, Distribution: "testing", Publish: []uuid.UUID{stored.ID}, Unpublish: []uuid.UUID{},
		Attribution: attribution,
	}).Return(repository.ChangedPublications{}, nil)

	require.NoError(t, svc.Publish(t.Context(), actor, repositoryID, stored.ID, "testing"))
	assert.Empty(t, svc.logged(), "nothing changed")
}

func TestPackageService_Unpublish(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(in(unpublishAction, "testing"), storedResource).Return(true, nil)
	mock.InOrder(
		svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"testing"}).Return(nil).Once(),
		svc.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
			RepositoryID: repositoryID, Distribution: "testing", Publish: []uuid.UUID{}, Unpublish: []uuid.UUID{stored.ID},
			Attribution: attribution,
		}).Return(repository.ChangedPublications{Unpublished: []uuid.UUID{stored.ID}}, nil).Once(),
		svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"testing"}).Return(nil).Once(),
	)

	require.NoError(t, svc.Unpublish(t.Context(), actor, repositoryID, stored.ID, "testing"))
	assert.Equal(t, []map[string]any{logLine("unpublished package", stored, "distribution", "testing")}, svc.logged())
}

// TestPackageService_Unpublish_NotPublished checks that unpublishing a package from a distribution that doesn't
// hold it fails after the decision, without writing anything.
func TestPackageService_Unpublish_NotPublished(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	// The mocks fail the test on a write.
	svc := newTestServiceWith(t, authorizer)
	svc.expectReadable(decider)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(in(unpublishAction, "stable"), storedResource).Return(true, nil)

	err := svc.Unpublish(t.Context(), actor, repositoryID, stored.ID, "stable")

	assert.ErrorIs(t, err, ErrPackageNotPublished)
}

// TestPackageService_Publication_IndexFails checks that publishing or unpublishing fails with the error of the
// indexer, whether it can't lock or can't rebuild, such as for an expired key, which names the key.
func TestPackageService_Publication_IndexFails(t *testing.T) {
	t.Parallel()
	keyID := uuid.MustParse("3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f")
	tests := []struct {
		name              string
		lockErr, buildErr error
		wantErr           error
	}{
		{name: "lock", lockErr: ErrDistributionNotFound, wantErr: ErrDistributionNotFound},
		{name: "lock unexpected", lockErr: errDB, wantErr: errDB},
		{name: "rebuild", buildErr: &SigningKeyExpiredError{SigningKeyID: keyID}, wantErr: ErrSigningKeyExpired},
		{name: "rebuild unexpected", buildErr: errDB, wantErr: errDB},
	}
	for _, call := range []string{"publish", "unpublish"} {
		for _, tt := range tests {
			t.Run(call+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				svc := newTestServiceWith(t, authz.AllowAll())
				svc.expectFormat(packagefile.FormatDeb)
				svc.repo.EXPECT().Get(mock.Anything, repositoryID, stored.ID).Return(stored, nil)
				svc.expectDistributions(distributions...)
				distribution := map[string]string{"publish": "stable", "unpublish": "testing"}[call]
				svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{distribution}).Return(tt.lockErr)
				if tt.lockErr == nil {
					svc.repo.EXPECT().ChangePublications(inTx, mock.Anything).
						Return(repository.ChangedPublications{Published: []uuid.UUID{stored.ID}}, nil)
					svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{distribution}).Return(tt.buildErr)
				}

				err := calls(t)[call](svc.packageService)

				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, svc.logged(), "the change was rolled back")
				if expired, ok := errors.AsType[*SigningKeyExpiredError](err); ok {
					assert.Equal(t, keyID, expired.SigningKeyID)
				}
			})
		}
	}
}

// TestPackageService_Publication_DistributionNotFound checks that publishing into or unpublishing from a
// distribution that the actor may not read, or that doesn't exist, fails like a missing one, before deciding the
// action and without writing anything.
func TestPackageService_Publication_DistributionNotFound(t *testing.T) {
	t.Parallel()
	for name, call := range calls(t) {
		if name != "publish" && name != "unpublish" {
			continue
		}
		for _, names := range [][]string{{"unstable"}, {}} {
			t.Run(fmt.Sprintf("%s %v", name, names), func(t *testing.T) {
				t.Parallel()
				authorizer, decider := newDeciding(t)
				// The mocks fail the test on another decision or a write.
				svc := newTestServiceWith(t, authorizer)
				svc.expectReadable(decider)
				svc.expectDistributions(names...)

				err := call(svc.packageService)

				require.ErrorIs(t, err, ErrDistributionNotFound)
			})
		}
	}
}

// TestPackageService_Publication_Denied checks that publishing or unpublishing that the actor may not do is
// denied, without writing anything.
func TestPackageService_Publication_Denied(t *testing.T) {
	t.Parallel()
	denied := map[string]authz.Action{
		"publish":   in(publishAction, "stable"),
		"unpublish": in(unpublishAction, "testing"),
	}
	for name, action := range denied {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on another decision or a write.
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			svc.expectDistributions(distributions...)
			decider.EXPECT().Can(action, storedResource).Return(false, nil)

			err := calls(t)[name](svc.packageService)

			require.ErrorIs(t, err, authz.ErrDenied)
			require.NotErrorIs(t, err, ErrPackageNotFound)
			assert.Empty(t, svc.logged())
		})
	}
}

func TestPackageService_Publication_TranslatesRepositoryErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		call    string
		repoErr error
		wantErr error
	}{
		// The distribution was deleted after the names were read.
		{"publish distribution", "publish", repository.ErrDistributionNotFound, ErrDistributionNotFound},
		// The package was deleted after it was read.
		{"publish package", "publish", repository.ErrNotFound, ErrPackageNotFound},
		{"publish unexpected", "publish", errDB, errDB},
		// The package was unpublished after it was read.
		{"unpublish not published", "unpublish", repository.ErrNotPublished, ErrPackageNotPublished},
		{"unpublish unexpected", "unpublish", errDB, errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			svc.expectDistributions(distributions...)
			decider.EXPECT().Can(mock.Anything, storedResource).Return(true, nil)
			svc.indexer.EXPECT().Lock(inTx, repositoryID, mock.Anything).Return(nil)
			svc.repo.EXPECT().ChangePublications(inTx, mock.Anything).
				Return(repository.ChangedPublications{}, tt.repoErr)

			err := calls(t)[tt.call](svc.packageService)

			servicetest.AssertTranslated(t, err, tt.wantErr, tt.repoErr)
		})
	}
}

// batch is a change of three packages, two published and one unpublished, as the repository returns them.
type batch struct {
	a, b, c repository.Record
}

// newBatch returns the packages of a change to stable: a and b, published nowhere, and c, published in stable.
func newBatch() batch {
	record := func(last byte, distributions ...string) repository.Record {
		rec := stored
		rec.ID[15] = last
		rec.Distributions = distributions
		return rec
	}

	return batch{a: record(1), b: record(2), c: record(3, "stable")}
}

// change returns the change that publishes a and b, and unpublishes c.
func (b batch) change() PublicationChange {
	return PublicationChange{
		Distribution: "stable", Publish: []uuid.UUID{b.a.ID, b.b.ID},
		Unpublish: []uuid.UUID{b.c.ID},
	}
}

// expectReadable makes the repository a readable deb repository with the packages of the batch, and the decider
// allow reading them, in their order.
func (b batch) expectReadable(svc *testService, decider *authzmocks.MockDecider) {
	svc.expectFormat(packagefile.FormatDeb)
	for _, rec := range []repository.Record{b.a, b.b, b.c} {
		svc.repo.EXPECT().Get(mock.Anything, repositoryID, rec.ID).Return(rec, nil).Once()
		decider.EXPECT().Can(actions.Read(), toResource(rec)).Return(true, nil).Once()
	}
}

// TestPackageService_UpdatePublications checks that a change checks every package, and then publishes and
// unpublishes them in one transaction that rebuilds the distribution's index once.
func TestPackageService_UpdatePublications(t *testing.T) {
	t.Parallel()
	authorizer, decider := newDeciding(t)
	svc := newTestServiceWith(t, authorizer)
	b := newBatch()
	b.expectReadable(svc, decider)
	svc.expectDistributions(distributions...)
	decider.EXPECT().Can(in(publishAction, "stable"), toResource(b.a)).Return(true, nil).Once()
	decider.EXPECT().Can(in(publishAction, "stable"), toResource(b.b)).Return(true, nil).Once()
	decider.EXPECT().Can(in(unpublishAction, "stable"), toResource(b.c)).Return(true, nil).Once()
	mock.InOrder(
		svc.indexer.EXPECT().Lock(inTx, repositoryID, []string{"stable"}).Return(nil).Once(),
		svc.repo.EXPECT().ChangePublications(inTx, repository.PublicationChange{
			RepositoryID: repositoryID, Distribution: "stable", Publish: []uuid.UUID{b.a.ID, b.b.ID},
			Unpublish:   []uuid.UUID{b.c.ID},
			Attribution: attribution,
		}).Return(
			// The distribution got a in the meantime.
			repository.ChangedPublications{Published: []uuid.UUID{b.b.ID}, Unpublished: []uuid.UUID{b.c.ID}}, nil).Once(),
		svc.indexer.EXPECT().Rebuild(inTx, repositoryID, []string{"stable"}).Return(nil).Once(),
	)

	change := b.change()
	// Each package counts once.
	change.Publish = append(change.Publish, b.a.ID)
	change.Unpublish = append(change.Unpublish, b.c.ID)
	require.NoError(t, svc.UpdatePublications(t.Context(), actor, repositoryID, change))
	assert.Equal(t, []map[string]any{
		logLine("published package", b.b, "distribution", "stable"),
		logLine("unpublished package", b.c, "distribution", "stable"),
	}, svc.logged())
}

// TestPackageService_UpdatePublications_Fails checks that a change that fails a check for any of its packages
// answers as Publish and Unpublish do, and writes nothing.
func TestPackageService_UpdatePublications_Fails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// expect sets up the decisions and reads after the repository's read.
		expect  func(svc *testService, decider *authzmocks.MockDecider, b batch)
		wantErr error
	}{
		{
			name: "package hidden",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				svc.repo.EXPECT().Get(mock.Anything, repositoryID, b.a.ID).Return(b.a, nil)
				decider.EXPECT().Can(actions.Read(), toResource(b.a)).Return(true, nil)
				svc.repo.EXPECT().Get(mock.Anything, repositoryID, b.b.ID).Return(b.b, nil)
				decider.EXPECT().Can(actions.Read(), toResource(b.b)).Return(false, nil)
			},
			wantErr: ErrPackageNotFound,
		},
		{
			name: "package missing",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				svc.repo.EXPECT().Get(mock.Anything, repositoryID, b.a.ID).Return(b.a, nil)
				decider.EXPECT().Can(actions.Read(), toResource(b.a)).Return(true, nil)
				svc.repo.EXPECT().Get(mock.Anything, repositoryID, b.b.ID).Return(b.b, nil)
				decider.EXPECT().Can(actions.Read(), toResource(b.b)).Return(true, nil)
				svc.repo.EXPECT().Get(mock.Anything, repositoryID, b.c.ID).Return(repository.Record{},
					repository.ErrNotFound)
			},
			wantErr: ErrPackageNotFound,
		},
		{
			name: "distribution missing",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				b.expectRest(svc, decider)
				svc.expectDistributions("testing")
			},
			wantErr: ErrDistributionNotFound,
		},
		{
			name: "publish denied",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				b.expectRest(svc, decider)
				svc.expectDistributions(distributions...)
				decider.EXPECT().Can(in(publishAction, "stable"), toResource(b.a)).Return(true, nil)
				decider.EXPECT().Can(in(publishAction, "stable"), toResource(b.b)).Return(false, nil)
			},
			wantErr: authz.ErrDenied,
		},
		{
			name: "unpublish denied",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				b.expectRest(svc, decider)
				svc.expectDistributions(distributions...)
				decider.EXPECT().Can(in(publishAction, "stable"), mock.Anything).Return(true, nil)
				decider.EXPECT().Can(in(unpublishAction, "stable"), toResource(b.c)).Return(false, nil)
			},
			wantErr: authz.ErrDenied,
		},
		{
			name: "decision fails",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				b.expectRest(svc, decider)
				svc.expectDistributions(distributions...)
				decider.EXPECT().Can(in(publishAction, "stable"), toResource(b.a)).Return(false, errDB)
			},
			wantErr: errDB,
		},
		{
			name: "not published",
			expect: func(svc *testService, decider *authzmocks.MockDecider, b batch) {
				b.c.Distributions = []string{"testing"}
				b.expectRest(svc, decider)
				svc.expectDistributions(distributions...)
				decider.EXPECT().Can(mock.Anything, mock.Anything).Return(true, nil)
			},
			wantErr: ErrPackageNotPublished,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			// The mocks fail the test on a lock, a write or a rebuild.
			svc := newTestServiceWith(t, authorizer)
			b := newBatch()
			svc.expectFormat(packagefile.FormatDeb)
			tt.expect(svc, decider, b)

			err := svc.UpdatePublications(t.Context(), actor, repositoryID, b.change())

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// expectRest makes the repository return the packages of the batch, and the decider allow reading them, after
// the repository's read.
func (b batch) expectRest(svc *testService, decider *authzmocks.MockDecider) {
	for _, rec := range []repository.Record{b.a, b.b, b.c} {
		svc.repo.EXPECT().Get(mock.Anything, repositoryID, rec.ID).Return(rec, nil)
		decider.EXPECT().Can(actions.Read(), toResource(rec)).Return(true, nil)
	}
}

// TestPackageService_UpdatePublications_Both checks that a change that both publishes and unpublishes a package
// fails before anything is read or decided.
func TestPackageService_UpdatePublications_Both(t *testing.T) {
	t.Parallel()
	// The mocks fail the test on any call.
	svc := newTestServiceWith(t, authzmocks.NewMockAuthorizer(t))

	err := svc.UpdatePublications(t.Context(), actor, repositoryID, PublicationChange{
		Distribution: "stable", Publish: []uuid.UUID{stored.ID}, Unpublish: []uuid.UUID{stored.ID},
	})

	assert.Error(t, err)
}

// TestPackageService_UpdatePublications_Empty checks that a change without packages checks the repository and the
// distribution, but writes nothing.
func TestPackageService_UpdatePublications_Empty(t *testing.T) {
	t.Parallel()
	authorizer, _ := newDeciding(t)
	// The mocks fail the test on a lock, a write or a rebuild.
	svc := newTestServiceWith(t, authorizer)
	svc.expectFormat(packagefile.FormatDeb)
	svc.expectDistributions(distributions...)

	require.NoError(t, svc.UpdatePublications(t.Context(), actor, repositoryID,
		PublicationChange{Distribution: "stable"}))
	assert.ErrorIs(t, svc.UpdatePublications(t.Context(), actor, repositoryID,
		PublicationChange{Distribution: "unstable"}), ErrDistributionNotFound)
}

// TestPublicationRules checks the rules of the IDs of a change.
func TestPublicationRules(t *testing.T) {
	t.Parallel()
	a, b := uuid.NewV4(), uuid.NewV4()
	tests := []struct {
		name               string
		publish, unpublish []uuid.UUID
		wantPublish        bool
		wantUnpublish      bool
	}{
		{name: "publish only", publish: []uuid.UUID{a}},
		{name: "unpublish only", unpublish: []uuid.UUID{a}},
		{name: "both", publish: []uuid.UUID{a}, unpublish: []uuid.UUID{b}},
		{name: "none", wantPublish: true, wantUnpublish: true},
		{name: "in both", publish: []uuid.UUID{a, b}, unpublish: []uuid.UUID{b}, wantUnpublish: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.wantPublish, validation.Validate(tt.publish, PublishRules(tt.unpublish)...) != nil)
			assert.Equal(t, tt.wantUnpublish,
				validation.Validate(tt.unpublish, UnpublishRules(tt.publish)...) != nil)
		})
	}
}

// TestPackageService_DistributionNamesFail checks that a failure to learn the distributions fails the request,
// and translates a repository deleted in between.
func TestPackageService_DistributionNamesFail(t *testing.T) {
	t.Parallel()
	for _, repoErr := range []error{errDB, repositoryservice.ErrRepositoryNotFound} {
		t.Run(repoErr.Error(), func(t *testing.T) {
			t.Parallel()
			authorizer, decider := newDeciding(t)
			svc := newTestServiceWith(t, authorizer)
			svc.expectReadable(decider)
			svc.repositories.EXPECT().DistributionNames(mock.Anything, actor, repositoryID).Return(nil, repoErr)

			_, err := svc.Get(t.Context(), actor, repositoryID, stored.ID)

			want := repoErr
			if errors.Is(repoErr, repositoryservice.ErrRepositoryNotFound) {
				want = ErrRepositoryNotFound
			}
			servicetest.AssertTranslated(t, err, want, repoErr)
		})
	}
}
