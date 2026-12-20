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
	"testing/iotest"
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
	// pause is how long a handler stops reading or writing, such as for a slow disk.
	pause = 2 * testTimeout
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
			response := longResponse(w, testTimeout)
			defer response.Done()
			w = response
		}
		rc := http.NewResponseController(w)
		for range chunks {
			time.Sleep(chunkGap)
			if _, err := io.WriteString(w, chunk); err != nil {
				break
			}
			// So that each chunk goes out alone.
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
				done := func() {}
				if tt.long {
					long := longBody(w, r.Body, testTimeout)
					body, done = long, long.Done
				}
				got, err := io.ReadAll(body)
				done()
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
			body.Done()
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

// TestLongBody_Pause checks that a handler may pause for longer than the timeout before, between and after the reads
// of a body, such as for a slow disk, and can still answer, with the request's context alive.
func TestLongBody_Pause(t *testing.T) {
	t.Parallel()
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		t.Helper()
		canceled := make(chan error, 1)
		srv := newTestServer(t, http2, func(w http.ResponseWriter, r *http.Request) {
			body := longBody(w, r.Body, testTimeout)
			time.Sleep(pause)
			first := make([]byte, len(chunk))
			_, err := io.ReadFull(body, first)
			assert.NoError(t, err)
			time.Sleep(pause)
			rest, err := io.ReadAll(body)
			assert.NoError(t, err)
			time.Sleep(pause)
			canceled <- r.Context().Err()
			body.Done()
			_, _ = fmt.Fprint(w, string(first)+string(rest))
		})
		// Larger than what the server buffers, so that the body is still arriving during the pauses.
		want := strings.Repeat(chunk, 200_000)

		res, err := srv.Client().Post(srv.URL, "text/plain", strings.NewReader(want))

		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		got, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		assert.Len(t, got, len(want))
		assert.NoError(t, <-canceled)
	})
}

// TestLongResponse_Pause checks that a handler may pause for longer than the timeout before, between and after the
// writes of a response, such as for a slow disk, with the request's context alive.
func TestLongResponse_Pause(t *testing.T) {
	t.Parallel()
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		t.Helper()
		canceled := make(chan error, 1)
		srv := newTestServer(t, http2, func(w http.ResponseWriter, r *http.Request) {
			long := longResponse(w, testTimeout)
			defer long.Done()
			for range 2 {
				time.Sleep(pause)
				_, err := io.WriteString(long, chunk)
				assert.NoError(t, err)
				assert.NoError(t, http.NewResponseController(long).Flush())
			}
			time.Sleep(pause)
			// Stays in the server's buffer until the handler has returned.
			_, err := io.WriteString(long, chunk)
			assert.NoError(t, err)
			time.Sleep(pause)
			canceled <- r.Context().Err()
		})

		res, err := srv.Client().Get(srv.URL)

		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		got, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat(chunk, 3), string(got))
		assert.NoError(t, <-canceled)
	})
}

// deadlineRecorder is a ResponseWriter that keeps the deadlines that are set on it, and those that its last Write or
// Flush ran with.
type deadlineRecorder struct {
	*httptest.ResponseRecorder

	read, write             time.Time
	duringRead, duringWrite time.Time
}

func (r *deadlineRecorder) SetReadDeadline(deadline time.Time) error { //nolint:unparam // For http.ResponseController.
	r.read = deadline
	return nil
}

func (r *deadlineRecorder) SetWriteDeadline(deadline time.Time) error { //nolint:unparam // For http.ResponseController.
	r.write = deadline
	return nil
}

func (r *deadlineRecorder) Write(p []byte) (int, error) {
	r.duringRead, r.duringWrite = r.read, r.write
	return r.ResponseRecorder.Write(p)
}

func (r *deadlineRecorder) FlushError() error { //nolint:unparam // For http.ResponseController.
	r.duringRead, r.duringWrite = r.read, r.write
	return nil
}

// newDeadlineRecorder returns a recorder with the deadlines that the server sets for every request.
func newDeadlineRecorder() *deadlineRecorder {
	deadline := time.Now().Add(testTimeout)

	return &deadlineRecorder{ResponseRecorder: httptest.NewRecorder(), read: deadline, write: deadline}
}

// TestLongBody_Deadlines checks that the deadlines are lifted while no read is in progress, and that Done sets them
// for the response, so that no client can hold the connection forever.
func TestLongBody_Deadlines(t *testing.T) {
	t.Parallel()
	w := newDeadlineRecorder()

	body := longBody(w, io.NopCloser(strings.NewReader(chunk)), testTimeout)
	assert.Zero(t, w.read)
	assert.Zero(t, w.write)

	_, err := body.Read(make([]byte, 1))
	require.NoError(t, err)
	assert.Zero(t, w.read)
	assert.Zero(t, w.write)

	body.Done()
	assert.WithinRange(t, w.read, time.Now(), time.Now().Add(testTimeout))
	assert.WithinRange(t, w.write, time.Now(), time.Now().Add(testTimeout))
}

// TestLongBody_DeadlinesAfterError checks that Done leaves the read deadline of a body that failed in the past, so
// that the server doesn't wait for the rest of the body before it answers.
func TestLongBody_DeadlinesAfterError(t *testing.T) {
	t.Parallel()
	w := newDeadlineRecorder()
	body := longBody(w, io.NopCloser(iotest.ErrReader(errors.New("broken off"))), testTimeout)

	_, err := body.Read(make([]byte, 1))
	require.Error(t, err)
	body.Done()

	assert.NotZero(t, w.read)
	assert.False(t, w.read.After(time.Now()))
	assert.WithinRange(t, w.write, time.Now(), time.Now().Add(testTimeout))
}

// TestLongResponse_Deadlines checks that the deadlines are set during each write and flush, lifted between them, and
// set by Done for what the server still has to write.
func TestLongResponse_Deadlines(t *testing.T) {
	t.Parallel()
	w := newDeadlineRecorder()

	long := longResponse(w, testTimeout)
	assert.Zero(t, w.read)
	assert.Zero(t, w.write)

	for name, use := range map[string]func() error{
		"write": func() error { _, err := io.WriteString(long, chunk); return err },
		"flush": func() error { return http.NewResponseController(long).Flush() },
	} {
		w.duringRead, w.duringWrite = time.Time{}, time.Time{}
		require.NoError(t, use(), name)
		assert.NotZero(t, w.duringRead, name)
		assert.NotZero(t, w.duringWrite, name)
		assert.Zero(t, w.read, name)
		assert.Zero(t, w.write, name)
	}

	long.Done()
	assert.WithinRange(t, w.read, time.Now(), time.Now().Add(testTimeout))
	assert.WithinRange(t, w.write, time.Now(), time.Now().Add(testTimeout))
}
