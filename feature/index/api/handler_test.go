package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"pkgsilo/core/audit"
	"pkgsilo/core/envelope"
	"pkgsilo/feature/index/service"
	"pkgsilo/feature/index/service/mocks"
	"pkgsilo/test/apitest"
	"pkgsilo/test/loggertest"
)

var (
	packageID  = uuid.MustParse("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")
	modifiedAt = time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)
	// lastModified is modifiedAt as Last-Modified and If-Modified-Since hold it.
	lastModified = "Sat, 12 Dec 2026 12:00:00 GMT"
	hash         = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// wantNotFound is the problem of every file that a client can't have, written out independently of the code.
var wantNotFound = envelope.NotFoundProblem.New(envelope.Occurrence{Detail: "The repository has no such file."})

// content is the content of a file that the service opened, which records whether it was closed.
type content struct {
	*bytes.Reader

	closed bool
}

func (c *content) Close() error {
	c.closed = true
	return nil
}

// newFile returns a file with the content, modified at modifiedAt.
func newFile(body, contentType string, immutable bool) (service.ClientFile, *content) {
	c := &content{Reader: bytes.NewReader([]byte(body))}

	return service.ClientFile{
		Content: c, ContentType: contentType, ModifiedAt: modifiedAt, Immutable: immutable,
	}, c
}

func newTestClient(t *testing.T) (*apitest.Client, *mocks.MockClientService) {
	t.Helper()
	svc := mocks.NewMockClientService(t)
	h := NewHandler(svc, loggertest.Discard())

	return apitest.NewClient(t, apitest.MountOrAnonymous("/repos", h.Routes())).
		WithHeader("Authorization", apitest.Credential), svc
}

// TestHandler_Files checks that each kind of path reaches its service method with its parts, and is answered with
// the file, its content type, its caching and its modification time.
func TestHandler_Files(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, target, contentType string
		immutable                 bool
		expect                    func(svc *mocks.MockClientService, file service.ClientFile)
		wantCache                 string
	}{
		{
			name: "release", target: "/repos/releases/dists/stable/InRelease", contentType: "text/plain; charset=utf-8",
			expect: func(svc *mocks.MockClientService, file service.ClientFile) {
				svc.EXPECT().IndexFile(mock.Anything, apitest.Actor, "releases", "stable", "InRelease").Return(file, nil)
			},
			wantCache: "no-cache",
		},
		{
			name:   "by hash",
			target: "/repos/releases/dists/stable/main/binary-amd64/by-hash/SHA256/" + hash, contentType: "application/x-xz",
			immutable: true,
			expect: func(svc *mocks.MockClientService, file service.ClientFile) {
				svc.EXPECT().IndexFile(mock.Anything, apitest.Actor, "releases", "stable",
					"main/binary-amd64/by-hash/SHA256/"+hash).Return(file, nil)
			},
			wantCache: "private, max-age=31536000, immutable",
		},
		{
			name: "repodata", target: "/repos/releases/dists/el9/repodata/" + hash + "-primary.xml.gz",
			contentType: "application/gzip", immutable: true,
			expect: func(svc *mocks.MockClientService, file service.ClientFile) {
				svc.EXPECT().IndexFile(mock.Anything, apitest.Actor, "releases", "el9",
					"repodata/"+hash+"-primary.xml.gz").Return(file, nil)
			},
			wantCache: "private, max-age=31536000, immutable",
		},
		{
			name:        "pool",
			target:      "/repos/releases/pool/" + packageID.String() + "/hello_1.0-1_amd64.deb",
			contentType: "application/vnd.debian.binary-package", immutable: true,
			expect: func(svc *mocks.MockClientService, file service.ClientFile) {
				svc.EXPECT().PoolFile(mock.Anything, apitest.Actor, "releases", packageID, "hello_1.0-1_amd64.deb").
					Return(file, nil)
			},
			wantCache: "private, max-age=31536000, immutable",
		},
		{
			name: "public key", target: "/repos/releases/key.asc", contentType: "application/pgp-keys",
			expect: func(svc *mocks.MockClientService, file service.ClientFile) {
				svc.EXPECT().PublicKey(mock.Anything, apitest.Actor, "releases").Return(file, nil)
			},
			wantCache: "no-cache",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			file, c := newFile("file content", tt.contentType, tt.immutable)
			tt.expect(svc, file)

			resp := api.For(t).Get(tt.target)

			resp.AssertStatus(http.StatusOK)
			assert.Equal(t, "file content", resp.Body.String())
			assert.Equal(t, tt.contentType, resp.Header().Get("Content-Type"))
			assert.Equal(t, "12", resp.Header().Get("Content-Length"))
			assert.Equal(t, lastModified, resp.Header().Get("Last-Modified"))
			assert.Equal(t, tt.wantCache, resp.Header().Get("Cache-Control"))
			assert.True(t, c.closed, "the file must be closed")
		})
	}
}

