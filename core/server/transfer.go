package server

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// Body is the body of a request that may take any time to arrive, such as a large file; see LongBody.
type Body struct {
	body    io.ReadCloser
	rc      *http.ResponseController
	timeout time.Duration
	err     error
}

// LongBody lifts the server's ReadTimeout and WriteTimeout from the request whose body is body and whose response
// w writes, for a handler that reads a body of any size, which would otherwise have to arrive within 15 seconds of
// the request's header. Instead, each read of the returned body must make progress within that time, and the
// response must be written within that time of the last read. A w that can't set deadlines, such as an
// httptest.ResponseRecorder, keeps the server's.
func LongBody(w http.ResponseWriter, body io.ReadCloser) *Body {
	return longBody(w, body, timeout)
}

func longBody(w http.ResponseWriter, body io.ReadCloser, timeout time.Duration) *Body {
	return &Body{body: body, rc: http.NewResponseController(w), timeout: timeout}
}

// Read reads from the body, which must make progress within the timeout. Once a read fails, the connection reads
// nothing more.
func (b *Body) Read(p []byte) (int, error) {
	start := time.Now()
	_ = b.rc.SetReadDeadline(start.Add(b.timeout))
	// Later than the read's: HTTP/2 resets the stream as soon as the write deadline passes, even while nothing is
	// written, which would leave a stalled body without its response.
	_ = b.rc.SetWriteDeadline(start.Add(2 * b.timeout))
	n, err := b.body.Read(p)

	// The read may have taken up to the timeout, which would leave the response no time.
	now := time.Now()
	_ = b.rc.SetWriteDeadline(now.Add(b.timeout))
	readDeadline := now.Add(b.timeout)
	if err != nil && !errors.Is(err, io.EOF) {
		if b.err == nil {
			b.err = err
		}
		// Before it answers, the server reads what's left of a body that the handler didn't read to its end, which
		// would take the response's time.
		readDeadline = now
	}
	// At the body's end, the server starts to read the connection itself, to notice a client that closes it, and
	// cancels the request's context if that read times out.
	_ = b.rc.SetReadDeadline(readDeadline)

	return n, err //nolint:wrapcheck // io.EOF must stay as it is.
}

// Close closes the body.
func (b *Body) Close() error {
	return b.body.Close() //nolint:wrapcheck // The body's own error, as http.Request.Body returns it.
}

// Err returns the error that reading the body failed with, such as for a client that stopped sending it for longer
// than the timeout or closed the connection, and nil if no read failed, the end of the body included.
func (b *Body) Err() error {
	return b.err
}

// LongResponse lifts the server's ReadTimeout and WriteTimeout from the response that w writes, for a handler that
// writes a body of any size, such as a file, which would otherwise have to be written within 15 seconds of the
// request's header. Instead, each write to the returned writer must make progress within that time. A w that can't
// set deadlines, such as an httptest.ResponseRecorder, keeps the server's.
func LongResponse(w http.ResponseWriter) http.ResponseWriter {
	return longResponse(w, timeout)
}

func longResponse(w http.ResponseWriter, timeout time.Duration) http.ResponseWriter {
	return &responseWriter{ResponseWriter: w, rc: http.NewResponseController(w), timeout: timeout}
}

// responseWriter is the ResponseWriter of LongResponse.
type responseWriter struct {
	http.ResponseWriter

	rc      *http.ResponseController
	timeout time.Duration
}

// Write writes to the response, which must make progress within the timeout. The read deadline moves along, since
// the server reads the connection while the handler writes, to notice a client that closes it, and cancels the
// request's context if that read times out.
func (w *responseWriter) Write(p []byte) (int, error) {
	deadline := time.Now().Add(w.timeout)
	_ = w.rc.SetReadDeadline(deadline)
	_ = w.rc.SetWriteDeadline(deadline)

	return w.ResponseWriter.Write(p) //nolint:wrapcheck // The writer's own error, as http.ResponseWriter returns it.
}

// Unwrap returns the ResponseWriter that w wraps, for http.ResponseController.
func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
