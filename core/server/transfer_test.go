package server

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The timeouts of the test server, and how a slow transfer comes: chunks a gap apart, which take far longer in all
// than the timeout, and each far shorter.
const (
	testTimeout = 200 * time.Millisecond
	chunks      = 25
	chunkGap    = 20 * time.Millisecond
	chunk       = "0123456789"
)

// connectPath is the path of the requests of connect, which don't reach the test's handler.
const connectPath = "/connect"

// forEachProtocol runs test for HTTP/1.1 and for HTTP/2 with TLS, the protocols that Run serves.
func forEachProtocol(t *testing.T, test func(t *testing.T, http2 bool)) {
	t.Helper()
	for name, http2 := range map[string]bool{"http1": false, "http2": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, http2)
		})
	}
}

// newTestServer starts a server with the timeouts testTimeout, as Run sets them, that serves handler over HTTP/1.1,
// or over HTTP/2 with TLS. A request over another protocol fails the test.
func newTestServer(t *testing.T, http2 bool, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	wantProto := 1
	if http2 {
		wantProto = 2
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == connectPath {
			return
		}
		assert.Equal(t, wantProto, r.ProtoMajor)
		handler(w, r)
	}))
	srv.Config.ReadTimeout = testTimeout
	srv.Config.WriteTimeout = testTimeout
	if http2 {
		srv.EnableHTTP2 = true
		// Keeps the connection that connect opens, for which the default is the ReadTimeout.
		srv.Config.IdleTimeout = time.Minute
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	if http2 {
		connect(t, srv)
	}

	return srv
}

// connect opens the connection of srv's client, which HTTP/2 uses for every request. The server's timeouts apply to
// the TLS handshake too, which can take longer than testTimeout on a busy machine, so connect tries again.
func connect(t *testing.T, srv *httptest.Server) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		res, err := srv.Client().Get(srv.URL + connectPath)
		if assert.NoError(c, err) {
			_ = res.Body.Close()
		}
	}, 10*time.Second, 10*time.Millisecond)
}

// slowBody returns a body that sends all chunks a chunkGap apart.
func slowBody() io.Reader {
	r, w := io.Pipe()
	go func() {
		for range chunks {
			time.Sleep(chunkGap)
			if _, err := io.WriteString(w, chunk); err != nil {
				return
			}
		}
		_ = w.Close()
	}()

	return r
}

// slowResponder returns a handler that writes all chunks a chunkGap apart, through LongResponse if long, and then
// sends the error of the request's context to canceled.
func slowResponder(long bool, canceled chan<- error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if long {
			w = longResponse(w, testTimeout)
		}
		rc := http.NewResponseController(w)
		for range chunks {
			time.Sleep(chunkGap)
			if _, err := io.WriteString(w, chunk); err != nil {
				break
			}
			// Through Unwrap, and so that each chunk goes out alone.
			if err := rc.Flush(); err != nil {
				break
			}
		}
		canceled <- r.Context().Err()
	}
}

// TestLongBody checks that a body that keeps arriving is read to its end, however long it takes, and that the
// response is written after it, where the server's timeouts cut off both without LongBody.
func TestLongBody(t *testing.T) {
	t.Parallel()
	forEachProtocol(t, testLongBody)
}

func testLongBody(t *testing.T, http2 bool) {
	t.Helper()
	tests := map[string]struct {
		long     bool
		wantRead bool
	}{
		"long":    {long: true, wantRead: true},
		"control": {long: false, wantRead: false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			read := make(chan error, 1)
			srv := newTestServer(t, http2, func(w http.ResponseWriter, r *http.Request) {
				var body io.Reader = r.Body
				if tt.long {
					body = longBody(w, r.Body, testTimeout)
				}
				got, err := io.ReadAll(body)
				read <- err
				_, _ = fmt.Fprint(w, len(got))
			})
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, slowBody())
			require.NoError(t, err)

			res, err := srv.Client().Do(req)
			if err == nil {
				defer func() { _ = res.Body.Close() }()
			}
			if !tt.wantRead {
				require.Error(t, <-read)
				return
			}

			require.NoError(t, err)
			require.NoError(t, <-read)
			got, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			assert.Equal(t, strconv.Itoa(chunks*len(chunk)), string(got))
		})
	}
}

// TestLongBody_Stall checks that a body that stops arriving fails once the timeout has passed, which Err reports,
// and that the handler can still answer.
func TestLongBody_Stall(t *testing.T) {
	t.Parallel()
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		t.Helper()
		failed := make(chan error, 1)
		srv := newTestServer(t, http2, func(w http.ResponseWriter, r *http.Request) {
			body := longBody(w, r.Body, testTimeout)
			_, err := io.ReadAll(body)
			assert.ErrorIs(t, err, body.Err())
			failed <- body.Err()
			w.WriteHeader(http.StatusBadRequest)
		})

		status := postStalled(t, srv, http2)

		netErr, ok := errors.AsType[net.Error](<-failed)
		require.True(t, ok, "the body didn't fail with a network error")
		assert.True(t, netErr.Timeout())
		assert.Equal(t, http.StatusBadRequest, status)
	})
}

// postStalled sends a request to srv with half of its body, then nothing, and returns the status of the
// response.
func postStalled(t *testing.T, srv *httptest.Server, http2 bool) int {
	t.Helper()

	if http2 {
		r, w := io.Pipe()
		t.Cleanup(func() { _ = w.Close() })
		go func() { _, _ = io.WriteString(w, "01234") }()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, r)
		require.NoError(t, err)
		req.ContentLength = 10
		res, err := srv.Client().Do(req)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())

		return res.StatusCode
	}

	// A raw connection, since the client may report the connection that the server closes instead of the response.
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 10\r\n\r\n01234")
	require.NoError(t, err)
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return res.StatusCode
}

// TestLongBody_End checks that Err is nil for a body read to its end.
func TestLongBody_End(t *testing.T) {
	t.Parallel()
	body := longBody(httptest.NewRecorder(), io.NopCloser(strings.NewReader(chunk)), testTimeout)

	got, err := io.ReadAll(body)

	require.NoError(t, err)
	assert.Equal(t, chunk, string(got))
	assert.NoError(t, body.Err())
	assert.NoError(t, body.Close())
}

// TestLongResponse checks that a response that keeps being written arrives whole, however long it takes, with
// the request's context alive, where the server's timeouts cut it off without LongResponse.
func TestLongResponse(t *testing.T) {
	t.Parallel()
	forEachProtocol(t, testLongResponse)
}

func testLongResponse(t *testing.T, http2 bool) {
	t.Helper()
	tests := map[string]struct {
		long      bool
		wantWhole bool
	}{
		"long":    {long: true, wantWhole: true},
		"control": {long: false, wantWhole: false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			canceled := make(chan error, 1)
			srv := newTestServer(t, http2, slowResponder(tt.long, canceled))

			res, err := srv.Client().Get(srv.URL)
			require.NoError(t, err)
			defer func() { _ = res.Body.Close() }()
			got, err := io.ReadAll(res.Body)

			if !tt.wantWhole {
				assert.Less(t, len(got), chunks*len(chunk), "the control's response arrived whole: %v", err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, strings.Repeat(chunk, chunks), string(got))
			assert.NoError(t, <-canceled)
		})
	}
}
