package packagefile_test

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"pkgsilo/core/packagefile"
	"pkgsilo/core/packagefile/deb"
	"pkgsilo/core/packagefile/rpm"
	"pkgsilo/test/packagetest"
	"pkgsilo/test/telemetrytest"
)

func TestParser_Parse(t *testing.T) {
	t.Parallel()
	debFile := packagetest.Deb{
		Name: "hello", Version: "1:2.10-3", Architecture: "amd64",
		Fields: []packagetest.Field{
			{Name: "Maintainer", Value: "Jane Doe <jane@example.com>"},
			{Name: "Homepage", Value: "https://example.com/hello"},
			{Name: "Description", Value: "Says hello\n to the world."},
		},
	}.Build(t)
	rpmFile := packagetest.Rpm{
		Name: "hello", Version: "2.10", Release: "3", Architecture: "x86_64",
		Summary: "Says hello", Description: "Says hello to the world.", Packager: "Jane Doe <jane@example.com>",
		URL: "https://example.com/hello",
	}.Build(t)
	tests := map[string]struct {
		format string
		file   []byte
		want   packagefile.Metadata
	}{
		"deb": {
			format: packagefile.FormatDeb, file: debFile,
			want: packagefile.Metadata{
				Name: "hello", Version: "1:2.10-3", Architecture: "amd64", Summary: "Says hello",
				Description: "to the world.", Maintainer: "Jane Doe <jane@example.com>",
				Homepage: "https://example.com/hello", Filename: "hello_2.10-3_amd64.deb",
			},
		},
		"rpm": {
			format: packagefile.FormatRPM, file: rpmFile,
			want: packagefile.Metadata{
				Name: "hello", Version: "2.10-3", Architecture: "x86_64", Summary: "Says hello",
				Description: "Says hello to the world.", Maintainer: "Jane Doe <jane@example.com>",
				Homepage: "https://example.com/hello", Filename: "hello-2.10-3.x86_64.rpm",
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder := telemetrytest.New(t)

			got, err := packagefile.NewParser(recorder.TracerProvider()).
				Parse(t.Context(), tt.format, bytes.NewReader(tt.file), int64(len(tt.file)))

			require.NoError(t, err)
			// The format's own metadata is its parser's, which its tests cover.
			if tt.format == packagefile.FormatDeb {
				require.NotNil(t, got.Deb)
				assert.Nil(t, got.RPM)
				assert.Equal(t, tt.want.Name, got.Deb.Name)
			} else {
				require.NotNil(t, got.RPM)
				assert.Nil(t, got.Deb)
				assert.Equal(t, tt.want.Name, got.RPM.Name)
			}
			got.Deb, got.RPM = nil, nil
			assert.Equal(t, tt.want, got)
			spans := recorder.Spans()
			require.Len(t, spans, 1)
			assert.Equal(t, "pkgsilo.packagefile.parse", spans[0].Name())
			assert.ElementsMatch(t, []attribute.KeyValue{
				attribute.String("pkgsilo.packagefile.format", tt.format),
				attribute.Int64("pkgsilo.packagefile.size", int64(len(tt.file))),
			}, spans[0].Attributes())
			assert.Equal(t, codes.Unset, spans[0].Status().Code)
		})
	}
}

// TestParser_Parse_Invalid checks that a file of another format is invalid, with the error of the format's
// parser, and that the span tells so without an error status.
func TestParser_Parse_Invalid(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		format    string
		file      []byte
		formatErr error
	}{
		"rpm as deb": {
			format: packagefile.FormatDeb, file: packagetest.NewRpm("hello", "1.0", "1", "noarch").Build(t),
			formatErr: deb.ErrInvalid,
		},
		"deb as rpm": {
			format: packagefile.FormatRPM, file: packagetest.NewDeb("hello", "1.0", "all").Build(t),
			formatErr: rpm.ErrInvalid,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			recorder := telemetrytest.New(t)

			_, err := packagefile.NewParser(recorder.TracerProvider()).
				Parse(t.Context(), tt.format, bytes.NewReader(tt.file), int64(len(tt.file)))

			require.ErrorIs(t, err, packagefile.ErrInvalid)
			require.ErrorIs(t, err, tt.formatErr)
			assert.Contains(t, err.Error(), tt.formatErr.Error())
			spans := recorder.Spans()
			require.Len(t, spans, 1)
			assert.Contains(t, spans[0].Attributes(), attribute.Bool("pkgsilo.packagefile.invalid", true))
			assert.Equal(t, codes.Unset, spans[0].Status().Code)
		})
	}
}

// TestParser_Parse_ReaderError checks that an error of the reader isn't invalid and sets the span's status.
func TestParser_Parse_ReaderError(t *testing.T) {
	t.Parallel()
	recorder := telemetrytest.New(t)
	errRead := errors.New("disk failed")

	_, err := packagefile.NewParser(recorder.TracerProvider()).
		Parse(t.Context(), packagefile.FormatDeb, readerAt{iotest.ErrReader(errRead)}, 1000)

	require.ErrorIs(t, err, errRead)
	require.NotErrorIs(t, err, packagefile.ErrInvalid)
	spans := recorder.Spans()
	require.Len(t, spans, 1)
	assert.Equal(t, codes.Error, spans[0].Status().Code)
}

func TestParser_Parse_UnknownFormat(t *testing.T) {
	t.Parallel()

	_, err := packagefile.NewParser(telemetrytest.New(t).TracerProvider()).
		Parse(t.Context(), "apk", bytes.NewReader(nil), 0)

	assert.ErrorIs(t, err, packagefile.ErrUnknownFormat)
}

// readerAt is an io.ReaderAt whose every read fails like its reader.
type readerAt struct {
	r io.Reader
}

func (r readerAt) ReadAt(p []byte, _ int64) (int, error) {
	return r.r.Read(p)
}
