package packagefile

import (
	"context"
	"errors"
	"fmt"
	"io"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"pkgsilo/core/packagefile/deb"
	"pkgsilo/core/packagefile/rpm"
)

// The formats that Parser parses, named like the formats of a repository.
const (
	// FormatDeb is Debian's .deb, parsed by package deb.
	FormatDeb = "deb"
	// FormatRPM is RPM's binary .rpm, parsed by package rpm.
	FormatRPM = "rpm"
)

const (
	// tracerName is the instrumentation scope of the parser's spans. semconv has no spans of parsing packages, so
	// they're pkgsilo's own.
	tracerName    = "pkgsilo/core/packagefile"
	parseSpanName = "pkgsilo.packagefile.parse"
	// formatKey is the format parsed.
	formatKey = attribute.Key("pkgsilo.packagefile.format")
	// sizeKey is the size of the file parsed, in bytes.
	sizeKey = attribute.Key("pkgsilo.packagefile.size")
	// invalidKey tells that the file isn't a valid package of the format: an answer, not a failure of parsing.
	invalidKey = attribute.Key("pkgsilo.packagefile.invalid")
)

var (
	// ErrInvalid is wrapped, together with the format's own ErrInvalid, by every error of Parser.Parse about the
	// file's content. Its text is the format's, such as `invalid deb package: …`, for a client to read.
	ErrInvalid = errors.New("invalid package")
	// ErrUnknownFormat is returned for a format that Parser doesn't parse, a bug in the caller.
	ErrUnknownFormat = errors.New("unknown package format")
)

// Metadata holds the fields that every format has in common, as the format's own Metadata holds them, and the
// format's own Metadata with every field read, such as for rendering an index.
type Metadata struct {
	Name         string
	Version      string
	Architecture string
	Summary      string
	Description  string
	Maintainer   string
	Homepage     string
	Filename     string
	// Deb is what package deb read, for a .deb, and nil otherwise.
	Deb *deb.Metadata
	// RPM is what package rpm read, for an .rpm, and nil otherwise.
	RPM *rpm.Metadata
}

// Parser parses the files of every format, in spans.
type Parser struct {
	tracer trace.Tracer
}

// NewParser returns a Parser whose spans come from tracerProvider.
func NewParser(tracerProvider trace.TracerProvider) *Parser {
	return &Parser{tracer: tracerProvider.Tracer(tracerName)}
}

// Parse reads the common metadata of the file of the given format and size that r holds, with the parser of the
// format, in the span pkgsilo.packagefile.parse. An error about the file's content wraps ErrInvalid and the
// format's ErrInvalid; the span then tells that the file is invalid, but its status stays unset, since an invalid
// file is an answer. Any other error is one of r, or ErrUnknownFormat.
func (p *Parser) Parse(ctx context.Context, format string, r io.ReaderAt, size int64) (Metadata, error) {
	_, span := p.tracer.Start(ctx, parseSpanName,
		trace.WithAttributes(formatKey.String(format), sizeKey.Int64(size)))
	defer span.End()

	m, err := parse(format, r, size)
	switch {
	case errors.Is(err, ErrInvalid):
		span.SetAttributes(invalidKey.Bool(true))
	case err != nil:
		span.SetStatus(codes.Error, err.Error())
	}

	return m, err
}

func parse(format string, r io.ReaderAt, size int64) (Metadata, error) {
	switch format {
	case FormatDeb:
		m, err := deb.Parse(r, size)
		if err != nil {
			return Metadata{}, wrapInvalid(err, deb.ErrInvalid)
		}
		return Metadata{
			Name: m.Name, Version: m.Version, Architecture: m.Architecture, Summary: m.Summary,
			Description: m.Description, Maintainer: m.Maintainer, Homepage: m.Homepage, Filename: m.Filename,
			Deb: &m,
		}, nil
	case FormatRPM:
		m, err := rpm.Parse(r, size)
		if err != nil {
			return Metadata{}, wrapInvalid(err, rpm.ErrInvalid)
		}
		return Metadata{
			Name: m.Name, Version: m.Version, Architecture: m.Architecture, Summary: m.Summary,
			Description: m.Description, Maintainer: m.Maintainer, Homepage: m.Homepage, Filename: m.Filename,
			RPM: &m,
		}, nil
	default:
		return Metadata{}, fmt.Errorf("%w: %q", ErrUnknownFormat, format)
	}
}

// wrapInvalid returns err of a format's parser, which wraps ErrInvalid too if it wraps the format's own
// formatInvalid, with err's text.
func wrapInvalid(err, formatInvalid error) error {
	if errors.Is(err, formatInvalid) {
		return &invalidError{err: err}
	}

	return fmt.Errorf("read package: %w", err)
}

// invalidError is an error about a file's content: it wraps ErrInvalid and the format's error, with the text of
// the latter.
type invalidError struct {
	err error
}

func (e *invalidError) Error() string {
	return e.err.Error()
}

func (e *invalidError) Unwrap() []error {
	return []error{ErrInvalid, e.err}
}
