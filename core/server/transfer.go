package server

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// Body is the body of a request that may take any time to arrive, such as a large file; see LongBody.
type Body struct {
	body      io.ReadCloser
	deadlines deadlines
	timeout   time.Duration
	err       error
}

// LongBody lifts the server's ReadTimeout and WriteTimeout from the request whose body is body and whose response
// w writes, for a handler that reads a body of any size, which would otherwise have to arrive within 15 seconds of
// the request's header. Instead, each read of the returned body must make progress within that time, while the
// handler may take any time between the reads, such as to write to a slow disk. The handler must call Done once it
// has read the body, and before it writes the response. A w that can't set deadlines, such as an
// httptest.ResponseRecorder, keeps the server's.
func LongBody(w http.ResponseWriter, body io.ReadCloser) *Body {
	return longBody(w, body, timeout)
}

func longBody(w http.ResponseWriter, body io.ReadCloser, timeout time.Duration) *Body {
	b := &Body{body: body, deadlines: newDeadlines(w), timeout: timeout}
	b.deadlines.lift()

	return b
}

// Read reads from the body, which must make progress within the timeout. Once a read fails, the connection reads
// nothing more.
func (b *Body) Read(p []byte) (int, error) {
	// The first read may write too, a 100 Continue. The write deadline is later than the read's, since HTTP/2 resets
	// the stream as soon as it passes, which would leave a stalled body without its response.
	b.deadlines.set(b.timeout, 2*b.timeout)
	n, err := b.body.Read(p)
	b.deadlines.lift()

	if err != nil && !errors.Is(err, io.EOF) {
		if b.err == nil {
			b.err = err
		}
		b.deadlines.expireRead()
	}

	return n, err //nolint:wrapcheck // io.EOF must stay as it is.
}

// Done ends the reading of the body: from now on, the response must be written within the timeout, which also bounds
// how long the server waits for the rest of a body that wasn't read to its end.
func (b *Body) Done() {
	b.deadlines.set(b.timeout, b.timeout)
	if b.err != nil {
		b.deadlines.expireRead()
	}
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

// Response is a response that may take any time to be written, such as a large file; see LongResponse.
type Response struct {
	http.ResponseWriter

	deadlines deadlines
	timeout   time.Duration
}

// LongResponse lifts the server's ReadTimeout and WriteTimeout from the response that w writes, for a handler that
// writes a body of any size, such as a file, which would otherwise have to be written within 15 seconds of the
// request's header. Instead, each write to the returned writer must make progress within that time, while the handler
// may take any time between the writes, such as to read from a slow disk. The handler must call Done once it has
// written the response. A w that can't set deadlines, such as an httptest.ResponseRecorder, keeps the server's.
func LongResponse(w http.ResponseWriter) *Response {
	return longResponse(w, timeout)
}

func longResponse(w http.ResponseWriter, timeout time.Duration) *Response {
	r := &Response{ResponseWriter: w, deadlines: newDeadlines(w), timeout: timeout}
	r.deadlines.lift()

	return r
}

// Write writes to the response, which must make progress within the timeout. That holds for reads too, since the
// server may read what's left of the request's body before it writes the first bytes of the response.
func (r *Response) Write(p []byte) (int, error) {
	r.deadlines.set(r.timeout, r.timeout)
	defer r.deadlines.lift()

	return r.ResponseWriter.Write(p) //nolint:wrapcheck // The writer's own error, as http.ResponseWriter returns it.
}

// FlushError sends what the server has buffered of the response, for http.ResponseController, which must make
// progress within the timeout as a Write must.
func (r *Response) FlushError() error {
	r.deadlines.set(r.timeout, r.timeout)
	defer r.deadlines.lift()

	return r.deadlines.rc.Flush() //nolint:wrapcheck // The writer's own error, as http.ResponseController returns it.
}

// Done ends the writing of the response: the server must send what it still has buffered within the timeout.
func (r *Response) Done() {
	r.deadlines.set(r.timeout, r.timeout)
}

// Unwrap returns the ResponseWriter that r wraps, for http.ResponseController.
func (r *Response) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// deadlines sets the read and write deadlines of a long transfer, which apply only while the server waits for the
// client. Past a deadline, HTTP/2 resets the stream, or fails the body, even while nothing is read or written, and
// HTTP/1.1 cancels the request's context, since the server reads the connection in the background to notice a client
// that closes it. A deadline that stayed set while the handler is busy would thus break off the transfer.
//
// The errors are dropped, since a ResponseWriter that can't set deadlines keeps the server's.
type deadlines struct {
	rc *http.ResponseController
}

func newDeadlines(w http.ResponseWriter) deadlines {
	return deadlines{rc: http.NewResponseController(w)}
}

// set sets the deadlines to the given times from now.
func (d deadlines) set(read, write time.Duration) {
	now := time.Now()
	_ = d.rc.SetReadDeadline(now.Add(read))
	_ = d.rc.SetWriteDeadline(now.Add(write))
}

// lift removes both deadlines.
func (d deadlines) lift() {
	_ = d.rc.SetReadDeadline(time.Time{})
	_ = d.rc.SetWriteDeadline(time.Time{})
}

// expireRead lets every further read fail at once. Before it answers, the server reads what's left of a body that
// the handler didn't read to its end, which would take the response's time.
func (d deadlines) expireRead() {
	_ = d.rc.SetReadDeadline(time.Now())
}