// TestHandler_DotSegments checks that dot segments, which yum sends for rpm-md's relative locations, and doubled
// slashes are resolved before routing, and can't leave /repos.
func TestHandler_DotSegments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, target string
	}{
		{name: "location", target: "/repos/releases/dists/el9/../../pool/" + packageID.String() + "/hello.rpm"},
		{name: "current directory", target: "/repos/releases/./pool/" + packageID.String() + "/./hello.rpm"},
		{name: "doubled slashes", target: "/repos/releases//pool/" + packageID.String() + "//hello.rpm"},
		{name: "encoded", target: "/repos/releases/dists/el9/%2E%2E/%2e%2e/pool/" + packageID.String() + "/hello.rpm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			file, _ := newFile("rpm", "application/x-rpm", true)
			svc.EXPECT().PoolFile(mock.Anything, apitest.Actor, "releases", packageID, "hello.rpm").Return(file, nil)

			resp := api.For(t).Get(tt.target)

			resp.AssertStatus(http.StatusOK)
			assert.Equal(t, "rpm", resp.Body.String())
		})
	}
}

// TestHandler_NotRouted checks that paths that name no file, directories included, and paths that dot segments
// would take out of a repository, answer 404 without asking the service.
func TestHandler_NotRouted(t *testing.T) {
	t.Parallel()
	targets := []string{
		"/repos/releases",
		"/repos/releases/",
		"/repos/releases/dists",
		"/repos/releases/dists/stable",
		"/repos/releases/dists/stable/",
		"/repos/releases/pool/" + packageID.String(),
		"/repos/releases/pool/" + packageID.String() + "/",
		"/repos/releases/pool/" + packageID.String() + "/hello.deb/more",
		"/repos/releases/key.asc/more",
		"/repos/releases/../../api/v1/repositories",
		"/repos/releases/dists/../key.gpg",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t)

			api.For(t).Get(target).AssertProblem(wantNotFound)
		})
	}
}

// TestHandler_InvalidPackageID checks that a package ID that isn't a UUID answers 404 without asking the service.
func TestHandler_InvalidPackageID(t *testing.T) {
	t.Parallel()
	api, _ := newTestClient(t)

	api.Get("/repos/releases/pool/hello/hello.deb").AssertProblem(wantNotFound)
}

// TestHandler_NotFound checks that every reason why a client can't have a file answers the same 404, so that
// none can be told from another.
func TestHandler_NotFound(t *testing.T) {
	t.Parallel()
	for _, err := range []error{
		service.ErrRepositoryNotFound, service.ErrDistributionNotFound, service.ErrFileNotFound,
		service.ErrPackageNotFound,
	} {
		t.Run(err.Error(), func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			svc.EXPECT().IndexFile(mock.Anything, apitest.Actor, "releases", "stable", "Release").
				Return(service.ClientFile{}, err)

			api.For(t).Get("/repos/releases/dists/stable/Release").AssertProblem(wantNotFound)
		})
	}
}

func TestHandler_Fails(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t)
	svc.EXPECT().PublicKey(mock.Anything, apitest.Actor, "releases").Return(service.ClientFile{}, assert.AnError)

	api.Get("/repos/releases/key.asc").AssertInternalError()
}

