package packagetest

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/packagefile/deb"
)

func TestDeb_Build(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		deb  Deb
		want deb.Metadata
	}{
		{
			name: "minimal",
			deb:  NewDeb("foo", "1.0-1", "amd64"),
			want: deb.Metadata{
				Name: "foo", Version: "1.0-1", Architecture: "amd64", Filename: "foo_1.0-1_amd64.deb",
				Fields: []deb.Field{
					{Name: "Package", Value: "foo"},
					{Name: "Version", Value: "1.0-1"},
					{Name: "Architecture", Value: "amd64"},
				},
			},
		},
		{
			name: "with fields",
			deb: Deb{
				Name: "bar-utils", Version: "2:3.1~rc1", Architecture: "all",
				Fields: []Field{
					{Name: "Maintainer", Value: "Jane Doe <jane@example.org>"},
					{Name: "Description", Value: "bar tools\n More about them."},
				},
			},
			want: deb.Metadata{
				Name: "bar-utils", Version: "2:3.1~rc1", Architecture: "all",
				Summary: "bar tools", Description: "More about them.", Maintainer: "Jane Doe <jane@example.org>",
				Filename: "bar-utils_3.1~rc1_all.deb",
				Fields: []deb.Field{
					{Name: "Package", Value: "bar-utils"},
					{Name: "Version", Value: "2:3.1~rc1"},
					{Name: "Architecture", Value: "all"},
					{Name: "Maintainer", Value: "Jane Doe <jane@example.org>"},
					{Name: "Description", Value: "bar tools\n More about them."},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := tt.deb.Build(t)
			got, err := deb.Parse(bytes.NewReader(data), int64(len(data)))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDeb_Build_Deterministic(t *testing.T) {
	t.Parallel()
	d := NewDeb("foo", "1.0", "amd64")
	first := d.Build(t)

	assert.Equal(t, first, d.Build(t))
}
