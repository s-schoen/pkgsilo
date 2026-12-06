package packagefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/packagefile"
	"pkgsilo/core/packagefile/deb"
	"pkgsilo/core/packagefile/rpm"
)

func TestVersion_Compare(t *testing.T) {
	t.Parallel()

	tests := []struct {
		format, a, b string
		want         int
	}{
		{packagefile.FormatDeb, "1.10-1", "1.9-1", 1},
		{packagefile.FormatDeb, "1.0~rc1", "1.0", -1},
		{packagefile.FormatDeb, "1:0.1", "2.0", 1},
		{packagefile.FormatDeb, "1.0", "1.0", 0},
		{packagefile.FormatRPM, "1.10-1", "1.9-1", 1},
		{packagefile.FormatRPM, "1.0-1", "1.0-2", -1},
		{packagefile.FormatRPM, "1:0.1-1", "2.0-1", 1},
		{packagefile.FormatRPM, "1.0-1", "1.0-1", 0},
	}
	for _, tt := range tests {
		t.Run(tt.format+" "+tt.a+" "+tt.b, func(t *testing.T) {
			t.Parallel()

			a, err := packagefile.ParseVersion(tt.format, tt.a)
			require.NoError(t, err)
			b, err := packagefile.ParseVersion(tt.format, tt.b)
			require.NoError(t, err)

			assert.Equal(t, tt.want, a.Compare(b))
			assert.Equal(t, -tt.want, b.Compare(a))
		})
	}
}

func TestVersion_Compare_FormatsDiffer(t *testing.T) {
	t.Parallel()

	a, err := packagefile.ParseVersion(packagefile.FormatDeb, "1.0")
	require.NoError(t, err)
	b, err := packagefile.ParseVersion(packagefile.FormatRPM, "1.0-1")
	require.NoError(t, err)

	assert.Panics(t, func() { a.Compare(b) })
}

func TestParseVersion_Invalid(t *testing.T) {
	t.Parallel()

	_, err := packagefile.ParseVersion(packagefile.FormatDeb, "1.0 beta")
	require.ErrorIs(t, err, packagefile.ErrInvalid)
	require.ErrorIs(t, err, deb.ErrInvalid)

	_, err = packagefile.ParseVersion(packagefile.FormatRPM, "1.0")
	require.ErrorIs(t, err, packagefile.ErrInvalid)
	require.ErrorIs(t, err, rpm.ErrInvalid)

	_, err = packagefile.ParseVersion("apk", "1.0")
	require.ErrorIs(t, err, packagefile.ErrUnknownFormat)
}