// TestHandler_Head checks that HEAD answers like GET, without the body.
func TestHandler_Head(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t)
	file, c := newFile("file content", "text/plain; charset=utf-8", false)
	svc.EXPECT().IndexFile(mock.Anything, apitest.Actor, "releases", "stable", "Release").Return(file, nil)

	resp := api.Send(http.MethodHead, "/repos/releases/dists/stable/Release", "")

	resp.AssertStatus(http.StatusOK)
	assert.Empty(t, resp.Body.String())
	assert.Equal(t, "12", resp.Header().Get("Content-Length"))
	assert.Equal(t, lastModified, resp.Header().Get("Last-Modified"))
	assert.True(t, c.closed, "the file must be closed")
}

// TestHandler_OtherMethods checks that the routes only read.
func TestHandler_OtherMethods(t *testing.T) {
	t.Parallel()
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			api, _ := newTestClient(t)

			resp := api.For(t).Send(method, "/repos/releases/dists/stable/Release", "")

			resp.AssertStatus(http.StatusMethodNotAllowed)
			assert.ElementsMatch(t, []string{http.MethodGet, http.MethodHead}, resp.Header().Values("Allow"))
		})
	}
}

// TestHandler_Range checks that a client resumes a download with a range, as apt does.
func TestHandler_Range(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t)
	file, _ := newFile("file content", "application/vnd.debian.binary-package", true)
	svc.EXPECT().PoolFile(mock.Anything, apitest.Actor, "releases", packageID, "hello.deb").Return(file, nil)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"/repos/releases/pool/"+packageID.String()+"/hello.deb", nil)
	req.Header.Set("Range", "bytes=5-")

	resp := api.Do(req)

	resp.AssertStatus(http.StatusPartialContent)
	assert.Equal(t, "content", resp.Body.String())
	assert.Equal(t, "bytes 5-11/12", resp.Header().Get("Content-Range"))
}

// TestHandler_IfModifiedSince checks that a client with a current copy of a file with a modification time, as apt
// keeps of a package, gets a 304 without the body, and one with an older copy the file.
func TestHandler_IfModifiedSince(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, since string
		wantStatus  int
		wantBody    string
	}{
		{name: "current", since: lastModified, wantStatus: http.StatusNotModified},
		{name: "older", since: "Sat, 12 Dec 2026 11:59:59 GMT", wantStatus: http.StatusOK, wantBody: "file content"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			file, _ := newFile("file content", "application/vnd.debian.binary-package", true)
			svc.EXPECT().PoolFile(mock.Anything, apitest.Actor, "releases", packageID, "hello.deb").Return(file, nil)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
				"/repos/releases/pool/"+packageID.String()+"/hello.deb", nil)
			req.Header.Set("If-Modified-Since", tt.since)

			resp := api.For(t).Do(req)

			resp.AssertStatus(tt.wantStatus)
			assert.Equal(t, tt.wantBody, resp.Body.String())
		})
	}
}

// TestHandler_ETag checks that a file with a hash and without a modification time, as an index's Release is, has
// its hash as its ETag and no Last-Modified, so that a client with a copy of its current content gets a 304
// without the body, and any other client the file, whatever time it asks about.
func TestHandler_ETag(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, header, value string
		wantStatus          int
		wantBody            string
	}{
		{name: "current", header: "If-None-Match", value: `"` + hash + `"`, wantStatus: http.StatusNotModified},
		{
			name: "other", header: "If-None-Match", value: `"` + strings.Repeat("f", 64) + `"`,
			wantStatus: http.StatusOK, wantBody: "file content",
		},
		{
			name: "modified since", header: "If-Modified-Since", value: "Sat, 12 Dec 2026 12:00:01 GMT",
			wantStatus: http.StatusOK, wantBody: "file content",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			file, _ := newFile("file content", "text/plain; charset=utf-8", false)
			file.ModifiedAt, file.SHA256 = time.Time{}, hash
			svc.EXPECT().IndexFile(mock.Anything, apitest.Actor, "releases", "stable", "InRelease").Return(file, nil)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/repos/releases/dists/stable/InRelease",
				nil)
			req.Header.Set(tt.header, tt.value)

			resp := api.For(t).Do(req)

			resp.AssertStatus(tt.wantStatus)
			assert.Equal(t, tt.wantBody, resp.Body.String())
			assert.Equal(t, `"`+hash+`"`, resp.Header().Get("ETag"))
			assert.Empty(t, resp.Header().Get("Last-Modified"))
		})
	}
}

// wantUnauthorized is the problem of a file that the anonymous actor can't have, written out independently of the
// code.
var wantUnauthorized = envelope.UnauthorizedProblem.New(envelope.Occurrence{})

// assertChallenged asserts that the response is the 401 of a file that the anonymous actor can't have, with the
// challenge of the test's authentication method.
func assertChallenged(t *testing.T, resp *apitest.Response) {
	t.Helper()

	resp.AssertProblem(wantUnauthorized)
	assert.Equal(t, []string{"Test"}, resp.Header().Values("WWW-Authenticate"))
}

// TestHandler_Anonymous checks that a request without credentials reaches the service as the anonymous actor, and
// gets the file that it may pull.
func TestHandler_Anonymous(t *testing.T) {
	t.Parallel()
	api, svc := newTestClient(t)
	file, _ := newFile("file content", "text/plain; charset=utf-8", false)
	svc.EXPECT().IndexFile(mock.Anything, audit.AnonymousActor(), "releases", "stable", "InRelease").Return(file, nil)

	resp := api.Anonymous().Get("/repos/releases/dists/stable/InRelease")

	resp.AssertStatus(http.StatusOK)
	assert.Equal(t, "file content", resp.Body.String())
}

// TestHandler_AnonymousDenied checks that every reason why the anonymous actor can't have a file answers 401 with
// the challenge, so that a client that sends credentials only after a challenge sends them, and a missing
// repository looks like a private one.
func TestHandler_AnonymousDenied(t *testing.T) {
	t.Parallel()
	for _, err := range []error{
		service.ErrRepositoryNotFound, service.ErrDistributionNotFound, service.ErrFileNotFound,
		service.ErrPackageNotFound,
	} {
		t.Run(err.Error(), func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			svc.EXPECT().PoolFile(mock.Anything, audit.AnonymousActor(), "releases", packageID, "hello.deb").
				Return(service.ClientFile{}, err)

			assertChallenged(t, api.For(t).Anonymous().Get("/repos/releases/pool/"+packageID.String()+"/hello.deb"))
		})
	}
}

// TestHandler_AnonymousNotRouted checks that the anonymous actor gets the 401 for a path that names no file too,
// so that it can't tell a missing file from a denied one.
func TestHandler_AnonymousNotRouted(t *testing.T) {
	t.Parallel()
	for _, target := range []string{
		"/repos/releases/",
		"/repos/releases/dists/stable",
		"/repos/releases/pool/hello/hello.deb",
	} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test if the service is called.
			api, _ := newTestClient(t)

			assertChallenged(t, api.For(t).Anonymous().Get(target))
		})
	}
}

// TestHandler_InvalidCredentials checks that a rejected credential answers 401 without asking the service, rather
// than falling back to the anonymous actor.
func TestHandler_InvalidCredentials(t *testing.T) {
	t.Parallel()
	// The mock fails the test if the service is called.
	api, _ := newTestClient(t)

	resp := api.WithHeader("Authorization", "Basic d3Jvbmc=").Get("/repos/releases/dists/stable/InRelease")

	assertChallenged(t, resp)
}

// TestHandler_PublicCache checks that an immutable file that the anonymous actor may pull may be kept by shared
// caches, and that a file whose path stays never is, even when it's public.
func TestHandler_PublicCache(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		immutable bool
		wantCache string
	}{
		{name: "immutable", immutable: true, wantCache: "public, max-age=31536000, immutable"},
		{name: "revalidated", wantCache: "no-cache"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api, svc := newTestClient(t)
			file, _ := newFile("file content", "application/x-xz", tt.immutable)
			file.Public = true
			svc.EXPECT().IndexFile(mock.Anything, audit.AnonymousActor(), "releases", "stable", "Release").
				Return(file, nil)

			resp := api.For(t).Anonymous().Get("/repos/releases/dists/stable/Release")

			resp.AssertStatus(http.StatusOK)
			assert.Equal(t, tt.wantCache, resp.Header().Get("Cache-Control"))
		})
	}
}
